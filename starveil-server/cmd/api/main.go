// Command api 是 Starveil 后端的 HTTP 入口。
//
// 只做装配：读配置 → 建 logger → 连库 → 校验 schema → 注册 handler → 起服务 → 优雅退出。
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/platform/config"
	"github.com/RemotePinee/starveil-server/internal/platform/dsn"
	"github.com/RemotePinee/starveil-server/internal/platform/geoip"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/platform/migrate"
	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/schedule"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/handlers"
	"github.com/RemotePinee/starveil-server/migrations"
)

const (
	// shutdownGrace 是收到信号后留给在途请求的时间。
	shutdownGrace = 15 * time.Second
	// workerGrace 是等采集 worker 与定时任务调度器收尾的时间上限。
	// 超时就不再等：宁可丢一个采集任务，也不让 systemctl restart 卡到 TimeoutStopSec。
	workerGrace = 10 * time.Second
)

// app 持有进程内共享的依赖与后台任务，并按顺序负责收尾。
type app struct {
	db    *mysql.DB
	probe *sql.DB // 只读的 schema 校验连接；没配 DSN 时为 nil
	queue *collect.Queue
	// geo 把注册/登录 IP 解析成省级地区；xdb 缺失时为 nil（写入点降级成空串）。
	geo *geoip.Resolver
	// workers 是采集 worker 与调度器的账：关停时要等它们退出，才允许关连接池。
	workers sync.WaitGroup
}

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

	a := &app{}
	a.geo = openGeoIP(cfg, logger)
	if a.db, err = openDB(ctx, cfg, logger); err != nil {
		return err
	}
	if a.probe, err = openSchemaProbe(cfg); err != nil {
		return err
	}
	defer a.close()
	if err := a.checkSchema(ctx); err != nil {
		return err
	}

	srv, err := newServer(ctx, cfg, logger, a)
	if err != nil {
		return err
	}
	logger.Info("http listening", slog.String("addr", cfg.Addr), slog.Bool("db", a.db != nil),
		slog.Bool("collect", cfg.RedisAddr != ""))

	serveErr := serve(ctx, srv, logger)
	stop() // 让采集 worker 与调度器退出；它们走完，deferred 的 close 才关连接池
	a.drain(logger)
	return serveErr
}

// checkSchema 在启动前对齐 schema：库落后于代码时，第一个请求才会在 SQL 上报错，
// 日志里只剩"服务异常"，看不出是没跑迁移。这里直接拒绝启动。
func (a *app) checkSchema(ctx context.Context) error {
	if a.probe == nil {
		return nil
	}
	if err := migrate.Check(ctx, a.probe, migrations.FS); err != nil {
		return fmt.Errorf("schema 未就绪: %w", err)
	}
	return nil
}

