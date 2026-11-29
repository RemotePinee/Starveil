package collect

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/redisx"
)

// 运行期注册与暂停放 Redis：合并闸门必须跨进程看到「有没有在途采集」，
// 只在进程里存 atomic 的话，独立命令/另一实例看到的是空的。
const (
	pausedKey      = "starveil:collect:paused"
	inflightKey    = "starveil:collect:inflight"
	inflightWindow = 60 * time.Second
	inflightTTL    = time.Hour
	// inflightHeartbeat 是心跳间隔；窗口 60s 能容忍连续丢两次。
	inflightHeartbeat = 10 * time.Second
)

// Inflight 是一次在途快照：合并闸门只看 Count 与最老时长。
type Inflight struct {
	Count         int      `json:"count"`
	OldestSeconds int      `json:"oldest_seconds"`
	Members       []string `json:"members"`
}

// NewInflightToken 生成一次 handle 的唯一成员名。
//
// 每次取到任务都换新 token：任务回队后另一 worker 接手时，旧成员绝不会
// 因为 ZREM 同一个名字把新心跳删掉。
func NewInflightToken(workerID string) string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return workerID + "|" + hex.EncodeToString(buf)
}

// redisNow 取 Redis 服务器时间（秒，带小数）。
//
// 心跳写与窗口读必须同一个时钟：多台机器各自 time.Now 时，几秒的时钟漂移就能
// 让一个活着的 worker 落到窗口外，或让死掉的成员一直算“新鲜”。
func (q *Queue) redisNow(ctx context.Context) (float64, error) {
	out, err := q.client.Do(ctx, "TIME")
	if err != nil {
		return 0, fmt.Errorf("collect: 读取 Redis 时间失败: %w", err)
	}
	list, ok := out.([]any)
	if !ok || len(list) < 2 {
		return 0, fmt.Errorf("collect: Redis TIME 回复格式异常: %T", out)
	}
	sec, err := strconv.ParseFloat(fmt.Sprint(list[0]), 64)
	if err != nil {
		return 0, fmt.Errorf("collect: 解析 Redis 秒失败: %w", err)
	}
	micro, err := strconv.ParseFloat(fmt.Sprint(list[1]), 64)
	if err != nil {
		return 0, fmt.Errorf("collect: 解析 Redis 微秒失败: %w", err)
	}
	return sec + micro/1e6, nil
}

// InflightStart 注册在途，并顺手清掉一小时前的残留（ZSET 不会自己过期）。
//
// 返回错误时调用方必须把任务放回队列、不得 handle：
// 注册失败还继续跑，合并闸门就会看到“0 在途”而放行。
func (q *Queue) InflightStart(token string) error {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	now, err := q.redisNow(ctx)
	if err != nil {
		return err
	}
	if _, err := q.client.Do(ctx, "ZADD", inflightKey,
		strconv.FormatFloat(now, 'f', 3, 64), token); err != nil {
		return fmt.Errorf("collect: 注册在途失败: %w", err)
	}
	_, _ = q.client.Do(ctx, "ZREMRANGEBYSCORE", inflightKey, "-inf",
		strconv.FormatFloat(now-inflightTTL.Seconds(), 'f', 3, 64))
	return nil
}

// InflightBeat 刷新心跳；失败由窗口兜住（连续丢两次才判死）。
func (q *Queue) InflightBeat(token string) error {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	now, err := q.redisNow(ctx)
	if err != nil {
		return err
	}
	if _, err := q.client.Do(ctx, "ZADD", inflightKey,
		strconv.FormatFloat(now, 'f', 3, 64), token); err != nil {
		return fmt.Errorf("collect: 刷新在途心跳失败: %w", err)
	}
	return nil
}

// InflightEnd 移除成员；关停路径也要能删，所以不跟随调用方 ctx 取消。
func (q *Queue) InflightEnd(ctx context.Context, token string) {
	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cmdTimeout)
	defer cancel()
	_, _ = q.client.Do(callCtx, "ZREM", inflightKey, token)
}

