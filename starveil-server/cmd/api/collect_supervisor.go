package main

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

/*
 * 采集 worker 的并发调度。
 *
 * 并发数是运营在「设置 → 采集」里改的运行时参数，不该要求重启服务才生效。
 * 但也不能直接按新数值重起 goroutine：
 *
 *   - 正在跑的任务可能已经翻了几百页，砍掉等于白采，还会留下半套剧集；
 *   - 减员时同时 kill 多个 goroutine，它们的收尾写库会互相踩。
 *
 * 所以做成「按天减员、立即增员」：
 *   增：立刻起新的消费者，队列里排着的任务马上有人接；
 *   减：只是标记，worker 处理完手上这一条、在取下一个任务之前退出。
 *
 * 减员的判定用 CAS 从活跃数里扣一个名额，保证目标从 4 调到 2 时
 * 恰好退两个，而不是四个 worker 同时看到「我该走了」。
 */

// scalePollInterval 是复查设置的周期。
//
// 10 秒是折中：改完设置最多等 10 秒生效，而读一次设置只是一条
// 几十行的 SELECT，代价可以忽略。
const scalePollInterval = 10 * time.Second

// workerPool 维护一组采集消费者，并按设置动态伸缩。
type workerPool struct {
	queue   *collect.Queue
	fetcher *collect.Fetcher
	repo    *mysql.CollectRepo
	db      *mysql.DB
	log     *slog.Logger
	wg      *sync.WaitGroup

	// active 是当前活着（含正在跑任务）的 worker 数；target 是设置的期望值。
	active atomic.Int32
	target atomic.Int32
	// interval 是翻页间隔，随设置一起刷新，新起的 worker 用它。
	interval atomic.Int64
}

// shouldRetire 由 worker 在取下一个任务前调用；返回 true 表示该退场了。
//
// 先比目标再 CAS 扣名额：调低到 2 而当前 4 个在跑时，只有前两个
// 检查到的会拿到退场资格，另外两个继续服务剩下的任务。
func (p *workerPool) shouldRetire() bool {
	for {
		cur := p.active.Load()
		if cur <= p.target.Load() {
			return false
		}
		if p.active.CompareAndSwap(cur, cur-1) {
			return true
		}
	}
}

// spawn 起一个消费者。
func (p *workerPool) spawn(ctx context.Context) {
	opts := []collect.WorkerOption{
		collect.WithPageInterval(time.Duration(p.interval.Load())),
		collect.WithRetire(p.shouldRetire),
	}
	w := collect.NewWorker(p.queue, p.fetcher, p.repo, p.log, opts...)
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		w.Run(ctx)
	}()
}

// grow 把活跃数抬到 n。
func (p *workerPool) grow(ctx context.Context, n int) {
	for i := p.active.Load(); i < int32(n); i++ {
		p.active.Add(1)
		p.spawn(ctx)
	}
	p.target.Store(int32(n))
}

// Run 起初始并发，然后按设置周期复查。
func (p *workerPool) Run(ctx context.Context, initial int) {
	if n, err := mysql.NewAdminOpsRepo(p.db).InterruptStaleJobs(ctx, 0); err == nil && n > 0 {
		p.log.Warn("启动时收尾上次重启中断的采集任务", slog.Int64("count", n))
	}
	p.grow(ctx, initial)
	p.log.Info("采集 worker 已启动", slog.Int("concurrency", initial))

	ticker := time.NewTicker(scalePollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.reload(ctx)
		}
	}
}

// reload 重读设置并调整并发与间隔。
func (p *workerPool) reload(ctx context.Context) {
	want := collectSettingInt(ctx, p.db, "collect_concurrency", 1, 1, maxConcurrency)
	p.interval.Store(int64(collectSettingInt(ctx, p.db, "collect_page_interval_ms", 0, 0, maxPageIntervalMs)) * int64(time.Millisecond))

	cur := int(p.target.Load())
	if want == cur {
		return
	}
	if want > cur {
		p.grow(ctx, want)
		p.log.Info("采集并发上调", slog.Int("from", cur), slog.Int("to", want))
		return
	}
	/*
	 * 下调只改目标值：active 留着不动，worker 自己按 shouldRetire 的名字
	 * 一个个退。日志里记一下，方便对上「为什么并发还没降下来」。
	 */
	p.target.Store(int32(want))
	p.log.Info("采集并发下调（等当前任务跑完后减员）", slog.Int("from", cur), slog.Int("to", want))
}

// maxConcurrency 是并发上限：再高只会把源站打挂，收益也不线性。
const maxConcurrency = 8

// maxPageIntervalMs 是翻页间隔上限（5 秒）。
const maxPageIntervalMs = 5000
