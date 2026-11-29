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
// 注意不要用 TrimSpace：它还会吃掉 tab/换行，而 MySQL 的 TRIM 只去空格。
// 改这里就要改迁移，并由 TestNameNormParity（需 STARVEIL_TEST_DSN）对拍。
func normalizedName(name string) string {
	name = strings.ReplaceAll(name, " ", "")
	name = strings.ReplaceAll(name, "　", "")
	return strings.ToLower(name)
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
	status     string
	legacy     bool
	sameSource bool
}

// matchDecision 是首采匹配的结论：
//
//	alias 非空 → 同源重复，记别名；
//	auto  非空 → 跨源强匹配，挂线路；
//	pairs  → 同源多候选之间本来就是重复，落候选表等人工并表；
//	weak   → 建新卡后落跨源候选。
type matchDecision struct {
	alias *matchCandidate
	auto  *matchCandidate
	pairs [][2]int
	weak  []matchCandidate
}

// findMatch 的优先级：同源重复 > 跨源强匹配 > 候选/新建。
//
// 同源（该 source_site_id 已绑过这部作品）按 owner 口径一律视为重复：
// 唯一候选直接记别名，不要求演员交集/分类根；多个候选把这几部作品互相入候选表，
// 新条目仍指向 id 最小的那个，不新建卡。
func (r *CollectRepo) findMatch(ctx context.Context, in VodUpsert) (matchDecision, error) {
	year := strings.TrimSpace(in.Year)
	if normalizedName(in.Name) == "" || year == "" {
		return matchDecision{}, nil
	}
	root, err := r.categoryRoot(ctx, in.CategoryID)
	if err != nil {
		return matchDecision{}, err
	}
	cands, err := r.matchCandidates(ctx, in, year)
	if err != nil {
		return matchDecision{}, err
	}
	return classifyCandidates(cands, root, in), nil
}

// classifyCandidates 把候选分成：同源重复、跨源强匹配、待确认。
// 同源优先（owner 口径：同源=重复），其次唯一强匹配，其余进候选表。
func classifyCandidates(cands []matchRow, root int, in VodUpsert) matchDecision {
	var (
		d      matchDecision
		same   []matchCandidate
		cross  []matchCandidate
		strong []matchCandidate
		review []matchCandidate
	)
	for _, c := range cands {
		mc := matchCandidate{
			vodID: c.vodID, sameSource: c.sameSource,
			hits: castOverlap(c.actor, c.director, in.Actor, in.Director),
		}
		mc.score = candidateScore(mc.hits)
		if c.sameSource {
			same = append(same, mc)
			continue
		}
		if root != 0 && c.root != root {
			// 分类根不同不自动并（可能是纪录片/剧集同名），但必须落候选：
			// 直接丢弃会让这类重复永远不出现在人工复核里。
			mc.reason = "category_mismatch"
			review = append(review, mc)
			continue
		}
		cross = append(cross, mc)
		if mc.hits > 0 && c.status == "published" && !c.legacy {
			strong = append(strong, mc)
		}
	}
	if len(same) > 0 {
		d.alias = &same[0]
		d.pairs = samePairs(same)
		return d
	}
	if len(strong) == 1 {
		d.auto = &strong[0]
		return d
	}
	d.weak = append(cross, review...)
	return d
}

// samePairs 把同源多候选两两配对，供后台并表。
func samePairs(same []matchCandidate) [][2]int {
	pairs := make([][2]int, 0, len(same)*(len(same)-1)/2)
	for i := range same {
		for j := i + 1; j < len(same); j++ {
			pairs = append(pairs, [2]int{same[i].vodID, same[j].vodID})
		}
	}
	return pairs
}

// matchCandidate 是候选作品的匹配结果。
type matchCandidate struct {
	vodID      int
	sameSource bool
	hits       int
	score      int
	// reason 是落候选时的证据标签：weak（演职无交集）/ category_mismatch（分类根不同）。
	reason string
}

// matchCandidates 按归一化片名 + 年份取候选（走 idx_vod_name_norm），上限 20。
//
// 不按 status/legacy_sparse 过滤：已下线旧片与存量稀疏作品也要参与「同源重复」判断，
// 否则同一源会被重新采成新卡。是否允许自动挂载由调用方按 status/legacy 再收口。
// sameSource 用 EXISTS 判断该作品是否已经绑过同一个采集源：已绑过说明这是同源重复。
func (r *CollectRepo) matchCandidates(ctx context.Context, in VodUpsert, year string) ([]matchRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT v.id, v.actor, v.director,
 COALESCE(NULLIF(c.parent_id, 0), c.id), v.status, v.legacy_sparse,
 EXISTS(SELECT 1 FROM vod_source s
        WHERE s.vod_id = v.id AND s.source_site_id = ? AND s.status = 'active')
 FROM vod v LEFT JOIN category c ON c.id = v.category_id
 WHERE v.deleted_at IS NULL AND v.name_norm = ? AND v.year = ?
 ORDER BY v.id LIMIT 20`, in.SourceSiteID, normalizedName(in.Name), year)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询匹配候选失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]matchRow, 0, 4)
	for rows.Next() {
		var (
			c      matchRow
			legacy int
		)
		if err := rows.Scan(&c.vodID, &c.actor, &c.director, &c.root, &c.status, &legacy, &c.sameSource); err != nil {
			return nil, fmt.Errorf("mysql: 扫描匹配候选失败: %w", err)
		}
		c.legacy = legacy != 0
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
		reason := c.reason
		if reason == "" {
			reason = "weak"
		}
		evidence, err := json.Marshal(map[string]any{
			"reason":      reason,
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

// recordPairs 把「同一源里重名的多部作品」互相入候选表（kind=same）。
//
// 这类重复与本次新条目无关，是已有作品之间就该并表；新条目只做别名，
// 不新建卡。人工处理后按 candidate 决定并哪两部。
func (r *CollectRepo) recordPairs(ctx context.Context, in VodUpsert, pairs [][2]int) error {
	for _, p := range pairs {
		a, b := p[0], p[1]
		if a > b {
			a, b = b, a
		}
		evidence, err := json.Marshal(map[string]any{
			"reason": "same_source_multi",
			"name":   in.Name,
			"year":   in.Year,
		})
		if err != nil {
			return fmt.Errorf("mysql: 编码候选证据失败: %w", err)
		}
		if _, err := r.db.db.ExecContext(ctx, `INSERT INTO vod_merge_candidate
 (kind, vod_a_id, vod_b_id, score, evidence, status) VALUES ('same',?,?,90,?,'pending')
 ON DUPLICATE KEY UPDATE score = VALUES(score), evidence = VALUES(evidence)`,
			a, b, evidence); err != nil {
			return fmt.Errorf("mysql: 写同源重复候选失败: %w", err)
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
	if cand.alias != nil {
		// 同源重复：多个同源候选之间先入候选表，本次条目仍指向最小 id，不建卡。
		if err := r.recordPairs(ctx, in, cand.pairs); err != nil {
			return 0, false, err
		}
		return r.attachMatched(ctx, *cand.alias, in, sources)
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
