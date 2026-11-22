package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
)

// registerRepo 只实现注册前置判定会碰到的两个方法；成功落库路径由 handler 集成测试覆盖。
type registerRepo struct {
	AccountRepo

	modes       string
	codeOK      bool
	verifyCalls int
}

func (f *registerRepo) SettingString(_ context.Context, key, def string) (string, error) {
	if key == "register_modes" {
		return f.modes, nil
	}
	return def, nil
}

func (f *registerRepo) VerifySmsCodeGuarded(context.Context, string, string, string) (bool, error) {
	f.verifyCalls++
	return f.codeOK, nil
}

func newRegisterSvc(repo *registerRepo) *AccountService {
	lim := ratelimit.New(&deviceAttempts{}, nil)
	return &AccountService{
		repo:  repo,
		guard: lim,
		cool:  NewContentGuard(lim),
		now:   func() time.Time { return time.Unix(1763318400, 0) },
	}
}

// TestRegisterPhoneModeRequiresSmsCode 钉住手机号注册的验证码校验。
//
// register_modes 含 phone 时，手机号不能只凭口令落库；否则关掉账号注册后，
// 攻击者仍可直接 POST 一个手机号注册成功。
func TestRegisterPhoneModeRequiresSmsCode(t *testing.T) {
	repo := &registerRepo{modes: `["phone"]`}
	svc := newRegisterSvc(repo)

	_, err := svc.Register(context.Background(), "13800138000", "password123", "000000", "1.2.3.4")
	if !errors.Is(err, ErrBadSmsCode) {
		t.Fatalf("错误验证码应返回 ErrBadSmsCode，实际 %v", err)
	}
	if repo.verifyCalls != 1 {
		t.Fatalf("应校验一次验证码，实际 %d", repo.verifyCalls)
	}
}

// TestRegisterAccountModeClosed 防止后台只开手机号后，普通用户名仍能绕过设置注册。
func TestRegisterAccountModeClosed(t *testing.T) {
	repo := &registerRepo{modes: `["phone"]`, codeOK: true}
	svc := newRegisterSvc(repo)

	_, err := svc.Register(context.Background(), "alice", "password123", "", "1.2.3.4")
	if !errors.Is(err, ErrWeakInput) {
		t.Fatalf("账号注册关闭时应返回 ErrWeakInput，实际 %v", err)
	}
	if repo.verifyCalls != 0 {
		t.Fatalf("非手机号不应查验证码，实际 %d 次", repo.verifyCalls)
	}
}