// close 释放连接池。放在 run 的 defer 里：提前 return 的路径也要释放。
func (a *app) close() {
	if a.probe != nil {
		_ = a.probe.Close()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
	if a.geo != nil {
		// 进程退出时顺手关文件句柄；关不掉也没有补救动作，忽略。
		_ = a.geo.Close()
	}
}

// drain 等后台任务退出；超时只记日志，不阻塞进程退出。
//
// 调用时机：serve 返回（已停止接流量、等在途请求结束）之后、关闭连接池之前。
// 顺序反过来，worker 会拿着已关闭的连接池写库。
func (a *app) drain(logger *slog.Logger) {
	done := make(chan struct{})
	go func() {
		a.workers.Wait()
		close(done)
	}()
	select {
	case <-done:
		logger.Info("后台任务已退出")
	case <-time.After(workerGrace):
		logger.Warn("后台任务未在超时内退出，继续关停", slog.Duration("timeout", workerGrace))
	}
}

// ready 是 /readyz 的实现：DB 可 ping 且 schema 版本与代码一致。
//
// Redis（采集队列）不参与判定：队列挂了只会让采集任务积压，客户端接口照常可用；
// 把它算成不健康，会让一次 Redis 抖动摘掉整站流量。
func (a *app) ready(ctx context.Context) error {
	if err := a.db.Ping(ctx); err != nil {
		return fmt.Errorf("mysql: %w", err)
	}
	if a.probe == nil {
		return nil
	}
	return migrate.Check(ctx, a.probe, migrations.FS)
}

// startQueue 建立采集队列，并在有数据库时启动消费 worker。
//
// Redis 不可用不应让整个服务起不来：采集是后台能力，降级成"采集页未配置"即可，
// 前台接口必须照常可用。
func (a *app) startQueue(ctx context.Context, cfg config.Config, logger *slog.Logger) {
	if cfg.RedisAddr == "" {
		return
	}
	queue, err := collect.NewQueue(cfg.RedisAddr, logger)
	if err != nil {
		logger.Warn("采集队列不可用，已跳过 worker", slog.String("err", err.Error()))
		return
	}
	a.queue = queue
	if a.db == nil {
		return
	}
	/*
	 * 并发数取自「设置 → 采集 → 并发数」（collect_concurrency）。
	 *
	 * 每个 worker 是一条独立的消费者协程，共用同一个 Redis 队列——加到 2 就是
	 * 两个采集任务并行跑。上限 8：再高只会把源站打挂，收益也不线性。
	 */
	fetcher := newCollectFetcher(ctx, a.db)
	/*
	 * 并发交给 workerPool 管：运营在设置里改完最多 10 秒生效，
	 * 不用重启服务。下调走优雅减员，不打断已经跑起来的任务。
	 */
	pool := &workerPool{
		queue: queue, fetcher: fetcher, repo: mysql.NewCollectRepo(a.db),
		db: a.db, log: logger, wg: &a.workers,
	}
	pool.interval.Store(int64(collectSettingInt(ctx, a.db, "collect_page_interval_ms", 0, 0, maxPageIntervalMs)) * int64(time.Millisecond))
	concurrency := collectSettingInt(ctx, a.db, "collect_concurrency", 1, 1, maxConcurrency)
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		pool.Run(ctx, concurrency)
	}()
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
	logger.Info("http 已停止接流量，等待后台任务收尾")
	return nil
}

// openDB 在配了 DSN 时连库；dev 下允许不连（只跑健康检查与路由）。
func openDB(ctx context.Context, cfg config.Config, logger *slog.Logger) (*mysql.DB, error) {
	if cfg.DBDSN == "" {
		logger.Warn("未配置 DB_DSN：业务接口不会注册")
		return nil, nil
	}
	// 解析、补默认值、打一次生效参数都在 Open 里：这里不重复实现一份，
	// 否则两边对 parseTime / loc 的判定迟早分叉。
	return mysql.Open(ctx, cfg.DBDSN, logger)
}

// openGeoIP 打开 ip2region 地区库。失败只 Warn、不阻断启动：
// 地区只服务后台分布统计，注册与登录必须照常可用（此时 region 写空串）。
func openGeoIP(cfg config.Config, logger *slog.Logger) *geoip.Resolver {
	if cfg.GeoIPDBPath == "" {
		logger.Warn("未配置 GEOIP_XDB：用户地区分布会一直是空的")
		return nil
	}
	resolver, err := geoip.Open(cfg.GeoIPDBPath)
	if err != nil {
		logger.Warn("地区库不可用，用户地区将记为未解析（可跑 scripts/fetch-geoip.sh 拉取）",
			slog.String("path", cfg.GeoIPDBPath), slog.String("err", err.Error()))
		return nil
	}
	return resolver
}

// openSchemaProbe 打开一条只读连接，专门用于校验迁移版本。
//
// 为什么不复用 a.db：internal/repo/mysql 的 DB 故意不导出底层 *sql.DB
// （业务层不该有执行任意 SQL 的入口），而迁移校验必须读 schema_migrations。
// 驱动由 internal/repo/mysql 导入时注册；这条连接只做校验，不需要写权限。
func openSchemaProbe(cfg config.Config) (*sql.DB, error) {
	if cfg.DBDSN == "" {
		return nil, nil
	}
	// 与 mysql.Open 走同一套规范化：校验读的也是同一批连接参数（parseTime / loc）。
	conn, err := dsn.Parse(cfg.DBDSN)
	if err != nil {
		return nil, err
	}
	probe, err := sql.Open("mysql", conn.DSN)
	if err != nil {
		return nil, fmt.Errorf("schema 探针: 打开连接失败: %w", err)
	}
	// 只用来跑一条 SELECT，一条连接足够，也不会和业务连接池抢配额。
	probe.SetMaxOpenConns(1)
	probe.SetMaxIdleConns(1)
	return probe, nil
}

