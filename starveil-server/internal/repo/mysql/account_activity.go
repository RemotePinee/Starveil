package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 收藏 / 播放进度 / 签到 / 积分流水：都挂在账号下，放在同一个文件里便于维护。

// FavoriteItem 是收藏列表里的一行（含影片基础信息）。
type FavoriteItem struct {
	VodID     int
	Name      string
	Poster    string
	Remarks   string
	CreatedAt time.Time
}

// AddFavorite 加收藏；重复收藏按已存在处理（幂等）。
func (r *AccountRepo) AddFavorite(ctx context.Context, accountID int64, vodID int) error {
	_, err := r.db.db.ExecContext(ctx,
		"INSERT IGNORE INTO favorite (account_id, vod_id) VALUES (?, ?)", accountID, vodID)
	if err != nil {
		return fmt.Errorf("mysql: 加收藏失败: %w", err)
	}
	return nil
}

// RemoveFavorites 批量删收藏。
func (r *AccountRepo) RemoveFavorites(ctx context.Context, accountID int64, vodIDs []int) error {
	if len(vodIDs) == 0 {
		return nil
	}
	args := make([]any, 0, len(vodIDs)+1)
	args = append(args, accountID)
	for _, id := range vodIDs {
		args = append(args, id)
	}
	//nolint:gosec // 占位符数量来自 vodIDs 长度，值全部走参数
	sqlText := "DELETE FROM favorite WHERE account_id = ? AND vod_id IN (" + placeholders(len(vodIDs)) + ")"
	if _, err := r.db.db.ExecContext(ctx, sqlText, args...); err != nil {
		return fmt.Errorf("mysql: 删收藏失败: %w", err)
	}
	return nil
}

// ListFavorites 分页返回收藏（带影片名称与封面，供列表直接渲染）。
func (r *AccountRepo) ListFavorites(ctx context.Context, accountID int64, page, limit int) ([]FavoriteItem, int, error) {
	var total int
	// 计数必须与下面的列表用同一套 JOIN 与软删条件，否则 total 会比列表多出
	// 「影片已下架」的收藏，客户端翻到最后一页还显示有下一页。
	if err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM favorite f
JOIN vod v ON v.id = f.vod_id AND v.deleted_at IS NULL
WHERE f.account_id = ?`, accountID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计收藏失败: %w", err)
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT f.vod_id, v.name, v.poster, v.remarks, f.created_at
FROM favorite f JOIN vod v ON v.id = f.vod_id AND v.deleted_at IS NULL
WHERE f.account_id = ? ORDER BY f.created_at DESC LIMIT ? OFFSET ?`,
		accountID, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询收藏失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]FavoriteItem, 0, limit)
	for rows.Next() {
		var it FavoriteItem
		if err := rows.Scan(&it.VodID, &it.Name, &it.Poster, &it.Remarks, &it.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描收藏失败: %w", err)
		}
		out = append(out, it)
	}
	return out, total, rows.Err()
}

// Progress 是播放进度。
//
// VodName / VodPic 不是 play_log 的列：继续观看要展示片名与封面，
// 由查询 JOIN vod 一并带出（软删/未发布的影片在列表里直接过滤掉）。
type Progress struct {
	VodID       int    `json:"vod_id"`
	VodName     string `json:"vod_name"`
	VodPic      string `json:"vod_pic"`
	VodPicSlide string `json:"vod_pic_slide"`
	SourceIndex int    `json:"source_index"`
	EpisodeNo   int    `json:"episode_index"`
	Position    int    `json:"progress"`
	UpdatedAt   string `json:"updated_at"`
}

// SaveProgress 写入播放进度（同一部片的每一集各一行）。
//
// updated_at 必须显式写：列上是 ON UPDATE CURRENT_TIMESTAMP(3)，而它只在**列值真的变了**
// 才触发。同一集拖动进度条回到同一秒、或客户端每秒重复上报同一位置时，
// ON DUPLICATE KEY UPDATE 会把新值写成与旧值相同的行，MySQL 判定"没有变化"→ 时间戳不动，
// 「继续观看」按 updated_at 排序就停在第一次播放的时刻，用户最近看的片永远沉在列表底部。
// 显式赋值绕过这个判定，只要写了这行就刷新时间。
func (r *AccountRepo) SaveProgress(ctx context.Context, accountID int64, p Progress) error {
	_, err := r.db.db.ExecContext(ctx, `INSERT INTO play_log
 (account_id, vod_id, source_index, episode_no, position_seconds)
 VALUES (?,?,?,?,?)
 ON DUPLICATE KEY UPDATE source_index=VALUES(source_index), episode_no=VALUES(episode_no),
  position_seconds=VALUES(position_seconds), updated_at=CURRENT_TIMESTAMP(3)`,
		accountID, p.VodID, p.SourceIndex, p.EpisodeNo, p.Position)
	if err != nil {
		return fmt.Errorf("mysql: 保存进度失败: %w", err)
	}
	return nil
}

