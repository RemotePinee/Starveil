package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 设备登录的三条防线：单 IP 频控、同 IP 建号上限、老设备不受建号上限。
//
// 这里不接数据库：频控用内存 Store，建号上限由 fake 按 IP 计数。
// 要验的都不是「SQL 对不对」，而是「拦在哪一步、拦了之后有没有留下垃圾账号」。

// deviceAttempts 是 ratelimit.Store 的内存实现，只记每条记录的时间戳。
//
// 不自带时钟：Policy 是配额型（Limit/Window），判断只看窗口内的条数。
type deviceAttempts struct {
	mu      sync.Mutex
	records map[ratelimit.Key][]time.Time
}

func (d *deviceAttempts) AttemptStat(
	_ context.Context, key ratelimit.Key, since time.Time,
) (ratelimit.Stat, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	stat := ratelimit.Stat{}
	for _, at := range d.records[key] {
		if !at.Before(since) {
			stat.Total++
		}
	}
	return stat, nil
}

func (d *deviceAttempts) RecordAttempt(
	_ context.Context, key ratelimit.Key, _ bool, at time.Time,
) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.records == nil {
		d.records = make(map[ratelimit.Key][]time.Time)
	}
	d.records[key] = append(d.records[key], at)
	return nil
}

func (d *deviceAttempts) ClearAttempts(_ context.Context, key ratelimit.Key) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.records, key)
	return nil
}

// fakeDeviceRepo 只实现设备登录用到的方法。
//
// 嵌入 AccountRepo 接口而不是抄几十个方法：设备登录只该碰
// FindOrCreateByDevice* / SessionSaltAndName / Profile，哪天它多查了一次余额，
// 这里会因为 nil 接口 panic 而当场暴露。
type fakeDeviceRepo struct {
	AccountRepo

	bound  map[string]int64 // 已绑定的 token → 账号 id
	byIP   map[string]int   // 每个 IP 已经建过的号数
	nextID int64
}

func newFakeDevice() *fakeDeviceRepo {
	return &fakeDeviceRepo{bound: map[string]int64{}, byIP: map[string]int{}}
}

func (f *fakeDeviceRepo) FindOrCreateByDevice(_ context.Context, token string) (int64, error) {
	if id, ok := f.bound[token]; ok {
		return id, nil
	}
	f.nextID++
	f.bound[token] = f.nextID
	return f.nextID, nil
}

func (f *fakeDeviceRepo) FindOrCreateByDeviceIP(
	_ context.Context, token, ip string, limit int, _ time.Time,
) (int64, error) {
	if id, ok := f.bound[token]; ok {
		return id, nil
	}
	if f.byIP[ip] >= limit {
		return 0, mysql.ErrDeviceSignupLimited
	}
	f.byIP[ip]++
	return f.FindOrCreateByDevice(context.Background(), token)
}

func (f *fakeDeviceRepo) SessionSaltAndName(context.Context, int64) (string, string, error) {
	return "salt", "dev_token", nil
}

func (f *fakeDeviceRepo) Profile(context.Context, int64, time.Time) (account.Account, error) {
	return account.Account{}, nil
}

// tokenOf 生成一个合法长度（16–64）的 token；不同 i 必须是不同 token。
func tokenOf(i int) string { return fmt.Sprintf("token-%02d-abcdefghij", i) }

func newDeviceSvc(repo *fakeDeviceRepo, guard *ratelimit.Limiter) *AccountService {
	return &AccountService{
		repo:  repo,
		guard: guard,
		cool:  NewContentGuard(guard),
		now:   func() time.Time { return time.Unix(1763318400, 0) },
	}
}

