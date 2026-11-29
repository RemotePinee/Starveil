package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 支付日对账的仓库能力：差异落库与列表、按自然日取单、查单时间戳回写。

// 差异类型。取值就是落库值，写入端（service）与后台筛选共用这一组常量。
//
// 三种类型对应三种不同的处置方式，见 0052 迁移的文件头：
// 补发 / 核对差额 / 追款，绝不能混在一条"对账异常"里由代码自己猜。
const (
	// DiffMissingPaid 本地未支付、平台已支付：钱到账但权益没发。
	DiffMissingPaid = "missing_paid"
	// DiffAmountMismatch 双方都已支付但金额不等：改价、部分支付、串单。
	DiffAmountMismatch = "amount_mismatch"
	// DiffPlatformUnpaid 本地已支付且已发权益，平台查不到支付记录。
	DiffPlatformUnpaid = "platform_unpaid"
	// DiffMissingLocal 平台有单、本地没有：当前实现只遍历本地订单，不会写入。
	// 保留在常量与白名单里，是给将来接平台账单接口留的位置。
	DiffMissingLocal = "missing_local"
)

// diffKinds 是 kind 的白名单。
//
// kind 会拼进 WHERE 条件，且请求参数来自后台 query string；
// 白名单是这里唯一的防注入手段，未知值一律不放行。
var diffKinds = map[string]struct{}{ //nolint:gochecknoglobals // 只读白名单，SQL 防注入依据
	DiffMissingPaid:    {},
	DiffAmountMismatch: {},
	DiffPlatformUnpaid: {},
	DiffMissingLocal:   {},
}

// ValidDiffKind 判断 kind 是否为已知取值。
func ValidDiffKind(kind string) bool {
	_, ok := diffKinds[kind]
	return ok
}

// ReconcileDiff 是一条待落库的对账差异。
//
// 金额一律「分」：对账要逐分比对，浮点在这一层出现就已经输了。
// Day 用 "2006-01-02" 字符串而不是 time.Time：DATE 列没有时间部分，
// 让驱动做时区换算会在 UTC/本地的零点前后把对账日挪一天。
type ReconcileDiff struct {
	OrderNo             string
	Kind                string
	LocalStatus         string
	PlatformStatus      string
	LocalAmountCents    int64
	PlatformAmountCents int64
	Day                 string
	Note                string
}

// ReconcileDiffRow 是后台列表里的一行差异。
type ReconcileDiffRow struct {
	ID                  int64  `json:"id"`
	OrderNo             string `json:"order_no"`
	Kind                string `json:"kind"`
	LocalStatus         string `json:"local_status"`
	PlatformStatus      string `json:"platform_status"`
	LocalAmountCents    int64  `json:"local_amount_cents"`
	PlatformAmountCents int64  `json:"platform_amount_cents"`
	Day                 string `json:"day"`
	Note                string `json:"note"`
	CreatedAt           string `json:"created_at"`
}

// ReconcileDiffFilter 是差异列表的查询条件；空字段表示不过滤。
type ReconcileDiffFilter struct {
	Day   string
	Kind  string
	Page  int
	Limit int
}

// saveReconcileDiffSQL 写一条差异，重跑同一天时原地更新。
//
// ON DUPLICATE KEY UPDATE 命中 uk_order_day_kind(order_no, day, kind)：
// 对账必然会被重跑（运维手动触发、进程重启、跨天补跑），没有它就是同一条差异
// 每天复制一份。更新的是"当前事实"（状态、金额、说明），created_at 保留首次发现的时间——
// 它记录的是问题被看见的那一刻，不该被重跑刷掉。
const saveReconcileDiffSQL = "INSERT INTO reconcile_diff" +
	" (order_no, kind, local_status, platform_status, local_amount_cents, platform_amount_cents, `day`, note)" +
	" VALUES (?,?,?,?,?,?,?,?)" +
	" ON DUPLICATE KEY UPDATE local_status = VALUES(local_status)," +
	" platform_status = VALUES(platform_status)," +
	" local_amount_cents = VALUES(local_amount_cents)," +
	" platform_amount_cents = VALUES(platform_amount_cents), note = VALUES(note)"

