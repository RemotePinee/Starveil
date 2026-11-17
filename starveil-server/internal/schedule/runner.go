// Package schedule 按 cron_task 表里的配置驱动定时任务。
//
// 设计取舍：调度器跑在 API 进程里，**只支持单实例部署**。没有 leader election，
// 同时起两个 API 实例时同一条任务会被两边各执行一遍：ranThisMinute 只能挡住
// 同一进程内的 ticker 抖动，挡不住跨进程并发。
// 要横向扩容，先把"领任务"改成基于库的独占（cron_task 加行锁，或
// SELECT ... FOR UPDATE SKIP LOCKED 抢一条再执行），否则定时采集会重复入库。
// 每分钟扫一次启用的任务；同一条任务在同一分钟内只执行一次。
package schedule

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/platform/cron"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// Runner 执行定时任务。
type Runner struct {
	repo  *mysql.AdminOpsRepo
	auth  *mysql.AdminAuthStore
	queue *collect.Queue
	log   *slog.Logger
	now   func() time.Time
	// reconcile 主动查单（回调丢失兜底），参数是单轮批量。
	// nil 表示未配置支付：调度器照常跑，只是跳过这一步。
	// 用函数注入而不是 import service：schedule 只依赖 repo/platform，
	// 引 service 会把"调度器"与"支付业务"绑死，单测也得拖起整套支付依赖。
	reconcile func(ctx context.Context, limit int) (int, error)
	// reconcileDay 日对账：每天核一遍前一天创建的**全部**订单（含已支付/已关单），
	// 参数是归属日、单批上限与该批的起点订单 id（断点续跑）。
	// nil 表示未配置支付：与 reconcile 一样跳过。
	reconcileDay func(ctx context.Context, day time.Time, limit int, afterID int64) (DayResult, error)
	// reconciledDay 是本进程**已核完**的那一天（yyyy-mm-dd）。
	// 跨天时"昨天"变了，比较自然失效，不需要显式清空。
	reconciledDay string
	// dayRun 是"当前这一天的对账跑到哪了"：单批被上限截断后，下一次 tick 从这里继续。
	dayRun dayRunState
}

// DayResult 是一轮日对账的结果。
//
// 定义在 schedule 而不是复用 service.DailyReconcileResult：schedule 不 import service
// （理由见 reconcile 字段的注释），两边只对齐这几个字段。
type DayResult struct {
	// Checked 是本轮核对条数。
	Checked int
	// Diffs 是本轮新增差异条数。
	Diffs int
	// Cursor 是本轮核到的最后一条订单 id，下一轮从它之后接着取。
	Cursor int64
	// Remaining 为 true 表示本批被单批上限截断，这一天还有单没核。
	Remaining bool
}

// dayRunState 记录正在对账的那一天与断点。
//
// 为什么必须有显式断点：reconcileDay 每次都从"当天第一条"开始翻页，
// ORDER BY id 只保证顺序、不保留进度。只靠 Remaining 在同一整天里反复重跑，
// 结果永远是"再核一遍前 2000 单"，第 2000 单之后照样排不到队——那正是要修的东西。
//
// 断点只在进程内：重启后游标归零，会从当天第一条重核一次（幂等，只是多打几次
// 平台接口），之后的 tick 再按新游标往下走。为这点损失引入状态表不值——
// schedule 包已经声明只支持单实例，重启本来就会丢掉整个进程的调度状态。
type dayRunState struct {
	label  string // 正在对账的归属日 yyyy-mm-dd
	cursor int64  // 已核到的最后一条订单 id
}

// 订单超时与关单批次。
const (
	// pendingOrderTTL 是待支付订单的超时阈值。
	//
	// 取值理由：收银台正常走完是 3–5 分钟（扫码/跳转 + 银行页），用户中途取钱、
	// 切 App 再回来也很少超过 15 分钟；30 分钟既覆盖正常支付，又让"下单后忘了付"
	// 的单在半小时内退出 pending。不能再短：收银台还开着就关单，用户付完回来看到
	// 「已关闭」，只能找客服对账。
	pendingOrderTTL = 30 * time.Minute
	// closeOrderBatch 单轮最多关多少单：关单是一条 UPDATE，持锁时间随行数线性增长，
	// 数百行是"一轮清完积压、又不至于超时"的量级；剩下的一次 tick 之后继续。
	closeOrderBatch = 200
	// reconcileOrderBatch 是单轮主动查单的批量：查单是串行 HTTP，每单最多 6 秒超时，
	// 10 单封顶一分钟，保证这一轮能在下一次 tick 之前收尾；剩下的一分钟后再查。
	reconcileOrderBatch = 10
	// dailyReconcileHour 是每天允许跑日对账的最早时刻（本地时间）。
	//
	// 0 点一到就核昨天并不安全：23:59 下单的用户可能还在收银台，平台的回调与
	// 对账归集也常在凌晨前后才落地。3 点跑，给"昨天的最后一笔"留出缓冲，
	// 又赶在运营上班前把结果放在那里。失败后当天 3 点之后的每一分钟都会重试。
	dailyReconcileHour = 3
	// dailyReconcileBatch 是单轮对账的批量上限（服务层还会再夹一次）。
	dailyReconcileBatch = 200
)

