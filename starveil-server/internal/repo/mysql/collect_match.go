package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// 本文件是「首采匹配」：没见过源键时，判断该建新片、挂副源，还是记同源别名。
// 所有可能写绑定/建片的入口都在这里拿 GET_LOCK，见 lockVodMatch。

// sqlExecer 抽 ExecContext：同一段 SQL 既能跑在连接池，也能跑进事务。
type sqlExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// normalizedName 必须与 0089 的生成列逐字节一致：
// LOWER(TRIM(REPLACE(REPLACE(name,' ',”),'　',”))).
// 改这里就要改迁移，并由 TestNameNormParity（需 STARVEIL_TEST_DSN）对拍。
func normalizedName(name string) string {
	name = strings.ReplaceAll(name, " ", "")
	name = strings.ReplaceAll(name, "　", "")
	return strings.ToLower(strings.TrimSpace(name))
}

// matchLockKey 用「归一化片名 + 年份」做锁键；同一部片的首采必须串行。
func matchLockKey(name, year string) string {
	sum := sha256.Sum256([]byte(normalizedName(name) + "|" + strings.TrimSpace(year)))
	return "vod_match:" + hex.EncodeToString(sum[:])[:24]
}

// lockVodMatch 在独立连接上拿会话级命名锁，返回释放函数。
//
// 等待 5s；GET_LOCK 返回 0（超时）或 NULL（错误）都按可重试错误返回，
// 由采集任务的重试/死信链路处理，绝不"没拿到锁也继续写"。
// 释放必须在同一条连接上，且要在事务提交之后（调用方负责）。
func (r *CollectRepo) lockVodMatch(ctx context.Context, name, year string) (func(), error) {
	key := matchLockKey(name, year)
	conn, err := r.db.db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("mysql: 获取匹配锁连接失败: %w", err)
	}
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 5)", key).Scan(&got); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("mysql: 获取匹配锁失败: %w", err)
	}
	if !got.Valid || got.Int64 != 1 {
		_ = conn.Close()
		return nil, fmt.Errorf("mysql: 等待匹配锁超时（%s）", key)
	}
	return func() {
		var released sql.NullInt64
		_ = conn.QueryRowContext(context.WithoutCancel(ctx),
			"SELECT RELEASE_LOCK(?)", key).Scan(&released)
		_ = conn.Close()
	}, nil
}

// matchRow 是候选作品在匹配阶段需要的列。
type matchRow struct {
	vodID      int
	actor      string
	director   string
	root       int
	sameSource bool
}

// matchDecision 是首采匹配的结论：auto 非空才自动挂/合，其余进候选表等人工。
type matchDecision struct {
	auto *matchCandidate
	weak []matchCandidate
}

// findMatch 只有「唯一一个强匹配（演员或导演至少一个交集）」才自动处理。
// 零交集、字段缺失、多个强匹配都只落候选，不自动合并：
// 误合要把两部剧的收藏/进度/弹幕搅在一起，代价远高于多一张卡。
func (r *CollectRepo) findMatch(ctx context.Context, in VodUpsert) (matchDecision, error) {
	if normalizedName(in.Name) == "" || strings.TrimSpace(in.Year) == "" {
		return matchDecision{}, nil
	}
	root, err := r.categoryRoot(ctx, in.CategoryID)
	if err != nil {
		return matchDecision{}, err
	}
	cands, err := r.matchCandidates(ctx, in)
	if err != nil {
		return matchDecision{}, err
	}
	strong := make([]matchCandidate, 0, 2)
	weak := make([]matchCandidate, 0, len(cands))
	for _, c := range cands {
		if root != 0 && c.root != root {
			continue
		}
		mc := matchCandidate{
			vodID: c.vodID, sameSource: c.sameSource,
			hits: castOverlap(c.actor, c.director, in.Actor, in.Director),
		}
		mc.score = candidateScore(mc.hits)
		if mc.hits > 0 {
			strong = append(strong, mc)
		}
		weak = append(weak, mc)
	}
	if len(strong) == 1 {
		return matchDecision{auto: &strong[0]}, nil
	}
	return matchDecision{weak: weak}, nil
}

// candidateScore 是入候选表的置信度：片名+年份是前提（60），交集每命中一个 +10。
func candidateScore(hits int) int {
	score := 60 + hits*10
	if score > 100 {
		score = 100
	}
	return score
}

// matchCandidate 是候选作品的匹配结果。
type matchCandidate struct {
	vodID      int
	sameSource bool
	hits       int
	score      int
}

