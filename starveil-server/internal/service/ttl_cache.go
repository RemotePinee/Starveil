package service

import (
	"context"
	"sync"
	"time"
)

type cacheEntry[V any] struct {
	val     V
	expires time.Time
}

type inflightCall[V any] struct {
	done chan struct{}
	gen  uint64
	val  V
	err  error
}

// ttlCache 为昂贵的只读聚合接口提供短时 TTL 缓存与并发请求合并（singleflight）。
//
// 错误结果不缓存；单次执行使用脱离调用方取消信号的受控超时上下文，避免某一个标签页
// 提前取消把已经在跑的全表聚合打断，导致重试时从头再来一遍。
type ttlCache[K comparable, V any] struct {
	mu       sync.Mutex
	ttl      time.Duration
	timeout  time.Duration
	maxItems int
	gen      uint64
	now      func() time.Time
	items    map[K]cacheEntry[V]
	flights  map[K]*inflightCall[V]
}

func newTTLCache[K comparable, V any](
	ttl, timeout time.Duration,
	now func() time.Time,
) *ttlCache[K, V] {
	return newBoundedTTLCache[K, V](ttl, timeout, 0, now)
}

func newBoundedTTLCache[K comparable, V any](
	ttl, timeout time.Duration,
	maxItems int,
	now func() time.Time,
) *ttlCache[K, V] {
	return &ttlCache[K, V]{
		ttl:      ttl,
		timeout:  timeout,
		maxItems: maxItems,
		now:      now,
		items:    make(map[K]cacheEntry[V]),
		flights:  make(map[K]*inflightCall[V]),
	}
}

func (c *ttlCache[K, V]) invalidateAll() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.gen++
	clear(c.items)
	c.mu.Unlock()
}

func (c *ttlCache[K, V]) get(
	ctx context.Context,
	key K,
	load func(context.Context) (V, error),
) (V, error) {
	if c == nil {
		return load(ctx)
	}
	now := c.now()
	c.mu.Lock()
	if entry, ok := c.items[key]; ok && now.Before(entry.expires) {
		c.mu.Unlock()
		return entry.val, nil
	}
	call, joining := c.flights[key]
	if !joining {
		call = &inflightCall[V]{done: make(chan struct{}), gen: c.gen}
		c.flights[key] = call
	}
	c.mu.Unlock()

	if !joining {
		go c.runFlight(ctx, key, call, load)
	}
	select {
	case <-call.done:
		return call.val, call.err
	case <-ctx.Done():
		var zero V
		return zero, ctx.Err()
	}
}

/*
 * getStale 是 stale-while-revalidate：有旧值就先返回旧值，同时后台刷新。
 */
func (c *ttlCache[K, V]) getStale(
	ctx context.Context,
	key K,
	load func(context.Context) (V, error),
) (V, error) {
	if c == nil {
		return load(ctx)
	}
	now := c.now()
	c.mu.Lock()
	entry, has := c.items[key]
	if has {
		if !now.Before(entry.expires) {
			if _, joining := c.flights[key]; !joining {
				call := &inflightCall[V]{done: make(chan struct{}), gen: c.gen}
				c.flights[key] = call
				go c.runFlight(context.WithoutCancel(ctx), key, call, load)
			}
		}
		c.mu.Unlock()
		return entry.val, nil
	}
	c.mu.Unlock()
	return c.get(ctx, key, load)
}

func (c *ttlCache[K, V]) runFlight(
	callerCtx context.Context,
	key K,
	call *inflightCall[V],
	load func(context.Context) (V, error),
) {
	defer close(call.done)
	fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(callerCtx), c.timeout)
	defer cancel()

	val, err := load(fetchCtx)
	call.val = val
	call.err = err

	c.mu.Lock()
	delete(c.flights, key)
	if err == nil && call.gen == c.gen {
		c.evictLocked(key)
		c.items[key] = cacheEntry[V]{
			val:     val,
			expires: c.now().Add(c.ttl),
		}
	}
	c.mu.Unlock()
}

func (c *ttlCache[K, V]) evictLocked(incoming K) {
	if c.maxItems <= 0 || len(c.items) < c.maxItems {
		return
	}
	if _, exists := c.items[incoming]; exists {
		return
	}
	now := c.now()
	for k, e := range c.items {
		if !now.Before(e.expires) {
			delete(c.items, k)
		}
	}
	if len(c.items) < c.maxItems {
		return
	}
	for k := range c.items {
		delete(c.items, k)
		break
	}
}
