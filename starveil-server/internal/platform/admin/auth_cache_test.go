package admin

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type detailFakeStore struct {
	*fakeStore
	touchCalls atomic.Int32
	idCalls    atomic.Int32
}

func (s *detailFakeStore) TouchSessionDetail(
	ctx context.Context, hash string, now time.Time,
) (int, time.Time, bool, error) {
	s.touchCalls.Add(1)
	ok, err := s.fakeStore.TouchSession(ctx, hash, now)
	if !ok || err != nil {
		return 0, time.Time{}, false, err
	}
	sess := s.fakeStore.sessions[hash]
	return sess.AdminID, sess.ExpiresAt, true, nil
}

func (s *detailFakeStore) SessionAdminID(ctx context.Context, hash string) (int, error) {
	s.idCalls.Add(1)
	return s.fakeStore.SessionAdminID(ctx, hash)
}

func TestAuthorizeCachesBurstAndEvictsOnInvalidateOrExpiry(t *testing.T) {
	store := &detailFakeStore{fakeStore: newFakeStore()}
	auth := NewAuth(store)
	if _, err := auth.Seed(context.Background(), "admin", "s3cret-pass"); err != nil {
		t.Fatalf("引导管理员失败: %v", err)
	}
	cur := time.Unix(1_700_000_000, 0)
	auth.now = func() time.Time { return cur }

	res, err := auth.Login(context.Background(), "admin", "s3cret-pass", "1.1.1.1", "ua")
	if err != nil {
		t.Fatalf("登录失败: %v", err)
	}

	// 刚登录后并发请求应全部命中内存缓存，不打 TouchSession
	for range 8 {
		if err := auth.Authorize(context.Background(), res.Token); err != nil {
			t.Fatalf("预期鉴权通过: %v", err)
		}
		if id, err := auth.SessionAdminID(context.Background(), res.Token); err != nil || id != 1 {
			t.Fatalf("预期命中管理员 id=1，实际 (%d, %v)", id, err)
		}
	}
	if store.touchCalls.Load() != 0 || store.idCalls.Load() != 0 {
		t.Fatalf("突发请求不应重复落库: touch=%d id=%d", store.touchCalls.Load(), store.idCalls.Load())
	}

	// 超过 10s 缓存窗后回源一次
	cur = cur.Add(sessionCacheTTL + time.Second)
	if err := auth.Authorize(context.Background(), res.Token); err != nil {
		t.Fatalf("回源鉴权应通过: %v", err)
	}
	if store.touchCalls.Load() != 1 {
		t.Fatalf("缓存过期后应回源 1 次，实际 %d", store.touchCalls.Load())
	}

	// 即使在缓存窗内，只要触发改密/停用，InvalidateAdmin 必须立刻生效
	store.revoked[HashToken(res.Token)] = true
	auth.InvalidateAdmin(1)
	if err := auth.Authorize(context.Background(), res.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("吊销并驱逐后应立即拒绝，实际 %v", err)
	}

	// 登录新会话后时间跨过 expiresAt，即使仍在 10s 内也不得放行
	res2, err := auth.Login(context.Background(), "admin", "s3cret-pass", "1.1.1.1", "ua")
	if err != nil {
		t.Fatalf("二次登录失败: %v", err)
	}
	cur = res2.ExpiresAt.Add(time.Second)
	if err := auth.Authorize(context.Background(), res2.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("会话过期后应立刻拒绝，实际 %v", err)
	}
}
