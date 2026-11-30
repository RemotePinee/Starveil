package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 播放地址、剧集解锁、广告 SSV 幂等。
//
// 解锁记录表 = episode_unlock（0054 迁移由 shortplay_unlock 改名而来）。
//
// 表存的是「账号 × 影片 × 集号」，不区分内容形态：正片付费墙、短剧、广告解锁
// 都写这一张表、共用唯一键 uk_account_ep(account_id, vod_id, episode_no)。
// 名字里的 shortplay 已经去掉——它是通用表，不是短剧专用；按内容形态分表会让
// 同一集在两条路径上各有一份状态，用户付了钱另一边仍显示未解锁。
//
// 解锁键里刻意不含线路 source_index，这是产品决策，不是漏写：
//  1. 用户买的是「这一集的内容」，不是「这条线路」。线路只是同一集的不同播放地址，
//     换条线路就要重新付钱，在用户看来是重复计费，也是客服解释不清的缺陷；
//  2. 采集会重排线路，source_index 随采集源给的地址列表变化。按线路记账的话，
//     一次采集就能让老用户买过的集失效——内容还在，键却对不上了。
// 所以 IsUnlocked / AddUnlock / UnlockWithPoints 只认 (account_id, vod_id, episode_no)，
// 任一线路的同一集都命中同一条记录。
//
// 如果以后真要按线路收费（例如不同清晰度单独定价），三件事必须同时做完，
// 缺一件都会让老用户的已购记录静默失效：
//  1. 迁移加 source_index 列，并给历史行回填 0：0 表示「全线路」，
//     回填 0 等于把已购内容按原语义保留下来，而不是解释成「只买了 0 号线路」；
//  2. 唯一键改成 (account_id, vod_id, episode_no, source_index)，
//     否则同一集买两条线路会被旧唯一键挡住；
//  3. IsUnlocked 的匹配从等值改成 `source_index = ? OR source_index = 0`，
//     让历史的全线路记录仍然命中任意线路。

// FirstEpisodeURL 取"第一条可用地址"：先按播放源顺序，再按集号。
//
// 预告片用得到：源站给的是「预告1$… # 预告2$…」这种多分P结构，
// 但首页那块只需要一支——取第一条就够了，不需要让前端挑线路或集号。
func (r *AccountRepo) FirstEpisodeURL(ctx context.Context, vodID int) (string, error) {
	var url string
	err := r.db.db.QueryRowContext(ctx, `SELECT url FROM vod_episode
 WHERE vod_id = ? AND status = 'ready' AND url <> ''
 ORDER BY source_index ASC, episode_no ASC LIMIT 1`, vodID).Scan(&url)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("mysql: 查询首条播放地址失败: %w", err)
	}
	return url, nil
}

// EpisodeURL 取某一集的播放地址。
func (r *AccountRepo) EpisodeURL(ctx context.Context, vodID, sourceIndex, episodeNo int) (string, error) {
	var url string
	err := r.db.db.QueryRowContext(ctx, `SELECT url FROM vod_episode
 WHERE vod_id = ? AND source_index = ? AND episode_no = ? AND status = 'ready' LIMIT 1`,
		vodID, sourceIndex, episodeNo).Scan(&url)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("mysql: 查询剧集地址失败: %w", err)
	}
	return url, nil
}

// IsUnlocked 判断某集是否已解锁。
//
// episodeNo 与 vod_episode.episode_no 同口径，从 1 起，不是 0 起的列表下标。
// 不传线路：解锁键不含 source_index，任一线路的同一集都算已解锁（见上方表注释）。
func (r *AccountRepo) IsUnlocked(ctx context.Context, accountID int64, vodID, episodeNo int) (bool, error) {
	var n int
	err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM episode_unlock
 WHERE account_id = ? AND vod_id = ? AND episode_no = ?`, accountID, vodID, episodeNo).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("mysql: 查询解锁状态失败: %w", err)
	}
	return n > 0, nil
}

// UnlockedEpisodes 一次取回该账号在这部片里已解锁的集号。
//
// 详情页要一次判定几百集：逐集 IsUnlocked 就是几百条 SQL，还会随集数线性劣化。
// 这里一条 SQL 出全集状态，判定在内存里做（见 service.DecidePlay）。
// 不返回线路：解锁键不含 source_index，任一线路的同一集都算已解锁（见文件头）。
func (r *AccountRepo) UnlockedEpisodes(ctx context.Context, accountID int64, vodID int) ([]int, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT episode_no FROM episode_unlock
 WHERE account_id = ? AND vod_id = ?`, accountID, vodID)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询解锁记录失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []int
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			return nil, fmt.Errorf("mysql: 读取解锁记录失败: %w", err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历解锁记录失败: %w", err)
	}
	return out, nil
}

