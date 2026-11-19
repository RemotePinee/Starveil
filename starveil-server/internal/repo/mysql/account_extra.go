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
// PointsDay / Week / Month / Year 是**旧模型**的四档价格（积分，客户端 /10 当元），
// 直接读 account_group.points_daily / points_week / points_month / points_year。
// 它们只为老客户端保留：现金支付读 member_plan.price_yuan，积分兑换读
// member_plan.points_price（迁移 0053），两条新链路都不再读这四列。
// 别在这里加新的定价逻辑——要改价改 member_plan，改这四列不会影响任何成交。
//
// 0 表示该档位没配价，客户端不足 10 分自动不画——不要用 0 表示「免费」。
type GroupRow struct {
	ID          int    `json:"group_id"`
	Name        string `json:"group_name"`
	PointsDay   int    `json:"points_daily"`
	PointsWeek  int    `json:"points_week"`
	PointsMonth int    `json:"points_month"`
	PointsYear  int    `json:"points_year"`
	// Plans 是这个组在 member_plan 里的套餐，按 sort 排；空表示还没配。
	Plans []PlanRow `json:"plans"`
}

// PlanRow 是一条会员套餐（对外下发用，不含 status/sort 这类后台字段）。
type PlanRow struct {
	ID          int     `json:"plan_id"`
	Title       string  `json:"title"`
	Period      string  `json:"period"`
	Days        int     `json:"days"`
	PriceYuan   float64 `json:"price_yuan"`
	PointsPrice int     `json:"points_price"`
}

// listGroupsSQL 是价目表的组查询：只取上架的组。
//
// 组的状态就是运营的上下架开关，而套餐挂在组下面：组下架了、它的套餐还照卖，
// 用户付完钱才会发现买到的是一档已经停售的东西（归组还是那个停用的组，权限一条不给）。
// 在查询层直接挡掉，attachPlans 与 PlanByID 就不必各自再判一次组状态——
// 三处各判一次的写法，漏掉一处就是这次要修的那个 bug。
const listGroupsSQL = `SELECT id, name, points_daily,
 points_week, points_month, points_year FROM account_group
 WHERE status = 'published' ORDER BY sort, id`

