package mysql

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// 客户端互动类：广告解锁、评论、留言、弹幕、试看。

// NewAdToken 生成一次性广告会话令牌。
func NewAdToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return hex.EncodeToString(buf)
}

// CreateAdSession 建广告会话，返回 token。
func (r *AdminOpsRepo) CreateAdSession(
	ctx context.Context, accountID int64, vodID, episodeNo int, slot string, ttl time.Duration,
) (string, time.Time, error) {
	token := NewAdToken()
	if token == "" {
		return "", time.Time{}, fmt.Errorf("mysql: 生成广告令牌失败")
	}
	expires := time.Now().Add(ttl)
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO ad_session
 (token, account_id, vod_id, episode_no, slot, expires_at) VALUES (?,?,?,?,?,?)`,
		token, accountID, vodID, episodeNo, slot, expires); err != nil {
		return "", time.Time{}, fmt.Errorf("mysql: 建广告会话失败: %w", err)
	}
	return token, expires, nil
}

// CompleteAdSession 核销广告会话；已过期或已用返回错误。
func (r *AdminOpsRepo) CompleteAdSession(ctx context.Context, token string, accountID int64) error {
	res, err := r.db.db.ExecContext(ctx, `UPDATE ad_session SET unlocked = 1
 WHERE token = ? AND account_id = ? AND unlocked = 0 AND expires_at > NOW(3)`, token, accountID)
	if err != nil {
		return fmt.Errorf("mysql: 核销广告会话失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	// 解锁记录写进剧集解锁表，供播放地址接口判断
	var (
		vodID, episodeNo int
	)
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT vod_id, episode_no FROM ad_session WHERE token = ?", token).Scan(&vodID, &episodeNo); err != nil {
		return fmt.Errorf("mysql: 读取广告会话失败: %w", err)
	}
	if _, err := r.db.db.ExecContext(ctx, `INSERT IGNORE INTO shortplay_unlock
 (account_id, vod_id, episode_no, source) VALUES (?,?,?, 'ad')`, accountID, vodID, episodeNo); err != nil {
		return fmt.Errorf("mysql: 写解锁记录失败: %w", err)
	}
	return nil
}

// CommentItem 是评论。
type CommentItem struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Avatar    string `json:"avatar"`
	Content   string `json:"content"`
	CreatedAt string `json:"created_at"`
}

// ListComments 按影片取评论（新在前）。
func (r *AdminOpsRepo) ListComments(ctx context.Context, vodID, page, limit int) ([]CommentItem, int, error) {
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM comment WHERE vod_id = ? AND status = 'published'", vodID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计评论失败: %w", err)
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT c.id, COALESCE(a.username,''), COALESCE(a.avatar,''),
 c.content, c.created_at FROM comment c LEFT JOIN account a ON a.id = c.account_id
WHERE c.vod_id = ? AND c.status = 'published' ORDER BY c.id DESC LIMIT ? OFFSET ?`,
		vodID, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询评论失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CommentItem, 0, limit)
	for rows.Next() {
		var c CommentItem
		var created interface{ Format(string) string }
		if err := rows.Scan(&c.ID, &c.Username, &c.Avatar, &c.Content, &created); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描评论失败: %w", err)
		}
		c.CreatedAt = created.Format("2006-01-02 15:04")
		out = append(out, c)
	}
	return out, total, rows.Err()
}

// AddComment 写评论；返回 id。
func (r *AdminOpsRepo) AddComment(ctx context.Context, vodID int, accountID int64, content, ip string) (int64, error) {
	res, err := r.db.db.ExecContext(ctx,
		"INSERT INTO comment (vod_id, account_id, content, ip) VALUES (?,?,?,?)", vodID, accountID, content, ip)
	if err != nil {
		return 0, fmt.Errorf("mysql: 写评论失败: %w", err)
	}
	return res.LastInsertId()
}

// ListGbook 取留言（只显示已发布）。
func (r *AdminOpsRepo) ListGbook(ctx context.Context, limit int) ([]CommentItem, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT g.id, COALESCE(a.username,''), COALESCE(a.avatar,''),
 g.content, g.created_at FROM gbook g LEFT JOIN account a ON a.id = g.account_id
WHERE g.status = 'published' ORDER BY g.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询留言失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CommentItem, 0, limit)
	for rows.Next() {
		var g CommentItem
		var created interface{ Format(string) string }
		if err := rows.Scan(&g.ID, &g.Username, &g.Avatar, &g.Content, &created); err != nil {
			return nil, fmt.Errorf("mysql: 扫描留言失败: %w", err)
		}
		g.CreatedAt = created.Format("2006-01-02 15:04")
		out = append(out, g)
	}
	return out, rows.Err()
}

// AddGbook 写留言（默认待审，避免刷屏直接上线）。
func (r *AdminOpsRepo) AddGbook(ctx context.Context, accountID int64, content string) (int64, error) {
	res, err := r.db.db.ExecContext(ctx,
		"INSERT INTO gbook (account_id, content) VALUES (?,?)", accountID, content)
	if err != nil {
		return 0, fmt.Errorf("mysql: 写留言失败: %w", err)
	}
	return res.LastInsertId()
}

