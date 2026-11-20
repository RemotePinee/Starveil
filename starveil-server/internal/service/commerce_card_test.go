package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 卡密核销的频控、后台特批补发、提现取整。
//
// 与 commerce_test.go 分开是因为那个文件已经接近 450 行的硬闸门（测试也计数）；
// 这里三块都属于"入口处的防守/人工放行"，与定价建单的主流程互不影响。

// fakeCardRepo 只实现卡密核销用到的那个方法。
//
// 嵌入 AccountRepo：其余方法被调用时会因 nil 接口 panic，正好暴露"核销链路
// 偷偷多了个依赖"。
type fakeCardRepo struct {
	AccountRepo
	kind    string
	value   int
	expires time.Time
	err     error
	calls   int
	gotPwd  string
}

func (f *fakeCardRepo) RedeemCard(
	_ context.Context, _ int64, _ string, pwd string, _ time.Time,
) (string, int, time.Time, error) {
	f.calls++
	f.gotPwd = pwd
	if f.kind == "" {
		f.kind = "vip"
	}
	return f.kind, f.value, f.expires, f.err
}

// newCardSvc 构造一条接了内存 limiter 的核销链路：冷却与失败计数共用同一个 store。
func newCardSvc(repo AccountRepo, store ratelimit.Store, now func() time.Time) *AccountService {
	lim := ratelimit.New(store, nil).WithClock(now)
	return &AccountService{repo: repo, guard: lim, cool: NewContentGuard(lim), now: now}
}

// TestCardCooldownWindow 锁住核销冷却是 10 秒。
//
// 窗口来自 cooldownWindow 的兜底档（throttle.go）：那个函数不认识卡密的 scope 时
// 落到默认档，所以这条用例把"默认档必须是 10 秒"钉住——改一次兜底值就会顺带
// 改掉卡密核销的冷却，而改动的人根本不会想到它。
func TestCardCooldownWindow(t *testing.T) {
	if got := cooldownWindow(scopeCooldownCard); got != 10*time.Second {
		t.Fatalf("卡密核销冷却应为 10 秒（与下单同档），实际 %v", got)
	}
}

// TestRedeemCardThrottled 验证同一账号 10 秒内第二次核销被 429 拦下。
//
// 频控必须在查库之前：核销会写订单、改到期时间，脚本连点既能刷脏单，
// 也能把"换一张卡再试"变成批量探测口令。
func TestRedeemCardThrottled(t *testing.T) {
	now := time.Now()
	repo := &fakeCardRepo{value: 30, expires: now.AddDate(0, 0, 30)}
	svc := newCardSvc(repo, &memStore{}, func() time.Time { return now })

	if _, _, _, err := svc.RedeemCard(context.Background(), 10086, "C1", "pwd", "1.2.3.4"); err != nil {
		t.Fatalf("第一次核销应放行: %v", err)
	}
	_, _, _, err := svc.RedeemCard(context.Background(), 10086, "C2", "pwd", "1.2.3.4")
	var cool *ContentThrottleError
	if !errors.As(err, &cool) {
		t.Fatalf("10 秒内第二次核销应被冷却拦下，实际 %v", err)
	}
	if repo.calls != 1 {
		t.Fatalf("被拦下的那次不该落到仓库，实际调用 %d 次", repo.calls)
	}
}

// TestRedeemCardLocksAfterRepeatedFailures 验证「1 分钟内输错 5 次就暂停」。
//
// 冷却挡不住"每 10 秒试一次"的慢速爆破：卡号印在卡上、口令空间不大，慢慢试就是
// 可行的攻击面。每轮把时钟推 11 秒，单独验失败计数那一层。
func TestRedeemCardLocksAfterRepeatedFailures(t *testing.T) {
	now := time.Now()
	repo := &fakeCardRepo{err: mysql.ErrCardPasswordWrong}
	svc := newCardSvc(repo, &memStore{}, func() time.Time { return now })

	for i := 0; i < cardFailLimit; i++ {
		_, _, _, err := svc.RedeemCard(context.Background(), 10086, "C1", "wrong", "1.2.3.4")
		if !errors.Is(err, ErrCardInvalid) {
			t.Fatalf("第 %d 次输错应回卡密无效，实际 %v", i+1, err)
		}
		now = now.Add(11 * time.Second) // 越过 10 秒冷却，只验失败计数
	}
	_, _, _, err := svc.RedeemCard(context.Background(), 10086, "C1", "wrong", "1.2.3.4")
	var too *ThrottleError
	if !errors.As(err, &too) {
		t.Fatalf("输错 %d 次后必须暂停核销，实际 %v", cardFailLimit, err)
	}
	var cool *ContentThrottleError
	if errors.As(err, &cool) {
		t.Fatal("这一层是失败计数，不该落成冷却错误（两者给用户的文案不同）")
	}
	if repo.calls != cardFailLimit {
		t.Fatalf("被失败计数拦下的那次不该落到仓库，实际调用 %d 次", repo.calls)
	}
}

