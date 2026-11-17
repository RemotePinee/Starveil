package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 支付日对账：把某一天创建的订单逐笔向平台核对，差异落 reconcile_diff 等人工处置。
//
// 与 ReconcilePending 的分工：
//   - ReconcilePending 每分钟扫 pending 单，只管"回调丢了、钱其实到了"，目标是自动补结算；
//   - DailyReconcile 每天扫一整天的**全部**订单（含 paid/closed），目标不是自动修账，
//     而是把对不上的单一条条摆出来——它发现的每一类都需要人判断是退款还是补发。
//
// 为什么已 paid 的单也必须核：本地已发权益而平台说没付（伪造回调、串单、平台侧
// 数据丢失）不会有任何回调再来提示，只看 pending 会把这一类问题永久遮住；
// 它的资损方向和"钱到账没发权益"相反，处置方式也相反（追款或回滚权益）。

// ErrReconcileUnsupported 表示注入的仓库不具备日对账能力。
var ErrReconcileUnsupported = errors.New("service: 仓库不支持日对账")

const (
	// reconcileDayMaxBatch 是单页条数：日对账是串行 HTTP，一次手动触发要能在
	// 可接受的等待时间内收尾（200 单 × 6 秒超时是上限，正常单只需几百毫秒）。
	reconcileDayMaxBatch = 200
	// reconcileDayHardCap 是单次运行的总上限：一天的单再异常也不该让一次手动触发
	// 一直跑下去；超出部分再点一次即可，重跑幂等。
	reconcileDayHardCap = 2000
	// dayLayout 是对账归属日的格式：DATE 列没有时间部分，只传日期不传时刻。
	dayLayout = "2006-01-02"
	// 平台侧只有"已支付/未支付"两态，查单接口给不出更多状态。
	platformPaid   = "paid"
	platformUnpaid = "unpaid"
)

// ReconcileRepo 是日对账额外需要的仓库能力。
//
// 单独定义而不是往 PaymentRepo 里加方法：PaymentRepo 是回调流程的契约，
// 加方法会让所有既有 fake 立刻不满足接口，回调的单测被迫实现对账用的方法。
// 生产实现是 *mysql.AccountRepo，DailyReconcile 用类型断言取这份能力。
type ReconcileRepo interface {
	// OrdersCreatedBetween 取 [from, to) 内创建、id 大于 afterID 的订单，按 id 升序。
	OrdersCreatedBetween(ctx context.Context, from, to time.Time, afterID int64, limit int) ([]mysql.PayOrder, error)
	// SaveReconcileDiff 落一条差异；返回是否为新发现（false = 已存在，被更新）。
	SaveReconcileDiff(ctx context.Context, d mysql.ReconcileDiff) (bool, error)
	// MarkOrdersChecked 回写查单时间，供 5 分钟节流使用。
	MarkOrdersChecked(ctx context.Context, ids []int64, now time.Time) error
}

// DailyReconcile 对某一天（本地时间）创建的订单逐笔向平台核对。
// 返回本次检查条数与新增差异数。
//
// 逐笔串行而不是并发：易支付按 IP/商户限频，并发只会把"偶发超时"放大成"整批失败"，
// 与 ReconcilePending 是同一个理由。查询失败的单只写审计、不算差异——
// 拿不到平台结论时记一条"差异"等于制造噪声，人工核对时会把它当成真问题。
//
// 未配置支付时返回 (0, 0, nil) 且不碰数据库：没开支付的部署每天都会调到这里。
func (s *PaymentService) DailyReconcile(ctx context.Context, day time.Time, limit int) (int, int, error) {
	if !s.cfg.Enabled() {
		return 0, 0, nil
	}
	repo, ok := s.repo.(ReconcileRepo)
	if !ok {
		return 0, 0, ErrReconcileUnsupported
	}
	return s.reconcileDay(ctx, repo, day, clampDayBatch(limit))
}

// clampDayBatch 兜住调用方传 0 或超大值。
func clampDayBatch(limit int) int {
	if limit <= 0 || limit > reconcileDayMaxBatch {
		return reconcileDayMaxBatch
	}
	return limit
}

// dayBounds 返回某个自然日的 [起, 止) —— 本地时区的左闭右开区间。
func dayBounds(day time.Time) (time.Time, time.Time) {
	y, m, d := day.Date()
	from := time.Date(y, m, d, 0, 0, 0, 0, day.Location())
	return from, from.AddDate(0, 0, 1)
}

