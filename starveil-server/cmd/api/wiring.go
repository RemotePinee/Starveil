// wiring.go 收拢 HTTP handler 的装配：客户端接口、后台路由，以及付费墙判定器的启动期断言。
//
// 从 main.go 拆出来的直接原因是 main.go 贴着 450 行硬上限；更实际的理由是
// "把 gate 传给 NewVod" 与 "检查 gate 是不是 nil" 必须写在同一个函数里——
// 分开写，改一处漏一处就会悄悄退回 fail-open，而这正是要防的那种回归。
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	assistantapp "github.com/RemotePinee/starveil-server/internal/assistant/app"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
	"github.com/RemotePinee/starveil-server/internal/assistant/llmconfig"
	"github.com/RemotePinee/starveil-server/internal/assistant/quota"
	"github.com/RemotePinee/starveil-server/internal/assistant/websearch"
	"github.com/RemotePinee/starveil-server/internal/platform/redisx"

	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/platform/config"
	"github.com/RemotePinee/starveil-server/internal/platform/geoip"
	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/platform/storage"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/schedule"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/handlers"
)

type clientWiring struct {
	accounts *handlers.Account
	webPlay  http.Handler
	webSEO   http.Handler
	vod      *service.VodService
	content  *service.ClientContentService
}

// newClientHandlers 装配客户端接口（与 newServer 分开，避免主装配函数超长）。
func newClientHandlers(ctx context.Context, logger *slog.Logger, d *transport.Dispatcher,
	db *mysql.DB, limiter *ratelimit.Limiter, geo *geoip.Resolver,
	paySvc *service.PaymentService, uploads storage.Store, adminBase, redisAddr string) clientWiring {
	accountSvc := service.NewAccountService(mysql.NewAccountRepo(db), limiter, geo)
	rds := wireEventRedis(logger, accountSvc, redisAddr)
	accountSvc.SetPayReady(func() bool { return paySvc != nil && paySvc.Config().Enabled() })
	accountHandler := handlers.NewAccount(accountSvc)
	accountHandler.SetUploadStore(uploads)
	llmResolver := wireAssistantHandler(logger, d, db, rds, accountHandler)
	// 收银台参数从支付服务来，不再自己读一遍环境变量（改键名只需改 config 一处）。
	if paySvc != nil {
		accountHandler.SetPayConfig(paySvc.Config())
	}
	accountHandler.Register(d)
	/*
	 * 首页/启动配置：v1.main/startup、banner、category、links、featured、hot、guess。
	 *
	 * 这里曾经漏了注册——`NewHome` 只在测试里出现过，线上所有 `v1.main/*` 都是
	 * 9001 接口不存在：客户端拿不到 startup（皮肤、底部 dock、首页模块顺序、广告位、
	 * 登录方式全是默认值），后台"首页装修"怎么改都不生效，而服务端日志里只有 404。
	 * 装配少一行不报错、接口照样 200 给别的东西，这类"漏挂一整个域"必须由测试兜住：
	 * handlers 包有 home_test.go 覆盖路由本身，main 侧靠这条注释提醒。
	 */
	homeSvc := service.NewHomeService(mysql.NewHomeRepo(db))
	trailerSvc := service.NewTrailerService(
		mysql.NewTrailerCutoutRepo(db), mysql.NewAdminHomeRepo(db), mysql.NewVodRepo(db))
	contentSvc := service.NewClientContentService(
		mysql.NewAdminOpsRepo(db), service.NewContentGuard(limiter))
	handlers.NewHome(homeSvc).WithTrailer(trailerSvc).WithVersions(contentSvc).Register(d)
	gate := playGate(accountSvc)
	vodSvc := service.NewVodService(mysql.NewVodRepo(db))
	vodHandler := handlers.NewVod(accountHandler, vodSvc, gate)
	vodHandler.SetPlayerInfo(homeSvc)
	vodHandler.SetFilterType(homeSvc)
	vodHandler.Register(d)
	assertPlayGate(ctx, logger, gate, accountSvc)
	if accountSvc != nil && accountSvc.TrialIsClientOnly(ctx) {
		logger.Warn("试看未接 CDN，只靠客户端到点停播（抓包可绕过）",
			"hint", "要服务端兜底请配置 cdn_enabled + cdn_sign_key", "setting", "trysee_minutes")
	}
	contentHandler := handlers.NewClientContent(accountHandler, contentSvc)
	contentHandler.SetEventOrigins(llmResolver.Origins)
	contentHandler.Register(d)

	handlers.NewPayment(paySvc).Register(d)
	seo := handlers.NewSEO(vodSvc, homeSvc, adminBase)
	return clientWiring{
		accounts: accountHandler,
		webPlay:  http.HandlerFunc(vodHandler.PlayPage),
		webSEO:   seo,
		vod:      vodSvc,
		content:  contentSvc,
	}
}

