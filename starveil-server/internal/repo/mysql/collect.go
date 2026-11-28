package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// CollectRepo 是采集写库所需的能力。
type CollectRepo struct {
	db *DB
}

// NewCollectRepo 构造仓库。
func NewCollectRepo(db *DB) *CollectRepo { return &CollectRepo{db: db} }

// CategoryID 按名称取分类 id，不存在则创建（采集源分类名千奇百怪，必须能自建）。
func (r *CollectRepo) CategoryID(ctx context.Context, name string) (int, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "未分类"
	}
	var id int
	err := r.db.db.QueryRowContext(ctx, "SELECT id FROM category WHERE name = ? LIMIT 1", name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("mysql: 查询分类失败: %w", err)
	}
	res, ierr := r.db.db.ExecContext(ctx,
		"INSERT INTO category (name, parent_id, sort) VALUES (?, 0, 0)", name)
	if ierr != nil {
		// 并发下可能已被别的 worker 建好
		if qerr := r.db.db.QueryRowContext(ctx,
			"SELECT id FROM category WHERE name = ? LIMIT 1", name).Scan(&id); qerr == nil {
			return id, nil
		}
		return 0, fmt.Errorf("mysql: 建分类失败: %w", ierr)
	}
	newID, _ := res.LastInsertId()
	return int(newID), nil
}

// UpsertVod 按 (source_site_id, source_vod_id) 幂等写入影片，返回 (本地 id, 是否首次新增, 错误)。
//
// 三条命中路径：vod 上的旧唯一键（canonical 行）→ vod_source（合并后的绑定、同源别名）→ 新建。
// 前两条都要顺手补一行 vod_source（自愈），否则回填没跑到的源会被当成新片再插一行。
func (r *CollectRepo) UpsertVod(ctx context.Context, in VodUpsert) (int, bool, error) {
	if in.SourceSiteID > 0 && in.SourceVodID > 0 {
		if id, ok, err := r.findBySourceID(ctx, in); err != nil {
			return 0, false, err
		} else if ok {
			return id, false, r.ensureSourceRow(ctx, id, in.SourceSiteID, in.SourceVodID)
		}
		if b, err := r.lookupBinding(ctx, in.SourceSiteID, in.SourceVodID); err != nil {
			return 0, false, err
		} else if b.found {
			return b.vodID, false, r.touchSourceRow(ctx, in.SourceSiteID, in.SourceVodID)
		}
	}
	id, err := r.insertVod(ctx, in)
	if err != nil {
		return 0, false, err
	}
	return id, true, r.ensureSourceRow(ctx, id, in.SourceSiteID, in.SourceVodID)
}

// insertVod 新建影片并同步筛选标签；vod_source 绑定由调用方补。
func (r *CollectRepo) insertVod(ctx context.Context, in VodUpsert) (int, error) {
	// area_list / year_list / class_list / lang_list 是多值字段的规范化副本（JSON 数组
	// 文本），筛选走 JSON_CONTAINS，读写口径统一在 vod.ValueList。采集现在能从
	// vod_class / vod_lang 拿到题材与语言，四列都写；源站没给的那个字段落 NULL。
	res, err := r.db.db.ExecContext(ctx, `INSERT INTO vod
 (name, sub_name, category_id, class, lang, year, area, actor, director, blurb,
  remarks, poster, backdrop, score, content, hits, is_finished, published_at, source_updated_at,
  area_list, year_list, class_list, lang_list,
  status, source_site_id, source_vod_id)
 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?, 'published', ?, ?)`,
		in.Name, in.SubName, in.CategoryID, in.Class, in.Lang,
		in.Year, in.Area, in.Actor, in.Director, in.Blurb,
		in.Remarks, in.Poster, in.Backdrop, in.Score, in.Content, in.Hits, in.IsFinished,
		nullableTime(in.PublishedAt), nullableTime(in.SourceUpdatedAt),
		vod.ValueList(in.Area), vod.ValueList(in.Year),
		vod.ValueList(in.Class), vod.ValueList(in.Lang),
		in.SourceSiteID, nullableID(in.SourceVodID))
	if err != nil {
		return 0, fmt.Errorf("mysql: 新增影片失败: %w", err)
	}
	id, _ := res.LastInsertId()
	if err := syncVodFacetTags(ctx, r.db, int(id), in.Area, in.Year, in.Class, in.Lang); err != nil {
		return 0, err
	}
	return int(id), nil
}