// SaveReconcileDiff 落一条差异，返回本次是否"新发现"（false = 已存在，被更新）。
//
// 用 RowsAffected 区分新增与更新是 MySQL 对 INSERT ... ON DUPLICATE KEY UPDATE 的语义：
// 1 = 插入，2 = 更新，0 = 命中但值没变。驱动默认不开 CLIENT_FOUND_ROWS，
// 所以这里拿到的就是真实插入/更新计数，不需要先查一次再写。
func (r *AccountRepo) SaveReconcileDiff(ctx context.Context, d ReconcileDiff) (bool, error) {
	res, err := r.db.db.ExecContext(ctx, saveReconcileDiffSQL, d.OrderNo, d.Kind,
		d.LocalStatus, d.PlatformStatus, d.LocalAmountCents, d.PlatformAmountCents, d.Day, d.Note)
	if err != nil {
		return false, fmt.Errorf("mysql: 写入对账差异失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("mysql: 读取对账差异写入结果失败: %w", err)
	}
	return n == 1, nil
}

// ordersCreatedBetweenSQL 按 id 升序取某天创建的全部订单。
//
// 不按状态过滤是刻意的：已 paid / closed 的单同样要核——"本地已发权益、
// 平台说没付"与"平台收钱本地没发"是同一枚硬币的两面，只看 pending 会把前者永远遮住，
// 而它恰恰没有回调会再来提示。
//
// 翻页用 id > ? 而不是 OFFSET：id 单调递增，翻页途中有单被更新也不会漏行或重复行。
const ordersCreatedBetweenSQL = `SELECT id, order_no, account_id, amount_cents, payment,
 status, plan, days, group_id, created_at FROM ` + "`order`" + `
 WHERE created_at >= ? AND created_at < ? AND id > ?
 ORDER BY id LIMIT ?`

// OrdersCreatedBetween 取 [from, to) 内创建、id 大于 afterID 的订单，按 id 升序。
//
// afterID 是日对账的断点续跑游标，不只是分页参数：单日单量超过单批上限时，
// 服务层把上一批最后核到的 id 传回来接着取。没有它、只靠"再跑一遍同一天"，
// 每一轮都从当天第一条开始，第 2000 单之后的行永远排不到队，而且没有任何信号。
func (r *AccountRepo) OrdersCreatedBetween(
	ctx context.Context, from, to time.Time, afterID int64, limit int,
) ([]PayOrder, error) {
	rows, err := r.db.db.QueryContext(ctx, ordersCreatedBetweenSQL, from, to, afterID,
		clampDayLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询对账订单失败: %w", err)
	}
	return scanRows(rows, func(rows *sql.Rows) (PayOrder, error) {
		var o PayOrder
		if err := rows.Scan(&o.ID, &o.OrderNo, &o.AccountID, &o.AmountCents, &o.Payment,
			&o.Status, &o.Plan, &o.Days, &o.GroupID, &o.CreatedAt); err != nil {
			return o, fmt.Errorf("mysql: 扫描对账订单失败: %w", err)
		}
		return o, nil
	})
}

// clampDayLimit 限制单页条数：日对账是串行 HTTP，页越大越容易把一次手动触发拖成超时。
func clampDayLimit(limit int) int {
	if limit <= 0 || limit > 500 {
		return 200
	}
	return limit
}

// markCheckedChunk 是单条 UPDATE 的行数上限：占位符数量随行数线性增长，
// 200 行一条与关单批次同量级，既不会逼近 max_allowed_packet，也不会长时间持锁。
const markCheckedChunk = 200

// MarkOrdersChecked 把一批订单的 last_checked_at 记为 now。
//
// 这是查单节流的唯一写入口：无论是每分钟的 pending 兜底还是每日对账，
// 只要打过平台接口就刷新一次时间戳，5 分钟内不再重复查同一张单。
func (r *AccountRepo) MarkOrdersChecked(ctx context.Context, ids []int64, now time.Time) error {
	for start := 0; start < len(ids); start += markCheckedChunk {
		end := start + markCheckedChunk
		if end > len(ids) {
			end = len(ids)
		}
		if err := r.markCheckedBatch(ctx, ids[start:end], now); err != nil {
			return err
		}
	}
	return nil
}

// markCheckedBatch 更新一小批订单的查单时间。
func (r *AccountRepo) markCheckedBatch(ctx context.Context, ids []int64, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	args := make([]any, 0, len(ids)+1)
	args = append(args, now)
	for _, id := range ids {
		args = append(args, id)
	}
	// 复用 queries.go 的 placeholders：IN 子句的占位符只有一种正确写法。
	q := "UPDATE `order` SET last_checked_at = ? WHERE id IN (" + placeholders(len(ids)) + ")" //nolint:gosec // 只拼 ? 占位符，值全部参数化

	if _, err := r.db.db.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("mysql: 记录查单时间失败: %w", err)
	}
	return nil
}

// reconcileDiffCols 是列表列清单。
//
// day 用 DATE_FORMAT 读成字符串而不是扫 time.Time：DATE 列没有时间部分，
// 交给驱动按 parseTime 转时区会在 UTC 与本地的零点之间把对账日挪一天。
const reconcileDiffCols = "id, order_no, kind, local_status, platform_status, " +
	"local_amount_cents, platform_amount_cents, DATE_FORMAT(`day`,'%Y-%m-%d'), note, created_at"

