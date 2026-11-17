package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/schedule"
	"github.com/RemotePinee/starveil-server/internal/service"
)

// startScheduler 创建并启动定时任务调度器（关单 / 查单 / 补发 / 对账 / cron）。
//
// 为什么单独一个函数、且只看 a.db：旧实现把 runner 建在 newAdminHandler 里，
// 而那个函数只在 ADMIN_PASSWORD 非空时才被调用。运维把已经 seed 过的
// ADMIN_PASSWORD 从环境变量删掉是正常操作（账号口令都在库里了），后果却是整个
// 调度器不启动——超时单不关、回调丢失不主动查单、paid 未发放不补发、日对账与
// cron 全部静默停摆，日志里一句话都没有：钱照收，权益补发与对账全停。
// 后台口令只该决定"后台路由是否挂载"，不该决定"后台任务是否运行"。
func (a *app) startScheduler(ctx context.Context, logger *slog.Logger,
	paySvc *service.PaymentService) *schedule.Runner {
	if a.db == nil {
		// 无库部署（例如只做静态转发）：每个任务都要读写业务表，没有可跑的东西。
		logger.Warn("无数据库，调度器未启动")
		return nil
	}
	// opsRepo / authStore 都是 *sql.DB 上的无状态包装，与后台各 new 一份不算两个
	// 调度器；真正的单例是 runner——它由这里创建，后台的"立即执行"按钮复用的就是它。
	runner := schedule.New(mysql.NewAdminOpsRepo(a.db), mysql.NewAdminAuthStore(a.db),
		a.queue, logger)
	// paySvc 与 a.db 在 newMux 里一起创建，连库成功时必然非 nil。
	// 回调丢失兜底：每轮主动向平台查一批 pending 单；ReconcilePending 自己还会按
	// 配置的 Enabled() 返回 0，未开支付时不会刷失败日志。
	runner.SetReconcile(paySvc.ReconcilePending)
	// 日对账：每天 03:00 之后跑一遍昨天，差异落 reconcile_diff 表等人工处理。
	// 适配层只做类型转换（schedule 不依赖 service）：单日超过单批上限时，
	// 调度器会带着上一批的断点再调一次，这里把 afterID 原样透传下去。
	runner.SetDailyReconcile(func(
		ctx context.Context, day time.Time, limit int, afterID int64,
	) (schedule.DayResult, error) {
		res, err := paySvc.DailyReconcile(ctx, day, limit, afterID)
		return schedule.DayResult{
			Checked: res.Checked, Diffs: res.Diffs, Cursor: res.AfterID, Remaining: res.Remaining,
		}, err
	})
	// 与进程同寿命：用调用方传入的 ctx（服务退出时一起取消），并登记到 WaitGroup，
	// 关停时等它退出后才关连接池。
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		runner.Run(ctx)
	}()
	s := schedule.Defaults()
	logger.Info("调度器已启动（关单 / 查单 / 补发 / 对账 / cron）",
		slog.Duration("order_ttl", s.OrderTTL), slog.Int("close_batch", s.CloseOrderBatch),
		slog.Int("reconcile_batch", s.ReconcileBatch),
		slog.Int("daily_reconcile_batch", s.DailyReconcileBatch))
	return runner
}