// DanmakuItem 是弹幕。
type DanmakuItem struct {
	ID       int64  `json:"id"`
	Content  string `json:"content"`
	AtSecond int    `json:"at"`
	Color    string `json:"color"`
}

// ListDanmaku 取某集弹幕（列名对齐 mac_danmaku）。
func (r *AdminOpsRepo) ListDanmaku(ctx context.Context, vodID, episodeNo, limit int) ([]DanmakuItem, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT danmaku_id, danmaku_text, danmaku_time, danmaku_color
FROM danmaku WHERE vod_id = ? AND vod_nid = ? AND danmaku_status = 1
ORDER BY danmaku_time LIMIT ?`, vodID, episodeNo, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询弹幕失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]DanmakuItem, 0, limit)
	for rows.Next() {
		var d DanmakuItem
		var at float64
		if err := rows.Scan(&d.ID, &d.Content, &at, &d.Color); err != nil {
			return nil, fmt.Errorf("mysql: 扫描弹幕失败: %w", err)
		}
		d.AtSecond = int(at)
		out = append(out, d)
	}
	return out, rows.Err()
}

// AddDanmaku 写弹幕；颜色缺省用 #FFFFFF（与 macCMS 默认一致）。
func (r *AdminOpsRepo) AddDanmaku(
	ctx context.Context, vodID, episodeNo int, accountID int64, content string, at int, color string,
) error {
	if color == "" {
		color = "#FFFFFF"
	}
	if len(color) != 7 || color[0] != '#' {
		color = "#FFFFFF"
	}
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO danmaku
 (vod_id, vod_sid, vod_nid, user_id, danmaku_time, danmaku_color, danmaku_text, danmaku_send_time, danmaku_status)
 VALUES (?, 0, ?, ?, ?, ?, ?, ?, 1)`,
		vodID, episodeNo, accountID, at, color, content, time.Now().Unix()); err != nil {
		return fmt.Errorf("mysql: 写弹幕失败: %w", err)
	}
	return nil
}

// TrySee 读取试看配置与影片级开关。
func (r *AdminOpsRepo) TrySee(ctx context.Context, vodID int) (int, bool, error) {
	var minutes int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COALESCE(CAST(value AS SIGNED),0) FROM setting WHERE key_name IN ('trysee_minutes','cdn_trysee_minutes') ORDER BY key_name LIMIT 1").
		Scan(&minutes); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("mysql: 读取试看配置失败: %w", err)
	}
	var trySee int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COALESCE(try_see_seconds,0) FROM vod WHERE id = ?", vodID).Scan(&trySee); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, false, ErrNotFound
		}
		return 0, false, fmt.Errorf("mysql: 读取影片试看失败: %w", err)
	}
	seconds := trySee
	if seconds == 0 {
		seconds = minutes * 60
	}
	return seconds, seconds > 0, nil
}

// DanmakuRow 是 CMS 弹幕接口的一行（字段名与 mac_danmaku 一致）。
type DanmakuRow struct {
	ID       int     `json:"danmaku_id"`
	Time     float64 `json:"danmaku_time"`
	Type     int     `json:"danmaku_type"`
	Color    string  `json:"danmaku_color"`
	Text     string  `json:"danmaku_text"`
	UserName string  `json:"user_name"`
	SendTime int64   `json:"danmaku_send_time"`
}

// ListDanmakuBySource 按影片/线路/集取弹幕（CMS 接口用）。
func (r *AdminOpsRepo) ListDanmakuBySource(
	ctx context.Context, vodID, sid, nid, limit int,
) ([]DanmakuRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT danmaku_id, danmaku_time, danmaku_type,
 COALESCE(danmaku_color,'#FFFFFF'), danmaku_text, user_name, danmaku_send_time
FROM danmaku WHERE vod_id = ? AND vod_sid = ? AND vod_nid = ? AND danmaku_status = 1
ORDER BY danmaku_time LIMIT ?`, vodID, sid, nid, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询弹幕失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]DanmakuRow, 0, limit)
	for rows.Next() {
		var d DanmakuRow
		if err := rows.Scan(&d.ID, &d.Time, &d.Type, &d.Color, &d.Text, &d.UserName, &d.SendTime); err != nil {
			return nil, fmt.Errorf("mysql: 扫描弹幕失败: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DanmakuInsert 是 CMS 发送弹幕的参数。
type DanmakuInsert struct {
	VodID  int
	VodSid int
	VodNid int
	Time   float64
	Type   int
	Color  string
	Text   string
}

// AddDanmakuFull 按 CMS 字段写弹幕。
func (r *AdminOpsRepo) AddDanmakuFull(ctx context.Context, in DanmakuInsert) error {
	color := in.Color
	if len(color) != 7 || color[0] != '#' {
		color = "#FFFFFF"
	}
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO danmaku
 (vod_id, vod_sid, vod_nid, user_id, danmaku_time, danmaku_type, danmaku_color, danmaku_text,
  danmaku_send_time, danmaku_status)
 VALUES (?,?,?, 0, ?,?,?,?, ?, 1)`,
		in.VodID, in.VodSid, in.VodNid, in.Time, in.Type, color, in.Text, time.Now().Unix()); err != nil {
		return fmt.Errorf("mysql: 写弹幕失败: %w", err)
	}
	return nil
}
