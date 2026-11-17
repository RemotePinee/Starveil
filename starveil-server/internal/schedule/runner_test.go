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
