package mysql

import (
	"strings"
	"testing"
)

// 后台"关单特批补发"的 SQL 形状。
//
// 这条路径是把 closed/failed 推到 paid 再发权益，出错的方式全是"静默多发/漏记"：
// 条件放宽会把已退款单再发一次、漏写 trade_no 会让平台交易号对不上账、
// 漏了 COALESCE 会把首次回调时间覆盖成人工点击的那一刻。都不会让编译报错。

// TestForceSettleSQLShape 锁住"只从 closed/failed 出发"。
//
// 允许 pending 会与正在跑的回调抢同一张单，两边各发一次权益；
// 允许 refunded 等于给已经退过钱的用户再发会员。
func TestForceSettleSQLShape(t *testing.T) {
	checks := []struct{ name, sqlText, want string }{
		{"只从终态出发", forceSettleSQL, "status IN ('closed','failed')"},
		{"写确认收款时间", forceSettleSQL, "paid_at=?"},
		{"记平台交易号", forceSettleSQL, "trade_no=?"},
		{"不覆盖首次回调时间", forceSettleSQL, "COALESCE(notified_at, ?)"},
		{"锁住订单再判断", forceSettleOrderSQL, "FOR UPDATE"},
	}
	for _, c := range checks {
		if !strings.Contains(c.sqlText, c.want) {
			t.Fatalf("%s：缺少 %q\n%s", c.name, c.want, c.sqlText)
		}
	}
}

// TestForceSettleResultIsDistinct 锁住审计里能认出"人工放行"。
//
// 与回调（accept:... / reject:...）、后台手工标记（admin:manual）、退款（refund:*）
// 共用 payment_log：result 一旦重合，巡检会把"补发的迟到到账"当成正常回调，
// 而它恰恰是最需要人复核的一类。
func TestForceSettleResultIsDistinct(t *testing.T) {
	if forceSettleResult != "admin:force-settle" {
		t.Fatalf("补发审计的 result 必须固定为 admin:force-settle，实际 %q", forceSettleResult)
	}
	for _, other := range []string{"admin:manual", "accept:settled", "refund:success"} {
		if forceSettleResult == other {
			t.Fatalf("补发审计不能与 %q 重合", other)
		}
	}
}