// ListGroups 返回**上架**的会员组（按排序）。
//
// draft（后台还没配完）与 offline（停售）都不出现在价目表里，见 listGroupsSQL。
// 四个 points_* 列仍然查出来给老客户端回填，但**不参与任何计价**：
// 它们是旧模型的价格，新链路（支付与积分兑换）只认 member_plan。
func (r *AccountRepo) ListGroups(ctx context.Context) ([]GroupRow, error) {
	rows, err := r.db.db.QueryContext(ctx, listGroupsSQL)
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
//
// points_price 一起带出去：客户端要在价目表里同时画「现金价」与「积分价」，
// 分两次查会让同一张卡片上的两个价格来自不同时刻的快照。
func (r *AccountRepo) attachPlans(ctx context.Context, groups []GroupRow) error {
	if len(groups) == 0 {
		return nil
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, group_id, title, period, days,
 price_yuan, points_price FROM member_plan WHERE status = 'published' ORDER BY sort, id`)
	if err != nil {
		return fmt.Errorf("mysql: 查询会员套餐失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	byGroup := make(map[int][]PlanRow, len(groups))
	for rows.Next() {
		var p PlanRow
		var groupID int
		if err := rows.Scan(&p.ID, &groupID, &p.Title, &p.Period, &p.Days,
			&p.PriceYuan, &p.PointsPrice); err != nil {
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

/*
 * 设备登录的建号入口。
 *
 * 为什么不直接把这几行改到 client_align.go 的 FindOrCreateByDevice：那条路径
 * 已经被别处依赖（登录态恢复、旧客户端），改动它的签名会牵连到服务层接口；
 * 这里做成"同一份建号逻辑 + 多记一个来源 IP + 多一道建号计数"，
 * 由调用方按需选，两条路径建出来的账号列完全一样（都走 FindOrCreateByDevice）。
 */

// ErrDeviceSignupLimited 表示该 IP 在窗口内建的号已达上限。
//
// 这是**限速命中**，不是故障：调用方要直接拒绝本次登录，并且不要按 error 级记日志——
// 批量脚本会立刻重试，每个被拒的请求写一行日志等于把日志盘写满，还盖掉真正的故障。
var ErrDeviceSignupLimited = errors.New("mysql: 设备建号已达该 IP 的上限")

// FindOrCreateByDeviceIP 设备登录：token 已绑定就复用，未绑定才建号。
//
// 与 FindOrCreateByDevice 的差别只有两处：
//  1. 建号前先数「该 IP 在 since 之后新建的账号数」，达到 limit 就返回
//     ErrDeviceSignupLimited；已绑定的老设备走上面那条复用分支，不数数、不受限；
//  2. 建号后把 registered_ip 补上，让下一次统计能看见这一次。
//
// 顺序必须是"先查 device → 再数 → 最后插"：靠 INSERT 撞唯一键来判重的话，
// 批量刷时每个请求都要付一次唯一键冲突 + 事务回滚，数据库日志里全是无用功。
// 并发下两个新 token 可能同时数到 limit-1 各建一个号，上限是软的，不做悲观锁——
// 为这点误差把建号串行化，代价比多出那一个垃圾号大得多。
func (r *AccountRepo) FindOrCreateByDeviceIP(
	ctx context.Context, token, ip string, limit int, since time.Time,
) (int64, error) {
	id, bound, err := r.deviceAccountID(ctx, token)
	if err != nil || bound {
		return id, err
	}
	if limit > 0 {
		n, err := r.countAccountsByIP(ctx, ip, since)
		if err != nil {
			return 0, err
		}
		if n >= limit {
			return 0, ErrDeviceSignupLimited
		}
	}
	id, err = r.FindOrCreateByDevice(ctx, token)
	if err != nil {
		return 0, err
	}
	// 只在 registered_ip 为空时写：并发下两个请求可能都走到这里，
	// 后来的那次不该覆盖第一次记下的来源 IP——统计口径的原始数据只认第一次。
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE account SET registered_ip = ? WHERE id = ? AND registered_ip = ''",
		ip, id); err != nil {
		return 0, fmt.Errorf("mysql: 记录设备注册 IP 失败: %w", err)
	}
	return id, nil
}

// DeviceTokenBound 报告 token 是否已经绑定过账号。
//
// 给 service 的设备登录频控用：那条「单 IP 10 秒一次」的规则是给「换随机 token
// 批量建号」设的；拿它去挡老设备的正常续期，会让「杀掉应用再打开」这种最普通的
// 操作隔一次就变成「请先登录」——客户端冷启动时会先走一次设备登录续期。
// 这里只读 device 表，不建号、不写 registered_ip。
func (r *AccountRepo) DeviceTokenBound(ctx context.Context, token string) (bool, error) {
	_, bound, err := r.deviceAccountID(ctx, token)
	return bound, err
}

// deviceAccountID 查 token 已绑定的账号；未绑定返回 bound=false。
//
// 单独拆出来是为了让"老设备复登录"与"建号"在调用处一眼分得开：
// 前者不该碰任何写入，也不该进建号限速。
func (r *AccountRepo) deviceAccountID(ctx context.Context, token string) (int64, bool, error) {
	var id int64
	err := r.db.db.QueryRowContext(ctx,
		"SELECT account_id FROM device WHERE device_token = ? LIMIT 1", token).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("mysql: 查询设备失败: %w", err)
	}
	return id, true, nil
}

// countAccountsByIP 统计该 IP 在 since 之后新建的账号数。
//
// account.registered_ip 上没有索引：扫描成本由「只有新设备登录才查一次」摊薄，
// 老设备复登录走不到这里。量真的上来之后要加索引，那是另开一条迁移的事，
// 不能顺手在代码里建表结构。
func (r *AccountRepo) countAccountsByIP(ctx context.Context, ip string, since time.Time) (int, error) {
	var n int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM account WHERE registered_ip = ? AND registered_at >= ?",
		ip, since).Scan(&n); err != nil {
		return 0, fmt.Errorf("mysql: 统计该 IP 新建账号数失败: %w", err)
	}
	return n, nil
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