// ReconcileDiffs 分页查差异，返回当页与总数。
func (r *AccountRepo) ReconcileDiffs(
	ctx context.Context, f ReconcileDiffFilter,
) ([]ReconcileDiffRow, int, error) {
	page, limit := clampDiffPage(f.Page, f.Limit)
	cond, args := diffWhere(f.Day, f.Kind)
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM reconcile_diff WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计对账差异失败: %w", err)
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := r.db.db.QueryContext(ctx, "SELECT "+reconcileDiffCols+ //nolint:gosec // 列清单是常量，cond 只含 ? 占位符与 kind 白名单

		" FROM reconcile_diff WHERE "+cond+" ORDER BY id DESC LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询对账差异失败: %w", err)
	}
	out, err := scanRows(rows, scanReconcileDiff)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// scanReconcileDiff 把一行差异映射成 ReconcileDiffRow。
func scanReconcileDiff(rows *sql.Rows) (ReconcileDiffRow, error) {
	var d ReconcileDiffRow
	var created interface{ Format(string) string }
	if err := rows.Scan(&d.ID, &d.OrderNo, &d.Kind, &d.LocalStatus, &d.PlatformStatus,
		&d.LocalAmountCents, &d.PlatformAmountCents, &d.Day, &d.Note, &created); err != nil {
		return d, fmt.Errorf("mysql: 扫描对账差异失败: %w", err)
	}
	d.CreatedAt = created.Format("2006-01-02 15:04")
	return d, nil
}

// diffWhere 拼列表过滤条件；空条件不过滤，未知 kind 也不拼进 SQL。
func diffWhere(day, kind string) (string, []any) {
	cond := "1=1"
	args := make([]any, 0, 2)
	if day != "" {
		cond += " AND `day` = ?"
		args = append(args, day)
	}
	if ValidDiffKind(kind) {
		cond += " AND kind = ?"
		args = append(args, kind)
	}
	return cond, args
}

// clampDiffPage 兜住分页参数：后台翻页传 0 或负数很常见，上限 100 与其它列表一致。
func clampDiffPage(page, limit int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return page, limit
}

// reconcile_run 是日对账的断点表（迁移 0058）：一天一行，存"核到哪个 order.id 了"
// 与"这一天核完没有"。
//
// 为什么和差异表放在同一个文件：两者是同一件事的两半——reconcile_diff 存核出来的
// 差异，reconcile_run 存核到哪了。分开两个文件，读的人要来回跳才能回答
// "这一天到底核完没有"，而这正是排查"日对账失败"的第一个问题。
//
// 为什么不能从 reconcile_diff 推：差异表只留"对不上的单"，对得上的单一行都没有，
// 推不出游标；也没有"已完成"状态（0 条差异的一天与没跑过的一天完全一样）。

// loadReconcileRunSQL 读回某一天的断点。day 是字符串（yyyy-mm-dd），
// 不做时区换算：归属日就是调度器本地时间的"昨天"，换算只会把它挪一天（同列表的口径）。
const loadReconcileRunSQL = "SELECT `cursor`, done FROM reconcile_run WHERE `day` = ?"

// LoadReconcileRun 读回某一天的 (cursor, done)；没有这一行时返回 (0, false, nil)。
//
// "没有记录"不是错误：它是第一天跑这一天的正常状态，游标 0 的语义就是"从第一条开始"。
// 报成 error 会让刚部署完的调度器每分钟刷一条告警，而它其实什么都没坏。
func (r *AdminOpsRepo) LoadReconcileRun(ctx context.Context, day string) (int64, bool, error) {
	var cursor int64
	var done bool
	err := r.db.db.QueryRowContext(ctx, loadReconcileRunSQL, day).Scan(&cursor, &done)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("mysql: 读取日对账断点失败: %w", err)
	}
	return cursor, done, nil
}

// saveReconcileRunSQL 写回断点：一天一行，同一天反复跑就原地更新。
//
// 不走先 SELECT 再 INSERT/UPDATE：两个进程（或一次重启前后）同时进来会插两行；
// PRIMARY KEY(day) + ON DUPLICATE KEY 让"一天一行"由库保证，而不是由调用方的顺序保证。
const saveReconcileRunSQL = "INSERT INTO reconcile_run (`day`, `cursor`, done) VALUES (?,?,?)" +
	" ON DUPLICATE KEY UPDATE `cursor` = VALUES(`cursor`), done = VALUES(done)"

// SaveReconcileRun 写回某一天的断点与完成标记。
//
// cursor 直接覆盖、不取 GREATEST：单实例单 goroutine 顺序写（schedule 包开头已声明
// 只支持单实例），游标本来就只增不减；用 GREATEST 只会在游标被写坏时把问题藏起来，
// 让人以为"它自己会涨回去"。
func (r *AdminOpsRepo) SaveReconcileRun(ctx context.Context, day string, cursor int64, done bool) error {
	if _, err := r.db.db.ExecContext(ctx, saveReconcileRunSQL, day, cursor, done); err != nil {
		return fmt.Errorf("mysql: 写回日对账断点失败: %w", err)
	}
	return nil
}