func wireEventRedis(logger *slog.Logger, accountSvc *service.AccountService, redisAddr string) *redisx.Client {
	if redisAddr == "" {
		return nil
	}
	rc, err := redisx.DialAuth(redisAddr, 3*time.Second, os.Getenv("REDIS_PASSWORD"))
	if err != nil {
		logger.Warn("埋点限频 Redis 不可用，事件直接丢弃（fail-closed）", "err", err.Error())
		return nil
	}
	accountSvc.SetEventGuard(quota.NewGuard(rc))
	return rc
}

func wireAssistantHandler(logger *slog.Logger, d *transport.Dispatcher, db *mysql.DB, rds *redisx.Client, accountHandler *handlers.Account) *llmconfig.Resolver {
	llmResolver := newLLMResolver(db)
	llmResolver.SetLogger(logger)
	handlers.NewAssistant(newAssistantService(rds, db, llmResolver), accountHandler).
		SetWishlist(mysql.NewAssistantRepo(db)).
		Register(d)
	return llmResolver
}

// startWarmup 在后台同步 vod_facet_tag 并预热分类/片库/榜单缓存，避免首个请求等待冷查询。
func startWarmup(ctx context.Context, logger *slog.Logger, a *app,
	vodSvc *service.VodService, contentSvc *service.ClientContentService) {
	if a.db == nil {
		return
	}
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		warmCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		if err := mysql.NewVodRepo(a.db).EnsureFacetTags(warmCtx); err != nil {
			logger.Warn("初始化筛选倒排索引失败（已退回 JSON 筛选）", slog.String("err", err.Error()))
		}
		if vodSvc != nil {
			vodSvc.Warm(warmCtx)
		}
		if contentSvc != nil {
			contentSvc.WarmRank(warmCtx)
		}
	}()
}

// playGate 决定注入给 NewVod 的判定器。
//
// 返回 nil 是给单测留的口子（handlers 的付费墙测试不需要真账号服务）；
// 生产装配下付费墙开着却拿到 nil，由 assertPlayGate 在启动期拦下。
// 用显式分支而不是直接传 accountSvc：把 nil 指针塞进接口是 Go 的经典坑，
// 那样 gate != nil 会成立，直到调用 PaywallOn 才 panic，错误现场离病根很远。
func playGate(svc *service.AccountService) handlers.PlayGate {
	if svc == nil {
		return nil
	}
	return svc
}

// assertPlayGate 在启动期断言"付费墙开着就一定有判定器"。
//
// 为什么不能只靠 applyPlayGate 里的 sync.Once 兜底：那条 Error 要等第一个详情
// 请求才写，上线初期没人盯日志、或详情页全走客户端快照时，这行可能永远不出现，
// 而接口一直 200 下发原始地址——付费墙等于没开。"漏了就是白送"的开关不该由
// 运行期日志兜底，这里直接拒绝启动。
//
// 用 os.Exit 而不是返回 error：main 的错误路径只会打一行 "startup failed: ..."，
// 看不出是哪把开关没落实；运维要的是这一行带名字的日志。此时服务还没开始监听，
// 也没有需要 defer 的清理工作。
//
// 开关从 accountSvc 读而不是从 gate 读：gate 正是被检查的对象，拿它自证等于
// 让被检查者当检查标准。读开关失败按"关"处理，与 PaywallOn 的口径一致。
func assertPlayGate(ctx context.Context, logger *slog.Logger, gate handlers.PlayGate,
	accountSvc *service.AccountService) {
	if gate != nil || accountSvc == nil || !accountSvc.PaywallOn(ctx) {
		return
	}
	logger.Error("付费墙已开启但判定器未注入，拒绝启动",
		"hint", "NewVod 的第三个参数必须是付费墙判定器（AccountService）",
		"setting", "paywall_enabled")
	os.Exit(1)
}

// newAdminHandler 装配后台路由（与 newServer 分开，避免主装配函数超长）。
//
// runner 由 startScheduler 创建并已启动，这里只把它交给 cron 面板的"立即执行"：
// 再 new 一个就是两个调度器实例，cron 任务会被跑两遍。
func newAdminHandler(ctx context.Context, cfg config.Config, logger *slog.Logger,
	a *app, paySvc *service.PaymentService, runner *schedule.Runner,
	uploads storage.Store, onContentChange func()) (http.Handler, error) {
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
	backdrop := startBackdropWorker(ctx, logger, a)
	deps, warmAdmin := adminDeps(a, opsRepo, authStore, runner, auth, paySvc, backdrop, onContentChange)
	router := handlers.NewAdminRouter(auth, logger, deps, cfg.AdminBase)
	router.SetUploadMaxBytes(cfg.UploadMaxBytes)
	router.SetUploadStore(uploads)
	startAdminWarmup(ctx, a, warmAdmin)
	return router, nil
}