// TestRedeemCardUsedCardIsNotAGuess 验证「卡已用过」不计入失败次数。
//
// 已用过的卡不是在猜口令：用户可能只是重复点了一次。把它算进失败次数，
// 手滑的正常用户会被锁一分钟，而攻击者一点成本都没多付。
func TestRedeemCardUsedCardIsNotAGuess(t *testing.T) {
	now := time.Now()
	repo := &fakeCardRepo{err: mysql.ErrCardUsed}
	svc := newCardSvc(repo, &memStore{}, func() time.Time { return now })

	for i := 0; i < cardFailLimit+2; i++ {
		if _, _, _, err := svc.RedeemCard(context.Background(), 10086, "C1", "pwd", "1.2.3.4"); !errors.Is(err, ErrCardInvalid) {
			t.Fatalf("已用过的卡应回卡密无效，实际 %v", err)
		}
		now = now.Add(11 * time.Second)
	}
	var too *ThrottleError
	if _, _, _, err := svc.RedeemCard(context.Background(), 10086, "C1", "pwd", "1.2.3.4"); errors.As(err, &too) {
		t.Fatal("重复提交已用过的卡不该触发失败锁定")
	}
}

// TestRedeemCardSuccessResetsFailures 验证核销成功后失败计数清零。
//
// 不清零的话，零散输错几次的用户会被永久压在"错误次数过多"上：
// 窗口是滑动的，等他下次真拿到新卡时，旧失败还躺在窗口边缘。
func TestRedeemCardSuccessResetsFailures(t *testing.T) {
	now := time.Now()
	repo := &fakeCardRepo{err: mysql.ErrCardPasswordWrong}
	svc := newCardSvc(repo, &memStore{}, func() time.Time { return now })

	for i := 0; i < cardFailLimit-1; i++ {
		if _, _, _, err := svc.RedeemCard(context.Background(), 10086, "C1", "wrong", "1.2.3.4"); !errors.Is(err, ErrCardInvalid) {
			t.Fatalf("第 %d 次输错应回卡密无效，实际 %v", i+1, err)
		}
		now = now.Add(11 * time.Second)
	}
	repo.err, repo.value, repo.expires = nil, 30, now.AddDate(0, 0, 30)
	if _, _, _, err := svc.RedeemCard(context.Background(), 10086, "C1", "right", "1.2.3.4"); err != nil {
		t.Fatalf("口令正确时应核销成功: %v", err)
	}
	repo.err = mysql.ErrCardPasswordWrong
	now = now.Add(11 * time.Second)
	if _, _, _, err := svc.RedeemCard(context.Background(), 10086, "C1", "wrong", "1.2.3.4"); !errors.Is(err, ErrCardInvalid) {
		t.Fatalf("成功核销后计数应清零，这一次仍是普通的卡密无效，实际 %v", err)
	}
}

// fakeForceSettleRepo 实现 forceSettleRepo，用来验服务层的错误分流。
type fakeForceSettleRepo struct {
	AdminManageRepo
	applied     bool
	err         error
	gotOperator string
}

func (f *fakeForceSettleRepo) ForceSettleClosed(
	_ context.Context, _, _, operator string, _ time.Time,
) (bool, error) {
	f.gotOperator = operator
	return f.applied, f.err
}

// TestForceSettleMapsRejectedState 验证"状态不允许"回 400 而不是 500。
//
// 运营看到的是"订单当前状态为 refunded"这种能直接行动的话；归 500 会让他以为
// 系统坏了，反复重试同一条本来就不该补发的单。
func TestForceSettleMapsRejectedState(t *testing.T) {
	svc := &AdminManageService{
		repo: &fakeForceSettleRepo{
			err: fmt.Errorf("订单 SF1 当前状态为 refunded: %w", mysql.ErrForceSettleRejected),
		},
		now: time.Now,
	}
	_, err := svc.ForceSettle(context.Background(), "SF1", "", "")
	var invalid InvalidInput
	if !errors.As(err, &invalid) {
		t.Fatalf("状态不允许应回参数错误，实际 %v", err)
	}
	if strings.Contains(err.Error(), "mysql:") {
		t.Fatalf("给运营的文案不该带仓库前缀: %v", err)
	}
}

// fakeAdminRepo 实现 AdminManageRepo 但**没有**补发能力：用来验类型断言失败时的报错。
type fakeAdminRepo struct {
	AdminManageRepo
}