// newServer 装配 handler 与超时；不在这里做任何 IO。
func newServer(ctx context.Context, cfg config.Config, logger *slog.Logger, a *app) (*http.Server, error) {
	mux, limiter, err := newMux(ctx, cfg, logger, a)
	if err != nil {
		return nil, err
	}
	trusted, err := resolveTrustedProxies(cfg, logger)
	if err != nil {
		return nil, err
	}
	handler := transport.Chain(
		mux,
		transport.RequestID,
		transport.RealIP(trusted),
		transport.AccessLog(logger),
		transport.Recover(logger),
		transport.SecurityHeaders,
		transport.BodyLimit(cfg.MaxBodyBytes, uploadPaths()...),
		transport.Timeout(cfg.RequestTimeout),
		// 频控门在最内层：先过限流、超时与体积，再判断能否放行到 handler
		transport.NewAuthGate(limiter).Middleware,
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

// newMux 装配路由与共享限流器（客户端接口、弹幕写接口与频控门用同一个）。
func newMux(ctx context.Context, cfg config.Config, logger *slog.Logger,
	a *app) (http.Handler, *ratelimit.Limiter, error) {
	dispatcher := transport.NewDispatcher()
	limiter := ratelimit.New(attemptStore(a.db), logger)
	var ready transport.Readiness
	var adminHandler http.Handler
	var accounts *handlers.Account
	var paySvc *service.PaymentService
	if a.db != nil {
		ready = a.ready
		// 支付服务只建一份：回调路由与调度器里的主动查单必须共用同一份配置，
		// 各建一份会在改 EPAY_* 重启后出现"回调用新配置、查单用旧配置"。
		paySvc = service.NewPaymentService(mysql.NewAccountRepo(a.db), service.PaymentConfig{
			PID: cfg.EpayPID, Key: cfg.EpayKey, API: cfg.EpayAPI,
			NotifyURL: cfg.EpayNotifyURL, ReturnURL: cfg.EpayReturnURL, SiteName: cfg.EpaySiteName,
		})
		accounts = newClientHandlers(dispatcher, a.db, limiter, a.geo, paySvc)
	}
	a.startQueue(ctx, cfg, logger)
	// 调度器无条件启动，ADMIN_PASSWORD 只决定下面这段后台路由挂不挂：删掉一个
	// 后台口令不该让关单、主动查单、补发、对账、cron 一起静默停摆（见 startScheduler）。
	runner := a.startScheduler(ctx, logger, paySvc)
	if a.db != nil && cfg.AdminPassword != "" {
		h, err := newAdminHandler(ctx, cfg, logger, a, paySvc, runner)
		if err != nil {
			return nil, nil, err
		}
		adminHandler = h
	}
	mux := transport.NewRouter(transport.Deps{
		Logger: logger, Dispatcher: dispatcher, Ready: ready,
		Admin: adminHandler, Owner: accountOwner(accounts),
	})
	return mux, limiter, nil
}

// newAdminHandler 装配后台路由（与 newServer 分开，避免主装配函数超长）。
//
// runner 由 startScheduler 创建并已启动，这里只把它交给 cron 面板的"立即执行"：
// 再 new 一个就是两个调度器实例，cron 任务会被跑两遍。
func newAdminHandler(ctx context.Context, cfg config.Config, logger *slog.Logger,
	a *app, paySvc *service.PaymentService, runner *schedule.Runner) (http.Handler, error) {
	authStore := mysql.NewAdminAuthStore(a.db)
	auth := admin.NewAuth(authStore)
	// 引导：库里没有任何管理员时，用环境变量建第一个账号；
	// 已存在账号则不动，避免每次重启把口令改回环境变量里的值。
	if created, err := auth.Seed(ctx, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		return nil, err
	} else if created {
		logger.Warn("已用环境变量创建初始管理员，请尽快登录后台修改口令",
			slog.String("username", cfg.AdminUsername))
	}
	opsRepo := mysql.NewAdminOpsRepo(a.db)
	router := handlers.NewAdminRouter(auth, logger, adminDeps(a, opsRepo, authStore, runner, auth, paySvc))
	router.SetUploadMaxBytes(cfg.UploadMaxBytes)
	return router, nil
}

// adminDeps 汇总后台各资源的处理器（与路由装配分开，避免主装配函数超长）。
func adminDeps(a *app, opsRepo *mysql.AdminOpsRepo, authStore *mysql.AdminAuthStore,
	runner *schedule.Runner, auth *admin.Auth, paySvc *service.PaymentService) handlers.AdminDeps {
	return handlers.AdminDeps{
		Home:   handlers.NewAdminHome(service.NewAdminHomeService(mysql.NewAdminHomeRepo(a.db))),
		Vod:    handlers.NewAdminVod(service.NewAdminVodService(mysql.NewVodRepo(a.db))),
		Ops:    handlers.NewAdminOps(service.NewAdminOpsService(opsRepo)),
		Manage: handlers.NewAdminManage(service.NewAdminManageService(opsRepo)),
		// 分类拉取与连通性测试要发真实 HTTP 请求，用与 worker 同配置的 Fetcher；
		// 启动期 new 一次，开销可忽略。
		Collect:    handlers.NewAdminCollect(a.queue, service.NewAdminCollectService(opsRepo), newCollectFetcher(context.Background(), a.db)),
		Catalog:    handlers.NewAdminCatalog(service.NewAdminCatalogService(opsRepo)),
		Commerce:   handlers.NewAdminCommerce(service.NewAdminCommerceService(opsRepo)),
		Cron:       handlers.NewAdminCron(service.NewAdminCronService(opsRepo), runner),
		AdminUsers: handlers.NewAdminUsers(service.NewAdminUsersService(authStore)),
		Refund:     handlers.NewAdminRefund(service.NewRefundService(mysql.NewAccountRepo(a.db), paySvc), auth),
		Reconcile:  handlers.NewAdminReconcile(paySvc, mysql.NewAccountRepo(a.db)),
	}
}

// newClientHandlers 装配客户端接口（与 newServer 分开，避免主装配函数超长）。
func newClientHandlers(d *transport.Dispatcher, db *mysql.DB,
	limiter *ratelimit.Limiter, geo *geoip.Resolver, paySvc *service.PaymentService) *handlers.Account {
	accountSvc := service.NewAccountService(mysql.NewAccountRepo(db), limiter, geo)
	accountSvc.SetPayReady(func() bool { return paySvc != nil && paySvc.Config().Enabled() })
	accountHandler := handlers.NewAccount(accountSvc)
	// 收银台参数从支付服务来，不再自己读一遍环境变量（改键名只需改 config 一处）。
	if paySvc != nil {
		accountHandler.SetPayConfig(paySvc.Config())
	}
	accountHandler.Register(d)
	// 详情页付费墙：accountHandler 解析登录态（未登录 = 0），accountSvc 批量判定；nil 即不判定。
	handlers.NewVod(accountHandler, service.NewVodService(mysql.NewVodRepo(db)), accountSvc).Register(d)
	handlers.NewClientContent(accountHandler, service.NewClientContentService(
		mysql.NewAdminOpsRepo(db), service.NewContentGuard(limiter))).Register(d)

	handlers.NewPayment(paySvc).Register(d)
	return accountHandler
}

// uploadPaths 是绕过全局 BodyLimit 的上传入口。
//
// http.MaxBytesReader 是嵌套语义：外层的 1 MiB 会先把上传截断，
// 这些 handler 内部各自设了更贴合业务的上限（后台 12MB、客户端 2MB）。
// 用函数返回而不是包级变量：这张表是常量语义，不该有可变的包级状态。
func uploadPaths() []string {
	return []string{
		"/admin/api/upload",
		"/icciu_api.php/v1.upload",
		"/icciu_api.php/v1.user/upload",
	}
}

// attemptStore 在没连库时返回 nil；限流器据此一律放行（dev 只跑健康检查）。
func attemptStore(db *mysql.DB) ratelimit.Store {
	if db == nil {
		return nil
	}
	return mysql.NewAttemptStore(db)
}

// accountOwner 把客户端 cookie 登录态交给静态资源归属校验（提现收款码）。
func accountOwner(accounts *handlers.Account) transport.OwnerFunc {
	if accounts == nil {
		return nil
	}
	return accounts.AccountIDFrom
}

// resolveTrustedProxies 解析可信代理白名单；生产未配置时提醒但不阻断启动。
func resolveTrustedProxies(cfg config.Config, logger *slog.Logger) ([]netip.Prefix, error) {
	trusted, err := transport.ParseTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}
	if len(trusted) == 0 && cfg.Env == config.EnvProd {
		logger.Warn("未配置 TRUSTED_PROXIES：反代部署下所有请求都会被记成代理 IP，" +
			"登录频控与审计会失真")
	}
	return trusted, nil
}