// Settings 是编译进二进制的调度参数。
//
// 导出它只为一件事：装配层把它们打进启动日志。运维最常问"关单到底多久关、
// 一次关多少"，而这些都在代码里、配置里看不到；日志里能看到，才算确认调度器
// 真的在跑，而不是"服务起来了但后台任务静默停摆"。
type Settings struct {
	// OrderTTL 是待支付订单的超时阈值。
	OrderTTL time.Duration
	// CloseOrderBatch 是单轮最多关多少单。
	CloseOrderBatch int
	// ReconcileBatch 是单轮主动查单的批量。
	ReconcileBatch int
	// DailyReconcileBatch 是单轮日对账的批量。
	DailyReconcileBatch int
}

// Defaults 返回当前生效的调度参数。
func Defaults() Settings {
	return Settings{
		OrderTTL:            pendingOrderTTL,
		CloseOrderBatch:     closeOrderBatch,
		ReconcileBatch:      reconcileOrderBatch,
		DailyReconcileBatch: dailyReconcileBatch,
	}
}

// SetReconcile 注入主动查单；nil 合法（未配置支付），调用时直接跳过。
//
// 用 Setter 而不是给 New 加参数：New 已经有 4 个依赖，再加一个会让所有
// 只测定时任务的单测都被迫传 nil；装配顺序也不必为了一个可选能力倒过来。
func (r *Runner) SetReconcile(fn func(ctx context.Context, limit int) (int, error)) {
	r.reconcile = fn
}

// SetDailyReconcile 注入日对账；nil 合法（未配置支付），调用时直接跳过。
//
// 与 SetReconcile 同一个理由用 Setter：New 的依赖已经够多，
// 一个可选能力不该让所有只测定时任务的单测都被迫再传一个 nil。
//
// 函数要带回 afterID：单日单量超过单批上限时必须能续跑，只返回计数的话
// 调度器只能从当天第一条重来，2000 单之后的行永远核不到。
func (r *Runner) SetDailyReconcile(
	fn func(ctx context.Context, day time.Time, limit int, afterID int64) (DayResult, error),
) {
	r.reconcileDay = fn
}

// New 构造调度器。
func New(repo *mysql.AdminOpsRepo, auth *mysql.AdminAuthStore, queue *collect.Queue, log *slog.Logger) *Runner {
	return &Runner{repo: repo, auth: auth, queue: queue, log: log, now: time.Now}
}

// Run 阻塞运行，直到 ctx 取消。
func (r *Runner) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	r.log.Info("定时任务调度器启动")
	r.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			r.log.Info("定时任务调度器退出")
			return
		case <-ticker.C:
			r.tick(ctx)
		}
	}
}

// guardOrders 每轮的两条订单治理。
//
// 补偿：钱到账但权益没发的单（回调只完成过 MarkOrderPaid、进程崩溃、历史缺陷留下的）。
// 平台放弃重试的订单不会自己好，只能在这里补，走与回调完全相同的结算路径。
//
// 关单：超时未支付的 pending 单推到 closed。放在补发之后——补发只认 status='paid'
// 且 granted_at IS NULL，关单只认 status='pending'，两者不会抢同一张单；
// 先补发能让"已付未发"的单尽早拿到权益，不会被这一轮的任何失败拖住。
//
// 拆成独立方法是 lint 与可读性的共同要求：tick 还要遍历 cron_task，
// 订单治理混在里面时，读代码的人很难一眼看出"这两段与定时任务无关、每轮必跑"。
func (r *Runner) guardOrders(ctx context.Context) {
	if n, serr := r.repo.SettleUngranted(ctx, 20, r.now()); serr != nil {
		r.log.Warn("补发未发放权益的订单失败", "err", serr)
	} else if n > 0 {
		r.log.Info("已补发未发放权益的订单", "count", n)
	}
	if n, cerr := r.repo.CloseExpiredOrders(ctx, r.now().Add(-pendingOrderTTL), closeOrderBatch); cerr != nil {
		r.log.Warn("关闭超时订单失败", "err", cerr)
	} else if n > 0 {
		r.log.Info("已关闭超时未支付订单", "count", n)
	}
}

