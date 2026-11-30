// Package quota 提供基于 Redis ZSET 的滑动窗口配额。
//
// 原子完成「清理过期 → 计数 → 准入即计数」：并发请求不会同时看到旧计数，
// 失败也不退还名额（避免故意打失败刷免费次数）。
package quota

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

// ErrUnavailable 表示配额存储不可用。
//
// 助手额度必须 fail-closed：调用方收到它要直接降级关键词搜索，不能放行；
// 埋点可以 fail-open（丢了不影响业务），由调用方自己决定。
var ErrUnavailable = errors.New("quota: Redis 不可用")

// Guard 是滑动窗口限流器。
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

// sliding 的 KEYS[1]=key；ARGV=now_ms, window_ms, limit, member, ttl_ms。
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
redis.call('PEXPIRE', key, ARGV[5])
return {1, 0, n+1}`

// Available 报告配额存储是否可用；false 时调用方必须降级，不能放行。
func (g *Guard) Available() bool { return g != nil && g.client != nil }

// Allow 原子检查并占用一个名额。
//
// 存储不可用返回 ErrUnavailable（fail-closed 信号）；limit<=0 视为配置错误，拒绝。
func (g *Guard) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	if !g.Available() {
		return false, 0, ErrUnavailable
	}
	if limit <= 0 || window <= 0 {
		return false, 0, ErrUnavailable
	}
	now := time.Now().UnixMilli()
	member := memberID()
	// TTL 比窗口多 1 小时：窗口内不 evict，过期后自动回收。
	ttl := window.Milliseconds() + time.Hour.Milliseconds()
	out, err := g.client.Do(ctx, "EVAL", sliding, "1", key,
		strconv.FormatInt(now, 10), strconv.FormatInt(window.Milliseconds(), 10),
		strconv.Itoa(limit), member, strconv.FormatInt(ttl, 10))
	if err != nil {
		return false, 0, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	list, ok := out.([]any)
	if !ok || len(list) < 3 {
		return false, 0, fmt.Errorf("quota: 脚本返回异常")
	}
	allowed := toInt(list[0]) == 1
	wait := time.Duration(toInt(list[1])) * time.Millisecond
	return allowed, wait, nil
}

// memberID 必须全局唯一：同一毫秒的并发请求若用相同 member，
// ZADD 会覆盖同一个 ZSET 元素，ZCARD 不增长，配额被并发打穿。
func memberID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return "ts:" + strconv.FormatInt(time.Now().UnixNano(), 10)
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