func startAdminWarmup(ctx context.Context, a *app, warm func(context.Context)) {
	if a.db == nil || warm == nil {
		return
	}
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		warmCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		warm(warmCtx)
	}()
}

// adminDeps 汇总后台各资源的处理器（与路由装配分开，避免主装配函数超长）。
func adminDeps(a *app, opsRepo *mysql.AdminOpsRepo, authStore *mysql.AdminAuthStore,
	runner *schedule.Runner, auth *admin.Auth, paySvc *service.PaymentService,
	backdrop *service.BackdropService, onContentChange func()) (handlers.AdminDeps, func(context.Context)) {
	catalogSvc := service.NewAdminCatalogService(opsRepo)
	manageSvc := service.NewAdminManageService(opsRepo)
	collectSvc := service.NewAdminCollectService(opsRepo)
	adminVodSvc := service.NewAdminVodService(mysql.NewVodRepo(a.db))
	adminUsersSvc := service.NewAdminUsersService(authStore)
	adminUsersSvc.SetOnSessionRevoke(auth.InvalidateAdmin)
	onCatalogOrVodChange := func() {
		catalogSvc.InvalidateCategories()
		manageSvc.InvalidateContentCaches()
		adminVodSvc.Invalidate()
		collectSvc.InvalidateBindStats()
		if onContentChange != nil {
			onContentChange()
		}
	}
	catalogSvc.SetOnCategoryChange(onCatalogOrVodChange)
	manageSvc.SetOnVodChange(onCatalogOrVodChange)
	warm := func(warmCtx context.Context) {
		catalogSvc.Warm(warmCtx)
		manageSvc.Warm(warmCtx)
	}
	adminHome := handlers.NewAdminHome(service.NewAdminHomeService(mysql.NewAdminHomeRepo(a.db)))
	adminLLM := newLLMResolver(a.db)
	adminAssistant := newAssistantService(nil, a.db, adminLLM)
	adminAssistant.SetOpsData(&assistantapp.MySQLOpsData{
		Settings: mysql.NewAdminHomeRepo(a.db),
		Vod:      mysql.NewVodRepo(a.db),
		Ops:      mysql.NewAdminOpsRepo(a.db),
		Assist:   mysql.NewAssistantRepo(a.db),
	})
	adminHome.SetAssistant(adminAssistant)
	adminHome.SetAssistantLLM(adminLLM)
	adminHome.SetAssistantWebSearch(newWebSearchResolver(a.db, adminLLM.Secret()))
	adminHome.SetWishlistStore(mysql.NewAssistantRepo(a.db))
	adminHome.SetAudit(auth.Audit)
	return handlers.AdminDeps{
		Home:   adminHome,
		Vod:    handlers.NewAdminVod(adminVodSvc),
		Ops:    handlers.NewAdminOps(service.NewAdminOpsService(opsRepo)),
		Manage: handlers.NewAdminManage(manageSvc),
		// 分类拉取与连通性测试要发真实 HTTP 请求，用与 worker 同配置的 Fetcher；
		// 启动期 new 一次，开销可忽略。
		Collect:    handlers.NewAdminCollect(a.queue, collectSvc, newCollectFetcher(context.Background(), a.db)),
		Catalog:    handlers.NewAdminCatalog(catalogSvc),
		Commerce:   handlers.NewAdminCommerce(service.NewAdminCommerceService(opsRepo), paySvc),
		Cron:       handlers.NewAdminCron(service.NewAdminCronService(opsRepo), runner),
		AdminUsers: handlers.NewAdminUsers(adminUsersSvc),
		Refund:     handlers.NewAdminRefund(service.NewRefundService(mysql.NewAccountRepo(a.db), paySvc), auth),
		Reconcile:  handlers.NewAdminReconcile(paySvc, mysql.NewAccountRepo(a.db)),
		Backdrop:   handlers.NewAdminBackdrop(backdrop),
		Trailer: handlers.NewAdminTrailer(service.NewTrailerService(
			mysql.NewTrailerCutoutRepo(a.db), mysql.NewAdminHomeRepo(a.db), mysql.NewVodRepo(a.db))),
		Tasks: handlers.NewAdminTask(service.NewAdminTaskService(opsRepo)),
	}, warm
}

// startBackdropWorker 装配横版海报补图，并在 ctx 生命周期内起常驻 worker。
//
// 放在后台装配里而不是 newServer：没有管理口令就没有后台入口，没人能开始或停止补图，
// 起一个永远 idle 的协程只会让人以为它在跑。生产必然设了 ADMIN_PASSWORD。
//
// worker 常驻、运行标志在库（backdrop_running）：Restore 读到 1 就接着跑，
// 所以这次装配发生在什么时候都不影响断点续跑。
func startBackdropWorker(ctx context.Context, logger *slog.Logger, a *app) *service.BackdropService {
	svc := service.NewBackdropService(mysql.NewBackdropRepo(a.db), mysql.NewAdminHomeRepo(a.db), logger)
	svc.Restore(ctx)
	// 与采集 worker、调度器同一本账：drain 要等它退出才允许关连接池。
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		svc.Run(ctx)
	}()
	return svc
}