// reconcilePending 跑一轮主动查单；未注入（未配置支付）时直接跳过。
func (r *Runner) reconcilePending(ctx context.Context) {
	if r.reconcile == nil {
		return
	}
	n, err := r.reconcile(ctx, reconcileOrderBatch)
	switch {
	case err != nil:
		r.log.Warn("主动查单失败", "err", err)
	case n > 0:
		r.log.Info("主动查单补结算订单", "count", n)
	}
}

// dailyReconcile 每天核一遍前一天（本地时间）创建的全部订单。
//
// 为什么进程内标记就够：schedule 包开头已声明只支持单实例部署（没有 leader election）。
// 多实例时同一个"昨天"会被每个实例各跑一次，靠 reconcile_diff 的 uk_order_day_kind
// 幂等——重复跑只是多打几次平台接口，不会多记一条差异，也不会重复处置。
// 反过来为这个标记引入一张状态表或分布式锁，是把"已声明单实例"的前提
// 用更大的复杂度再补一遍，收益为零。
//
// 失败不写标记：下一分钟继续重试，直到当天成功为止；成功才写，
// 保证"这一天的账只跑一次"是真的跑完过，而不是尝试过一次。
//
// 被单批上限截断时同样不写标记：那一批之外的单还没核，写下去等于宣布"这一天核完了"，
// 而且是永久性的（跨天之后 reconciledDay 再也对不上这一天，没人会回来补）。
func (r *Runner) dailyReconcile(ctx context.Context) {
	if r.reconcileDay == nil {
		return
	}
	now := r.now()
	if now.Hour() < dailyReconcileHour {
		return
	}
	day, label := previousDay(now)
	if r.reconciledDay == label {
		return
	}
	if r.dayRun.label != label {
		// 换了一天：断点归零，新的归属日从第一条开始。
		r.dayRun = dayRunState{label: label}
	}
	res, err := r.reconcileDay(ctx, day, dailyReconcileBatch, r.dayRun.cursor)
	if err != nil {
		r.log.Warn("日对账失败", "day", label, "err", err)
		return
	}
	if res.Remaining {
		r.dayRun.cursor = res.Cursor
		r.log.Warn("日对账达到单批上限，本日未完成，下一次 tick 继续",
			"day", label, "checked", res.Checked, "cursor", res.Cursor)
		return
	}
	r.reconciledDay = label
	r.dayRun = dayRunState{}
	r.log.Info("日对账完成", "day", label, "checked", res.Checked, "diffs", res.Diffs)
}

// previousDay 返回"昨天"这一天的零点与日期标签（本地时区）。
//
// 单独摘出来是因为 dailyReconcile 的主线已经够长：日期构造的两行噪声
// 混在里面，读的人要先把它们从业务判断里剥出来才看得懂续跑逻辑。
func previousDay(now time.Time) (time.Time, string) {
	y := now.AddDate(0, 0, -1)
	day := time.Date(y.Year(), y.Month(), y.Day(), 0, 0, 0, 0, now.Location())
	return day, day.Format("2006-01-02")
}

// tick 扫一次到期任务，并顺带跑订单治理：主动查单、补发权益、关闭超时单、日对账。
func (r *Runner) tick(ctx context.Context) {
	// 主动查单必须排在关单之前：30 分钟没回调的单正是即将被关掉的那批，
	// 先查一次还有机会按"平台已支付"补结算；反过来先关单，settleSkip 会把
	// closed 当终态拒绝，钱就真的对不上账了。
	r.reconcilePending(ctx)
	r.guardOrders(ctx)
	// 日对账放在补发/关单之后：这两步可能刚好把某张 pending 单推成 paid 或 closed，
	// 对账看到的是它们处理完之后的最终状态，不会把"刚补发成功"误报成 missing_paid。
	r.dailyReconcile(ctx)
	tasks, err := r.repo.EnabledCron(ctx)
	if err != nil {
		r.log.Warn("读取定时任务失败", "err", err)
		return
	}
	now := r.now().Truncate(time.Minute)
	for _, task := range tasks {
		spec, perr := cron.Parse(task.Expr)
		if perr != nil {
			r.log.Warn("定时任务表达式非法", "id", task.ID, "expr", task.Expr, "err", perr)
			continue
		}
		if !spec.Match(now) {
			continue
		}
		if ranThisMinute(task.LastRunAt, now) {
			continue
		}
		result, runErr := r.exec(ctx, task)
		if runErr != nil {
			result = "失败: " + runErr.Error()
			r.log.Warn("定时任务执行失败", "id", task.ID, "action", task.Action, "err", runErr)
		}
		if err := r.repo.MarkCronRun(ctx, task.ID, result, r.now()); err != nil {
			r.log.Warn("记录定时任务失败", "id", task.ID, "err", err)
		}
	}
}

