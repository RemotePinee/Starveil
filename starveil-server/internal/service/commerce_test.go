package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// fakeOrderRepo 只实现下单用到的三个方法。
//
// 嵌入 AccountRepo 接口而不是把 50 多个方法抄一遍：创建订单只碰
// PlanByID / PayChannels / CreateOrder，其余方法被调用时会因 nil 接口 panic，
// 正好在测试里暴露"下单链路偷偷多了个依赖"。
type fakeOrderRepo struct {
	AccountRepo

	plan     mysql.PlanPrice
	planErr  error
	channels []map[string]string
	created  []mysql.OrderRow
	settings map[string]int
}

func (f *fakeOrderRepo) SettingInt(_ context.Context, key string, def int) (int, error) {
	if v, ok := f.settings[key]; ok {
		return v, nil
	}
	return def, nil
}

func (f *fakeOrderRepo) PlanByID(context.Context, int) (mysql.PlanPrice, error) {
	return f.plan, f.planErr
}

func (f *fakeOrderRepo) PayChannels(context.Context) ([]map[string]string, error) {
	return f.channels, nil
}

func (f *fakeOrderRepo) CreateOrder(_ context.Context, o mysql.OrderRow) (int64, error) {
	f.created = append(f.created, o)
	return int64(len(f.created)), nil
}

// paidPlan 是一档正常的月卡：30 元 / 30 天 / 归入 3 组。
func paidPlan() mysql.PlanPrice {
	return mysql.PlanPrice{ID: 7, GroupID: 3, Period: "month", Days: 30, PriceCents: 3000}
}

func newCommerceSvc(repo *fakeOrderRepo) *AccountService {
	return &AccountService{
		repo: repo,
		cool: NewContentGuard(nil), // 不接库：冷却一律放行
		now:  func() time.Time { return time.Unix(1763318400, 0) },
	}
}

