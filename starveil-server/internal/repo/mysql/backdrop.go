package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 横版海报补图（vod.backdrop）的读写。
//
// 没有单独的队列表：vod.backdrop_state 就是队列。进程重启后未处理的片子仍是 0，
// 天然断点续跑；也不会出现"队列里删掉了、库里却没补上"这种两份状态对不上的情况。

// BackdropStats 是补图进度快照。
//
// total 是范围内已发布影片总数，pending 是其中还需要尝试的；二者之差 + done +
// nomatch + failed 不一定相等——人工在后台换过图的片子 backdrop 非空但 state 仍是 0，
// 它既不进 pending 也不算 done。这里只求"看得出还剩多少"，不做账目核对。
type BackdropStats struct {
	Total   int `json:"total"`
	Pending int `json:"pending"`
	Done    int `json:"done"`
	NoMatch int `json:"nomatch"`
	Failed  int `json:"failed"`
}

// BackdropItem 是补图需要的最小列集：匹配只看片名与年份。
// area 取出来只写进日志（"美剧/日剧"能解释一部分无匹配），不参与判定。
type BackdropItem struct {
	ID   int
	Name string
	Year string
	Area string
}

// BackdropRepo 读写补图状态。
type BackdropRepo struct{ db *DB }

// NewBackdropRepo 构造仓库。
func NewBackdropRepo(db *DB) *BackdropRepo { return &BackdropRepo{db: db} }

// backdropScope 拼出"已发布、未删除、且在选中分类内"的范围条件。
//
// categories 为空表示全部分类：后台没选分类时按全库补，省掉一次"先选分类"的心理负担。
// 分类 id 走占位符（placeholders），不拼进 SQL。
func backdropScope(categories []int) (string, []any) {
	where := "v.status = 'published' AND v.deleted_at IS NULL"
	args := make([]any, 0, len(categories))
	if len(categories) > 0 {
		where += " AND v.category_id IN (" + placeholders(len(categories)) + ")"
		for _, id := range categories {
			args = append(args, id)
		}
	}
	return where, args
}