// findBySourceID 命中已有影片时就地更新并返回 id。
//
// 必须按 (source_site_id, source_vod_id) 查：vod 的唯一键就是这两列。原来只按
// source_vod_id 全局匹配，A 站的 id 会命中 B 站编号相同的另一部片，采集直接串改别人的影片
// （跨源串片）。按唯一键前缀查同时也避免全表扫。
//
// source_vod_id 是 varchar，绑定参数必须传**字符串**：给整数时 MySQL 会把两边都转成
// double 比较，而聚合源的 19 位 id（9000000000000000571）在 double 下全部相等——
// 几十条会被判成同一条，第一条入库、其余全落进"已存在"分支。
func (r *CollectRepo) findBySourceID(ctx context.Context, in VodUpsert) (int, bool, error) {
	var id int
	// 绑成字符串：列是 varchar，给整数会让 MySQL 把两边转 double 比较（见上方注释）。
	// 不用 CAST(? AS CHAR)——那会引入连接排序规则，和列的 utf8mb4_unicode_ci 冲突。
	idText := strconv.FormatInt(int64(in.SourceVodID), 10)
	err := r.db.db.QueryRowContext(ctx,
		"SELECT id FROM vod WHERE source_site_id = ? AND source_vod_id = ? LIMIT 1",
		in.SourceSiteID, idText).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("mysql: 查询影片失败: %w", err)
	}
	// *_list 必须跟着源字段一起刷新：留着旧的规范化副本，筛选结果就会和页面上
	// 显示的地区 / 题材对不上（同一行的两份数据各说各话）。
	//
	// backdrop 用 COALESCE(NULLIF(?, ''), backdrop)：源站这次没给横图时保留上一次的
	// 好数据。空串覆盖等于每跑一轮采集就把横图擦一次，而多数源站只在详情接口给这个字段。
	// 不在这里抬 updated_at：采集成功不等于内容变化，空响应会把 newest 列表搅乱。
	// 真正的结构更新由 ReplaceSource 全部落库后统一 bumpVodUpdated。
	if _, err := r.db.db.ExecContext(ctx, `UPDATE vod SET name=?, sub_name=?, category_id=?,
 class=?, lang=?, poster=?, backdrop=COALESCE(NULLIF(?, ''), backdrop),
 remarks=?, year=?, area=?, actor=?, director=?, blurb=?,
 is_finished=?, published_at=?, source_updated_at=?, area_list=?, year_list=?, class_list=?,
 lang_list=?, score=?, content=?, hits=?, status='published'
 WHERE id=?`, in.Name, in.SubName, in.CategoryID, in.Class, in.Lang, in.Poster, in.Backdrop,
		in.Remarks, in.Year, in.Area, in.Actor, in.Director, in.Blurb, in.IsFinished,
		nullableTime(in.PublishedAt), nullableTime(in.SourceUpdatedAt),
		vod.ValueList(in.Area), vod.ValueList(in.Year), vod.ValueList(in.Class),
		vod.ValueList(in.Lang), in.Score, in.Content, in.Hits, id); err != nil {
		return 0, false, fmt.Errorf("mysql: 更新影片失败: %w", err)
	}
	if err := syncVodFacetTags(ctx, r.db, id, in.Area, in.Year, in.Class, in.Lang); err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// VodUpsert 是采集写入参数。
type VodUpsert struct {
	Name            string
	SubName         string
	CategoryID      int
	Class           string
	Lang            string
	Poster          string
	Backdrop        string
	Remarks         string
	Year            string
	Area            string
	Actor           string
	Director        string
	Blurb           string
	IsFinished      bool
	Score           float64
	Content         string
	Hits            int
	PublishedAt     time.Time
	SourceUpdatedAt time.Time
	// SourceSiteID 是采集源 id（collect_source.id），与 SourceVodID 一起构成幂等键。
	SourceSiteID int
	SourceVodID  int
}

// ReplaceSource 用一个源的采集结果替换它在该作品下的线路与剧集。
//
// 与旧 ReplaceEpisodes 的区别：线路不再是「本次响应里的第几个」，而是 vod_line 里
// 持久化的 sid。源站换线路顺序、或同一作品有多个源时，sid 不会漂移，
// 不同源也不会互写同一 uk_ep 键。
//
// 取舍照旧：源站自己改集号时，play_log / episode_unlock 里记录的 episode_no 会错位，
// 这一层修不了（源站只给集号，不给稳定集 id）；宁可让进度错位，
// 也不每次采集删表重建。
func (r *CollectRepo) ReplaceSource(ctx context.Context, vodID, sourceID, sourceVodID int, sources []vod.Source) error {
	status, err := r.sourceRowStatus(ctx, sourceID, sourceVodID)
	if err != nil {
		return err
	}
	if status == "duplicate" {
		// 同源重复别名：不追加线路、不改作品，只记该源刚采过。
		return r.touchSourceRow(ctx, sourceID, sourceVodID)
	}
	lines := mergeSourceLines(sources)
	if len(lines) > 0 {
		if err := retryLineRace(ctx, func() error {
			return r.replaceSourceOnce(ctx, vodID, sourceID, lines)
		}); err != nil {
			return err
		}
	}
	if err := r.touchSourceRow(ctx, sourceID, sourceVodID); err != nil {
		return err
	}
	if len(lines) == 0 {
		// 空响应只记「这个源刚采过」：不删线、不删集，也不抬 vod.updated_at。
		return nil
	}
	primary, err := r.sourceIsPrimary(ctx, vodID, sourceID, sourceVodID)
	if err != nil || !primary {
		return err
	}
	return r.bumpVodUpdated(ctx, vodID)
}

