package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 账号域的补充能力：任务状态、分享奖励、会员组、头像。

// ErrInsufficientPoints 表示积分不足以完成扣减。
var ErrInsufficientPoints = errors.New("mysql: 积分不足")

// TaskState 是"我的任务"页需要的状态。
type TaskState struct {
	SignedToday  bool    `json:"signed_today"`
	SignPoints   float64 `json:"sign_points"`
	ViewSeconds  int     `json:"view_seconds"`
	WatchAwarded int     `json:"watch_awarded"`
	ShareAwarded bool    `json:"share_awarded"`
	SharePoints  float64 `json:"share_points"`
	Points       float64 `json:"points"`
}

// TodayViewSeconds 读取当日观看秒数。
func (r *AccountRepo) TodayViewSeconds(ctx context.Context, accountID int64, day time.Time) (int, error) {
	var seconds int
	err := r.db.db.QueryRowContext(ctx,
		"SELECT seconds FROM view_seconds_daily WHERE account_id = ? AND day = ?",
		accountID, day.Format("2006-01-02")).Scan(&seconds)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取观看时长失败: %w", err)
	}
	return seconds, nil
}

// AwardedToday 判断某类奖励当天是否已发放（points_ledger 的 ref 存日期）。
func (r *AccountRepo) AwardedToday(ctx context.Context, accountID int64, reason, day string) (bool, error) {
	var n int
	err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM points_ledger WHERE account_id = ? AND reason = ? AND ref = ?",
		accountID, reason, day).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("mysql: 查询奖励记录失败: %w", err)
	}
	return n > 0, nil
}

// AwardOnce 当天只发一次奖励；已发过返回 (0,false)。
func (r *AccountRepo) AwardOnce(ctx context.Context, accountID int64, points float64, reason, day string) (float64, bool, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var n int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM points_ledger WHERE account_id = ? AND reason = ? AND ref = ?",
		accountID, reason, day).Scan(&n); err != nil {
		return 0, false, fmt.Errorf("mysql: 查询奖励记录失败: %w", err)
	}
	if n > 0 {
		return 0, false, nil
	}
	balance, err := addPointsTx(ctx, tx, accountID, points, reason, day)
	if err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("mysql: 提交奖励失败: %w", err)
	}
	return balance, true, nil
}

// GroupRow 是会员组。
type GroupRow struct {
	ID        int     `json:"group_id"`
	Name      string  `json:"group_name"`
	PointsDay int     `json:"points_daily"`
	Price     float64 `json:"price_points"`
	Months    int     `json:"months"`
}

// ListGroups 返回全部会员组（按排序）。
func (r *AccountRepo) ListGroups(ctx context.Context) ([]GroupRow, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT id, name, points_daily FROM account_group ORDER BY sort, id")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询会员组失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]GroupRow, 0, 4)
	for rows.Next() {
		var g GroupRow
		if err := rows.Scan(&g.ID, &g.Name, &g.PointsDay); err != nil {
			return nil, fmt.Errorf("mysql: 扫描会员组失败: %w", err)
		}
		// 价格与时长先用固定换算：1 个月 = 1000 积分，后续可移到配置
		g.Months, g.Price = 1, 1000
		out = append(out, g)
	}
	return out, rows.Err()
}

// UpgradeGroup 扣积分并延长会员（扣分与改期同事务）。
func (r *AccountRepo) UpgradeGroup(ctx context.Context, accountID int64, groupID, months int, cost float64, now time.Time) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var points float64
	if err := tx.QueryRowContext(ctx,
		"SELECT points FROM account WHERE id = ? FOR UPDATE", accountID).Scan(&points); err != nil {
		return fmt.Errorf("mysql: 读取积分失败: %w", err)
	}
	if points < cost {
		return ErrInsufficientPoints
	}
	if _, err := addPointsTx(ctx, tx, accountID, -cost, "group_upgrade", ""); err != nil {
		return err
	}
	var current sql.NullTime
	if err := tx.QueryRowContext(ctx,
		"SELECT expires_at FROM account WHERE id = ?", accountID).Scan(&current); err != nil {
		return fmt.Errorf("mysql: 读取到期时间失败: %w", err)
	}
	base := now
	if current.Valid && current.Time.After(now) {
		base = current.Time
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE account SET group_id = ?, expires_at = ? WHERE id = ?",
		groupID, base.AddDate(0, months, 0), accountID); err != nil {
		return fmt.Errorf("mysql: 升级会员失败: %w", err)
	}
	return tx.Commit()
}

// UpdateAvatar 更新头像地址。
func (r *AccountRepo) UpdateAvatar(ctx context.Context, accountID int64, url string) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE account SET avatar = ? WHERE id = ?", url, accountID); err != nil {
		return fmt.Errorf("mysql: 更新头像失败: %w", err)
	}
	return nil
}

// ClientLiveGroups 返回直播分组（客户端筛选用）。
func (r *AdminOpsRepo) ClientLiveGroups(ctx context.Context) ([]map[string]any, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT id, name FROM live_group WHERE status = 'published' ORDER BY sort, id")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询直播分组失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]map[string]any, 0, 8)
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("mysql: 扫描直播分组失败: %w", err)
		}
		out = append(out, map[string]any{"group_id": id, "group_name": name})
	}
	return out, rows.Err()
}