// TestCreateOrderRejectsMemberDisabled 防止后台关闭会员体系后仍能通过直连 API 建单。
func TestCreateOrderRejectsMemberDisabled(t *testing.T) {
	repo := &fakeOrderRepo{
		plan:     paidPlan(),
		channels: oneChannel(),
		settings: map[string]int{"member_enabled": 0},
	}
	_, err := newCommerceSvc(repo).CreateOrder(context.Background(), 10086, 7, "wxpay", "")
	if !errors.Is(err, ErrMemberDisabled) {
		t.Fatalf("会员体系关闭时应拒绝下单，实际 %v", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("拒绝后不应落单，实际 %d 条", len(repo.created))
	}
}

// TestCreateOrderRejectsBadIDs 挡住没有账号或没传 plan_id 的建单。
//
// plan_id 是唯一的定价入口：缺了它，服务端除金额之外无从上架套餐里取值，
// 必须直接拒绝，不能回退到"客户端说买什么就买什么"。
func TestCreateOrderRejectsBadIDs(t *testing.T) {
	cases := []struct {
		name      string
		accountID int64
		planID    int
	}{
		{"未登录/账号为 0", 0, 7},
		{"没传 plan_id", 10086, 0},
		{"plan_id 为负", 10086, -1},
	}
	for _, c := range cases {
		repo := &fakeOrderRepo{plan: paidPlan(), channels: oneChannel()}
		_, err := newCommerceSvc(repo).CreateOrder(context.Background(), c.accountID, c.planID, "", "")
		if !errors.Is(err, ErrWeakInput) {
			t.Fatalf("%s：期望 ErrWeakInput，实际 %v", c.name, err)
		}
		if len(repo.created) != 0 {
			t.Fatalf("%s：参数非法时不能落单", c.name)
		}
	}
}

// TestCreateOrderRejectsUnavailablePlan 覆盖"套餐不存在"与"套餐已下架"。
//
// 仓库层把两者都收敛成 ErrNotFound（status='published' 是查询条件的一部分），
// 所以这里对同一种错误验两遍语义：不论哪种都不许建单，更不许 500。
func TestCreateOrderRejectsUnavailablePlan(t *testing.T) {
	for _, name := range []string{"套餐不存在", "套餐已下架"} {
		repo := &fakeOrderRepo{planErr: mysql.ErrNotFound, channels: oneChannel()}
		_, err := newCommerceSvc(repo).CreateOrder(context.Background(), 10086, 999, "wxpay", "")
		if !errors.Is(err, ErrPlanUnavailable) {
			t.Fatalf("%s：期望 ErrPlanUnavailable，实际 %v", name, err)
		}
		if len(repo.created) != 0 {
			t.Fatalf("%s：不能落单", name)
		}
	}
}

// TestCreateOrderRejectsIncompletePlan 挡住脏套餐：0 元、0 天、没挂靠会员组。
//
// 后台 SavePlan 已经校验过这三项，但直接改库/迁移中断留下的行同样能查到，
// 而它们一旦变成订单，结果就是"钱收了但权益发不出来"。
func TestCreateOrderRejectsIncompletePlan(t *testing.T) {
	cases := []struct {
		name string
		plan mysql.PlanPrice
	}{
		{"售价为 0", mysql.PlanPrice{ID: 7, GroupID: 3, Period: "month", Days: 30}},
		{"天数为 0", mysql.PlanPrice{ID: 7, GroupID: 3, Period: "month", PriceCents: 3000}},
		{"没有会员组", mysql.PlanPrice{ID: 7, Period: "month", Days: 30, PriceCents: 3000}},
	}
	for _, c := range cases {
		repo := &fakeOrderRepo{plan: c.plan, channels: oneChannel()}
		_, err := newCommerceSvc(repo).CreateOrder(context.Background(), 10086, 7, "wxpay", "")
		if !errors.Is(err, ErrPlanUnavailable) {
			t.Fatalf("%s：期望 ErrPlanUnavailable，实际 %v", c.name, err)
		}
	}
}

// TestCreateOrderRejectsStalePrice 是 P0 的正面用例：
// 客户端展示价 0.01 与实价 30.00 不符时返回价格变更错误，绝不能按 0.01 建单。
func TestCreateOrderRejectsStalePrice(t *testing.T) {
	cases := []struct {
		name string
		hint string
	}{
		{"旧价 0.01", "0.01"},
		{"少一分", "29.99"},
		{"多一位精度", "30.005"},
		{"非数字", "三十元"},
	}
	for _, c := range cases {
		repo := &fakeOrderRepo{plan: paidPlan(), channels: oneChannel()}
		_, err := newCommerceSvc(repo).CreateOrder(context.Background(), 10086, 7, "wxpay", c.hint)
		if c.name == "多一位精度" || c.name == "非数字" {
			if !errors.Is(err, ErrWeakInput) {
				t.Fatalf("%s：期望 ErrWeakInput，实际 %v", c.name, err)
			}
		} else if !errors.Is(err, ErrPriceChanged) {
			t.Fatalf("%s：期望 ErrPriceChanged，实际 %v", c.name, err)
		}
		if len(repo.created) != 0 {
			t.Fatalf("%s：价格不符时不能落单，实际落了 %d 张", c.name, len(repo.created))
		}
	}
}

// TestCreateOrderPricesFromServerPlan 断言金额、时长、会员组全部来自套餐。
//
// 客户端展示价传对了（"19.90"）也一样：服务端只用它做校验。写入订单的金额是
// plan.PriceCents（整数分），days 是套餐天数，plan 是 period；元值由仓库层
// 反算，服务层不碰 float64。
func TestCreateOrderPricesFromServerPlan(t *testing.T) {
	repo := &fakeOrderRepo{
		plan:     mysql.PlanPrice{ID: 7, GroupID: 3, Period: "week", Days: 7, PriceCents: 1990},
		channels: oneChannel(),
	}
	order, err := newCommerceSvc(repo).CreateOrder(context.Background(), 10086, 7, "", "19.90")
	if err != nil {
		t.Fatalf("正常下单不该失败: %v", err)
	}
	// 金额只以整数分为准：Amount 由仓库层从分反算，服务层不再做 float64(cents)/100
	// 的往返（29.90 这类价格往返一次就可能差一分，而回调比对用的是整数分）。
	if order.PriceCents != 1990 || order.PlanID != 7 || order.Days != 7 ||
		order.GroupID != 3 || order.Plan != "week" {
		t.Fatalf("订单快照错误: %+v", order)
	}
	if len(repo.created) != 1 || repo.created[0].PriceCents != 1990 || repo.created[0].Days != 7 {
		t.Fatalf("落库订单必须以套餐为准: %+v", repo.created)
	}
	if order.Amount != 0 || repo.created[0].Amount != 0 {
		t.Fatalf("服务层不该自己算元值（换算只在仓库层做一次）: %+v", order)
	}
	if order.Payment != "wxpay" {
		t.Fatalf("渠道为空时应回退到唯一启用通道，实际 %q", order.Payment)
	}
	if order.Status != "pending" || order.OrderNo == "" || order.ID == 0 {
		t.Fatalf("响应字段缺失: %+v", order)
	}
}

// TestCreateOrderChannelValidation 覆盖渠道校验：未知渠道与"多渠道却不选"都拒绝。
func TestCreateOrderChannelValidation(t *testing.T) {
	repo := &fakeOrderRepo{plan: paidPlan(), channels: oneChannel()}
	_, err := newCommerceSvc(repo).CreateOrder(context.Background(), 10086, 7, "alipay", "")
	if !errors.Is(err, ErrPayChannelInvalid) {
		t.Fatalf("未知渠道必须拒绝，实际 %v", err)
	}

	multi := &fakeOrderRepo{plan: paidPlan(), channels: []map[string]string{
		{"code": "wxpay"}, {"code": "alipay"},
	}}
	_, err = newCommerceSvc(multi).CreateOrder(context.Background(), 10086, 7, "", "")
	if !errors.Is(err, ErrPayChannelInvalid) {
		t.Fatalf("多渠道时空 channel 必须拒绝，实际 %v", err)
	}
}

// memStore 是 ratelimit.Store 的内存实现：记时间戳与成败。
//
// 不接 MySQL 也能验两道频控：冷却（配额型）只看窗口内的 Total，
// 卡密失败计数（退避型）只看 Failed 与最近一次失败时间。
type memStore struct {
	mu      sync.Mutex
	records map[ratelimit.Key][]attempt
}

// attempt 是一条频控记录：配额型维度不看 ok，退避型维度只数 ok=false 的那些。
type attempt struct {
	at time.Time
	ok bool
}

func (m *memStore) AttemptStat(_ context.Context, key ratelimit.Key, since time.Time) (ratelimit.Stat, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	stat := ratelimit.Stat{}
	for _, a := range m.records[key] {
		if a.at.Before(since) {
			continue
		}
		stat.Total++
		if !a.ok {
			stat.Failed++
			if a.at.After(stat.LastFailedAt) {
				stat.LastFailedAt = a.at
			}
		}
	}
	return stat, nil
}

func (m *memStore) RecordAttempt(_ context.Context, key ratelimit.Key, succeeded bool, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.records == nil {
		m.records = make(map[ratelimit.Key][]attempt)
	}
	m.records[key] = append(m.records[key], attempt{at: at, ok: succeeded})
	return nil
}

func (m *memStore) ClearAttempts(_ context.Context, key ratelimit.Key) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.records, key)
	return nil
}