// AddUnlock 写解锁记录（唯一键保证幂等）。
//
// source 记的是解锁途径（ad/points/vip/card），不是线路，也不参与唯一键：
// 同一集不管从哪条路径解锁，只留一行。episodeNo 从 1 起；重复解锁靠
// INSERT IGNORE 静默返回，调用方不需要先查再写。
func (r *AccountRepo) AddUnlock(ctx context.Context, accountID int64, vodID, episodeNo int, source string) error {
	if _, err := r.db.db.ExecContext(ctx, `INSERT IGNORE INTO episode_unlock
 (account_id, vod_id, episode_no, source) VALUES (?,?,?,?)`,
		accountID, vodID, episodeNo, source); err != nil {
		return fmt.Errorf("mysql: 写解锁记录失败: %w", err)
	}
	return nil
}

// UnlockOutcome 是积分解锁的三种结果。
//
// 不能用 bool：false 同时表示"之前就解锁过"和"积分不足"，service 只好一律报积分不足。
// 并发重试（点两下、弱网重发）时用户明明没扣分、也已经能看，却被提示"积分不足"。
type UnlockOutcome int

const (
	// UnlockInsufficient 积分不够，本次没解锁。
	UnlockInsufficient UnlockOutcome = iota
	// UnlockAlreadyOpen 之前就解锁过，本次没扣分。
	UnlockAlreadyOpen
	// UnlockSuccess 本次扣分并解锁。
	UnlockSuccess
)

// UnlockWithPoints 扣积分并解锁（同事务）。
//
// episodeNo 从 1 起；不含线路，买一集即全线路可看（见上方表注释）。
// cost 是调用方按影片定价算好的扣减额，单位是积分。
//
// 顺序必须是"先插解锁记录，再扣分"：旧实现先扣分再 INSERT IGNORE，冲突时积分已经扣掉、
// 解锁记录被静默丢弃，同一集会被重复付费。现在 RowsAffected=0 即已解锁，直接返回不扣分。
func (r *AccountRepo) UnlockWithPoints(
	ctx context.Context, accountID int64, vodID, episodeNo, cost int,
) (UnlockOutcome, float64, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return UnlockInsufficient, 0, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO episode_unlock
 (account_id, vod_id, episode_no, source) VALUES (?,?,?, 'points')`, accountID, vodID, episodeNo)
	if err != nil {
		return UnlockInsufficient, 0, fmt.Errorf("mysql: 写解锁记录失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// 之前就解锁过：这次不扣分，但要明确告诉调用方"能看"，
		// 别再落进"积分不足"那条分支（并发点两下、弱网重发都会走到这里）。
		balance, berr := unlockedBalance(ctx, tx, accountID)
		return UnlockAlreadyOpen, balance, berr
	}
	balance, err := addPointsTx(ctx, tx, pointsDelta{
		accountID: accountID, delta: -float64(cost), reason: "unlock",
	})
	if errors.Is(err, ErrInsufficientPoints) {
		// 事务不提交：刚插入的解锁记录随 Rollback 一起撤销，用户不会"扣分没解锁"。
		rest, berr := unlockedBalance(ctx, tx, accountID)
		return UnlockInsufficient, rest, berr
	}
	if err != nil {
		return UnlockInsufficient, 0, err
	}
	if err := tx.Commit(); err != nil {
		return UnlockInsufficient, 0, fmt.Errorf("mysql: 提交解锁失败: %w", err)
	}
	return UnlockSuccess, balance, nil
}

// unlockedBalance 读余额：两条"本次没扣分"的分支都要把余额带回客户端，
// 具体是"已解锁"还是"积分不足"由调用方的 outcome 决定，这个函数不再表达它。
func unlockedBalance(ctx context.Context, tx *sql.Tx, accountID int64) (float64, error) {
	balance, err := balanceTx(ctx, tx, accountID)
	if err != nil {
		return 0, err
	}
	return balance, nil
}

// SsvSeen 判断广告平台回调是否已处理过（幂等键 = trans_id）。
func (r *AdminOpsRepo) SsvSeen(ctx context.Context, transID string) (bool, error) {
	var n int
	if err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM payment_log
 WHERE out_trade_no = ? AND result = 'ssv:accept'`, transID).Scan(&n); err != nil {
		return false, fmt.Errorf("mysql: 查询 SSV 记录失败: %w", err)
	}
	return n > 0, nil
}