// matchCandidates 按归一化片名 + 年份取候选（走 idx_vod_name_norm），上限 20。
//
// sameSource 用 EXISTS 判断该作品是否已经绑过同一个采集源：已绑过说明这是同源重复，
// 只能记别名，不能再挂一条线路。
func (r *CollectRepo) matchCandidates(ctx context.Context, in VodUpsert) ([]matchRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT v.id, v.actor, v.director,
 COALESCE(NULLIF(c.parent_id, 0), c.id),
 EXISTS(SELECT 1 FROM vod_source s
        WHERE s.vod_id = v.id AND s.source_site_id = ? AND s.status = 'active')
 FROM vod v LEFT JOIN category c ON c.id = v.category_id
 WHERE v.deleted_at IS NULL AND v.status = 'published' AND v.legacy_sparse = 0
   AND v.name_norm = ? AND v.year = ?
 ORDER BY v.id LIMIT 20`, in.SourceSiteID, normalizedName(in.Name), in.Year)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询匹配候选失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]matchRow, 0, 4)
	for rows.Next() {
		var c matchRow
		if err := rows.Scan(&c.vodID, &c.actor, &c.director, &c.root, &c.sameSource); err != nil {
			return nil, fmt.Errorf("mysql: 扫描匹配候选失败: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历匹配候选失败: %w", err)
	}
	return out, nil
}

// categoryRoot 取分类根（两级分类：有 parent 取 parent，否则取自己）。
func (r *CollectRepo) categoryRoot(ctx context.Context, id int) (int, error) {
	if id <= 0 {
		return 0, nil
	}
	var root int
	err := r.db.db.QueryRowContext(ctx,
		"SELECT COALESCE(NULLIF(parent_id, 0), id) FROM category WHERE id = ?", id).Scan(&root)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取分类根失败: %w", err)
	}
	return root, nil
}

// castOverlap 返回演员/导演交集命中数（0 表示没有硬证据）。
//
// 只有 >0 才算强匹配；零交集或任一侧字段缺失都只进候选表。
// 片段按中英文标点拆，大小写不敏感。
func castOverlap(aActor, aDirector, bActor, bDirector string) int {
	aAct, bAct := castTokens(aActor), castTokens(bActor)
	aDir, bDir := castTokens(aDirector), castTokens(bDirector)
	return len(castIntersect(aAct, bAct)) + len(castIntersect(aDir, bDir))
}

// castTokens 拆分演员/导演串，去掉空项与空格。
func castTokens(s string) map[string]struct{} {
	out := make(map[string]struct{}, 4)
	fields := strings.FieldsFunc(s, func(r rune) bool {
		switch r {
		case ',', '，', '、', '/', '|', ';', '；':
			return true
		}
		return false
	})
	for _, f := range fields {
		f = strings.ToLower(strings.TrimSpace(f))
		if f != "" {
			out[f] = struct{}{}
		}
	}
	return out
}

func castIntersect(a, b map[string]struct{}) map[string]struct{} {
	out := make(map[string]struct{})
	for k := range a {
		if _, ok := b[k]; ok {
			out[k] = struct{}{}
		}
	}
	return out
}

// insertAliasBinding 记同源重复别名：指向该源现有主绑定，不参与线路。
func insertAliasBinding(ctx context.Context, tx *sql.Tx, vodID int, in VodUpsert) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO vod_source
 (vod_id, source_site_id, source_vod_id, status, duplicate_of, priority, source_updated_at)
 SELECT ?, ?, ?, 'duplicate',
   (SELECT s2.id FROM vod_source s2
     WHERE s2.vod_id = ? AND s2.source_site_id = ? AND s2.status = 'active'
     ORDER BY s2.priority ASC, s2.id ASC LIMIT 1),
   100, NOW(3)`,
		vodID, in.SourceSiteID, strconv.FormatInt(int64(in.SourceVodID), 10), vodID, in.SourceSiteID)
	if err != nil {
		return fmt.Errorf("mysql: 写同源别名失败: %w", err)
	}
	return nil
}

// createMatched 建片 + 建绑定 + 弱候选入队在同一个事务：任何一步失败整段重试，
// 不会留下「片建了但候选丢了」的半状态。筛选标签在提交后同步。
func (r *CollectRepo) createMatched(ctx context.Context, in VodUpsert, weak []matchCandidate) (int, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mysql: 开启建片事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	id, err := insertVod(ctx, tx, in)
	if err != nil {
		return 0, err
	}
	if err := ensureSourceRowOn(ctx, tx, id, in.SourceSiteID, in.SourceVodID); err != nil {
		return 0, err
	}
	if err := recordCandidatesOn(ctx, tx, id, in, weak); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交建片事务失败: %w", err)
	}
	if err := syncVodFacetTags(ctx, r.db, id, in.Area, in.Year, in.Class, in.Lang); err != nil {
		return 0, err
	}
	return id, nil
}

