package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// fakeRedeemRepo 只实现兑换用到的方法。
//
// 嵌入 AccountRepo 接口而不是抄 50 多个方法：兑换链路只该碰 PlanByID / RedeemPlan，
// 哪天它偷偷多查了一次余额，这里会因为 nil 接口 panic 而当场暴露。
type fakeRedeemRepo struct {
	AccountRepo

	plan    mysql.PlanPrice
	planErr error
	balance float64
	err     error

	calls    int
	gotAcct  int64
	gotPlan  mysql.PlanPrice
	settings map[string]int
}

func (f *fakeRedeemRepo) SettingInt(_ context.Context, key string, def int) (int, error) {
	if v, ok := f.settings[key]; ok {
		return v, nil
	}
	return def, nil
}

func (f *fakeRedeemRepo) PlanByID(context.Context, int) (mysql.PlanPrice, error) {
	return f.plan, f.planErr
}

func (f *fakeRedeemRepo) RedeemPlan(
	_ context.Context, accountID int64, plan mysql.PlanPrice, _ time.Time,
) (float64, error) {
	f.calls++
	f.gotAcct, f.gotPlan = accountID, plan
	return f.balance, f.err
}

// redeemable 是一档可兑换的月卡：30 天 / 归入 3 组 / 500 积分。
func redeemable() mysql.PlanPrice {
	return mysql.PlanPrice{
		ID: 7, GroupID: 3, Period: "month", Days: 30, PriceCents: 3000, PointsPrice: 500,
	}
}

func newRedeemSvc(repo *fakeRedeemRepo) *AccountService {
	return &AccountService{
		repo: repo,
		cool: NewContentGuard(nil), // 不接库：冷却一律放行
		now:  func() time.Time { return time.Unix(1763318400, 0) },
	}
}

// TestRedeemPlanUsesServerPlan 断言扣多少积分、发多少天全部来自那条 member_plan。
//
// 客户端只传 plan_id。任何一项（积分价、天数、归组）取自请求参数，
// 就等于让用户自己定价、自己发会员。
func TestRedeemPlanUsesServerPlan(t *testing.T) {
	repo := &fakeRedeemRepo{plan: redeemable(), balance: 1500}
	balance, err := newRedeemSvc(repo).RedeemPlan(context.Background(), 10086, 7)
	if err != nil {
		t.Fatalf("正常兑换不该失败: %v", err)
	}
	if balance != 1500 {
		t.Fatalf("应返回兑换后的余额，实际 %v", balance)
	}
	if repo.calls != 1 || repo.gotAcct != 10086 {
		t.Fatalf("仓库调用次数/账号不对: calls=%d acct=%d", repo.calls, repo.gotAcct)
	}
	if repo.gotPlan.PointsPrice != 500 || repo.gotPlan.Days != 30 || repo.gotPlan.GroupID != 3 {
		t.Fatalf("交给仓库的套餐必须与库里一致: %+v", repo.gotPlan)
	}
}

// TestRedeemPlanRejectsMemberDisabled 防止后台关闭会员体系后仍能拿积分兑换会员。
func TestRedeemPlanRejectsMemberDisabled(t *testing.T) {
	repo := &fakeRedeemRepo{
		plan:     redeemable(),
		balance:  1500,
		settings: map[string]int{"member_enabled": 0},
	}
	_, err := newRedeemSvc(repo).RedeemPlan(context.Background(), 10086, 7)
	if !errors.Is(err, ErrMemberDisabled) {
		t.Fatalf("会员体系关闭时应拒绝兑换，实际 %v", err)
	}
	if repo.calls != 0 {
		t.Fatalf("拒绝后不应调用仓库兑换，实际 %d 次", repo.calls)
	}
}

// TestRedeemPlanRejectsBadIDs 挡住没有账号或没传 plan_id 的兑换。
func TestRedeemPlanRejectsBadIDs(t *testing.T) {
	cases := []struct {
		name      string
		accountID int64
		planID    int
	}{
		{"没有账号", 0, 7},
		{"没传 plan_id", 10086, 0},
		{"plan_id 为负", 10086, -1},
	}
	for _, c := range cases {
		repo := &fakeRedeemRepo{plan: redeemable()}
		_, err := newRedeemSvc(repo).RedeemPlan(context.Background(), c.accountID, c.planID)
		if !errors.Is(err, ErrWeakInput) {
			t.Fatalf("%s：期望 ErrWeakInput，实际 %v", c.name, err)
		}
		if repo.calls != 0 {
			t.Fatalf("%s：参数非法时不能动积分", c.name)
		}
	}
}

// TestRedeemPlanRejectsNotRedeemable 覆盖 points_price = 0。
//
// 0 的语义是「这档只卖现金」：不能让用户用 0 积分换到会员，
// 也不能回「套餐不存在」——套餐明明还在，只是不给积分换。
func TestRedeemPlanRejectsNotRedeemable(t *testing.T) {
	plan := redeemable()
	plan.PointsPrice = 0
	repo := &fakeRedeemRepo{plan: plan}
	_, err := newRedeemSvc(repo).RedeemPlan(context.Background(), 10086, 7)
	if !errors.Is(err, ErrPlanNotRedeemable) {
		t.Fatalf("期望 ErrPlanNotRedeemable，实际 %v", err)
	}
	if repo.calls != 0 {
		t.Fatal("不可兑换的套餐不能进扣分流程")
	}
}

