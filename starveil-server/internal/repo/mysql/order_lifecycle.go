package mysql

import (
	"context"
	"fmt"
	"time"
)

// 订单生命周期：超时关单。

// closeExpiredOrdersSQL 把超时未支付的单一次性推到 closed。
//
// 条件只有 status='pending' + created_at 早于阈值两条：
//   - 只动 pending：paid 的单可能正在结算，或已 paid 等待补发权益（granted_at IS NULL）；
//     把它关掉等于让一笔已收的钱进不了结算路径。
//   - 只动 created_at 早于阈值：created_at 是下单时刻、不随状态变化，
//     用它而不是 paid_at/notified_at，才挡得住"回调永远不来"的单。
//
// LIMIT 由调用方给（调度器单轮最多关一批），避免一次 UPDATE 长时间持锁。
const closeExpiredOrdersSQL = "UPDATE `order` SET status='closed'" +
	" WHERE status='pending' AND created_at < ? LIMIT ?"

// CloseExpiredOrders 关闭创建时间早于 before 的待支付订单，返回本次关单数。
//
// 为什么必须关单：pending 单会一直出现在订单页，用户重复点支付，而收银台链接
// 本身有有效期（易支付侧通常 24 小时），过了就付不了；同时套餐价格可能已经变了，
// 让一张按老价建的单继续挂着，等于给"改价前下单、改价后支付"留后门。
// 关单后订单不能再被回调结算：settleSkip 对 closed 直接按终态处理（见 payment.go）。
func (r *AccountRepo) CloseExpiredOrders(ctx context.Context, before time.Time, limit int) (int64, error) {
	res, err := r.db.db.ExecContext(ctx, closeExpiredOrdersSQL, before, clampCloseLimit(limit))
	if err != nil {
		return 0, fmt.Errorf("mysql: 关闭超时订单失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取关单数量失败: %w", err)
	}
	return n, nil
}

// clampCloseLimit 限制单轮关单批量：一次 UPDATE 持锁时间随行数线性增长，
// 与补发批次（clampSettleLimit）保持同一个量级，慢查询时也不会堵住下单。
func clampCloseLimit(limit int) int {
	if limit <= 0 || limit > 500 {
		return 200
	}
	return limit
}
