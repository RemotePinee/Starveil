package mysql

import (
	"context"
	"fmt"
	"time"
)

// 客户端侧的内容查询：榜单、专题、直播、消息、版本。

// RankRow 是榜单条目。
type RankRow struct {
	VodID   int     `json:"vod_id"`
	Name    string  `json:"vod_name"`
	Poster  string  `json:"vod_pic"`
	Remarks string  `json:"vod_remarks"`
	Hits    int     `json:"vod_hits"`
	Score   float64 `json:"vod_score"`
}

// TopByHits 按播放量取榜；days>0 时只统计该时间窗内上映/更新的片。
//
// 旧插件按 mac_vod.vod_hits 排序，这里保持一致：用户看到的"热度"必须与
// 老数据连续，否则切流当天榜单会整体跳变。
func (r *VodRepo) TopByHits(ctx context.Context, categoryID, limit, days int) ([]RankRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	args := make([]any, 0, 4)
	where := "v.deleted_at IS NULL AND v.status = 'published'"
	if categoryID > 0 {
		where += " AND v.category_id = ?"
		args = append(args, categoryID)
	}
	if days > 0 {
		where += " AND v.updated_at >= ?"
		args = append(args, time.Now().AddDate(0, 0, -days))
	}
	args = append(args, limit)

	sqlText := "SELECT v.id, v.name, v.poster, v.remarks, v.hits, v.score FROM vod v WHERE " +
		where + " ORDER BY v.hits DESC, v.id DESC LIMIT ?"
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询榜单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]RankRow, 0, limit)
	for rows.Next() {
		var it RankRow
		if err := rows.Scan(&it.VodID, &it.Name, &it.Poster, &it.Remarks, &it.Hits, &it.Score); err != nil {
			return nil, fmt.Errorf("mysql: 扫描榜单失败: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// TopicBrief 是专题列表项。
type TopicBrief struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Cover    string `json:"cover"`
	Blurb    string `json:"blurb"`
	Count    int    `json:"count"`
}

// ClientTopics 返回已发布专题。
func (r *AdminOpsRepo) ClientTopics(ctx context.Context, limit int) ([]TopicBrief, error) {
	if limit <= 0 || limit > 60 {
		limit = 20
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT t.id, t.title, t.subtitle, t.cover, t.blurb,
 (SELECT COUNT(*) FROM topic_vod tv WHERE tv.topic_id = t.id)
FROM topic t WHERE t.status = 'published' ORDER BY t.sort, t.id LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询专题失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]TopicBrief, 0, limit)
	for rows.Next() {
		var t TopicBrief
		if err := rows.Scan(&t.ID, &t.Title, &t.Subtitle, &t.Cover, &t.Blurb, &t.Count); err != nil {
			return nil, fmt.Errorf("mysql: 扫描专题失败: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TopicVods 返回专题下的影片（按配置顺序）。
func (r *AdminOpsRepo) TopicVods(ctx context.Context, topicID, limit int) ([]RankRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT v.id, v.name, v.poster, v.remarks, v.hits, v.score
FROM topic_vod tv JOIN vod v ON v.id = tv.vod_id AND v.deleted_at IS NULL AND v.status = 'published'
WHERE tv.topic_id = ? ORDER BY tv.sort, tv.id LIMIT ?`, topicID, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询专题影片失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]RankRow, 0, limit)
	for rows.Next() {
		var it RankRow
		if err := rows.Scan(&it.VodID, &it.Name, &it.Poster, &it.Remarks, &it.Hits, &it.Score); err != nil {
			return nil, fmt.Errorf("mysql: 扫描专题影片失败: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// LiveItem 是客户端直播项。
type LiveItem struct {
	ID      int    `json:"id"`
	GroupID int    `json:"group_id"`
	Name    string `json:"name"`
	Cover   string `json:"cover"`
	URL     string `json:"url"`
	EpgURL  string `json:"epg_url"`
}

// ClientLives 返回已发布直播，可选按分组过滤。
func (r *AdminOpsRepo) ClientLives(ctx context.Context, groupID, limit int) ([]LiveItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	args := make([]any, 0, 3)
	where := "status = 'published'"
	if groupID > 0 {
		where += " AND group_id = ?"
		args = append(args, groupID)
	}
	args = append(args, limit)
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT id, group_id, name, cover, url, epg_url FROM live WHERE "+where+" ORDER BY sort, id LIMIT ?", args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询直播失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]LiveItem, 0, limit)
	for rows.Next() {
		var l LiveItem
		if err := rows.Scan(&l.ID, &l.GroupID, &l.Name, &l.Cover, &l.URL, &l.EpgURL); err != nil {
			return nil, fmt.Errorf("mysql: 扫描直播失败: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// MessageItem 是客户端消息。
type MessageItem struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Kind      string `json:"kind"`
	LinkType  string `json:"link_type"`
	LinkID    int    `json:"link_id"`
	LinkURL   string `json:"link_url"`
	CreatedAt string `json:"created_at"`
	Read      bool   `json:"read"`
}

// ClientMessages 返回已发布消息（带当前账号已读状态）。
func (r *AdminOpsRepo) ClientMessages(ctx context.Context, accountID int64, limit int) ([]MessageItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT m.id, m.title, COALESCE(m.content,''), m.kind,
 m.link_type, m.link_id, m.link_url, m.created_at,
 EXISTS(SELECT 1 FROM message_read r WHERE r.message_id = m.id AND r.account_id = ?)
FROM message m WHERE m.published_at IS NOT NULL ORDER BY m.id DESC LIMIT ?`, accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询消息失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]MessageItem, 0, limit)
	for rows.Next() {
		var m MessageItem
		var created interface{ Format(string) string }
		if err := rows.Scan(&m.ID, &m.Title, &m.Content, &m.Kind, &m.LinkType, &m.LinkID,
			&m.LinkURL, &created, &m.Read); err != nil {
			return nil, fmt.Errorf("mysql: 扫描消息失败: %w", err)
		}
		m.CreatedAt = created.Format("2006-01-02 15:04")
		out = append(out, m)
	}
	return out, rows.Err()
}

// MarkMessageRead 标记已读（重复标记幂等）。
func (r *AdminOpsRepo) MarkMessageRead(ctx context.Context, accountID int64, messageID int) error {
	if _, err := r.db.db.ExecContext(ctx,
		"INSERT IGNORE INTO message_read (message_id, account_id) VALUES (?, ?)", messageID, accountID); err != nil {
		return fmt.Errorf("mysql: 标记已读失败: %w", err)
	}
	return nil
}

// LatestVersion 返回指定平台的最新已发布版本。
func (r *AdminOpsRepo) LatestVersion(ctx context.Context, platform string) (map[string]any, error) {
	var (
		version   string
		build     int
		url       string
		changelog string
		force     bool
	)
	err := r.db.db.QueryRowContext(ctx, `SELECT version, build, url, COALESCE(changelog,''), `+"`force`"+`
FROM app_version WHERE platform = ? AND status = 'published' ORDER BY build DESC, id DESC LIMIT 1`, platform).
		Scan(&version, &build, &url, &changelog, &force)
	if err != nil {
		// 没有版本记录不是错误：客户端按"无更新"处理
		return map[string]any{
			"platform": platform, "version": "", "build": 0, "url": "",
			"changelog": "", "force": false,
		}, nil
	}
	return map[string]any{
		"platform": platform, "version": version, "build": build, "url": url,
		"changelog": changelog, "force": force,
	}, nil
}

// TopByHits 让后台仓库也满足客户端内容接口：榜单查询复用影片仓库的同一段 SQL，
// 避免两处排序规则漂移。
func (r *AdminOpsRepo) TopByHits(ctx context.Context, categoryID, limit, days int) ([]RankRow, error) {
	return NewVodRepo(r.db).TopByHits(ctx, categoryID, limit, days)
}
