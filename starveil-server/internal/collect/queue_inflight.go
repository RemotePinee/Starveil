package collect

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"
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

func nowScore() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// InflightStart 注册在途，并顺手清掉一小时前的残留（ZSET 不会自己过期）。
func (q *Queue) InflightStart(token string) {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	now := nowScore()
	_, _ = q.client.Do(ctx, "ZADD", inflightKey, strconv.FormatFloat(now, 'f', 3, 64), token)
	_, _ = q.client.Do(ctx, "ZREMRANGEBYSCORE", inflightKey, "-inf",
		strconv.FormatFloat(now-inflightTTL.Seconds(), 'f', 3, 64))
}

// InflightBeat 刷新心跳。
func (q *Queue) InflightBeat(token string) {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	_, _ = q.client.Do(ctx, "ZADD", inflightKey, strconv.FormatFloat(nowScore(), 'f', 3, 64), token)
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
func (q *Queue) InflightSnapshot(ctx context.Context) (Inflight, error) {
	now := nowScore()
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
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
// Redis 写失败时不撤销本地状态：管理端看到"已暂停"，worker 本进程也停；
// 跨进程序列化的合并闸门会因为拿不到 Redis 状态而 fail-closed，方向安全。
func (q *Queue) SetPaused(paused bool) bool {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	if paused {
		_, _ = q.client.Do(ctx, "SET", pausedKey, "1")
	} else {
		_, _ = q.client.Do(ctx, "DEL", pausedKey)
	}
	q.paused.Store(paused)
	return paused
}

// PausedRemote 读 Redis 的暂停位；读失败回落本进程状态。
//
// worker 每个循环调用一次：多实例部署时，暂停必须对每台机器立刻生效，
// 只改本进程 atomic 会让另一台继续消费。
func (q *Queue) PausedRemote(ctx context.Context) bool {
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	out, err := q.client.Do(cmdCtx, "GET", pausedKey)
	if err != nil {
		return q.Paused()
	}
	v, _ := out.(string)
	return v == "1"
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
