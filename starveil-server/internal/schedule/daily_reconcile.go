package schedule

import (
	"context"
	"time"
)

// 日对账：断点续跑与断点落库。
//
// 单独一个文件而不是继续塞在 runner.go 里：runner.go 已经贴着 450 行的单文件上限
// （tools/gate 的 filesize 闸门）。而且这一块是 tick 里唯一带"跨进程状态"的部分，
// 拿出来之后"哪个状态在内存、哪个在库里"一眼就能看清。

// reconcileRunStore 是日对账断点的持久化能力（reconcile_run 表，迁移 0058）。
//
// 用接口而不是直接抓 *mysql.AdminOpsRepo：单测要能验"写回的形状 / 读回的游标 /
// done 之后不再跑"，这三件事都发生在调度器的分支里，没有数据库也得能测。
// 生产实现是 *mysql.AdminOpsRepo，由 New 注入；nil 表示只在内存里记。
type reconcileRunStore interface {
	// LoadReconcileRun 读回某一天的 (cursor, done)；没有记录时返回 (0, false, nil)。
	LoadReconcileRun(ctx context.Context, day string) (int64, bool, error)
	// SaveReconcileRun 写回某一天的断点与完成标记。
	SaveReconcileRun(ctx context.Context, day string, cursor int64, done bool) error
}

// dayRunState 记录正在对账的那一天与断点。
//
// 为什么必须有显式断点：reconcileDay 每次都从"当天第一条"开始翻页，
// ORDER BY id 只保证顺序、不保留进度。只靠 Remaining 在同一整天里反复重跑，
// 结果永远是"再核一遍前 2000 单"，第 2000 单之后照样排不到队——那正是要修的东西。
type dayRunState struct {
	label  string // 正在对账的归属日 yyyy-mm-dd
	cursor int64  // 已核到的最后一条订单 id
	// loaded 表示这一天的断点已经从 reconcile_run 读回。
	// 少了它就无法区分"游标真的是 0"与"还没读过库"：前者是第一次跑这一天，
	// 后者是重启后必须先读回来的状态。混在一起，重启就退化成从第一条重来。
	loaded bool
}

// dailyReconcile 每天核一遍前一天（本地时间）创建的全部订单，被单批上限截断时按游标续跑。
//
// 为什么游标必须落库：断点原来只活在进程内存里。跑到一半重启，下一次 tick 从当天
// 第一条重来——重跑是幂等的（reconcile_diff 的 uk_order_day_kind 挡住重复差异），
// 但会把最多 2000 单的平台查单接口再打一遍。平台按商户/IP 限频，配额被自己吃掉之后
// 的表现是"日对账失败"，日志里只有一句 Warn，看不出起因是重启而不是平台故障。
//
// 为什么 done 丢了不致命：最坏情况是"核完之后重启"，那一天再核一遍，重跑不写新的差异，
// 只是一次多余的全量查询。cursor 丢了伤限流配额，done 丢了只是重复劳动——两者代价
// 不对称，所以为 cursor 建表，done 顺手落在同一行的同一次更新里（不额外付一次写）。
//
// 失败不写完成标记：下一分钟继续重试，直到当天成功为止；成功才写，
// 保证"这一天的账只跑一次"是真的跑完过，而不是尝试过一次。
//
// 被单批上限截断时同样不写完成标记：那一批之外的单还没核，写下去等于宣布"这一天核完了"，
// 而且是永久性的（跨天之后 reconciledDay 再也对不上这一天，没人会回来补）；
// 但游标必须立刻写回，否则重启之后仍然从第一条重来。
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
	if !r.prepareDayRun(ctx, label) {
		return
	}
	res, err := r.reconcileDay(ctx, day, dailyReconcileBatch, r.dayRun.cursor)
	if err != nil {
		r.log.Warn("日对账失败", "day", label, "after_id", r.dayRun.cursor, "err", err)
		return
	}
	if res.Remaining {
		r.dayRun.cursor = res.Cursor
		r.saveRun(ctx, label, res.Cursor, false)
		r.log.Warn("日对账达到单批上限，本日未完成，下一次 tick 继续",
			"day", label, "checked", res.Checked, "cursor", res.Cursor)
		return
	}
	r.reconciledDay = label
	r.dayRun = dayRunState{}
	r.saveRun(ctx, label, res.Cursor, true)
	r.log.Info("日对账完成", "day", label, "checked", res.Checked, "diffs", res.Diffs)
}

// prepareDayRun 保证 dayRun 指向 label 这一天，且断点已从库里读回。
//
// 返回 false 表示这一轮不能跑。读断点失败时**不退化成从 0 开始**：那正是要修的
// 限流问题（重启一次就重打一遍平台接口），宁可下一分钟再试一次，也要先确认游标。
// 表缺失这种故障会每分钟留一条 Warn，比"静默重跑一整天"更容易被发现。
func (r *Runner) prepareDayRun(ctx context.Context, label string) bool {
	if r.dayRun.label != label {
		// 换了一天：断点归零，新的归属日从第一条开始（读回见下）。
		r.dayRun = dayRunState{label: label}
	}
	if r.dayRun.loaded || r.runStore == nil {
		return true
	}
	cursor, done, err := r.runStore.LoadReconcileRun(ctx, label)
	if err != nil {
		r.log.Warn("读取日对账断点失败，本轮跳过（避免从第一条重打平台接口）",
			"day", label, "err", err)
		return false
	}
	r.dayRun.cursor = cursor
	r.dayRun.loaded = true
	if done {
		// 这一天在重启前已经核完：done 落库的意义就是这里不再重跑。
		r.reconciledDay = label
		r.log.Info("日对账此前已完成，跳过", "day", label, "cursor", cursor)
		return false
	}
	if cursor > 0 {
		r.log.Info("日对账断点续跑", "day", label, "after_id", cursor)
	}
	return true
}

// saveRun 把断点写回 reconcile_run；写失败只告警，不打断这一轮。
//
// 内存里的游标已经是对的，这一轮照常推进；丢的只是"重启后能续跑"这层保障，
// 而它最坏的后果就是重核一天（幂等）。为一次写失败让日对账停摆不划算。
// 完成标记同样如此：写不进去时本进程仍然记着这一天已核完，只是重启后会再核一遍。
func (r *Runner) saveRun(ctx context.Context, label string, cursor int64, done bool) {
	if r.runStore == nil {
		return
	}
	if err := r.runStore.SaveReconcileRun(ctx, label, cursor, done); err != nil {
		r.log.Warn("日对账断点写回失败（重启后会从更早的位置续跑，幂等）",
			"day", label, "cursor", cursor, "done", done, "err", err)
	}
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