// GetProgress 取单部片的进度；没看过返回零值。
func (r *AccountRepo) GetProgress(ctx context.Context, accountID int64, vodID, episodeNo int) (Progress, error) {
	var p Progress
	var updated time.Time
	// episodeNo>0 精确取这一集；<=0 返回最近更新的一条（旧客户端 / 继续观看入口）。
	sqlText := `SELECT p.vod_id, COALESCE(v.name,''), COALESCE(v.poster,''),
 p.source_index, p.episode_no, p.position_seconds, p.updated_at
FROM play_log p LEFT JOIN vod v ON v.id = p.vod_id AND v.deleted_at IS NULL
WHERE p.account_id = ? AND p.vod_id = ?`
	args := []any{accountID, vodID}
	if episodeNo > 0 {
		sqlText += ` AND p.episode_no = ?`
		args = append(args, episodeNo)
	} else {
		sqlText += ` ORDER BY p.updated_at DESC LIMIT 1`
	}
	err := r.db.db.QueryRowContext(ctx, sqlText, args...).Scan(
		&p.VodID, &p.VodName, &p.VodPic, &p.SourceIndex, &p.EpisodeNo, &p.Position, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Progress{VodID: vodID}, nil
	}
	if err != nil {
		return Progress{}, fmt.Errorf("mysql: 查询进度失败: %w", err)
	}
	p.UpdatedAt = updated.Format(time.DateTime)
	return p, nil
}

// ListProgress 返回最近 N 条进度（继续观看列表），带片名与封面。
//
// JOIN 用 INNER 且要求影片已发布：软删/下架的记录不该出现在「继续观看」里，
// 点进去只会是 404。片名与封面随进度一起带出，客户端不用再逐条查详情。
func (r *AccountRepo) ListProgress(ctx context.Context, accountID int64, limit int) ([]Progress, error) {
	// 横图（backdrop）一起带出：继续观看的卡片是 1.6 横卡，拿竖图裁会切脸。
	// 每部片只取 updated_at 最新的一条：一个用户对一部片可能有很多集进度，
	// 直接查 play_log 会让继续观看被同一部片刷屏。
	rows, err := r.db.db.QueryContext(ctx, `SELECT p.vod_id, v.name, v.poster, v.backdrop,
 p.source_index, p.episode_no, p.position_seconds, p.updated_at
FROM play_log p
JOIN vod v ON v.id = p.vod_id AND v.deleted_at IS NULL AND v.status = 'published'
JOIN (SELECT vod_id, MAX(updated_at) AS mx FROM play_log WHERE account_id = ? GROUP BY vod_id) m
  ON m.vod_id = p.vod_id AND m.mx = p.updated_at
WHERE p.account_id = ? ORDER BY p.updated_at DESC LIMIT ?`, accountID, accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询进度列表失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]Progress, 0, limit)
	for rows.Next() {
		var p Progress
		var updated time.Time
		if err := rows.Scan(&p.VodID, &p.VodName, &p.VodPic, &p.VodPicSlide, &p.SourceIndex, &p.EpisodeNo,
			&p.Position, &updated); err != nil {
			return nil, fmt.Errorf("mysql: 扫描进度失败: %w", err)
		}
		p.UpdatedAt = updated.Format(time.DateTime)
		out = append(out, p)
	}
	return out, rows.Err()
}

// SignInResult 是签到结果。
type SignInResult struct {
	AlreadySigned bool
	Points        float64
	Balance       float64
}

// SignIn 当日签到：唯一键冲突即视为已签到，积分与流水在同一事务里写。
func (r *AccountRepo) SignIn(ctx context.Context, accountID int64, day time.Time, points float64) (SignInResult, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return SignInResult{}, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		"INSERT IGNORE INTO sign_in (account_id, day, points) VALUES (?, ?, ?)",
		accountID, day.Format("2006-01-02"), points)
	if err != nil {
		return SignInResult{}, fmt.Errorf("mysql: 签到失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		balance, _ := balanceTx(ctx, tx, accountID)
		return SignInResult{AlreadySigned: true, Balance: balance}, nil
	}

	balance, err := addPointsTx(ctx, tx, pointsDelta{accountID: accountID, delta: points, reason: "sign"})
	if err != nil {
		return SignInResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return SignInResult{}, fmt.Errorf("mysql: 提交签到失败: %w", err)
	}
	return SignInResult{Points: points, Balance: balance}, nil
}

