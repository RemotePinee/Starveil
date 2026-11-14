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
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM favorite WHERE account_id = ?", accountID).Scan(&total); err != nil {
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
type Progress struct {
	VodID       int    `json:"vod_id"`
	SourceIndex int    `json:"source_index"`
	EpisodeNo   int    `json:"episode_index"`
	Position    int    `json:"progress"`
	UpdatedAt   string `json:"updated_at"`
}

// SaveProgress 写入播放进度（同一部片只保留一行）。
func (r *AccountRepo) SaveProgress(ctx context.Context, accountID int64, p Progress) error {
	_, err := r.db.db.ExecContext(ctx, `INSERT INTO play_log
 (account_id, vod_id, source_index, episode_no, position_seconds)
 VALUES (?,?,?,?,?)
 ON DUPLICATE KEY UPDATE source_index=VALUES(source_index), episode_no=VALUES(episode_no),
  position_seconds=VALUES(position_seconds)`,
		accountID, p.VodID, p.SourceIndex, p.EpisodeNo, p.Position)
	if err != nil {
		return fmt.Errorf("mysql: 保存进度失败: %w", err)
	}
	return nil
}

// GetProgress 取单部片的进度；没看过返回零值。
func (r *AccountRepo) GetProgress(ctx context.Context, accountID int64, vodID int) (Progress, error) {
	var p Progress
	var updated time.Time
	err := r.db.db.QueryRowContext(ctx, `SELECT vod_id, source_index, episode_no, position_seconds, updated_at
FROM play_log WHERE account_id = ? AND vod_id = ?`, accountID, vodID).Scan(
		&p.VodID, &p.SourceIndex, &p.EpisodeNo, &p.Position, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Progress{VodID: vodID}, nil
	}
	if err != nil {
		return Progress{}, fmt.Errorf("mysql: 查询进度失败: %w", err)
	}
	p.UpdatedAt = updated.Format(time.DateTime)
	return p, nil
}

// ListProgress 返回最近 N 条进度（继续观看列表）。
func (r *AccountRepo) ListProgress(ctx context.Context, accountID int64, limit int) ([]Progress, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT vod_id, source_index, episode_no, position_seconds, updated_at
FROM play_log WHERE account_id = ? ORDER BY updated_at DESC LIMIT ?`, accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询进度列表失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]Progress, 0, limit)
	for rows.Next() {
		var p Progress
		var updated time.Time
		if err := rows.Scan(&p.VodID, &p.SourceIndex, &p.EpisodeNo, &p.Position, &updated); err != nil {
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

	balance, err := addPointsTx(ctx, tx, accountID, points, "sign", "")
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

	balance, err := addPointsTx(ctx, tx, accountID, delta, reason, ref)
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

func addPointsTx(ctx context.Context, tx *sql.Tx, accountID int64, delta float64, reason, ref string) (float64, error) {
	if _, err := tx.ExecContext(ctx,
		"UPDATE account SET points = points + ? WHERE id = ?", delta, accountID); err != nil {
		return 0, fmt.Errorf("mysql: 更新积分失败: %w", err)
	}
	balance, err := balanceTx(ctx, tx, accountID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO points_ledger
 (account_id, delta, reason, ref, balance) VALUES (?,?,?,?,?)`,
		accountID, delta, reason, ref, balance); err != nil {
		return 0, fmt.Errorf("mysql: 写积分流水失败: %w", err)
	}
	return balance, nil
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