// TestDeviceLoginThrottledByIP 验证同一 IP 10 秒内第二次设备登录被 429 拦下。
//
// 频控必须排在查库之前：先建号再报错，等于脚本每点一次照样落一个账号。
func TestDeviceLoginThrottledByIP(t *testing.T) {
	repo := newFakeDevice()
	svc := newDeviceSvc(repo, ratelimit.New(&deviceAttempts{}, nil))
	ctx := context.Background()

	if _, err := svc.DeviceLoginFrom(ctx, tokenOf(1), "1.2.3.4"); err != nil {
		t.Fatalf("第一次登录应放行: %v", err)
	}
	_, err := svc.DeviceLoginFrom(ctx, tokenOf(2), "1.2.3.4")
	var te *ThrottleError
	if !errors.As(err, &te) {
		t.Fatalf("同一 IP 连发必须被频控拦下（handler 据此回 429），实际 %v", err)
	}
	if !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("必须能被识别成限流错误，实际 %v", err)
	}
	if _, hit := repo.bound[tokenOf(2)]; hit {
		t.Fatal("被频控拦下的请求不能留下账号")
	}
	// 频控按 IP 计：另一个 IP 不该被前一个 IP 的额度挡住（否则全站共用一把钥匙）。
	if _, err := svc.DeviceLoginFrom(ctx, tokenOf(3), "5.6.7.8"); err != nil {
		t.Fatalf("另一个 IP 不该被挡: %v", err)
	}
}

// TestDeviceLoginSignupLimitPerIP 验证同 IP 建号超限后直接拒绝，且不再建号。
//
// guard 传 nil：本用例只验建号上限，别让 10 秒频控先把第二次登录挡掉
// （那样测到的就是频控而不是上限了）。
func TestDeviceLoginSignupLimitPerIP(t *testing.T) {
	repo := newFakeDevice()
	svc := newDeviceSvc(repo, nil)
	ctx := context.Background()

	for i := 0; i < deviceSignupLimit; i++ {
		if _, err := svc.DeviceLoginFrom(ctx, tokenOf(i), "1.2.3.4"); err != nil {
			t.Fatalf("第 %d 个新号不该被拦: %v", i+1, err)
		}
	}
	_, err := svc.DeviceLoginFrom(ctx, tokenOf(90), "1.2.3.4")
	if !errors.Is(err, ErrDeviceLoginLimited) {
		t.Fatalf("超过每小时建号上限必须拒绝登录，实际 %v", err)
	}
	if repo.byIP["1.2.3.4"] != deviceSignupLimit {
		t.Fatalf("超限的那次不能建号，实际建了 %d 个", repo.byIP["1.2.3.4"])
	}
	if _, hit := repo.bound[tokenOf(90)]; hit {
		t.Fatal("被建号上限拦下的请求不能留下账号")
	}
	// 上限按 IP 计：别的 IP 照常放行。
	if _, err := svc.DeviceLoginFrom(ctx, tokenOf(91), "5.6.7.8"); err != nil {
		t.Fatalf("另一个 IP 不该受前一个 IP 的建号额度影响: %v", err)
	}
}

// TestDeviceLoginExistingDeviceBypassesSignupLimit 验证老设备复登录不受建号上限。
//
// 换机、重装、卸载重登都不该被「这个 IP 建了太多号」挡住——
// 这条上限约束的是新建，不是登录。
func TestDeviceLoginExistingDeviceBypassesSignupLimit(t *testing.T) {
	repo := newFakeDevice()
	repo.bound[tokenOf(7)] = 42
	repo.byIP["1.2.3.4"] = deviceSignupLimit // 额度已经用满

	sess, err := newDeviceSvc(repo, nil).DeviceLoginFrom(context.Background(), tokenOf(7), "1.2.3.4")
	if err != nil {
		t.Fatalf("老设备复登录不该被建号上限拦住: %v", err)
	}
	if sess.AccountID != 42 {
		t.Fatalf("必须复用已绑定的账号，实际 %d", sess.AccountID)
	}
	if repo.nextID != 0 {
		t.Fatal("老设备复登录不能再建号")
	}
}

// TestDeviceLoginWithoutIPSkipsThrottle 验证空 IP 不会被折叠成「全站共用一把钥匙」。
//
// ratelimit 的 subjectOr 会把空 IP 变成 ip:unknown：真把空串交给 IP 维度，
// 10 秒里全站只放行一个人——比不设限更糟，一次批量刷就能把正常用户全挡在门外。
// 拿不到 IP 时宁可只留建号上限，也不能制造这把共享钥匙。
func TestDeviceLoginWithoutIPSkipsThrottle(t *testing.T) {
	svc := newDeviceSvc(newFakeDevice(), ratelimit.New(&deviceAttempts{}, nil))
	for i := 0; i < 3; i++ {
		if _, err := svc.DeviceLogin(context.Background(), tokenOf(i)); err != nil {
			t.Fatalf("没有 IP 时不该落到共享桶上（第 %d 次被拦: %v）", i+1, err)
		}
	}
}
