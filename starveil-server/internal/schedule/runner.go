// Package schedule 按 cron_task 表里的配置驱动定时任务。
//
// 设计取舍：调度器跑在 API 进程里（单实例部署足够），每分钟扫一次启用的任务；
// 同一条任务在同一分钟内只会执行一次（用 last_run_at 的分钟判断），
// 避免 ticker 抖动导致重复采集。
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
func (r *Runner) runCollect(ctx context.Context, task mysql.CronRow) (string, error) {
	if r.queue == nil {
		return "跳过：未配置 Redis", nil
	}
	sourceID, err := strconv.Atoi(strings.TrimSpace(task.Params))
	if err != nil || sourceID <= 0 {
		return "跳过：未配置采集源 id", nil
	}
	url, err := r.repo.CollectSourceURL(ctx, sourceID)
	if err != nil {
		return "", err
	}
	job := collect.Job{
		ID:         r.now().Format("20060102150405"),
		SourceID:   sourceID,
		SourceURL:  url,
		Pages:      1,
		EnqueuedAt: r.now(),
	}
	if err := r.queue.Enqueue(job); err != nil {
		return "", err
	}
	return "已入队采集源 " + strconv.Itoa(sourceID), nil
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
