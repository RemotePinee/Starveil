package admin

import (
	"context"
	"sync"
	"time"
)

const (
	sessionCacheTTL     = 10 * time.Second
	sessionCacheMaxSize = 1024
)

type cachedSession struct {
	adminID    int
	expiresAt  time.Time
	verifiedAt time.Time
}

// sessionCache 缓存在 TTL 窗口内已校验过的后台会话，避免页面并发加载时
// 每个 HTTP 请求都去抢同一行 admin_session 的排他锁。
//
// 登出、改密、停用/删除管理员时必须主动驱逐，不等待 TTL 自然过期。
type sessionCache struct {
	mu      sync.RWMutex
	entries map[string]cachedSession
}

func newSessionCache() *sessionCache {
	return &sessionCache{entries: make(map[string]cachedSession, 32)}
}

func (c *sessionCache) get(tokenHash string, now time.Time) (cachedSession, bool) {
	if c == nil || tokenHash == "" {
		return cachedSession{}, false
	}
	c.mu.RLock()
	e, ok := c.entries[tokenHash]
	c.mu.RUnlock()
	if !ok {
		return cachedSession{}, false
	}
	if now.After(e.expiresAt) || now.Before(e.verifiedAt) || now.Sub(e.verifiedAt) >= sessionCacheTTL {
		return cachedSession{}, false
	}
	return e, true
}

func (c *sessionCache) adminID(tokenHash string, now time.Time) (int, bool) {
	if e, ok := c.get(tokenHash, now); ok && e.adminID > 0 {
		return e.adminID, true
	}
	return 0, false
}

func (c *sessionCache) set(tokenHash string, adminID int, expiresAt, now time.Time) {
	if c == nil || tokenHash == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= sessionCacheMaxSize {
		for k, v := range c.entries {
			if now.After(v.expiresAt) || now.Sub(v.verifiedAt) >= sessionCacheTTL {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= sessionCacheMaxSize {
			clear(c.entries)
		}
	}
	c.entries[tokenHash] = cachedSession{
		adminID:    adminID,
		expiresAt:  expiresAt,
		verifiedAt: now,
	}
}

func (c *sessionCache) deleteToken(tokenHash string) {
	if c == nil || tokenHash == "" {
		return
	}
	c.mu.Lock()
	delete(c.entries, tokenHash)
	c.mu.Unlock()
}

func (c *sessionCache) invalidateAdmin(adminID int) {
	if c == nil || adminID <= 0 {
		return
	}
	c.mu.Lock()
	for k, v := range c.entries {
		if v.adminID == adminID {
			delete(c.entries, k)
		}
	}
	c.mu.Unlock()
}

// SessionTouchDetailStore 是 AdminAuthStore 可选提供的精细会话校验接口，
// 一次查询同时拿回管理员归属与真实 expires_at，配合内存缓存消除并发心跳写锁。
// SessionTouchDetailStore 是 AdminAuthStore 可选提供的精细会话校验接口，
// 一次查询同时拿回管理员归属与真实 expires_at，配合内存缓存消除并发心跳写锁。
type SessionTouchDetailStore interface {
	TouchSessionDetail(ctx context.Context, tokenHash string, now time.Time) (adminID int, expiresAt time.Time, ok bool, err error)
}

func (a *Auth) authorizeCached(ctx context.Context, raw string) error {
	now := a.now()
	hash := HashToken(raw)
	if _, ok := a.cache.get(hash, now); ok {
		return nil
	}
	if detailStore, ok := a.store.(SessionTouchDetailStore); ok {
		adminID, expiresAt, valid, err := detailStore.TouchSessionDetail(ctx, hash, now)
		if err != nil {
			return err
		}
		if !valid {
			a.cache.deleteToken(hash)
			return ErrUnauthorized
		}
		a.cache.set(hash, adminID, expiresAt, now)
		return nil
	}
	ok, err := a.store.TouchSession(ctx, hash, now)
	if err != nil {
		return err
	}
	if !ok {
		a.cache.deleteToken(hash)
		return ErrUnauthorized
	}
	a.cache.set(hash, 0, now.Add(SessionTTL), now)
	return nil
}