// errLineRace 表示 sid 分配被并发写抢先（插入线路时撞主键/唯一键）。
// 整段事务重试即可：第二次会读到对方已经落库的线路。
var errLineRace = errors.New("mysql: 线路并发分配冲突")

// retryLineRace 重试两类并发错误：sid 分配被抢先（1062）与 InnoDB 死锁/锁等待（1213/1205）。
// 线路与剧集是一体的，任何一步失败都整段重开，不能半提交。
func retryLineRace(ctx context.Context, op func() error) error {
	var err error
	for i := range 3 {
		if err = op(); err == nil || (!errors.Is(err, errLineRace) && !isLockConflict(err)) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Duration(i+1) * 20 * time.Millisecond):
		}
	}
	return err
}

// replaceSourceOnce 是一个源的完整替换：分配 sid、按 sid 写集、按 sid 删旧集，同一事务。
func (r *CollectRepo) replaceSourceOnce(ctx context.Context, vodID, sourceID int, lines []sourceLine) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	mapped, err := ensureSourceLines(ctx, tx, vodID, sourceID, lines)
	if err != nil {
		return err
	}
	for _, ln := range mapped {
		rows := flattenLine(vodID, ln.sid, ln.from, ln.episodes)
		if err := upsertEpisodes(ctx, tx, rows); err != nil {
			return err
		}
		if err := deleteStaleEpisodes(ctx, tx, vodID, ln.sid, rows); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("mysql: 提交剧集失败: %w", err)
	}
	return nil
}

// retryLockConflict 对 InnoDB 死锁（1213）/ 锁等待超时（1205）做有限重试。
//
// 只重试这两类：它们由并发顺序决定，重放一次多半就过；
// 数据类错误重试多少次都一样，重试反而把真正的 bug 掩盖成"偶发失败"。
func retryLockConflict(ctx context.Context, op func() error) error {
	const attempts = 4
	delay := 40 * time.Millisecond
	var err error
	for i := 0; i < attempts; i++ {
		err = op()
		if err == nil || !isLockConflict(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(delay):
		}
		delay *= 2
	}
	return err
}

// isLockConflict 判断是否为死锁或锁等待超时（MySQL 错误码 1213 / 1205）。
func isLockConflict(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1213") || strings.Contains(msg, "Error 1205")
}

// episodeBatch 是单条多值 INSERT / DELETE 的最大行数。
//
// 500 行 × 6 列 = 3000 个占位符，离驱动的参数上限还很远，单条语句也只有几十 KB：
// 再大对吞吐没有帮助（真正的瓶颈是往返次数），只会让出错时的语句没法读。
const episodeBatch = 500

// episodeRow 是待写入的一行剧集。
type episodeRow struct {
	vodID int
	sid   int
	from  string
	no    int
	title string
	url   string
}

// episodeKey 是剧集的业务键（不含 vod_id：一次调用只处理一部片）。
type episodeKey struct {
	sid int
	no  int
}

// upsertEpisodes 分批写入全部剧集。
func upsertEpisodes(ctx context.Context, tx *sql.Tx, rows []episodeRow) error {
	for start := 0; start < len(rows); start += episodeBatch {
		end := min(start+episodeBatch, len(rows))
		if err := upsertEpisodeChunk(ctx, tx, rows[start:end]); err != nil {
			return err
		}
	}
	return nil
}

