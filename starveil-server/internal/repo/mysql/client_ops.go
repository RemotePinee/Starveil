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

// ErrAdIncomplete 表示会话有效但观看进度/真实时长没到解锁门槛。
// 与“令牌无效/过期”分开，接口才能回一句用户看得懂的“广告未看完”。
var ErrAdIncomplete = errors.New("mysql: 广告未观看完成")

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
	ctx context.Context, accountID int64, vodID, episodeNo int, slot string,
	requiredSec int, ttl time.Duration,
) (string, time.Time, error) {
	token := NewAdToken()
	if token == "" {
		return "", time.Time{}, fmt.Errorf("mysql: 生成广告令牌失败")
	}
	expires := time.Now().Add(ttl)
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO ad_session
 (token, account_id, vod_id, episode_no, slot, required_sec, expires_at) VALUES (?,?,?,?,?,?,?)`,
		token, accountID, vodID, episodeNo, slot, requiredSec, expires); err != nil {
		return "", time.Time{}, fmt.Errorf("mysql: 建广告会话失败: %w", err)
	}
	return token, expires, nil
}

// RecordAdProgress 记录观看进度心跳。位置由客户端上报，服务端保存最大值，
// 但会按会话已流逝时间封顶：不能第一秒就报满 30 秒进度。
// 真正的“看没看完”在 CompleteAdSession 里按进度 + 真实经过时间一起判定。
func (r *AdminOpsRepo) RecordAdProgress(ctx context.Context, token string, accountID int64, positionSec int) error {
	res, err := r.db.db.ExecContext(ctx, `UPDATE ad_session
 SET started_at = COALESCE(started_at, NOW(3)),
     progress_sec = GREATEST(progress_sec, LEAST(?,
       required_sec,
       TIMESTAMPDIFF(SECOND, COALESCE(started_at, NOW(3)), NOW(3)) + 2)),
     progress_at = NOW(3)
 WHERE token = ? AND account_id = ? AND unlocked = 0 AND expires_at > NOW(3)`,
		positionSec, token, accountID)
	if err != nil {
		return fmt.Errorf("mysql: 记录广告进度失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// CompleteAdSession 核销广告会话；令牌无效/过期/已用或观看未完成都返回错误。
func (r *AdminOpsRepo) CompleteAdSession(ctx context.Context, token string, accountID int64) error {
	var (
		required, progress    int
		startedAt, progressAt sql.NullTime
		elapsedSec, heartbeat sql.NullInt64
	)
	err := r.db.db.QueryRowContext(ctx, `SELECT required_sec, progress_sec, started_at, progress_at,
 TIMESTAMPDIFF(SECOND, started_at, NOW(3)), TIMESTAMPDIFF(SECOND, progress_at, NOW(3))
 FROM ad_session WHERE token = ? AND account_id = ? AND unlocked = 0 AND expires_at > NOW(3)`,
		token, accountID).Scan(&required, &progress, &startedAt, &progressAt, &elapsedSec, &heartbeat)
	if errors.Is(err, sql.ErrNoRows) {
		return sql.ErrNoRows
	}
	if err != nil {
		return fmt.Errorf("mysql: 读取广告会话失败: %w", err)
	}
	if required > 0 {
		if !startedAt.Valid || !progressAt.Valid || progress < required {
			return ErrAdIncomplete
		}
		// 给中间件/网络往返留 1 秒余量；心跳超过 60 秒说明不是刚看完。
		if !elapsedSec.Valid || elapsedSec.Int64 < int64(required)-1 {
			return ErrAdIncomplete
		}
		if !heartbeat.Valid || heartbeat.Int64 > 60 {
			return ErrAdIncomplete
		}
	}
	res, err := r.db.db.ExecContext(ctx, `UPDATE ad_session SET unlocked = 1
 WHERE token = ? AND account_id = ? AND unlocked = 0 AND expires_at > NOW(3)`, token, accountID)
	if err != nil {
		return fmt.Errorf("mysql: 核销广告会话失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	// 解锁记录写进 episode_unlock（账号 × 影片 × 集号，不含线路），供播放地址接口判断
	var (
		vodID, episodeNo int
	)
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT vod_id, episode_no FROM ad_session WHERE token = ?", token).Scan(&vodID, &episodeNo); err != nil {
		return fmt.Errorf("mysql: 读取广告会话失败: %w", err)
	}
	if _, err := r.db.db.ExecContext(ctx, `INSERT IGNORE INTO episode_unlock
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

// danmakuDefaultLimit 是列表缺省条数。调用方（v1.danmu）已按契约夹过 1..500，
// 这里的兜底只防 LIMIT 0——那会返回空列表，看起来像"这一集没有弹幕"。
const danmakuDefaultLimit = 200

// DanmakuItem 是 v1.danmu 列表的一行。列名沿用历史（早期对齐过 mac_danmaku），
// 但这张表已经不再与 macCMS 同步，改名要动迁移，不值当。
//
// Pending 只对"当前账号自己的待审弹幕"为 true：客户端据此把它画成「审核中」，
// 而不是让用户以为弹幕丢了。它不是 danmaku_status 的镜像——过审之后 status
// 变成 1，这一行就该从「审核中」消失，而不是永远停在待审。
type DanmakuItem struct {
	ID       int64
	Time     float64
	Type     int
	Color    string
	Text     string
	UserName string
	SendTime int64
	Pending  bool
}

// DanmakuSend 是 v1.danmu 的入参：列表按 keyset 翻页，发送写一条待审弹幕。
//
// 合成结构体而不是位置参数：定位一集要 vod_id + sid + nid 三个值，把 sid 与 nid
// 传反不会报错，只会在别的集上冒出一条弹幕。列表与发送共用同一组定位字段，
// 拆成两个结构只会让"改了一边忘了另一边"更难发现。
type DanmakuSend struct {
	// 定位一集：sid 是线路，nid 是集下标（0 表示第一集）。
	VodID int
	SID   int
	NID   int

	// 发送字段。
	AccountID   int64
	Content     string
	At          float64 // 出现时间点（秒，可带小数）
	Type        int     // 0 滚动 / 1 顶部 / 2 底部（枚举见 danmaku_moderation.go）
	Color       string
	ClientMsgID string
	IP          string

	// 列表字段：keyset 游标（上一页最后一条的 time / id）与条数。
	Limit     int
	AfterTime float64
	AfterID   int64
}

// danmakuEpisodeWhere 拼列表与计数共用的 WHERE 与参数。
//
// 条件顺序照着 idx_danmaku_ep_timeline（vod_id, vod_sid, vod_nid, danmaku_time,
// danmaku_id）写：前置等值列、后置范围列，索引才能直接给出顺序。少了 vod_sid
// 就会串集——同一部剧的多条线路共用 vod_nid，只按 vod_id + nid 取会把别的线路
// 的弹幕画到当前画面上。
func danmakuEpisodeWhere(in DanmakuSend) (string, []any) {
	return "WHERE vod_id = ? AND vod_sid = ? AND vod_nid = ? AND " + danmakuVisibleSQL,
		[]any{in.VodID, in.SID, in.NID, in.AccountID}
}

// danmakuListSQL 拼列表 SQL 与参数：keyset 分页，不用 OFFSET。
//
// 排序键显式写 `danmaku_time, danmaku_id`：只写 time 时，同一时间点上的多行顺序
// 由优化器决定，上一页的末条会在下一页重复出现（或整条漏掉）；客户端只按 id
// 去重，重复的那条会在画面上叠两层。
func danmakuListSQL(in DanmakuSend) (string, []any) {
	cond, args := danmakuEpisodeWhere(in)
	query := `SELECT danmaku_id, danmaku_time, danmaku_type, COALESCE(danmaku_color,'#FFFFFF'),
 danmaku_text, user_name, danmaku_send_time, user_id, danmaku_status
FROM danmaku ` + cond + `
 AND (danmaku_time > ? OR (danmaku_time = ? AND danmaku_id > ?))
ORDER BY danmaku_time, danmaku_id LIMIT ?`
	return query, append(args, in.AfterTime, in.AfterTime, in.AfterID, in.Limit)
}

// ListDanmaku 取某集弹幕与筛选后的总数。
//
// count 与 list 各一条 SQL、共用同一个可见性条件：客户端读 total 显示「共 N 条」，
// 拿本页条数顶替时翻页会越翻越少；两条条件不一致则会出现「列表里有我自己待审
// 那一条、总数说没有」。total 不受 keyset 游标影响，它是这一集的总量。
func (r *AdminOpsRepo) ListDanmaku(ctx context.Context, in DanmakuSend) ([]DanmakuItem, int, error) {
	if in.Limit <= 0 {
		in.Limit = danmakuDefaultLimit
	}
	cond, args := danmakuEpisodeWhere(in)
	var total int
	if err := r.db.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM danmaku "+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计弹幕失败: %w", err)
	}
	query, qArgs := danmakuListSQL(in)
	rows, err := r.db.db.QueryContext(ctx, query, qArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询弹幕失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]DanmakuItem, 0, in.Limit)
	for rows.Next() {
		var (
			d      DanmakuItem
			userID int64
			status int
		)
		if err := rows.Scan(&d.ID, &d.Time, &d.Type, &d.Color, &d.Text, &d.UserName,
			&d.SendTime, &userID, &status); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描弹幕失败: %w", err)
		}
		d.Pending = in.AccountID > 0 && userID == in.AccountID && status != DanmakuStatusPublished
		out = append(out, d)
	}
	return out, total, rows.Err()
}

