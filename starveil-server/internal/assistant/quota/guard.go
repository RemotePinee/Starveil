// Package quota 提供基于 Redis ZSET 的滑动窗口配额。
//
// 原子完成「清理过期 → 计数 → 准入即计数」：并发请求不会同时看到旧计数，
// 失败也不退还名额（避免故意打失败刷免费次数）。
package quota

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/redisx"
)

// Guard 是滑动窗口限流器；nil 或未接 Redis 时一律放行（调用方决定是否 fail-open）。
type Guard struct {
	client *redisx.Client
}

// NewGuard 用 Redis 客户端构造；nil 客户端返回 nil。
func NewGuard(c *redisx.Client) *Guard {
	if c == nil {
		return nil
	}
	return &Guard{client: c}
}

// sliding 的 KEYS[1]=key；ARGV=now_ms, window_ms, limit, member。
// 返回 {allowed, retry_after_ms, count}。
const sliding = `local key=KEYS[1]
local now=tonumber(ARGV[1])
local window=tonumber(ARGV[2])
local limit=tonumber(ARGV[3])
local member=ARGV[4]
redis.call('ZREMRANGEBYSCORE', key, 0, now-window)
local n=redis.call('ZCARD', key)
if n >= limit then
  local first=redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
  local oldest=now
  if first[2] then oldest=tonumber(first[2]) end
  local wait=oldest+window-now
  if wait < 0 then wait=0 end
  return {0, wait, n}
end
redis.call('ZADD', key, now, member)
redis.call('PEXPIRE', key, window)
return {1, 0, n+1}`

// Allow 原子检查并占用一个名额；err 非空时调用方决定降级策略。
func (g *Guard) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	if g == nil || g.client == nil || limit <= 0 || window <= 0 {
		return true, 0, nil
	}
	now := time.Now().UnixMilli()
	member := strconv.FormatInt(now, 10) + ":" + strconv.FormatInt(now%1000, 10)
	out, err := g.client.Do(ctx, "EVAL", sliding, "1", key,
		strconv.FormatInt(now, 10), strconv.FormatInt(window.Milliseconds(), 10),
		strconv.Itoa(limit), member)
	if err != nil {
		return false, 0, fmt.Errorf("quota: 滑动窗口失败: %w", err)
	}
	list, ok := out.([]any)
	if !ok || len(list) < 3 {
		return false, 0, fmt.Errorf("quota: 脚本返回异常")
	}
	allowed := toInt(list[0]) == 1
	wait := time.Duration(toInt(list[1])) * time.Millisecond
	return allowed, wait, nil
}

func toInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case []byte:
		n, _ := strconv.ParseInt(string(x), 10, 64)
		return n
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	default:
		return 0
	}
}
