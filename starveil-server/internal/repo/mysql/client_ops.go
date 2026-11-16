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

// 列表可见性：过审的（published / 1）所有人可见，自己的待审内容只有本人看得到。
//
// 评论与弹幕改成"先审后发"之后必须放宽这一条：列表原先只查已发布，用户发完
// 刷新一次就看不到自己那条，只会以为发送失败，再发一遍——审核队列里于是堆满
// 同一段话的重复稿。account_id > 0 / user_id > 0 是必要条件：未登录（0）
// 不能借这个分支看到匿名待审行。
const (
	commentVisibleSQL = "(c.status = 'published' OR (c.account_id = ? AND c.account_id > 0 AND c.status = 'pending'))"
	danmakuVisibleSQL = "(danmaku_status = 1 OR (user_id = ? AND user_id > 0 AND danmaku_status = 0))"
)

// ListComments 按影片取评论（新在前）。
//
// accountID 是当前登录账号，未登录传 0：此时只剩已发布分支，
// 与"游客只看得到过审内容"的预期一致。
func (r *AdminOpsRepo) ListComments(
	ctx context.Context, vodID, page, limit int, accountID int64,
) ([]CommentItem, int, error) {
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM comment c WHERE c.vod_id = ? AND "+commentVisibleSQL,
		vodID, accountID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计评论失败: %w", err)
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT c.id, COALESCE(a.username,''), COALESCE(a.avatar,''),
 c.content, c.created_at FROM comment c LEFT JOIN account a ON a.id = c.account_id
WHERE c.vod_id = ? AND `+commentVisibleSQL+` ORDER BY c.id DESC LIMIT ? OFFSET ?`,
		vodID, accountID, limit, (page-1)*limit)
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

// AddComment 写评论（待审）；返回 id。
//
// status 显式写成 pending：表默认值只是给历史行兜底，靠它决定新评论上不上线，
// 等于让一次迁移（0036 把默认值改回 published）就能解除审核。写入路径说了算。
func (r *AdminOpsRepo) AddComment(ctx context.Context, vodID int, accountID int64, content, ip string) (int64, error) {
	res, err := r.db.db.ExecContext(ctx,
		`INSERT INTO comment (vod_id, account_id, content, ip, status)
 VALUES (?,?,?,?, 'pending')`, vodID, accountID, content, ip)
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

// AddGbook 写留言（写入即可见）。
//
// 留言板是公开的问候区，不是评论区：这里的口径是"先发后审"——
// 默认 published，出问题由后台按 id 改成 rejected 撤下。
func (r *AdminOpsRepo) AddGbook(ctx context.Context, accountID int64, content string) (int64, error) {
	res, err := r.db.db.ExecContext(ctx,
		`INSERT INTO gbook (account_id, content, status) VALUES (?,?, 'published')`, accountID, content)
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
//
// accountID 语义同 ListComments：未登录 0 时只看得到已过审的。
func (r *AdminOpsRepo) ListDanmaku(
	ctx context.Context, vodID, episodeNo, limit int, accountID int64,
) ([]DanmakuItem, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT danmaku_id, danmaku_text, danmaku_time, danmaku_color
FROM danmaku WHERE vod_id = ? AND vod_nid = ? AND `+danmakuVisibleSQL+`
ORDER BY danmaku_time LIMIT ?`, vodID, episodeNo, accountID, limit)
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

// DanmakuSend 是客户端发弹幕（v1.danmu/add）的入参。
//
// 收成结构体而不是继续加位置参数：字段已经到 7 个，把 at 与 episodeNo 传反
// 不会报错，只会在别的集上冒出一条弹幕。IP 只用于发送冷却的兜底维度
// （账号为 0 时按 IP 计），不落库——这张表没有可靠的 IP 列。
type DanmakuSend struct {
	VodID     int
	EpisodeNo int
	AccountID int64
	Content   string
	At        int
	Color     string
	IP        string
}