// TestRedeemPlanRejectsUnavailable 覆盖「不存在/已下架」与脏套餐（0 天、没归组）。
//
// PlanByID 用 status='published' 过滤，所以不存在与已下架在仓库层都是 ErrNotFound；
// 服务层对它们只做一件事：让客户端刷新价目表。
func TestRedeemPlanRejectsUnavailable(t *testing.T) {
	badPlan := []struct {
		name string
		plan mysql.PlanPrice
	}{
		{"没有天数", mysql.PlanPrice{ID: 7, GroupID: 3, PointsPrice: 500}},
		{"没有归组", mysql.PlanPrice{ID: 7, Days: 30, PointsPrice: 500}},
	}
	for _, c := range badPlan {
		repo := &fakeRedeemRepo{plan: c.plan}
		_, err := newRedeemSvc(repo).RedeemPlan(context.Background(), 10086, 7)
		if !errors.Is(err, ErrPlanUnavailable) {
			t.Fatalf("%s：期望 ErrPlanUnavailable，实际 %v", c.name, err)
		}
		if repo.calls != 0 {
			t.Fatalf("%s：脏套餐不能进扣分流程", c.name)
		}
	}

	repo := &fakeRedeemRepo{planErr: mysql.ErrNotFound}
	_, err := newRedeemSvc(repo).RedeemPlan(context.Background(), 10086, 99)
	if !errors.Is(err, ErrPlanUnavailable) {
		t.Fatalf("套餐不存在/下架期望 ErrPlanUnavailable，实际 %v", err)
	}
}

// TestRedeemPlanInsufficientPoints 把仓库的「扣不动」翻成业务错误。
//
// 必须归一：mysql.ErrInsufficientPoints 的文案带「mysql:」前缀，
// 直接回给用户就是一句机房黑话；两者 handler 都映射到 400，语义也对得上。
func TestRedeemPlanInsufficientPoints(t *testing.T) {
	repo := &fakeRedeemRepo{plan: redeemable(), err: mysql.ErrInsufficientPoints}
	_, err := newRedeemSvc(repo).RedeemPlan(context.Background(), 10086, 7)
	if !errors.Is(err, ErrInsufficientPoints) {
		t.Fatalf("期望 ErrInsufficientPoints，实际 %v", err)
	}
}

// TestRedeemPlanRepoGuardSurfaces 是两处判断不同步时的兜底：
// 仓库层拒了（积分价 0），服务层也要把它还原成业务错误，而不是 500。
func TestRedeemPlanRepoGuardSurfaces(t *testing.T) {
	repo := &fakeRedeemRepo{plan: redeemable(), err: mysql.ErrPlanNotRedeemable}
	_, err := newRedeemSvc(repo).RedeemPlan(context.Background(), 10086, 7)
	if !errors.Is(err, ErrPlanNotRedeemable) {
		t.Fatalf("期望 ErrPlanNotRedeemable，实际 %v", err)
	}
}

// TestRedeemPlanInternalError 保证真故障仍然是内部错误（handler 回 9500 并记日志），
// 不会被上面的归一逻辑误判成「积分不足」这种用户能自己解决的事。
func TestRedeemPlanInternalError(t *testing.T) {
	repo := &fakeRedeemRepo{plan: redeemable(), err: errors.New("dial tcp 127.0.0.1:3306")}
	_, err := newRedeemSvc(repo).RedeemPlan(context.Background(), 10086, 7)
	if err == nil {
		t.Fatal("数据库故障必须报错")
	}
	if errors.Is(err, ErrInsufficientPoints) || errors.Is(err, ErrPlanUnavailable) {
		t.Fatalf("故障不能伪装成业务错误: %v", err)
	}
}

// TestRedeemPlanThrottled 验证同一账号 10 秒内第二次兑换被拒。
//
// 复用下单的冷却桶：兑换也会扣分、改到期时间，连点的代价比下单更直接
// （第一笔扣完分，第二笔可能因为余额刚好够而再扣一次）。
// 文案要换成「兑换」口径，用户点的是积分兑换，不该看到「下单太频繁」。
func TestRedeemPlanThrottled(t *testing.T) {
	now := time.Now()
	svc := &AccountService{
		repo: &fakeRedeemRepo{plan: redeemable(), balance: 100},
		cool: NewContentGuard(ratelimit.New(&memStore{}, nil).WithClock(func() time.Time { return now })),
		now:  func() time.Time { return now },
	}
	if _, err := svc.RedeemPlan(context.Background(), 10086, 7); err != nil {
		t.Fatalf("第一次兑换应放行: %v", err)
	}
	_, err := svc.RedeemPlan(context.Background(), 10086, 7)
	var te *ContentThrottleError
	if !errors.As(err, &te) {
		t.Fatalf("第二次兑换应被冷却拦下，实际 %v", err)
	}
	if te.UserMessage() != "兑换太频繁，请 10 秒后再试" {
		t.Fatalf("429 文案必须是兑换口径，实际 %q", te.UserMessage())
	}
}

// TestRedeemPlanTwiceSamePlan 是续费的正面用例：同账号对同一档连续兑换两次都成功。
//
// 仓库把流水单号写成 plan:<套餐id>:<纳秒>，绕开了 uk_award(account_id, reason, ref)；
// 这一层验的是「两次都放行、都进扣分流程」。fake 不判重，所以撞键那次要由
// repo/mysql 的 TestPlanRedeemRefIsUniqueAndTraceable 挡住，两处一起才完整。
func TestRedeemPlanTwiceSamePlan(t *testing.T) {
	repo := &fakeRedeemRepo{plan: redeemable(), balance: 1000}
	svc := newRedeemSvc(repo)
	for i := 0; i < 2; i++ {
		if _, err := svc.RedeemPlan(context.Background(), 10086, 7); err != nil {
			t.Fatalf("第 %d 次兑换同一档不该失败: %v", i+1, err)
		}
	}
	if repo.calls != 2 || repo.gotPlan.ID != 7 {
		t.Fatalf("两次兑换都要按同一档进扣分流程，实际 calls=%d plan=%+v", repo.calls, repo.gotPlan)
	}
}