// AddDanmaku 写一条待审弹幕。
//
// 用户名字段由子查询回填：这条 App 路径历史上漏写 user_name，弹幕在后台审核列表
// 里全是「无名氏」，运营没法追人。随后按快照存下来——用户改名之后，历史弹幕
// 保留当时的名字，审计要的是"发的时候是谁"，不是"现在叫什么"。
//
// ON DUPLICATE KEY UPDATE 让重复提交变成无操作：唯一键是 0042 加的
// (user_id, dedupe_key)，dedupe_key 是生成列，client_msg_id 为空或匿名时取 NULL，
// 所以不发幂等键的老客户端行为不变。更新成自身而不是 INSERT IGNORE：
// IGNORE 会把其它约束错误一起吞掉。
func (r *AdminOpsRepo) AddDanmaku(ctx context.Context, in DanmakuSend) error {
	args := []any{
		in.VodID, in.SID, in.NID, in.AccountID, in.AccountID,
		in.At, danmakuTypeOrScroll(in.Type), danmakuColorOrDefault(in.Color),
		in.Content, in.ClientMsgID, in.IP, time.Now().Unix(), DanmakuStatusPending,
	}
	if _, err := r.db.db.ExecContext(ctx, danmakuInsertSQL, args...); err != nil {
		return fmt.Errorf("mysql: 写弹幕失败: %w", err)
	}
	return nil
}

