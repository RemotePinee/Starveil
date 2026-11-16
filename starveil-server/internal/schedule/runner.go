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

// tick 扫一次到期任务。
func (r *Runner) tick(ctx context.Context) {
	// 补偿：钱到账但权益没发的单（回调只完成过 MarkOrderPaid、进程崩溃、历史缺陷留下的）。
	// 平台放弃重试的订单不会自己好，只能在这里补，走与回调完全相同的结算路径。
	if n, serr := r.repo.SettleUngranted(ctx, 20, r.now()); serr != nil {
		r.log.Warn("补发未发放权益的订单失败", "err", serr)
	} else if n > 0 {
		r.log.Info("已补发未发放权益的订单", "count", n)
	}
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