// recordCandidatesOn 把弱候选写进待确认队列。
//
// 只刷新分数与证据，不覆盖已处理状态（rejected/merged 是人工结论，采集无权改回）。
// 同源弱匹配记 kind=same（别名待确认），跨源记 kind=cross（合并在待确认）。
func recordCandidatesOn(ctx context.Context, q sqlExecer, vodID int, in VodUpsert, weak []matchCandidate) error {
	for _, c := range weak {
		a, b := vodID, c.vodID
		if a > b {
			a, b = b, a
		}
		kind := "cross"
		if c.sameSource {
			kind = "same"
		}
		evidence, err := json.Marshal(map[string]any{
			"reason":      "weak",
			"name":        in.Name,
			"year":        in.Year,
			"hits":        c.hits,
			"same_source": c.sameSource,
		})
		if err != nil {
			return fmt.Errorf("mysql: 编码候选证据失败: %w", err)
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO vod_merge_candidate
 (kind, vod_a_id, vod_b_id, score, evidence, status) VALUES (?,?,?,?,?,'pending')
 ON DUPLICATE KEY UPDATE score = VALUES(score), evidence = VALUES(evidence)`,
			kind, a, b, c.score, evidence); err != nil {
			return fmt.Errorf("mysql: 写归并候选失败: %w", err)
		}
	}
	return nil
}

// attachMatched 把本次源挂到已有作品：同源重复只记别名，跨源则加绑定后写线路。
func (r *CollectRepo) attachMatched(ctx context.Context, cand matchCandidate, in VodUpsert, sources []vod.Source) (int, bool, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, fmt.Errorf("mysql: 开启绑定事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if cand.sameSource {
		err = insertAliasBinding(ctx, tx, cand.vodID, in)
	} else {
		err = ensureSourceRowOn(ctx, tx, cand.vodID, in.SourceSiteID, in.SourceVodID)
	}
	if err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("mysql: 提交绑定事务失败: %w", err)
	}
	if cand.sameSource {
		return cand.vodID, false, r.touchSourceRow(ctx, in.SourceSiteID, in.SourceVodID)
	}
	return cand.vodID, false, r.applySource(ctx, cand.vodID, in, sources)
}

// SaveVod 采集写入总入口：解析绑定 → 必要时的匹配 → 线路与剧集。
//
// 快路径（vod 旧唯一键 / vod_source 已有绑定）不拿锁；只有「没见过这个源键」才进
// 匹配锁，锁内重查一次再决定：建新片、挂副源、还是记同源别名。
func (r *CollectRepo) SaveVod(ctx context.Context, in VodUpsert, sources []vod.Source) (int, bool, error) {
	if id, found, err := r.resolveSource(ctx, in); err != nil || found {
		if err != nil {
			return 0, false, err
		}
		return id, false, r.applySource(ctx, id, in, sources)
	}
	return r.saveUnseen(ctx, in, sources)
}

// resolveSource 走两条已有绑定路径；found=true 时 id 就是目标作品。
func (r *CollectRepo) resolveSource(ctx context.Context, in VodUpsert) (int, bool, error) {
	if in.SourceSiteID <= 0 || in.SourceVodID <= 0 {
		return 0, false, nil
	}
	if id, ok, err := r.findBySourceID(ctx, in); err != nil {
		return 0, false, err
	} else if ok {
		return id, true, r.ensureSourceRow(ctx, id, in.SourceSiteID, in.SourceVodID)
	}
	b, err := r.lookupBinding(ctx, in.SourceSiteID, in.SourceVodID)
	if err != nil {
		return 0, false, err
	}
	if !b.found {
		return 0, false, nil
	}
	return b.vodID, true, nil
}

// applySource 把剧集写到目标作品；同源别名会在 ReplaceSource 内部被识别并跳过。
func (r *CollectRepo) applySource(ctx context.Context, vodID int, in VodUpsert, sources []vod.Source) error {
	return r.ReplaceSource(ctx, vodID, in.SourceSiteID, in.SourceVodID, sources)
}

// saveUnseen 处理「这个源键没有绑定」：拿匹配锁，锁内重查后再决定。
//
// 锁内重查不能省：两个 worker 同时首采同一部片时，先拿锁的建完，后拿锁的必须
// 在锁内看到结果，而不是按锁前的快照再建一行。
func (r *CollectRepo) saveUnseen(ctx context.Context, in VodUpsert, sources []vod.Source) (int, bool, error) {
	release, err := r.lockVodMatch(ctx, in.Name, in.Year)
	if err != nil {
		return 0, false, err
	}
	defer release()

	if id, found, err := r.resolveSource(ctx, in); err != nil || found {
		if err != nil {
			return 0, false, err
		}
		return id, false, r.applySource(ctx, id, in, sources)
	}
	cand, err := r.findMatch(ctx, in)
	if err != nil {
		return 0, false, err
	}
	if cand.auto != nil {
		return r.attachMatched(ctx, *cand.auto, in, sources)
	}
	id, err := r.createMatched(ctx, in, cand.weak)
	if err != nil {
		return 0, false, err
	}
	return id, true, r.applySource(ctx, id, in, sources)
}
