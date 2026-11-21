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
	users    map[string]AdminUser
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		sessions: map[string]Session{},
		revoked:  map[string]bool{},
		failures: map[string]int{},
		users:    map[string]AdminUser{},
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

func (f *fakeStore) RecordAttempt(_ context.Context, subject, _ string, succeeded bool, _ time.Time) error {
	f.attempts++
	if !succeeded {
		f.failures[subject]++
	}
	return nil
}

func (f *fakeStore) CountFailures(_ context.Context, subject string, _ time.Time) (int, error) {
	return f.failures[subject], nil
}

func (f *fakeStore) Audit(_ context.Context, entry AuditEntry) error {
	f.audits = append(f.audits, entry.Action+"|"+entry.Target+"|"+entry.Result)
	return nil
}

func newTestAuth(t *testing.T) (*Auth, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	auth := NewAuth(store)
	if _, err := auth.Seed(context.Background(), "admin", "s3cret-pass"); err != nil {
		t.Fatalf("引导管理员失败: %v", err)
	}
	fixed := time.Unix(1_700_000_000, 0)
	auth.now = func() time.Time { return fixed }
	return auth, store
}

func TestSeedRejectsShortPassword(t *testing.T) {
	auth := NewAuth(newFakeStore())
	if _, err := auth.Seed(context.Background(), "admin", "short"); err == nil {
		t.Fatal("少于 8 位的口令必须拒绝")
	}
}

func TestLoginWrongPasswordRecordsFailure(t *testing.T) {
	auth, store := newTestAuth(t)
	if _, err := auth.Login(context.Background(), "admin", "wrong-pass", "1.1.1.1", "ua"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("错误口令应返回 ErrUnauthorized，实际 %v", err)
	}
	if store.failures["ip:1.1.1.1"] != 1 {
		t.Fatalf("失败次数应被记录，实际 %d", store.failures["ip:1.1.1.1"])
	}
}

func TestLoginStoresOnlyHash(t *testing.T) {
	auth, store := newTestAuth(t)
	res, err := auth.Login(context.Background(), "admin", "s3cret-pass", "1.1.1.1", "ua")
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
	res, _ := auth.Login(context.Background(), "admin", "s3cret-pass", "1.1.1.1", "ua")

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
	res, _ := auth.Login(context.Background(), "admin", "s3cret-pass", "1.1.1.1", "ua")

	// 时间前进超过会话有效期
	auth.now = func() time.Time { return time.Unix(1_700_000_000, 0).Add(SessionTTL + time.Minute) }
	if err := auth.Authorize(context.Background(), res.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("过期会话必须拒绝")
	}
}

func TestLoginRateLimitedAfterFailures(t *testing.T) {
	auth, _ := newTestAuth(t)
	for i := 0; i < MaxFailures; i++ {
		_, _ = auth.Login(context.Background(), "admin", "wrong-pass", "2.2.2.2", "ua")
	}
	if _, err := auth.Login(context.Background(), "admin", "s3cret-pass", "2.2.2.2", "ua"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("超过阈值必须返回 ErrTooManyAttempts，实际 %v", err)
	}
	// 用户名维度也被锁：换 IP 撞同一个账号必须继续拒，
	// 否则定向爆破只要换出口就能接着试。
	if _, err := auth.Login(context.Background(), "admin", "s3cret-pass", "3.3.3.3", "ua"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("同一账号换 IP 仍应被拦，实际 %v", err)
	}
	// 但别的账号不受牵连：打一个号不能把整个后台锁死（反代部署下的老问题）
	if _, err := auth.Login(context.Background(), "other", "x", "4.4.4.4", "ua"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("其他账号应正常走口令校验，实际 %v", err)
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

// AdminByUsername 供 Login 使用。
func (f *fakeStore) AdminByUsername(_ context.Context, username string) (AdminUser, error) {
	u, ok := f.users[username]
	if !ok {
		return AdminUser{}, ErrUnauthorized
	}
	return u, nil
}

// SeedAdmin 记录引导账号。
func (f *fakeStore) SeedAdmin(_ context.Context, username, hash string) (bool, error) {
	if len(f.users) > 0 {
		return false, nil
	}
	f.users[username] = AdminUser{ID: 1, Username: username, PasswordHash: hash, Status: "active"}
	return true, nil
}

// TouchAdminLogin 记录登录时间（测试不关心）。
func (f *fakeStore) TouchAdminLogin(_ context.Context, _ int, _ string, _ time.Time) error {
	return nil
}

// SessionAdminID 返回会话归属。
func (f *fakeStore) SessionAdminID(_ context.Context, hash string) (int, error) {
	if s, ok := f.sessions[hash]; ok {
		return s.AdminID, nil
	}
	return 0, nil
}

func TestLoginRequiresTOTPWhenEnabled(t *testing.T) {
	auth, store := newTestAuth(t)
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	u := store.users["admin"]
	u.TOTPSecret = secret
	store.users["admin"] = u

	if _, err := auth.Login(context.Background(), "admin", "s3cret-pass", "1.1.1.1", "ua"); !errors.Is(err, ErrTOTPRequired) {
		t.Fatalf("启用 TOTP 后无动态码应返回 ErrTOTPRequired，实际 %v", err)
	}
	if _, err := auth.LoginWithTOTP(context.Background(), "admin", "s3cret-pass", "000000", "1.1.1.1", "ua"); !errors.Is(err, ErrTOTPInvalid) {
		t.Fatalf("错误动态码应返回 ErrTOTPInvalid，实际 %v", err)
	}
	code, err := TOTPCode(secret, auth.now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.LoginWithTOTP(context.Background(), "admin", "s3cret-pass", code, "1.1.1.1", "ua"); err != nil {
		t.Fatalf("正确口令 + 动态码应登录: %v", err)
	}
}