// newAssistantService 装配 C 端助手；Redis 缺失时配额 fail-closed、会话不可用，均走降级。
func newAssistantService(rds *redisx.Client, db *mysql.DB, resolver *llmconfig.Resolver) *assistantapp.Service {
	var q assistantapp.Quota
	var sessions assistantapp.SessionStore
	if rds != nil {
		q = quota.NewGuard(rds)
		sessions = assistantapp.RedisSessions{Client: rds}
	}
	model := assistantapp.Model{Provider: "openai"}
	if resolver != nil {
		// 每次调用按 30s 缓存解析设置组/env，保存后无需重启。
		model.Client = dynamicLLM{resolver: resolver}
	} else if env, ok := llm.FromEnv(); ok {
		model.Client = llm.NewOpenAI(env)
		model.Model = env.Model
	}
	settingsRepo := mysql.NewAdminHomeRepo(db)
	svc := assistantapp.New(model, q,
		assistantapp.MySQLSettings{Repo: settingsRepo},
		assistantapp.MySQLSearch{Vod: mysql.NewVodRepo(db), Settings: settingsRepo},
		assistantapp.MySQLUsage{Repo: mysql.NewAssistantRepo(db)},
		sessions)
	if resolver != nil {
		svc.SetWebSearch(newWebSearchResolver(db, resolver.Secret()))
	}
	return svc
}

func newWebSearchResolver(db *mysql.DB, secret *llmconfig.Secret) *websearch.Resolver {
	settings := func(ctx context.Context) (map[string]string, error) {
		pairs, err := mysql.NewAdminHomeRepo(db).ListSettings(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[string]string, len(pairs))
		for _, p := range pairs {
			out[p.Key] = p.Value
		}
		return out, nil
	}
	var hosts []string
	for _, h := range strings.Split(os.Getenv("ASSISTANT_WEB_SEARCH_ALLOWED_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	return websearch.NewResolver(settings, secret, hosts, nil)
}

// dynamicLLM 把配置解析推迟到每次请求，后台改设置 30s 内生效。
type dynamicLLM struct{ resolver *llmconfig.Resolver }

func (d dynamicLLM) Chat(ctx context.Context, req llm.ChatRequest) (llm.Result, error) {
	client, _, err := d.resolver.Client(ctx)
	if err != nil {
		return llm.Result{}, err
	}
	return client.Chat(ctx, req)
}

// ChatStream 让后台助手走真正的流式。
//
// 没有这一步时 dynamicLLM 只满足 Client 接口，handler 的类型断言拿不到 Streamer，
// 后台助手会静默退回一次性调用——看起来"能用"，但永远没有逐字输出。
// 解析器给回来的客户端本身不支持流式时，退回一次完整调用并把整段当一帧吐出去。
func (d dynamicLLM) ChatStream(ctx context.Context, req llm.ChatRequest, onDelta func(string)) (llm.Result, error) {
	client, _, err := d.resolver.Client(ctx)
	if err != nil {
		return llm.Result{}, err
	}
	if streamer, ok := client.(llm.Streamer); ok {
		return streamer.ChatStream(ctx, req, onDelta)
	}
	res, err := client.Chat(ctx, req)
	if err == nil && onDelta != nil && res.Text != "" {
		onDelta(res.Text)
	}
	return res, err
}

// newLLMResolver 读 setting 表 + env 回退；主密钥缺失时设置组不可用（只走 env）。
func newLLMResolver(db *mysql.DB) *llmconfig.Resolver {
	settings := func(ctx context.Context) (map[string]string, error) {
		pairs, err := mysql.NewAdminHomeRepo(db).ListSettings(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[string]string, len(pairs))
		for _, p := range pairs {
			out[p.Key] = p.Value
		}
		return out, nil
	}
	env := llmconfig.Env{}
	if e, ok := llm.FromEnv(); ok {
		env = llmconfig.Env{BaseURL: e.BaseURL, Model: e.Model, APIKey: e.APIKey}
	}
	secret, err := llmconfig.SecretFromEnv()
	if err != nil {
		secret = nil
	}
	var hosts []string
	for _, h := range strings.Split(os.Getenv("ASSISTANT_LLM_ALLOWED_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	return llmconfig.NewResolver(settings, secret, env, os.Getenv("ASSISTANT_EVENT_ORIGINS"), hosts, nil)
}