// TestForceSettleNeedsCapability 验证装配不支持时明确报错，而不是静默"没补发"。
//
// 服务层用类型断言取能力（不扩 AdminManageRepo，免得所有 fake 连锁改动），
// 换成一个没有该方法的对象时必须报错——静默返回 applied=false 会让运营
// 以为"订单已经处理过"，而实际上一次都没补发。
func TestForceSettleNeedsCapability(t *testing.T) {
	svc := &AdminManageService{repo: &fakeAdminRepo{}, now: time.Now}
	if _, err := svc.ForceSettle(context.Background(), "SF1", "", ""); err == nil {
		t.Fatal("仓库没有补发能力时必须报错")
	}
}

// TestForceSettleDefaultsOperator 验证 operator 不为空：审计里要能看出是人工放行。
func TestForceSettleDefaultsOperator(t *testing.T) {
	repo := &fakeForceSettleRepo{applied: true}
	svc := &AdminManageService{repo: repo, now: func() time.Time { return time.Unix(1763318400, 0) }}
	applied, err := svc.ForceSettle(context.Background(), " SF1 ", "T1", "")
	if err != nil || !applied {
		t.Fatalf("正常补发应成功: applied=%v err=%v", applied, err)
	}
	if repo.gotOperator != "admin" {
		t.Fatalf("operator 为空时应落 admin，实际 %q", repo.gotOperator)
	}
}

// TestForceSettleRejectsEmptyOrderNo 验证空单号在服务层就被挡掉。
func TestForceSettleRejectsEmptyOrderNo(t *testing.T) {
	svc := &AdminManageService{repo: &fakeForceSettleRepo{applied: true}, now: time.Now}
	_, err := svc.ForceSettle(context.Background(), "   ", "", "")
	var invalid InvalidInput
	if !errors.As(err, &invalid) {
		t.Fatalf("空单号应回参数错误，实际 %v", err)
	}
}

// fakeWithdrawRepo 只实现提现用到的三个方法。
type fakeWithdrawRepo struct {
	AccountRepo
	minYuan, goldPerYuan int
	points               float64
	created              []mysql.WithdrawRow
}

func (f *fakeWithdrawRepo) SettingInt(_ context.Context, key string, _ int) (int, error) {
	if key == "gold_per_yuan" {
		return f.goldPerYuan, nil
	}
	return f.minYuan, nil
}

func (f *fakeWithdrawRepo) Profile(_ context.Context, id int64, _ time.Time) (account.Account, error) {
	return account.Account{ID: id, Points: f.points}, nil
}

func (f *fakeWithdrawRepo) CreateWithdraw(_ context.Context, w mysql.WithdrawRow) (int64, error) {
	f.created = append(f.created, w)
	return int64(len(f.created)), nil
}

// TestApplyWithdrawFloorsPoints 锁住"提现扣的是整积分"。
//
// 1.55 元 × 10 = 15.5 分：半积分落进流水后，"为什么扣了 15.5"对用户和客服都
// 解释不清，而它只能靠下次提现凑整。向下取整是"宁少不多"——那半分是用户的。
func TestApplyWithdrawFloorsPoints(t *testing.T) {
	repo := &fakeWithdrawRepo{minYuan: 1, goldPerYuan: 10, points: 1000}
	svc := &AccountService{repo: repo, cool: NewContentGuard(nil), now: time.Now}

	if _, err := svc.ApplyWithdraw(context.Background(), mysql.WithdrawRow{
		AccountID: 1, Amount: 1.55, Method: "alipay", AccountInfo: "a@b.c", Realname: "张三",
	}); err != nil {
		t.Fatalf("正常提现应成功: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("应落一条提现单，实际 %d 条", len(repo.created))
	}
	if got := repo.created[0].Points; got != 15 {
		t.Fatalf("1.55 元应按整积分扣 15 分，实际 %v", got)
	}
}

// 单码模型：card_pwd 为空也必须允许核销，仓储层按"stored pwd 是否为空"决定。
func TestRedeemCardSingleCodeAllowsEmptyPassword(t *testing.T) {
	now := time.Now()
	repo := &fakeCardRepo{value: 30, expires: now.AddDate(0, 0, 30)}
	svc := newCardSvc(repo, &memStore{}, func() time.Time { return now })

	if _, _, _, err := svc.RedeemCard(context.Background(), 10086, "ABC234", "", "1.2.3.4"); err != nil {
		t.Fatalf("单码卡不应因密码为空失败: %v", err)
	}
	if repo.gotPwd != "" {
		t.Fatalf("空密码应原样传给仓储层，实际 %q", repo.gotPwd)
	}
}