// reconcileDay 翻页核完这一天，返回检查条数与新增差异数。
func (s *PaymentService) reconcileDay(
	ctx context.Context, repo ReconcileRepo, day time.Time, pageSize int,
) (int, int, error) {
	from, to := dayBounds(day)
	label := from.Format(dayLayout)
	checked, diffs := 0, 0
	var afterID int64
	ids := make([]int64, 0, pageSize)
	for checked < reconcileDayHardCap {
		list, err := repo.OrdersCreatedBetween(ctx, from, to, afterID, pageSize)
		if err != nil {
			return checked, diffs, fmt.Errorf("service: 读取 %s 的订单失败: %w", label, err)
		}
		if len(list) == 0 {
			break
		}
		for _, o := range list {
			afterID = o.ID
			ids = append(ids, o.ID)
			checked++
			diffs += s.recordDiff(ctx, repo, o, label)
		}
		if len(list) < pageSize {
			break
		}
	}
	// 回写查单时间：这些单刚被查过，5 分钟内的 pending 兜底批不该再打一次平台。
	// 失败不再往上抛：差异已经落库，账该不该平不取决于这一条更新时间戳的 UPDATE；
	// 下一轮重跑会重新核对，最坏结果只是多打几次平台接口。
	_ = repo.MarkOrdersChecked(ctx, ids, s.now())
	return checked, diffs, nil
}

// recordDiff 比对单笔订单，命中差异就落库；返回新增的差异行数。
//
// 重跑同一天时 SaveReconcileDiff 命中 uk_order_day_kind 变成 UPDATE，返回 false，
// 因此这里计入 0——"新增差异数"报的是新发现的问题，不是已经处理过的问题又数一遍。
func (s *PaymentService) recordDiff(
	ctx context.Context, repo ReconcileRepo, o mysql.PayOrder, day string,
) int {
	qr, err := s.queryOrder(ctx, o.OrderNo)
	if err != nil {
		// 单笔失败只记审计：一次接口超时不能把整天的对账推翻，也不该算成差异。
		s.logReconcile(ctx, o, false, "reconcile:query-failed")
		return 0
	}
	kind, note := classifyDiff(o.Status, o.AmountCents, qr)
	if kind == "" {
		return 0
	}
	created, err := repo.SaveReconcileDiff(ctx, mysql.ReconcileDiff{
		OrderNo: o.OrderNo, Kind: kind,
		LocalStatus: o.Status, PlatformStatus: platformStatus(qr),
		LocalAmountCents: o.AmountCents, PlatformAmountCents: qr.Cents,
		Day: day, Note: note,
	})
	if err != nil {
		// 写不进去同样只留审计：继续核后面的单，一条写库失败不该中断整天。
		s.logReconcile(ctx, o, true, "error:reconcile-diff")
		return 0
	}
	if created {
		return 1
	}
	return 0
}

// classifyDiff 决定一笔单该记哪种差异；kind 为空表示账已平。
//
// 顺序即优先级：先判"该收的钱有没有收到"，再判金额——一笔本地 pending、平台已付
// 且金额还不一致的订单，可处置的是 missing_paid，金额差写进 note，
// 避免同一笔单在差异表里占两行、被人当成两个问题各处理一遍。
func classifyDiff(localStatus string, localCents int64, qr QueryResult) (string, string) {
	switch {
	case localStatus == "refunded":
		// 平台侧不回报退款：本地已退款即终局，再比对只会每天刷一条噪声。
		return "", ""
	case !qr.Paid && localStatus == "paid":
		return mysql.DiffPlatformUnpaid, "本地已发权益但平台查不到支付记录：需人工追款或回滚权益"
	case qr.Paid && localStatus != "paid":
		return mysql.DiffMissingPaid, missingPaidNote(localStatus, localCents, qr.Cents)
	case qr.Paid && qr.Cents > 0 && qr.Cents != localCents:
		return mysql.DiffAmountMismatch, "平台金额与本地订单金额不一致：需人工核对改价或部分支付"
	}
	return "", ""
}

// missingPaidNote 生成"钱到了、权益没发"的说明；平台金额对不上时一并写上。
func missingPaidNote(localStatus string, localCents, platformCents int64) string {
	note := "平台已支付但本地状态为 " + localStatus + "：需人工补发权益或退款"
	if platformCents > 0 && platformCents != localCents {
		note += fmt.Sprintf("（平台 %d 分 / 本地 %d 分，金额也不一致）", platformCents, localCents)
	}
	return note
}

// platformStatus 把查单结论翻成差异表的 platform_status 取值。
func platformStatus(qr QueryResult) string {
	if qr.Paid {
		return platformPaid
	}
	return platformUnpaid
}
