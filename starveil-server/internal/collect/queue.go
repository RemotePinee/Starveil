package collect

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync/atomic"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/redisx"
)

// 采集队列：Redis 列表的薄封装。
//
// 与 worker 分文件：队列是「任务的存放与运维操作」，worker 是「怎么跑任务」。
// 队列这块会随运维需求继续长（暂停、清空、查看、将来的限速），
// 混在 worker 里会让那个文件很快再次撞上 450 行上限。

const (
	// cmdTimeout 是单条普通命令（入队、状态查询、写快照）的上限。
	// 没有它，Redis 半开时 HTTP 侧的状态查询会把后台页面一起拖住。
	cmdTimeout = 5 * time.Second
	// pollSeconds 是一次 BRPOP 的阻塞时长：够长以免空转，够短以免关停迟钝。
	pollSeconds = 2
	// passwordEnv 是 Redis 认证口令的环境变量名。
	//
	// 生产 Redis 常带 requirepass，而配置结构体（internal/platform/config）
	// 不在本次改动范围内，所以口令在这里从环境读一次即可。
	passwordEnv = "REDIS_PASSWORD"
)

// 任务历史的状态取值；与 collect_job.status 的 ENUM('queued','running','done','failed') 一致。
const (
	statusRunning = "running"
	statusDone    = "done"
	statusFailed  = "failed"
)

// Queue 是 Redis 列表队列的薄封装。
type Queue struct {
	// client 用于普通命令（入队、状态查询）
	client *redisx.Client
	// blocking 专供 worker 的 BRPOP：阻塞命令会占住连接，不能与普通命令共用。
	// 两条连接是刻意的：共用一条时，BRPOP 阻塞的几秒里后台"刷新状态"要排在
	// 它的锁后面，表现为采集页转圈。
	blocking *redisx.Client
	log      *slog.Logger
	/*
	 * paused 让运营能暂停消费而不清空队列。
	 *
	 * 清空是不可逆的：排着的任务直接没了；暂停只是让 worker 不再取新任务，
	 * 队列原样留着，恢复后接着采。两者是不同的操作，别合并。
	 */
	paused atomic.Bool
	// current 是正在执行的任务，由 worker 写、后台状态接口读；空闲为 nil。
	current atomic.Pointer[CurrentJob]
}

// NewQueue 连接 Redis。addr 为空时应由调用方跳过，这里不兜底。
func NewQueue(addr string, log *slog.Logger) (*Queue, error) {
	password := os.Getenv(passwordEnv)
	client, err := redisx.DialAuth(addr, cmdTimeout, password)
	if err != nil {
		return nil, err
	}
	// 探活用的 ctx 自带超时：NewQueue 由 main 在启动阶段调用，没有上游 ctx 可借
	pingCtx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	if err := client.Ping(pingCtx); err != nil {
		// 探活失败就把这条连接关掉：留着它只会在第一次 Do 时再报一次同样的错
		_ = client.Close()
		return nil, fmt.Errorf("collect: Redis 不可用: %w", err)
	}
	blocking, err := redisx.DialAuth(addr, cmdTimeout, password)
	if err != nil {
		if cerr := client.Close(); cerr != nil {
			log.Warn("collect 关闭 Redis 连接失败", "err", cerr)
		}
		return nil, err
	}
	return &Queue{client: client, blocking: blocking, log: log}, nil
}

// Close 关闭两条连接。
func (q *Queue) Close() error {
	return errors.Join(q.blocking.Close(), q.client.Close())
}

// Enqueue 入队。
//
// 为什么不带 ctx：HTTP 侧（handlers）按现有签名调用，改签名会牵动别的模块；
// 内部自带 cmdTimeout，不会无限阻塞。
func (q *Queue) Enqueue(j Job) error {
	return q.EnqueueContext(context.Background(), j)
}

// EnqueueContext 入队，遵守调用方的 ctx。
func (q *Queue) EnqueueContext(ctx context.Context, j Job) error {
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	if _, err := q.client.LPush(cmdCtx, QueueKey, j.Encode()); err != nil {
		return fmt.Errorf("collect: 入队失败: %w", err)
	}
	return nil
}

// persistCtx 返回一个"关停后仍能写完"的 ctx。
//
// 任务的重试与死信记录不能因为进程正在关停而消失（那样一次采集就静默丢了），
// 但也不需要无限等，仍受 cmdTimeout 约束。
func persistCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), cmdTimeout)
}

// deadLetter 把任务原文投进死信列表。
func (q *Queue) deadLetter(ctx context.Context, raw string) error {
	writeCtx, cancel := persistCtx(ctx)
	defer cancel()
	if _, err := q.client.LPush(writeCtx, DeadKey, raw); err != nil {
		return fmt.Errorf("collect: 写死信失败: %w", err)
	}
	return nil
}

// Pause 暂停或恢复消费。返回设置后的状态；同时写 Redis，跨进程生效。
func (q *Queue) Pause(paused bool) bool {
	ok, err := q.SetPaused(paused)
	if err != nil {
		q.log.Warn("采集暂停位写入失败", "err", err)
	}
	return ok
}