// SignedToday 判断今天是否已签到。
func (r *AccountRepo) SignedToday(ctx context.Context, accountID int64, day time.Time) (bool, error) {
	var n int
	err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sign_in WHERE account_id = ? AND day = ?",
		accountID, day.Format("2006-01-02")).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("mysql: 查询签到状态失败: %w", err)
	}
	return n > 0, nil
}

// AddPoints 加/扣积分并写流水（余额与流水同事务）。
func (r *AccountRepo) AddPoints(ctx context.Context, accountID int64, delta float64, reason, ref string) (float64, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	balance, err := addPointsTx(ctx, tx, pointsDelta{accountID: accountID, delta: delta, reason: reason, ref: ref})
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交积分失败: %w", err)
	}
	return balance, nil
}

func balanceTx(ctx context.Context, tx *sql.Tx, accountID int64) (float64, error) {
	var balance float64
	if err := tx.QueryRowContext(ctx,
		"SELECT points FROM account WHERE id = ?", accountID).Scan(&balance); err != nil {
		return 0, fmt.Errorf("mysql: 读取积分失败: %w", err)
	}
	return balance, nil
}

// pointsDelta 是一次积分变动的全部参数（扣减与加分共用同一写入路径）。
type pointsDelta struct {
	accountID int64
	delta     float64
	reason    string
	ref       string
}

// addPointsTx 写余额与流水，同事务内完成。
//
// 扣减（delta<0）把守卫写进 UPDATE 的 WHERE：并发两笔扣减时只有一笔能拿到
// points + delta >= 0，另一笔 RowsAffected=0，返回 ErrInsufficientPoints。
// 事务外先 SELECT 再判断余额是无效的——读不到别的事务尚未提交的扣减。
// 加分（delta>0）保持原语句，不做上界限制。
func addPointsTx(ctx context.Context, tx *sql.Tx, d pointsDelta) (float64, error) {
	var (
		res sql.Result
		err error
	)
	if d.delta < 0 {
		res, err = tx.ExecContext(ctx,
			"UPDATE account SET points = points + ? WHERE id = ? AND points + ? >= 0",
			d.delta, d.accountID, d.delta)
	} else {
		res, err = tx.ExecContext(ctx,
			"UPDATE account SET points = points + ? WHERE id = ?", d.delta, d.accountID)
	}
	if err != nil {
		return 0, fmt.Errorf("mysql: 更新积分失败: %w", err)
	}
	if d.delta < 0 {
		// 账户不存在与余额不足在这里都是 0 行：对调用方语义相同（扣不动）。
		if n, _ := res.RowsAffected(); n == 0 {
			return 0, ErrInsufficientPoints
		}
	}
	balance, err := balanceTx(ctx, tx, d.accountID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO points_ledger
 (account_id, delta, reason, ref, balance) VALUES (?,?,?,?,?)`,
		d.accountID, d.delta, d.reason, nullIfEmpty(d.ref), balance); err != nil {
		if isDuplicateKey(err) {
			return 0, fmt.Errorf("mysql: 积分流水已存在: %w", errDuplicateLedger)
		}
		return 0, fmt.Errorf("mysql: 写积分流水失败: %w", err)
	}
	return balance, nil
}

// errDuplicateLedger 表示 points_ledger 的 uk_award(account_id, reason, ref) 已存在。
var errDuplicateLedger = errors.New("mysql: 积分流水已存在")

// nullIfEmpty 把空关联号写成 NULL：uk_award 允许多个 NULL，但只允许一条空串。
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// AddViewSeconds 累加当日观看秒数，返回累计值（按自然日封顶由调用方决定）。
func (r *AccountRepo) AddViewSeconds(ctx context.Context, accountID int64, day time.Time, seconds int) (int, error) {
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO view_seconds_daily (account_id, day, seconds)
 VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE seconds = seconds + VALUES(seconds)`,
		accountID, day.Format("2006-01-02"), seconds); err != nil {
		return 0, fmt.Errorf("mysql: 累加观看时长失败: %w", err)
	}
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT seconds FROM view_seconds_daily WHERE account_id = ? AND day = ?",
		accountID, day.Format("2006-01-02")).Scan(&total); err != nil {
		return 0, fmt.Errorf("mysql: 读取当日观看时长失败: %w", err)
	}
	return total, nil
}
