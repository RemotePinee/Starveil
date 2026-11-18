package mysql

import (
	"strings"
	"testing"
	"time"
)

// 日对账与查单节流里"改一个字符就静默错账"的语句形状。
//
// 与 payment_test.go 一样不接数据库：这里验的是 SQL 与常量，它们出错的症状
// （同一差异每天复制一份、节流失效把配额打爆、对账日被时区挪一天）
// 都不会让编译或联调报错，只会在几周后从账单上才看得出来。

// TestPendingReconcileSQLThrottled 锁住 5 分钟节流条件。
//
// 少了这个条件就退回旧行为：每轮 tick 把同一批 pending 单重查一遍，
// 平台按 IP/商户限频，配额被正常订单吃掉之后，真正回调丢失的单反而查不动。
func TestPendingReconcileSQLThrottled(t *testing.T) {
	checks := []struct{ name, want string }{
		{"节流：刚查过的不再入选", "last_checked_at IS NULL OR last_checked_at < ?"},
		{"只看待支付", "status = 'pending'"},
		{"下界：太老不查", "created_at >= ?"},
		{"上界：太新不查", "created_at < ?"},
		{"单批限量", "LIMIT ?"},
	}
	for _, c := range checks {
		if !strings.Contains(pendingReconcileSQL, c.want) {
			t.Fatalf("%s：SQL 缺少 %q\n%s", c.name, c.want, pendingReconcileSQL)
		}
	}
}

// TestReconcileThrottleFitsCloseWindow 节流间隔要落在"够用且不打爆"的窗口里。
//
// 30 分钟关单窗口内至少要能查 6 次（5 分钟间隔）：间隔接近窗口长度时，
// 一次平台侧抖动就会让这张单再也没有确认机会——关单后 settleSkip 按终态拒绝。
func TestReconcileThrottleFitsCloseWindow(t *testing.T) {
	if reconcileThrottle != 5*time.Minute {
		t.Fatalf("节流间隔应为 5 分钟，实际 %v", reconcileThrottle)
	}
	if got := 30 * time.Minute / reconcileThrottle; got < 6 {
		t.Fatalf("30 分钟关单窗口内至少要查 6 次，实际 %d 次", got)
	}
}

// TestSaveReconcileDiffIsIdempotent 差异写入必须靠唯一键幂等。
//
// 对账会被重跑（运维手动触发、进程重启、跨天补跑），没有 ON DUPLICATE KEY
// 就是同一条差异每天复制一份，"这条问题处理到哪了"再也说不清。
// day 是唯一键的一部分，绝不能出现在 UPDATE 列表里——改它等于绕过幂等。
func TestSaveReconcileDiffIsIdempotent(t *testing.T) {
	for _, want := range []string{"INSERT INTO reconcile_diff", "ON DUPLICATE KEY UPDATE", "note = VALUES(note)"} {
		if !strings.Contains(saveReconcileDiffSQL, want) {
			t.Fatalf("写入语句缺少 %q\n%s", want, saveReconcileDiffSQL)
		}
	}
	if strings.Contains(saveReconcileDiffSQL, "`day` = VALUES") {
		t.Fatalf("day 属于唯一键，不允许更新:\n%s", saveReconcileDiffSQL)
	}
	if strings.Contains(saveReconcileDiffSQL, "created_at") {
		t.Fatalf("created_at 记录首次发现时间，重跑不应改写:\n%s", saveReconcileDiffSQL)
	}
}

// TestOrdersCreatedBetweenCoversEveryStatus 对账要核一整天，且不按状态过滤。
//
// 只看 pending 会把"本地已发权益、平台说没付"永久遮住：这一类恰恰没有回调
// 会再来提示，是日对账存在的首要理由。
func TestOrdersCreatedBetweenCoversEveryStatus(t *testing.T) {
	checks := []struct{ name, want string }{
		{"当天起点（含）", "created_at >= ?"},
		{"次日零点（不含）", "created_at < ?"},
		{"按 id 翻页", "id > ?"},
		{"稳定顺序", "ORDER BY id"},
	}
	for _, c := range checks {
		if !strings.Contains(ordersCreatedBetweenSQL, c.want) {
			t.Fatalf("%s：SQL 缺少 %q\n%s", c.name, c.want, ordersCreatedBetweenSQL)
		}
	}
	if strings.Contains(ordersCreatedBetweenSQL, "status =") {
		t.Fatalf("日对账不允许按状态过滤（已付/已关同样要核）:\n%s", ordersCreatedBetweenSQL)
	}
}