/*
 * 取消信号。
 *
 * 「暂停」只让 worker 不再取新任务，管不住正在跑的那一个：运营看到的是
 * "已暂停但入库还在涨"，页面上也没有任何手段能停它。取消信号补上这一环：
 * 后台写一个按任务 id 的 Redis 键，worker 每处理完一页检查一次，命中就优雅退出。
 *
 * 为什么放 Redis 而不是 DB 字段：它是控制面、要立即可见，且允许丢
 * （进程重启后那个任务本来就不再跑，键一小时自动过期）。任务状态仍然只写在 collect_job。
 */
func cancelKey(jobID int64) string { return fmt.Sprintf("starveil:collect:cancel:%d", jobID) }

// RequestCancel 请求停止某个任务。
func (q *Queue) RequestCancel(jobID int64) error {
	cmdCtx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	if _, err := q.client.Do(cmdCtx, "SETEX", cancelKey(jobID), "3600", "1"); err != nil {
		return fmt.Errorf("collect: 写入取消信号失败: %w", err)
	}
	return nil
}

// CancelRequested 判断任务是否被请求停止。
func (q *Queue) CancelRequested(jobID int64) bool {
	cmdCtx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	out, err := q.client.Do(cmdCtx, "GET", cancelKey(jobID))
	if err != nil {
		return false // Redis 抖动时不误杀任务：宁可多采一页
	}
	v, _ := out.(string)
	return v == "1"
}

// ClearCancel 清掉取消信号（任务结束或重入队时）。
func (q *Queue) ClearCancel(jobID int64) {
	cmdCtx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	_, _ = q.client.Do(cmdCtx, "DEL", cancelKey(jobID))
}

// Current 返回正在执行的任务；空闲时为 nil。
func (q *Queue) Current() *CurrentJob { return q.current.Load() }

// setCurrent 记录 / 清除当前任务，只由 worker 调用。
func (q *Queue) setCurrent(c *CurrentJob) { q.current.Store(c) }

// setCurrentPages 在首次知道「采全部」总页数时刷新运行指针上的 Pages。
func (q *Queue) setCurrentPages(pages int) {
	if q == nil || pages <= 0 {
		return
	}
	cur := q.current.Load()
	if cur == nil || cur.Pages == pages {
		return
	}
	next := *cur
	next.Pages = pages
	q.current.Store(&next)
}

// Paused 返回当前是否暂停。
func (q *Queue) Paused() bool { return q.paused.Load() }

// Clear 清空队列。
//
// dead 为 true 时清死信，否则清待采队列。返回清掉的条数。
// 用 DEL 而不是逐条 RPOP：待采队列可能堆着上千条，逐条删既慢又会和
// worker 的 BRPOP 抢。
func (q *Queue) Clear(ctx context.Context, dead bool) (int, error) {
	key := QueueKey
	if dead {
		key = DeadKey
	}
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()

	n, err := q.client.LLen(cmdCtx, key)
	if err != nil {
		return 0, fmt.Errorf("collect: 读取队列长度失败: %w", err)
	}
	if n == 0 {
		return 0, nil
	}
	// 客户端只暴露了少量命令，DEL 走通用 Do
	if _, err := q.client.Do(cmdCtx, "DEL", key); err != nil {
		return 0, fmt.Errorf("collect: 清空队列失败: %w", err)
	}
	return int(n), nil
}

// Peek 返回队列里的任务原文（最新的在前），用于日志页。
//
// 只读前 limit 条：待采队列可能上千条，全量读出来只为展示没有意义，
// 反而会让后台页面等上几秒。
func (q *Queue) Peek(ctx context.Context, dead bool, limit int) ([]string, error) {
	key := QueueKey
	if dead {
		key = DeadKey
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()

	items, err := q.client.LRange(cmdCtx, key, 0, int64(limit-1))
	if err != nil {
		return nil, fmt.Errorf("collect: 读取队列内容失败: %w", err)
	}
	return items, nil
}

// Status 返回队列状态。走 client 连接，不与 worker 的 BRPOP 抢同一条连接。
func (q *Queue) Status(ctx context.Context) (Status, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	queued, err := q.client.LLen(cmdCtx, QueueKey)
	if err != nil {
		return Status{}, fmt.Errorf("collect: 读取队列长度失败: %w", err)
	}
	dead, err := q.client.LLen(cmdCtx, DeadKey)
	if err != nil {
		return Status{}, fmt.Errorf("collect: 读取死信长度失败: %w", err)
	}
	last := ""
	if out, gerr := q.client.Do(cmdCtx, "GET", LastKey); gerr == nil {
		// ErrNil（还没跑过任何任务）不是错误，取不到就当空串；
		// 类型断言失败同理，快照内容是后台展示用的，不值当为此报错。
		last, _ = out.(string)
	}
	// Current 由 worker 持有，Queue 不知道谁在跑；handler 合并两边的结果
	return Status{Queued: queued, Dead: dead, Paused: q.Paused(), Last: last, Updated: time.Now()}, nil
}