// ranThisMinute 判断本次分钟是否已跑过。
func ranThisMinute(lastRunAt string, now time.Time) bool {
	if lastRunAt == "" {
		return false
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", lastRunAt, time.Local)
	if err != nil {
		return false
	}
	return t.Truncate(time.Minute).Equal(now)
}

// exec 执行单个任务，返回写入 last_result 的描述。
func (r *Runner) exec(ctx context.Context, task mysql.CronRow) (string, error) {
	switch task.Action {
	case "collect":
		return r.runCollect(ctx, task)
	case "cleanup":
		if r.auth == nil {
			return "跳过：后台未启用", nil
		}
		if err := r.auth.CleanupExpired(ctx, r.now()); err != nil {
			return "", err
		}
		return "已清理过期会话", nil
	default:
		return "", nil
	}
}

// runCollect 把采集源入队。
//
// task.Params 支持三种写法，覆盖「定时采全部」与「定时采指定几个」两类需求：
//   - 留空 或 all —— 入队所有 status=published 的源（最常用：每晚全量跑一遍）
//   - 12    —— 只采 id=12 这个源
//   - 3,7,9 —— 采这几个源
//
// 单个源失败不影响其它源：逐个入队，把失败的数量一起报出来，
// 而不是整条任务红掉——一条源配错了不该让整轮定时采集停摆。
func (r *Runner) runCollect(ctx context.Context, task mysql.CronRow) (string, error) {
	if r.queue == nil {
		return "跳过：未配置 Redis", nil
	}
	ids, recentHours, err := r.collectSourceIDs(ctx, task.Params)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "跳过：没有可采集的源", nil
	}

	now := r.now()
	queued, failed := 0, 0
	for _, id := range ids {
		brief, err := r.repo.CollectSourceBrief(ctx, id)
		if err != nil {
			failed++
			continue
		}
		/*
		 * 把接口类型与附加参数一起带进 Job。
		 *
		 * 不带的话 Job.APIType 恒为 0（自动），worker 每次都要先试 JSON 再回退 XML，
		 * 慢源上白等一轮；附加参数（&ct=1 之类）不带则源站可能直接拒绝。
		 */
		job := collect.Job{
			// 同一秒入队多个源时 ID 必须唯一，否则队列里会互相覆盖
			ID:          now.Format("20060102150405") + "-" + strconv.Itoa(id),
			SourceID:    id,
			SourceURL:   brief.URL,
			APIType:     brief.APIType,
			Param:       brief.Param,
			RecentHours: recentHours,
			Pages:       1,
			EnqueuedAt:  now,
		}
		if err := r.queue.Enqueue(job); err != nil {
			failed++
			continue
		}
		queued++
	}
	msg := "已入队 " + strconv.Itoa(queued) + " 个采集源"
	if failed > 0 {
		msg += "，失败 " + strconv.Itoa(failed) + " 个"
	}
	return msg, nil
}

// collectSourceIDs 解析 task.Params：空/all 取全部已发布源，否则按逗号分隔的 id 列表。
func (r *Runner) collectSourceIDs(ctx context.Context, params string) (ids []int, recentHours int, err error) {
	raw := strings.TrimSpace(params)
	// 解析 "<源列表>:<最近小时数>"，两段都可省：":24" = 全部源最近 24 小时
	if i := strings.LastIndex(raw, ":"); i >= 0 {
		if n, e := strconv.Atoi(strings.TrimSpace(raw[i+1:])); e == nil && n > 0 {
			recentHours = n
		}
		raw = strings.TrimSpace(raw[:i])
	}
	if raw == "" || strings.EqualFold(raw, "all") {
		sources, err := r.repo.ListCollectSources(ctx)
		if err != nil {
			return nil, 0, err
		}
		out := make([]int, 0, len(sources))
		for _, s := range sources {
			if s.Status == "published" {
				out = append(out, s.ID)
			}
		}
		return out, recentHours, nil
	}
	out := make([]int, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		id, e := strconv.Atoi(strings.TrimSpace(part))
		if e != nil || id <= 0 {
			continue
		}
		out = append(out, id)
	}
	return out, recentHours, nil
}

// ExecNow 手动触发一次（后台"立即执行"按钮）。
func (r *Runner) ExecNow(ctx context.Context, id int) (string, error) {
	task, err := r.repo.GetCron(ctx, id)
	if err != nil {
		return "", err
	}
	result, runErr := r.exec(ctx, task)
	if runErr != nil {
		result = "失败: " + runErr.Error()
	}
	if err := r.repo.MarkCronRun(ctx, id, result, r.now()); err != nil {
		return result, err
	}
	return result, runErr
}
