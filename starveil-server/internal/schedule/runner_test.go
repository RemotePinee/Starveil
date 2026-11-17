package schedule

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// TestRanThisMinute 覆盖"同一分钟内只跑一次"的去重：它挡住的是 ticker 抖动，
// 也是唯一能挡住跨分钟重复执行的逻辑（last_run_at 解析失败时宁可再跑一次，
// 也不要因为一条脏数据让任务永久停摆）。
func TestRanThisMinute(t *testing.T) {
	now := time.Date(2026, 11, 16, 9, 30, 0, 0, time.Local)
	cases := []struct {
		lastRunAt string
		want      bool
	}{
		{"", false},                     // 从未跑过
		{"2026-11-16 09:30", true},      // 本分钟跑过
		{"2026-11-16 09:29", false},     // 上一分钟
		{"2026-11-16 09:31", false},     // 未来（时钟回拨）
		{"2026-11-16T09:30:00Z", false}, // 格式不合契约
	}
	for _, c := range cases {
		if got := ranThisMinute(c.lastRunAt, now); got != c.want {
			t.Fatalf("last_run_at=%q 期望 %v 实际 %v", c.lastRunAt, c.want, got)
		}
	}
}

// TestExecSkipsMissingDependencies 校验任务分发：依赖没接好时给一句说明，
// 不要把"未配置 Redis/后台未启用"升级成任务失败，否则日志里全是噪音告警。
func TestExecSkipsMissingDependencies(t *testing.T) {
	r := &Runner{} // queue / auth 都为 nil，模拟只配了部分依赖的部署
	ctx := context.Background()

	msg, err := r.exec(ctx, mysql.CronRow{Action: "collect"})
	if err != nil || !strings.Contains(msg, "未配置 Redis") {
		t.Fatalf("collect 缺 Redis 应跳过，实际 %q / %v", msg, err)
	}
	msg, err = r.exec(ctx, mysql.CronRow{Action: "cleanup"})
	if err != nil || !strings.Contains(msg, "后台未启用") {
		t.Fatalf("cleanup 缺后台应跳过，实际 %q / %v", msg, err)
	}
	msg, err = r.exec(ctx, mysql.CronRow{Action: "unknown"})
	if err != nil || msg != "" {
		t.Fatalf("未知 action 应静默返回空，实际 %q / %v", msg, err)
	}
}

// TestReconcilePendingSkipsWhenNotWired 未配置支付（未注入）时调度器必须静默跳过。
//
// nil 是合法状态：只跑采集/清理的部署不接支付，tick 里不能因此 panic，
// 也不该每轮刷一条"主动查单失败"。
func TestReconcilePendingSkipsWhenNotWired(t *testing.T) {
	r := &Runner{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	r.reconcilePending(context.Background()) // reconcile == nil：直接返回

	var gotLimit int
	r.SetReconcile(func(_ context.Context, limit int) (int, error) {
		gotLimit = limit
		return 0, nil
	})
	r.reconcilePending(context.Background())
	if gotLimit != reconcileOrderBatch {
		t.Fatalf("批量应为 %d，实际 %d", reconcileOrderBatch, gotLimit)
	}
}

// TestReconcilePendingSwallowsError 查单失败只记日志，不能把 tick 打断。
func TestReconcilePendingSwallowsError(t *testing.T) {
	r := &Runner{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	r.SetReconcile(func(context.Context, int) (int, error) { return 0, errors.New("平台超时") })
	r.reconcilePending(context.Background())
}

// TestDailyReconcileSkipsWhenNotWired 未配置支付时静默跳过，且 3 点之前不跑。
//
// nil 与"时间不到"都是每天都可能成立的状态，不能因此 panic 或刷告警。
func TestDailyReconcileSkipsWhenNotWired(t *testing.T) {
	r := &Runner{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	r.dailyReconcile(context.Background()) // reconcileDay == nil：直接返回

	called := false
	r.SetDailyReconcile(func(context.Context, time.Time, int, int64) (DayResult, error) {
		called = true
		return DayResult{}, nil
	})
	r.now = func() time.Time { return time.Date(2026, 11, 16, 2, 59, 0, 0, time.Local) }
	r.dailyReconcile(context.Background())
	if called {
		t.Fatal("03:00 之前不该跑日对账：昨天的最后一单可能还在收银台上")
	}
}

// TestDailyReconcileMarksDayOnlyWhenFinished 核完才写标记，且不会重复跑同一天。
//
// 标记的语义是"这一天的账真的核完了"，不是"尝试过"。写早了（比如被上限截断时）
// 就等于宣布剩下的单不用核了，而且跨天之后再没人会回来补。
func TestDailyReconcileMarksDayOnlyWhenFinished(t *testing.T) {
	r := &Runner{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	r.now = func() time.Time { return time.Date(2026, 11, 16, 9, 0, 0, 0, time.Local) }
	calls := 0
	r.SetDailyReconcile(func(context.Context, time.Time, int, int64) (DayResult, error) {
		calls++
		return DayResult{Checked: 5, Diffs: 1, Cursor: 5}, nil
	})
	r.dailyReconcile(context.Background())
	r.dailyReconcile(context.Background())
	if r.reconciledDay != "2026-11-15" {
		t.Fatalf("核完应写昨天的标记，实际 %q", r.reconciledDay)
	}
	if calls != 1 {
		t.Fatalf("同一天核完后不该重跑，实际跑了 %d 次", calls)
	}
}

// TestDailyReconcileKeepsGoingWhenTruncated 被单批上限截断时不写标记，下一次 tick 带断点续跑。
//
// P1-6 的回归测试：旧实现只判 err==nil 就写 reconciledDay，于是单日超过 2000 单时
// 第 2000 单之后的账永远不会被核，日志里也一句都没有。现在要求：
//   - 截断 → 不写标记 + 一条可搜的 Warn；
//   - 下一次 tick 从上一批的游标之后开始，而不是从当天第一条重来
//     （ORDER BY id 只保证顺序，不保留进度）。
func TestDailyReconcileKeepsGoingWhenTruncated(t *testing.T) {
	var logs strings.Builder
	r := &Runner{log: slog.New(slog.NewTextHandler(&logs, nil))}
	r.now = func() time.Time { return time.Date(2026, 11, 16, 9, 0, 0, 0, time.Local) }
	var gotAfter []int64
	r.SetDailyReconcile(func(_ context.Context, _ time.Time, _ int, afterID int64) (DayResult, error) {
		gotAfter = append(gotAfter, afterID)
		if len(gotAfter) == 1 {
			return DayResult{Checked: dailyReconcileBatch, Cursor: 4200, Remaining: true}, nil
		}
		return DayResult{Checked: 30, Cursor: 4230}, nil
	})
	r.dailyReconcile(context.Background())
	if r.reconciledDay != "" {
		t.Fatalf("被截断时不能写已核完标记，实际 %q", r.reconciledDay)
	}
	if !strings.Contains(logs.String(), "日对账达到单批上限") {
		t.Fatalf("截断必须留下可搜的告警，实际日志 %q", logs.String())
	}
	r.dailyReconcile(context.Background()) // 下一分钟的 tick：同一天继续
	if len(gotAfter) != 2 || gotAfter[1] != 4200 {
		t.Fatalf("第二轮应从上一批的游标之后继续，实际 afterID 序列 %v", gotAfter)
	}
	if r.reconciledDay != "2026-11-15" {
		t.Fatalf("核完之后应写标记，实际 %q", r.reconciledDay)
	}
}
