// Command api 是 Starveil 后端的 HTTP 入口。
//
// 只做装配：读配置 → 建 logger → 连库 → 注册 handler → 起服务 → 优雅退出。
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/platform/config"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/schedule"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/handlers"
)

// shutdownGrace 是收到信号后留给在途请求的时间。
const shutdownGrace = 15 * time.Second

func main() {
	if err := run(); err != nil {
		// 启动期失败只写 stderr：此时 logger 可能还没建好。
		_, _ = os.Stderr.WriteString("startup failed: " + err.Error() + "\n")
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := applog.New(cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := openDB(ctx, cfg, logger)
	if err != nil {
		return err
	}
	if db != nil {
		defer func() { _ = db.Close() }()
	}

	srv, err := newServer(ctx, cfg, logger, db, newCollectQueue(ctx, cfg, logger, db))
	if err != nil {
		return err
	}
	logger.Info("http listening", slog.String("addr", cfg.Addr), slog.Bool("db", db != nil),
		slog.Bool("collect", cfg.RedisAddr != ""))
	return serve(ctx, srv, logger)
}

// newCollectQueue 建立采集队列，并在有数据库时启动消费 worker。
//
// Redis 不可用不应让整个服务起不来：采集是后台能力，降级成"采集页未配置"即可，
// 前台接口必须照常可用。
func newCollectQueue(ctx context.Context, cfg config.Config, logger *slog.Logger, db *mysql.DB) *collect.Queue {
	if cfg.RedisAddr == "" {
		return nil
	}
	queue, err := collect.NewQueue(cfg.RedisAddr, logger)
	if err != nil {
		logger.Warn("采集队列不可用，已跳过 worker", slog.String("err", err.Error()))
		return nil
	}
	if db != nil {
		worker := collect.NewWorker(queue, collect.NewFetcher(0, ""), mysql.NewCollectRepo(db), logger)
		go worker.Run(ctx)
	}
	return queue
}

// serve 起监听并等待退出信号，负责优雅关闭。
func serve(ctx context.Context, srv *http.Server, logger *slog.Logger) error {
	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutdown 开始")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("shutdown 完成")
	return nil
}

// openDB 在配了 DSN 时连库；dev 下允许不连（只跑健康检查与路由）。
func openDB(ctx context.Context, cfg config.Config, logger *slog.Logger) (*mysql.DB, error) {
	if cfg.DBDSN == "" {
		logger.Warn("未配置 DB_DSN：业务接口不会注册")
		return nil, nil
	}
	db, err := mysql.Open(ctx, cfg.DBDSN)
	if err != nil {
		return nil, err
	}
	return db, nil
}

// newServer 装配 handler 与超时；不在这里做任何 IO。
func newServer(ctx context.Context, cfg config.Config, logger *slog.Logger, db *mysql.DB,
	queue *collect.Queue) (*http.Server, error) {
	dispatcher := transport.NewDispatcher()
	var ready transport.Readiness
	var adminHandler http.Handler
	if db != nil {
		ready = db.Ping
		newClientHandlers(dispatcher, cfg, db)
	}
	if db != nil && cfg.AdminPassword != "" {
		h, err := newAdminHandler(ctx, cfg, logger, db, queue)
		if err != nil {
			return nil, err
		}
		adminHandler = h
	}

	var cmsDanmaku http.Handler
	if db != nil {
		cmsDanmaku = handlers.NewCmsDanmaku(mysql.NewAdminOpsRepo(db))
	}

	handler := transport.Chain(
		transport.NewRouter(logger, dispatcher, ready, adminHandler, cmsDanmaku),
		transport.RequestID,
		transport.AccessLog(logger),
		transport.Recover(logger),
		transport.SecurityHeaders,
		transport.BodyLimit(cfg.MaxBodyBytes),
		transport.Timeout(cfg.RequestTimeout),
	)

	return &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}, nil
}

// newAdminHandler 装配后台路由（与 newServer 分开，避免主装配函数超长）。
func newAdminHandler(ctx context.Context, cfg config.Config, logger *slog.Logger, db *mysql.DB,
	queue *collect.Queue) (http.Handler, error) {
	authStore := mysql.NewAdminAuthStore(db)
	auth := admin.NewAuth(authStore)
	// 引导：库里没有任何管理员时，用环境变量建第一个账号；
	// 已存在账号则不动，避免每次重启把口令改回环境变量里的值。
	if created, err := auth.Seed(ctx, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		return nil, err
	} else if created {
		logger.Warn("已用环境变量创建初始管理员，请尽快登录后台修改口令",
			slog.String("username", cfg.AdminUsername))
	}
	opsRepo := mysql.NewAdminOpsRepo(db)
	home := handlers.NewAdminHome(service.NewAdminHomeService(mysql.NewAdminHomeRepo(db)))
	vod := handlers.NewAdminVod(service.NewAdminVodService(mysql.NewVodRepo(db)))
	ops := handlers.NewAdminOps(service.NewAdminOpsService(opsRepo))
	manage := handlers.NewAdminManage(service.NewAdminManageService(opsRepo))
	catalog := handlers.NewAdminCatalog(service.NewAdminCatalogService(opsRepo))
	commerce := handlers.NewAdminCommerce(service.NewAdminCommerceService(opsRepo))
	// 调度器与后台共用同一个 Redis 队列；未配 Redis 时只跑不需要队列的任务（会话清理）
	runner := schedule.New(opsRepo, authStore, queue, logger)
	// 调度器与进程同寿命：用调用方传入的 ctx（服务退出时一起取消），
	// 而不是 Background，否则关闭服务后 goroutine 还在跑。
	go runner.Run(ctx)
	cronHandler := handlers.NewAdminCron(opsRepo, runner)
	adminUsers := handlers.NewAdminUsers(authStore)
	return handlers.NewAdminRouter(auth, logger, home, vod, ops, manage,
		handlers.NewAdminCollect(queue, opsRepo), catalog, commerce, cronHandler, adminUsers), nil
}

// newClientHandlers 装配客户端接口（与 newServer 分开，避免主装配函数超长）。
func newClientHandlers(d *transport.Dispatcher, cfg config.Config, db *mysql.DB) {
	vodRepo := mysql.NewVodRepo(db)
	handlers.NewVod(service.NewVodService(vodRepo)).Register(d)
	handlers.NewHome(service.NewHomeService(mysql.NewHomeRepo(db))).Register(d)

	accountHandler := handlers.NewAccount(service.NewAccountService(mysql.NewAccountRepo(db)))
	accountHandler.Register(d)
	handlers.NewClientContent(accountHandler, service.NewClientContentService(mysql.NewAdminOpsRepo(db))).Register(d)

	handlers.NewPayment(service.NewPaymentService(mysql.NewAccountRepo(db), service.PaymentConfig{
		PID: cfg.EpayPID, Key: cfg.EpayKey, API: cfg.EpayAPI,
		NotifyURL: cfg.EpayNotifyURL, ReturnURL: cfg.EpayReturnURL, SiteName: cfg.EpaySiteName,
	})).Register(d)
}