// danmakuInsertSQL 是写待审弹幕的唯一语句。
//
// vod_sid 必须写真实线路：写死 0 时列表按 vod_sid 精确匹配，于是 App 发的弹幕
// 在 sid 非 0 的剧集上一条都查不到——写入成功、回显为空，看起来像发送失败。
// danmaku_type 必须进列清单：v1.danmu/add 的 type 决定顶部/底部，漏写就恒取
// 列默认值 0（滚动），客户端选的"顶部弹幕"会照旧飘过去，而用户说不清哪里不对。
const danmakuInsertSQL = `INSERT INTO danmaku
 (vod_id, vod_sid, vod_nid, user_id, user_name, danmaku_time, danmaku_type,
  danmaku_color, danmaku_text, client_msg_id, danmaku_ip, danmaku_send_time,
  danmaku_status)
 VALUES (?,?,?,?, COALESCE((SELECT username FROM account WHERE id = ?), ''),
         ?,?,?,?,?,?,?,?)
 ON DUPLICATE KEY UPDATE danmaku_id = danmaku_id`

// danmakuColorOrDefault 兜住非法颜色：写库前的最后一道，返回 #RRGGBB 原值或默认白。
//
// 校验（400）在 transport 层做；这里只防"绕过接口的调用方"把客户端颜色字段
// 原样塞进来——列里出现 "#fff" 这种半截值，播放器画出来是一层白影。
func danmakuColorOrDefault(color string) string {
	if len(color) != 7 && len(color) != 9 || len(color) == 0 || color[0] != '#' {
		return "#FFFFFF"
	}
	return color
}

// danmakuTypeOrScroll 兜住非法类型：只放行 0/1/2，其余落回滚动。
//
// 与颜色同一套理由：400 的判定在 transport 层，这里只防绕过接口的内部调用方。
// 不回错而回落，是因为枚举多一档时客户端要么当滚动画、要么整条不画——后者
// 看起来就是"弹幕丢了"，而按滚动发出去至少还在画面上。
func danmakuTypeOrScroll(t int) int {
	if t < DanmakuTypeScroll || t > DanmakuTypeBottom {
		return DanmakuTypeScroll
	}
	return t
}

// ResolveTrySeeSeconds 是试看窗口的唯一口径，单位**秒**。
//
// 来源只有两个全局配置，优先级：setting.trysee_minutes > setting.cdn_trysee_minutes。
// 为什么必须只有一份：详情/单集按这个窗口签 CDN 地址（到点 403），checkVodTrySee
// 把同一个窗口下发给客户端去截断播放。两边各算一套就会出现"服务端签 120 秒、
// 客户端 90 秒停"——抓包能多看 30 秒；反过来则是试看没放完就 403。
//
// 影片级 `vod.try_see_seconds` 已在 0060 删除：它没有任何后台入口，只能手改库，
// 等于一个没有校验也没有审计的隐藏旋钮。要按片配试看，先把入口做出来再加列。
//
// 换算只在这里做一次：两个 setting 是分钟，调用方与客户端都只认秒。
//
// 窗口本身与 CDN 无关，两种部署各有各的执行端：
//   - CDN 签名可用：地址按"窗口 + 30 秒余量"签发，到点 403，抓包也只能拿到这一段；
//   - CDN 不可用：窗口照给，靠客户端到点停播——**这条抓包能绕过**，是明确的降级模式，
//     后台「试看分钟数」的提示里写着；要真正的兜底只能接 CDN。
func ResolveTrySeeSeconds(tryseeMinutes, cdnMinutes int) int {
	switch {
	case tryseeMinutes > 0:
		return tryseeMinutes * 60
	case cdnMinutes > 0:
		return cdnMinutes * 60
	}
	return 0
}