// AddDanmaku 写弹幕（待审）；颜色缺省用 #FFFFFF（与 macCMS 默认一致）。
//
// 状态与 AddDanmakuPending 保持一致：这条路径曾是免审直发——danmaku_status
// 硬写 1，谁都能让文字立刻出现在弹幕区，审核队列根本看不到。待审后由后台
// danmaku_status 筛选逐条放行，与 /api.php/danmaku/send 同一条口径。
func (r *AdminOpsRepo) AddDanmaku(ctx context.Context, in DanmakuSend) error {
	color := in.Color
	if len(color) != 7 || color[0] != '#' {
		color = "#FFFFFF"
	}
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO danmaku
 (vod_id, vod_sid, vod_nid, user_id, danmaku_time, danmaku_color, danmaku_text,
  danmaku_send_time, danmaku_status)
 VALUES (?, 0, ?, ?, ?, ?, ?, ?, ?)`,
		in.VodID, in.EpisodeNo, in.AccountID, in.At, color, in.Content,
		time.Now().Unix(), DanmakuStatusPending); err != nil {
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

// DanmakuQuery 是 CMS 弹幕列表的筛选条件。
//
// 用结构体而不是位置参数：分页把它从 4 个涨到 6 个，再往下长就只能靠背顺序，
// 把 sid 和 nid 传反也不会报错，只会返回空列表。
type DanmakuQuery struct {
	VodID int
	SID   int
	NID   int
	Page  int
	Limit int
	// AccountID 是当前登录账号（未登录 0），用来让作者看到自己的待审弹幕。
	AccountID int64
}

// ListDanmakuBySource 分页取某集弹幕，返回当页数据与总数（CMS 接口用）。
//
// count 与 list 各一条独立 SQL：客户端读 info.total 显示「共 N 条」，
// 拿本页条数顶替时，翻到第二页数字会莫名其妙变小。
// 两条 SQL 用同一个可见性条件，否则会出现"列表有自己的待审那条、总数说没有"。
func (r *AdminOpsRepo) ListDanmakuBySource(ctx context.Context, q DanmakuQuery) ([]DanmakuRow, int, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	var total int
	if err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM danmaku
WHERE vod_id = ? AND vod_sid = ? AND vod_nid = ? AND `+danmakuVisibleSQL,
		q.VodID, q.SID, q.NID, q.AccountID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计弹幕失败: %w", err)
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT danmaku_id, danmaku_time, danmaku_type,
 COALESCE(danmaku_color,'#FFFFFF'), danmaku_text, user_name, danmaku_send_time
FROM danmaku WHERE vod_id = ? AND vod_sid = ? AND vod_nid = ? AND `+danmakuVisibleSQL+`
ORDER BY danmaku_time LIMIT ? OFFSET ?`,
		q.VodID, q.SID, q.NID, q.AccountID, q.Limit, (q.Page-1)*q.Limit)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询弹幕失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]DanmakuRow, 0, q.Limit)
	for rows.Next() {
		var d DanmakuRow
		if err := rows.Scan(&d.ID, &d.Time, &d.Type, &d.Color, &d.Text, &d.UserName, &d.SendTime); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描弹幕失败: %w", err)
		}
		out = append(out, d)
	}
	return out, total, rows.Err()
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
//
// 状态同样走待审：这条路径写 user_id=0 的匿名弹幕，若直发就等于给
// "不登录也能往任意剧集塞字"留了口子。
func (r *AdminOpsRepo) AddDanmakuFull(ctx context.Context, in DanmakuInsert) error {
	color := in.Color
	if len(color) != 7 || color[0] != '#' {
		color = "#FFFFFF"
	}
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO danmaku
 (vod_id, vod_sid, vod_nid, user_id, danmaku_time, danmaku_type, danmaku_color, danmaku_text,
  danmaku_send_time, danmaku_status)
 VALUES (?,?,?, 0, ?,?,?,?, ?, ?)`,
		in.VodID, in.VodSid, in.VodNid, in.Time, in.Type, color, in.Text,
		time.Now().Unix(), DanmakuStatusPending); err != nil {
		return fmt.Errorf("mysql: 写弹幕失败: %w", err)
	}
	return nil
}