// RecordSsv 记录一次 SSV 回调并解锁对应剧集。
func (r *AdminOpsRepo) RecordSsv(ctx context.Context, transID string, accountID int64, vodID, episodeNo int) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 唯一键 uk_out_result(out_trade_no, result) 是 SSV 的幂等键：
	// 冲突说明同一个 trans_id 已经处理过，直接返回，不再解锁一次。
	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO payment_log
 (out_trade_no, trade_no, raw, verify_ok, query_ok, result) VALUES (?, '', '{}', 1, 1, 'ssv:accept')`,
		transID)
	if err != nil {
		return fmt.Errorf("mysql: 写 SSV 记录失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	if accountID > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO episode_unlock
 (account_id, vod_id, episode_no, source) VALUES (?,?,?, 'ad')`, accountID, vodID, episodeNo); err != nil {
			return fmt.Errorf("mysql: 写解锁记录失败: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("mysql: 提交 SSV 失败: %w", err)
	}
	return nil
}

// SsvSeen / RecordSsv 让账号仓库也能处理广告 SSV：底层是同一张 payment_log，
// 这里只做转发，避免把两个仓库的方法集强行合并。
func (r *AccountRepo) SsvSeen(ctx context.Context, transID string) (bool, error) {
	return NewAdminOpsRepo(r.db).SsvSeen(ctx, transID)
}

// RecordSsv 记录 SSV 并解锁。
func (r *AccountRepo) RecordSsv(ctx context.Context, transID string, accountID int64, vodID, episodeNo int) error {
	return NewAdminOpsRepo(r.db).RecordSsv(ctx, transID, accountID, vodID, episodeNo)
}

// EpisodeLine 是同一集在某条线路上的记录（含不可播状态，供自动换源排序）。
type EpisodeLine struct {
	SID       int
	From      string
	URL       string
	LineReady bool
	EpReady   bool
}

// EpisodeLines 取该作品该集在所有线路上的记录：
// 可播（线路 ready 且该集 ready）优先，其次按 sid 升序。
//
// 与详情页不同，这里把 broken/缺集也带出来——播放端据此决定自动换到哪条线路，
// 而不是在「404」之后再去详情里翻一遍。
func (r *AccountRepo) EpisodeLines(ctx context.Context, vodID, episodeNo int) ([]EpisodeLine, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT l.sid, l.from_code, COALESCE(e.url, ''),
 (l.status = 'ready'), COALESCE(e.status = 'ready', 0)
 FROM vod_line l
 LEFT JOIN vod_episode e
   ON e.vod_id = l.vod_id AND e.source_index = l.sid AND e.episode_no = ?
 WHERE l.vod_id = ?
 ORDER BY (l.status = 'ready' AND e.status = 'ready') DESC, l.sid
 LIMIT 200`, episodeNo, vodID)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询线路剧集失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]EpisodeLine, 0, 4)
	for rows.Next() {
		var (
			line      EpisodeLine
			lineOK    int
			episodeOK int
		)
		if err := rows.Scan(&line.SID, &line.From, &line.URL, &lineOK, &episodeOK); err != nil {
			return nil, fmt.Errorf("mysql: 扫描线路剧集失败: %w", err)
		}
		line.LineReady = lineOK != 0
		line.EpReady = episodeOK != 0
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历线路剧集失败: %w", err)
	}
	if len(out) == 0 {
		// 回填完成前 vod_line 仍可能是 0 行：详情页会回落旧查询，
		// 播放接口不回落的话，所有 playUrl 都会 404/4413。
		return r.episodeLinesLegacy(ctx, vodID, episodeNo)
	}
	return out, nil
}

// episodeLinesLegacy 是 vod_line 为空时的兼容查询（与详情页的 sourcesLegacy 同口径）。
func (r *AccountRepo) episodeLinesLegacy(ctx context.Context, vodID, episodeNo int) ([]EpisodeLine, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT source_index, source_name, url, (status = 'ready')
 FROM vod_episode WHERE vod_id = ? AND episode_no = ?
 ORDER BY (status = 'ready') DESC, source_index
 LIMIT 200`, vodID, episodeNo)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询旧剧集失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]EpisodeLine, 0, 4)
	for rows.Next() {
		var (
			line EpisodeLine
			epOK int
		)
		if err := rows.Scan(&line.SID, &line.From, &line.URL, &epOK); err != nil {
			return nil, fmt.Errorf("mysql: 扫描旧剧集失败: %w", err)
		}
		line.LineReady = true // 没有 vod_line 时，线路可用性只能看剧集本身
		line.EpReady = epOK != 0
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历旧剧集失败: %w", err)
	}
	return out, nil
}