// TestCreateOrderThrottled 验证同一账号 10 秒内第二次下单会被 429 拦下。
//
// 频控必须返回 ContentThrottleError（handler 才认得出 429），
// 且不能是"先落单再报错"——那等于刷单照样能写脏数据。
func TestCreateOrderThrottled(t *testing.T) {
	now := time.Now()
	svc := &AccountService{
		repo: &fakeOrderRepo{plan: paidPlan(), channels: oneChannel()},
		cool: NewContentGuard(ratelimit.New(&memStore{}, nil).WithClock(func() time.Time { return now })),
		now:  func() time.Time { return now },
	}
	if _, err := svc.CreateOrder(context.Background(), 10086, 7, "", ""); err != nil {
		t.Fatalf("第一次下单应放行: %v", err)
	}
	_, err := svc.CreateOrder(context.Background(), 10086, 7, "", "")
	var te *ContentThrottleError
	if !errors.As(err, &te) {
		t.Fatalf("第二次下单应被冷却拦下，实际 %v", err)
	}
	if te.UserMessage() != "下单太频繁，请 10 秒后再试" {
		t.Fatalf("429 文案必须是下单口径，实际 %q", te.UserMessage())
	}
}

func oneChannel() []map[string]string {
	return []map[string]string{{"code": "wxpay", "name": "微信支付"}}
}

// TestCreateOrderRejectsWhenPaymentNotConfigured 覆盖"支付通道没配好"。
//
// 不拦的话会先建出一张 pending 单：用户点进收银台只看到「支付通道未配置」，
// 半小时后又被关单任务收走——纯废数据，后台订单列表里全是这种单。
// 判断只在装配时注入（payReady），单测不注入等于不检查，所以这条用例自己显式打开。
func TestCreateOrderRejectsWhenPaymentNotConfigured(t *testing.T) {
	repo := &fakeOrderRepo{plan: paidPlan(), channels: oneChannel()}
	svc := newCommerceSvc(repo)
	svc.SetPayReady(func() bool { return false })

	_, err := svc.CreateOrder(context.Background(), 10086, 7, "", "")
	if !errors.Is(err, ErrPayNotConfigured) {
		t.Fatalf("期望 ErrPayNotConfigured，实际 %v", err)
	}
	if len(repo.created) != 0 {
		t.Fatal("支付未配置时不能落单")
	}
}