// TestReconcileDiffDayWrittenAsDate 对账日不能交给驱动做时区换算。
//
// DATE 列没有时间部分，按 time.Time 读写会在 UTC 与本地的零点之间把日期挪一天；
// 写侧用 "2006-01-02" 字符串、读侧用 DATE_FORMAT 是唯一稳的做法。
func TestReconcileDiffDayWrittenAsDate(t *testing.T) {
	if !strings.Contains(reconcileDiffCols, "DATE_FORMAT(`day`,'%Y-%m-%d')") {
		t.Fatalf("列表必须把 day 读成字符串:\n%s", reconcileDiffCols)
	}
	if !strings.Contains(saveReconcileDiffSQL, "`day`") {
		t.Fatalf("写入语句必须显式写 day 列:\n%s", saveReconcileDiffSQL)
	}
}

// TestValidDiffKind 挡住把未知 kind 拼进 WHERE 的路径。
func TestValidDiffKind(t *testing.T) {
	for _, k := range []string{DiffMissingPaid, DiffAmountMismatch, DiffPlatformUnpaid, DiffMissingLocal} {
		if !ValidDiffKind(k) {
			t.Fatalf("%q 应是合法差异类型", k)
		}
	}
	for _, k := range []string{"", "missing_paid; DROP TABLE `order`", "unknown"} {
		if ValidDiffKind(k) {
			t.Fatalf("%q 不能通过白名单", k)
		}
	}
}

// TestDiffWhereIgnoresUnknownFilters 未知过滤值不拼进 SQL。
func TestDiffWhereIgnoresUnknownFilters(t *testing.T) {
	cond, args := diffWhere("", "")
	if cond != "1=1" || len(args) != 0 {
		t.Fatalf("空条件应为 1=1 且无参数，实际 %q %v", cond, args)
	}
	cond, args = diffWhere("2026-11-16", "x'; DROP TABLE `order`; --")
	if len(args) != 1 || args[0] != "2026-11-16" {
		t.Fatalf("只应带 day 参数，实际 %v", args)
	}
	if !strings.Contains(cond, "`day` = ?") || strings.Contains(cond, "kind = ?") {
		t.Fatalf("未知 kind 不能进入条件，实际 %q", cond)
	}
}

// TestClampDiffPage 兜住后台翻页参数。
func TestClampDiffPage(t *testing.T) {
	cases := []struct{ page, limit, wantPage, wantLimit int }{
		{0, 0, 1, 20},
		{-3, -1, 1, 20},
		{2, 50, 2, 50},
		{1, 500, 1, 20},
	}
	for _, c := range cases {
		page, limit := clampDiffPage(c.page, c.limit)
		if page != c.wantPage || limit != c.wantLimit {
			t.Fatalf("clampDiffPage(%d,%d) = (%d,%d)，期望 (%d,%d)",
				c.page, c.limit, page, limit, c.wantPage, c.wantLimit)
		}
	}
}

// TestClampDayLimit 防止调用方把单页放大到拖垮一次手动触发。
func TestClampDayLimit(t *testing.T) {
	cases := []struct{ in, want int }{{0, 200}, {1, 1}, {200, 200}, {500, 500}, {501, 200}, {-1, 200}}
	for _, c := range cases {
		if got := clampDayLimit(c.in); got != c.want {
			t.Fatalf("clampDayLimit(%d) = %d，期望 %d", c.in, got, c.want)
		}
	}
}

// TestReconcileRunSQLShape 断点表的读写语句形状（迁移 0058）。
//
// 这几处错一个都不会编译报错：
//   - 写入漏了 ON DUPLICATE KEY → 同一天跑第二次时主键冲突，日对账从"续跑"
//     变成"每分钟都写回失败"，而日志只会说写回失败；
//   - 写入漏了某个列 → 断点或 done 永远不更新，重启后从旧位置重打平台接口；
//   - 读取漏了 `cursor` 或 done → 游标恒为 0，等于没落库。
func TestReconcileRunSQLShape(t *testing.T) {
	for _, want := range []string{"reconcile_run", "`cursor`", "done", "VALUES (?,?,?)"} {
		if !strings.Contains(saveReconcileRunSQL, want) {
			t.Fatalf("写入语句缺少 %q\n%s", want, saveReconcileRunSQL)
		}
	}
	// day 是主键：命中已有行只能更新 cursor/done，绝不能把 day 也 UPDATE 掉。
	if !strings.Contains(saveReconcileRunSQL, "ON DUPLICATE KEY UPDATE") {
		t.Fatalf("写入必须是 upsert（一天一行）:\n%s", saveReconcileRunSQL)
	}
	if strings.Contains(saveReconcileRunSQL, "`day` = VALUES") {
		t.Fatalf("day 是主键，不允许更新:\n%s", saveReconcileRunSQL)
	}
	if !strings.Contains(loadReconcileRunSQL, "FROM reconcile_run WHERE `day` = ?") {
		t.Fatalf("读取必须按归属日取一行:\n%s", loadReconcileRunSQL)
	}
}
