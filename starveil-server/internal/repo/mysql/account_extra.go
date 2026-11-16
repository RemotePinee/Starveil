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
//
// 只用于展示"今天领过没有"；真正的并发判重靠 AwardOnce 的唯一键，别用它做发放决策。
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
//
// 判重交给 points_ledger 的唯一键 uk_award(account_id, reason, ref)：
// 冲突说明本次奖励已被并发请求领走，事务整体回滚（余额与流水一起回退），返回 applied=false。
// 原来的 SELECT COUNT 在并发下两个事务都读 0，会双倍发分。
func (r *AccountRepo) AwardOnce(ctx context.Context, accountID int64, points float64, reason, day string) (float64, bool, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	balance, err := addPointsTx(ctx, tx, pointsDelta{
		accountID: accountID, delta: points, reason: reason, ref: day,
	})
	if errors.Is(err, errDuplicateLedger) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("mysql: 提交奖励失败: %w", err)
	}
	return balance, true, nil
}

// GroupRow 是会员组。
//
// PointsDay / Week / Month / Year 是四个时长档的价格（积分，客户端 /10 当元），
// 直接读 account_group.points_daily / points_week / points_month / points_year
// （周/月/年三列见 0011_schema_parity，后台 AdminSaveGroup 一直在写）。
// 0 表示该档位没配价，客户端不足 10 分自动不画——不要用 0 表示「免费」。
type GroupRow struct {
	ID          int     `json:"group_id"`
	Name        string  `json:"group_name"`
	PointsDay   int     `json:"points_daily"`
	PointsWeek  int     `json:"points_week"`
	PointsMonth int     `json:"points_month"`
	PointsYear  int     `json:"points_year"`
	Price       float64 `json:"price_points"`
	Months      int     `json:"months"`
	// Plans 是这个组在 member_plan 里的套餐，按 sort 排；空表示还没配。
	Plans []PlanRow `json:"plans"`
}

// PlanRow 是一条会员套餐（对外下发用，不含 status/sort 这类后台字段）。
type PlanRow struct {
	ID        int     `json:"plan_id"`
	Title     string  `json:"title"`
	Period    string  `json:"period"`
	Days      int     `json:"days"`
	PriceYuan float64 `json:"price_yuan"`
}

// ListGroups 返回全部会员组（按排序）。
func (r *AccountRepo) ListGroups(ctx context.Context) ([]GroupRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, name, points_daily,
 points_week, points_month, points_year FROM account_group ORDER BY sort, id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询会员组失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]GroupRow, 0, 4)
	for rows.Next() {
		var g GroupRow
		if err := rows.Scan(&g.ID, &g.Name, &g.PointsDay,
			&g.PointsWeek, &g.PointsMonth, &g.PointsYear); err != nil {
			return nil, fmt.Errorf("mysql: 扫描会员组失败: %w", err)
		}
		// 兑换用的价格与时长先用固定换算：1 个月 = 1000 积分，后续可移到配置
		g.Months, g.Price = 1, 1000
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	/*
	 * 把套餐按组合并进来。
	 *
	 * 用一条查询捞全量再在内存里分组，而不是每组查一次：
	 * 组是运营手工维护的，数量个位数；N+1 查询在这里只增加故障点。
	 */
	if err := r.attachPlans(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// attachPlans 给每个组填上它的套餐（只取上架的，按 sort）。
func (r *AccountRepo) attachPlans(ctx context.Context, groups []GroupRow) error {
	if len(groups) == 0 {
		return nil
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, group_id, title, period, days, price_yuan
FROM member_plan WHERE status = 'published' ORDER BY sort, id`)
	if err != nil {
		return fmt.Errorf("mysql: 查询会员套餐失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	byGroup := make(map[int][]PlanRow, len(groups))
	for rows.Next() {
		var p PlanRow
		var groupID int
		if err := rows.Scan(&p.ID, &groupID, &p.Title, &p.Period, &p.Days, &p.PriceYuan); err != nil {
			return fmt.Errorf("mysql: 扫描会员套餐失败: %w", err)
		}
		byGroup[groupID] = append(byGroup[groupID], p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range groups {
		if plans, ok := byGroup[groups[i].ID]; ok {
			groups[i].Plans = plans
		}
	}
	return nil
}

// UpgradeGroup 扣积分并延长会员（扣分与改期同事务）。
//
// 先 SELECT ... FOR UPDATE 锁住账号行：并发升级必须串行，两笔都基于同一个到期
// 时间加月份就会互相覆盖（少发一个月）。到期时间本身用 DATE_ADD 原子计算，
// 不再在 Go 里算完再 UPDATE。
func (r *AccountRepo) UpgradeGroup(ctx context.Context, accountID int64, groupID, months int, cost float64, now time.Time) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := lockAccountTx(ctx, tx, accountID); err != nil {
		return err
	}
	if _, err := addPointsTx(ctx, tx, pointsDelta{
		accountID: accountID, delta: -cost, reason: "group_upgrade",
	}); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE account SET group_id = ?,
 expires_at = DATE_ADD(GREATEST(COALESCE(expires_at, ?), ?), INTERVAL ? MONTH) WHERE id = ?`,
		groupID, now, now, months, accountID); err != nil {
		return fmt.Errorf("mysql: 升级会员失败: %w", err)
	}
	return tx.Commit()
}

// lockAccountTx 锁住账号行，作为同一账号上的并发写操作的串行点。
func lockAccountTx(ctx context.Context, tx *sql.Tx, accountID int64) error {
	var id int64
	if err := tx.QueryRowContext(ctx,
		"SELECT id FROM account WHERE id = ? FOR UPDATE", accountID).Scan(&id); err != nil {
		return fmt.Errorf("mysql: 锁定账号失败: %w", err)
	}
	return nil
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
