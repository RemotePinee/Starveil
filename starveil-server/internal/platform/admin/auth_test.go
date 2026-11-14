package admin

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeStore 是内存实现，用来验证鉴权策略本身（不依赖 MySQL）。
type fakeStore struct {
	sessions map[string]Session
	revoked  map[string]bool
	failures map[string]int
	attempts int
	audits   []string
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		sessions: map[string]Session{},
		revoked:  map[string]bool{},
		failures: map[string]int{},
	}
}

func (f *fakeStore) CreateSession(_ context.Context, s Session) error {
	f.sessions[s.TokenHash] = s
	return nil
}

func (f *fakeStore) TouchSession(_ context.Context, hash string, now time.Time) (bool, error) {
	s, ok := f.sessions[hash]
	if !ok || f.revoked[hash] || s.ExpiresAt.Before(now) {
		return false, nil
	}
	return true, nil
}

func (f *fakeStore) RevokeSession(_ context.Context, hash string) error {
	f.revoked[hash] = true
	return nil
}

func (f *fakeStore) RecordAttempt(_ context.Context, ip string, succeeded bool, _ time.Time) error {
	f.attempts++
	if !succeeded {
		f.failures[ip]++
	}
	return nil
}

func (f *fakeStore) CountFailures(_ context.Context, ip string, _ time.Time) (int, error) {
	return f.failures[ip], nil
}

func (f *fakeStore) Audit(_ context.Context, action, target, result, _, _ string) error {
	f.audits = append(f.audits, action+"|"+target+"|"+result)
	return nil
}

func newTestAuth(t *testing.T) (*Auth, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	auth, err := NewAuth("s3cret-pass", store)
	if err != nil {
		t.Fatalf("构造鉴权器失败: %v", err)
	}
	fixed := time.Unix(1_700_000_000, 0)
	auth.now = func() time.Time { return fixed }
	return auth, store
}

func TestNewAuthRejectsShortPassword(t *testing.T) {
	if _, err := NewAuth("short", newFakeStore()); err == nil {
		t.Fatal("少于 8 位的口令必须拒绝构造")
	}
}

func TestLoginWrongPasswordRecordsFailure(t *testing.T) {
	auth, store := newTestAuth(t)
	if _, err := auth.Login(context.Background(), "wrong-pass", "1.1.1.1", "ua"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("错误口令应返回 ErrUnauthorized，实际 %v", err)
	}
	if store.failures["1.1.1.1"] != 1 {
		t.Fatalf("失败次数应被记录，实际 %d", store.failures["1.1.1.1"])
	}
}

func TestLoginStoresOnlyHash(t *testing.T) {
	auth, store := newTestAuth(t)
	res, err := auth.Login(context.Background(), "s3cret-pass", "1.1.1.1", "ua")
	if err != nil {
		t.Fatalf("正确口令应签发令牌: %v", err)
	}
	if res.Token == "" || len(res.Token) < 32 {
		t.Fatalf("令牌熵不足: %q", res.Token)
	}
	if _, exists := store.sessions[res.Token]; exists {
		t.Fatal("不得以令牌原文作为键落库")
	}
	if _, exists := store.sessions[HashToken(res.Token)]; !exists {
		t.Fatal("应以令牌哈希落库")
	}
}

func TestAuthorizeAfterLogoutFails(t *testing.T) {
	auth, _ := newTestAuth(t)
	res, _ := auth.Login(context.Background(), "s3cret-pass", "1.1.1.1", "ua")

	if err := auth.Authorize(context.Background(), res.Token); err != nil {
		t.Fatalf("登录后应可访问: %v", err)
	}
	if err := auth.Logout(context.Background(), res.Token); err != nil {
		t.Fatalf("登出失败: %v", err)
	}
	if err := auth.Authorize(context.Background(), res.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("登出后令牌必须立即失效")
	}
}

func TestAuthorizeRejectsExpiredSession(t *testing.T) {
	auth, _ := newTestAuth(t)
	res, _ := auth.Login(context.Background(), "s3cret-pass", "1.1.1.1", "ua")

	// 时间前进超过会话有效期
	auth.now = func() time.Time { return time.Unix(1_700_000_000, 0).Add(SessionTTL + time.Minute) }
	if err := auth.Authorize(context.Background(), res.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("过期会话必须拒绝")
	}
}

func TestLoginRateLimitedAfterFailures(t *testing.T) {
	auth, _ := newTestAuth(t)
	for i := 0; i < MaxFailures; i++ {
		_, _ = auth.Login(context.Background(), "wrong-pass", "2.2.2.2", "ua")
	}
	if _, err := auth.Login(context.Background(), "s3cret-pass", "2.2.2.2", "ua"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("超过阈值必须返回 ErrTooManyAttempts，实际 %v", err)
	}
	// 其他 IP 不受影响
	if _, err := auth.Login(context.Background(), "s3cret-pass", "3.3.3.3", "ua"); err != nil {
		t.Fatalf("其他 IP 不应被牵连: %v", err)
	}
}

func TestTokenHashIsStable(t *testing.T) {
	a := HashToken("abc")
	b := HashToken("abc")
	if a != b || len(a) != 64 {
		t.Fatalf("哈希应稳定且为 64 位十六进制: %q %q", a, b)
	}
	if a == HashToken("abd") {
		t.Fatal("不同令牌不能产生相同哈希")
	}
}