// InflightSnapshot 返回窗口内仍有心跳的成员。
//
// 读失败必须返回错误：合并闸门拿到错误要 fail-closed，绝不能当成"没有在途"。
// now 用 Redis TIME：worker 心跳与闸门读取必须同一个时钟，跨机器时 Go 的本地时间不可信。
func (q *Queue) InflightSnapshot(ctx context.Context) (Inflight, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	now, err := q.redisNow(cmdCtx)
	if err != nil {
		return Inflight{}, err
	}
	if _, err := q.client.Do(cmdCtx, "ZREMRANGEBYSCORE", inflightKey, "-inf",
		strconv.FormatFloat(now-inflightTTL.Seconds(), 'f', 3, 64)); err != nil {
		return Inflight{}, fmt.Errorf("collect: 清理在途残留失败: %w", err)
	}
	out, err := q.client.Do(cmdCtx, "ZRANGEBYSCORE", inflightKey,
		strconv.FormatFloat(now-inflightWindow.Seconds(), 'f', 3, 64), "+inf", "WITHSCORES")
	if err != nil {
		return Inflight{}, fmt.Errorf("collect: 读取在途注册失败: %w", err)
	}
	list, ok := out.([]any)
	if !ok {
		return Inflight{}, fmt.Errorf("collect: 在途注册回复格式异常: %T", out)
	}
	snap := Inflight{Members: make([]string, 0, len(list)/2)}
	oldest := now
	for i := 0; i+1 < len(list); i += 2 {
		member, ok := list[i].(string)
		if !ok {
			continue
		}
		score, err := strconv.ParseFloat(fmt.Sprint(list[i+1]), 64)
		if err != nil {
			continue
		}
		snap.Members = append(snap.Members, member)
		if score < oldest {
			oldest = score
		}
	}
	snap.Count = len(snap.Members)
	if snap.Count > 0 {
		snap.OldestSeconds = int(now - oldest)
	}
	return snap, nil
}

// SetPaused 把暂停位写进 Redis，并同步本进程缓存。
//
// 返回错误时调用方必须把它当成失败（管理端提示、合并闸门 fail-closed）；
// 不能假装暂停成功，否则 worker 在别的实例上继续消费。
func (q *Queue) SetPaused(paused bool) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	var err error
	if paused {
		_, err = q.client.Do(ctx, "SET", pausedKey, "1")
	} else {
		_, err = q.client.Do(ctx, "DEL", pausedKey)
	}
	if err != nil {
		return q.paused.Load(), fmt.Errorf("collect: 写暂停位失败: %w", err)
	}
	q.paused.Store(paused)
	return paused, nil
}

// PauseState 严格读 Redis 暂停位：读失败返回错误，供合并闸门 fail-closed。
func (q *Queue) PauseState(ctx context.Context) (bool, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	out, err := q.client.Do(cmdCtx, "GET", pausedKey)
	if errors.Is(err, redisx.ErrNil) {
		return false, nil // 键不存在 = 未暂停，不是故障
	}
	if err != nil {
		return false, fmt.Errorf("collect: 读取暂停位失败: %w", err)
	}
	v, _ := out.(string)
	return v == "1", nil
}

// PausedRemote 读 Redis 的暂停位；读失败回落本进程状态。
//
// worker 每个循环调用一次：多实例部署时，暂停必须对每台机器立刻生效。
// 合并闸门不要用它，用 PauseState（读失败必须拒绝放行）。
func (q *Queue) PausedRemote(ctx context.Context) bool {
	v, err := q.PauseState(ctx)
	if err != nil {
		return q.Paused()
	}
	return v
}

// Requeue 把刚取到的任务放回队尾（右端）。
//
// 队列是 LPUSH 入队、BRPOP 出队（左进右出）：放回右端 = 下一个被取，
// 顺序不会翻转到所有排队任务之后。
func (q *Queue) Requeue(ctx context.Context, raw string) error {
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	if _, err := q.client.Do(cmdCtx, "RPUSH", QueueKey, raw); err != nil {
		return fmt.Errorf("collect: 任务回队失败: %w", err)
	}
	return nil
}