// upsertEpisodeChunk 写一批剧集：命中 uk_ep 时就地更新，行 id 不变。
func upsertEpisodeChunk(ctx context.Context, tx *sql.Tx, chunk []episodeRow) error {
	var b strings.Builder
	b.WriteString("INSERT INTO vod_episode (vod_id, source_index, source_name, episode_no, title, url) VALUES ")
	args := make([]any, 0, len(chunk)*6)
	for i, ep := range chunk {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("(?,?,?,?,?,?)")
		args = append(args, ep.vodID, ep.sid, ep.from, ep.no, ep.title, ep.url)
	}
	b.WriteString(" ON DUPLICATE KEY UPDATE source_name = VALUES(source_name),")
	b.WriteString(" title = VALUES(title), url = VALUES(url), status = 'ready'")
	if _, err := tx.ExecContext(ctx, b.String(), args...); err != nil {
		return fmt.Errorf("mysql: 写剧集失败: %w", err)
	}
	return nil
}

// deleteStaleEpisodes 删掉本条线新列表里已经不存在的集号。
//
// 必须按 sid 收窄：同一作品的其他线路不归这次采集管，跨 sid 求差集会把
// 别的源整条线路判成 stale 删掉。
// 差集在 Go 里算：一条 NOT IN 要拼进全部集号，几千项时语句体积和解析成本都不划算；
// 而把 NOT IN 分块会误删——「不在这一块」不等于「整体不存在」。
// 按精确的 (source_index, episode_no) 分批 IN 删除没有这个问题：每批只删自己确认为旧的行。
func deleteStaleEpisodes(ctx context.Context, tx *sql.Tx, vodID, sid int, keep []episodeRow) error {
	stale, err := staleEpisodeKeys(ctx, tx, vodID, sid, keep)
	if err != nil {
		return err
	}
	for start := 0; start < len(stale); start += episodeBatch {
		end := min(start+episodeBatch, len(stale))
		if err := deleteEpisodeChunk(ctx, tx, vodID, stale[start:end]); err != nil {
			return err
		}
	}
	return nil
}

// staleEpisodeKeys 读出该片该条线现有集号，返回新列表里没有的那些。
func staleEpisodeKeys(ctx context.Context, tx *sql.Tx, vodID, sid int, keep []episodeRow) ([]episodeKey, error) {
	wanted := make(map[episodeKey]struct{}, len(keep))
	for _, ep := range keep {
		wanted[episodeKey{sid: ep.sid, no: ep.no}] = struct{}{}
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT source_index, episode_no FROM vod_episode WHERE vod_id = ? AND source_index = ?", vodID, sid)
	if err != nil {
		return nil, fmt.Errorf("mysql: 读取现有剧集失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var stale []episodeKey
	for rows.Next() {
		var k episodeKey
		if err := rows.Scan(&k.sid, &k.no); err != nil {
			return nil, fmt.Errorf("mysql: 扫描现有剧集失败: %w", err)
		}
		if _, ok := wanted[k]; !ok {
			stale = append(stale, k)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历现有剧集失败: %w", err)
	}
	return stale, nil
}

// deleteEpisodeChunk 按 (source_index, episode_no) 精确删除一批旧集。
func deleteEpisodeChunk(ctx context.Context, tx *sql.Tx, vodID int, chunk []episodeKey) error {
	var b strings.Builder
	b.WriteString("DELETE FROM vod_episode WHERE vod_id = ? AND (source_index, episode_no) IN (")
	args := make([]any, 0, len(chunk)*2+1)
	args = append(args, vodID)
	for i, k := range chunk {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("(?,?)")
		args = append(args, k.sid, k.no)
	}
	b.WriteString(")")
	if _, err := tx.ExecContext(ctx, b.String(), args...); err != nil {
		return fmt.Errorf("mysql: 删除过期剧集失败: %w", err)
	}
	return nil
}

// nullableID 把 0 写成 NULL（列是 varchar，非 0 时按字符串绑定）。
//
// 绑成字符串而不是整数：列是 varchar(64)，聚合源的 id 是 19 位数字，
// 写成数值会让比较退化成 double（见 findBySourceID 的注释）。
func nullableID(id int) any {
	if id > 0 {
		return strconv.FormatInt(int64(id), 10)
	}
	return nil
}

// nullableTime 把零值时间写成 NULL：published_at / source_updated_at 都是 NULL DEFAULT NULL，
// 源站没给时间就是「不知道」，写 1970 或 0000-00-00 会骗过按时间排序与「最近更新」的筛选。
func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// CreateJob / FinishJob / ListJobs 让采集 worker 复用后台的历史记录方法。
func (r *CollectRepo) CreateJob(ctx context.Context, in CollectJobSpec) (int64, error) {
	return NewAdminOpsRepo(r.db).CreateCollectJob(ctx, in)
}

// FinishJob 落任务结果。
func (r *CollectRepo) FinishJob(ctx context.Context, id int64, in CollectJobOutcome) error {
	return NewAdminOpsRepo(r.db).FinishCollectJob(ctx, id, in)
}