// PendingBackdrops 取一批待补影片。
//
// 空值要按 IS NULL 或空串两种都判：0072 把 backdrop 定义成 NOT NULL 且默认值为空串，
// 只写 IS NULL 会一条都查不到（这是本功能最容易踩的坑）。
//
// ORDER BY id 让两轮之间、两个进程之间的处理顺序一致，进度日志读起来才连贯。
func (r *BackdropRepo) PendingBackdrops(ctx context.Context, categories []int, limit int) ([]BackdropItem, error) {
	if limit <= 0 {
		limit = 10
	}
	where, args := backdropScope(categories)
	const tail = ` AND v.backdrop_state = 0 AND (v.backdrop IS NULL OR v.backdrop = '')
 AND v.backdrop_tries < 3 ORDER BY v.id LIMIT ?`
	//nolint:gosec // 拼接的只有常量与占位符，值全部走参数
	sqlText := "SELECT v.id, v.name, v.year, v.area FROM vod v WHERE " + where + tail
	rows, err := r.db.db.QueryContext(ctx, sqlText, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询待补影片失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]BackdropItem, 0, limit)
	for rows.Next() {
		var it BackdropItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Year, &it.Area); err != nil {
			return nil, fmt.Errorf("mysql: 扫描待补影片失败: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// BackdropVodByID 取单片补图所需的列。
//
// 给「手动补单条」用：运营在后台搜到某一部、点一次立即补，只处理这一条，
// 不碰 backdrop_state —— 手动补失败不该把片子标成「无匹配」，那是自动队列的语义。
func (r *BackdropRepo) BackdropVodByID(ctx context.Context, id int) (BackdropItem, error) {
	var it BackdropItem
	err := r.db.db.QueryRowContext(ctx,
		"SELECT id, name, COALESCE(year,''), COALESCE(area,'') FROM vod WHERE id = ? AND deleted_at IS NULL", id).
		Scan(&it.ID, &it.Name, &it.Year, &it.Area)
	if errors.Is(err, sql.ErrNoRows) {
		return BackdropItem{}, fmt.Errorf("mysql: 影片 %d 不存在", id)
	}
	if err != nil {
		return BackdropItem{}, fmt.Errorf("mysql: 查询影片失败: %w", err)
	}
	return it, nil
}

// MarkBackdropHit 记录补图成功，同时落下来源引用（movie:637536 / tv:94686）。
//
// 成功后不再碰 tries：那一列是失败重试预算，已补的片子不会再参与筛选。
// 来源必须一起写：只存图片 URL 的话，运营看到一张不对的图根本查不出是哪条记录补的。
func (r *BackdropRepo) MarkBackdropHit(ctx context.Context, id int, url, tmdbRef string) error {
	const q = `UPDATE vod SET backdrop = ?, backdrop_tmdb = ?, backdrop_state = 1,
 backdrop_checked_at = NOW() WHERE id = ?`
	if _, err := r.db.db.ExecContext(ctx, q, url, tmdbRef, id); err != nil {
		return fmt.Errorf("mysql: 写入横版海报失败: %w", err)
	}
	return nil
}

// MarkBackdropNoMatch 记录"查过了、没有"。
//
// 置 2 是永久跳过：TMDB 对同一个片名不会明天就多出一张横图，
// 反复查只会把配额烧在同一批片子上。人工换图走后台编辑，不受这个状态限制。
func (r *BackdropRepo) MarkBackdropNoMatch(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE vod SET backdrop_state = 2, backdrop_checked_at = NOW() WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 标记补图无匹配失败: %w", err)
	}
	return nil
}

// MarkBackdropFailed 记一次请求失败：tries+1，只有到 3 次才把状态钉成 3。
//
// 为什么第一次失败不置 3：网络抖动、TMDB 限流都会失败，一次失败就永久排除
// 等于把补到的机会交给运气。反过来，一直失败会占着队头反复重试，
// 所以第 3 次落到 3（失败）彻底退出队列。
//
// 两个赋值顺序不能换：MySQL 的 UPDATE 从左到右求值，后面的表达式看到的是
// 前面已更新的值。先按旧 tries 判断 state，再自增 tries——
// 反过来写，"tries >= 2"会被算成自增后的值，第二次失败就被提前排除。
func (r *BackdropRepo) MarkBackdropFailed(ctx context.Context, id int) error {
	const q = `UPDATE vod SET
 backdrop_state = CASE WHEN backdrop_tries >= 2 THEN 3 ELSE 0 END,
 backdrop_tries = backdrop_tries + 1,
 backdrop_checked_at = NOW()
 WHERE id = ?`
	if _, err := r.db.db.ExecContext(ctx, q, id); err != nil {
		return fmt.Errorf("mysql: 标记补图失败状态失败: %w", err)
	}
	return nil
}

// BackdropStats 统计范围内各状态的数量。
//
// 用 COUNT(CASE WHEN ...) 而不是 SUM(布尔)：SUM 返回 DECIMAL，
// 驱动给的是字节串，扫进 int 要在运行期才知道能不能转；COUNT 恒为 BIGINT。
func (r *BackdropRepo) BackdropStats(ctx context.Context, categories []int) (BackdropStats, error) {
	where, args := backdropScope(categories)
	//nolint:gosec // 拼接的只有常量与占位符，值全部走参数
	sqlText := `SELECT COUNT(*),
 COUNT(CASE WHEN v.backdrop_state = 0 AND (v.backdrop IS NULL OR v.backdrop = '')
   AND v.backdrop_tries < 3 THEN 1 END),
 COUNT(CASE WHEN v.backdrop_state = 1 THEN 1 END),
 COUNT(CASE WHEN v.backdrop_state = 2 THEN 1 END),
 COUNT(CASE WHEN v.backdrop_state = 3 THEN 1 END)
FROM vod v WHERE ` + where

	var st BackdropStats
	if err := r.db.db.QueryRowContext(ctx, sqlText, args...).Scan(
		&st.Total, &st.Pending, &st.Done, &st.NoMatch, &st.Failed); err != nil {
		return BackdropStats{}, fmt.Errorf("mysql: 统计补图进度失败: %w", err)
	}
	return st, nil
}

// ResetBackdropState 把指定状态的行退回待补。
//
// 存在的理由：匹配规则会变（清洗词表、校验松紧），改完要让之前被判「无匹配」
// 的片再跑一遍，否则那批片永远补不到。只重置状态，不动已补上的 backdrop。
func (r *BackdropRepo) ResetBackdropState(ctx context.Context, state int, categories []int) (int64, error) {
	if state != 2 && state != 3 {
		return 0, fmt.Errorf("mysql: 只能重置「无匹配(2)」或「失败(3)」，收到 %d", state)
	}
	where, args := backdropScope(categories)
	//nolint:gosec // 拼接的只有常量与占位符，值全部走参数
	sqlText := "UPDATE vod v SET v.backdrop_state = 0, v.backdrop_tries = 0 WHERE v.backdrop_state = ? AND " + where
	res, err := r.db.db.ExecContext(ctx, sqlText, append([]any{state}, args...)...)
	if err != nil {
		return 0, fmt.Errorf("mysql: 重置补图状态失败: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
