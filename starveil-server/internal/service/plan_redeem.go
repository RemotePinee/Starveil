package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 积分兑换会员：价目表里的每一档套餐都可以标一个积分价，兑换与现金支付
// 买的是同一档东西（同一个 group、同样的 member_plan.days 天）。
//
// 路由名沿用旧的 `v1.user/group`（客户端契约固定）：语义早已从「按整月升级会员组」
// 改成「按套餐兑换」，请求里只有 plan_id，积分价与天数全取自 member_plan。
// 别把这个名字当成旧接口顺手删掉，也别照着旧模型改回去。

// ErrPlanNotRedeemable 表示这档套餐不开放积分兑换（points_price = 0）。
//
// 单独一类错误，不并进 ErrPlanUnavailable：套餐确实存在、现金也买得到，
// 只是「这一档不给用积分」。客户端据此把兑换按钮置灰并给一句解释，
// 而不是提示用户去刷新价目表。
var ErrPlanNotRedeemable = errors.New("service: 该套餐不支持积分兑换")

// RedeemPlan 用积分兑换某个套餐；返回兑换后的积分余额。
//
// 只认 published 且 points_price > 0 的套餐；PlanByID 已经带了套餐状态与
// 所属组状态的过滤：组下架时它的套餐同样兑换不了，避免兑到一档归入停用组的会员。
func (s *AccountService) RedeemPlan(ctx context.Context, accountID int64, planID int) (float64, error) {
	if accountID <= 0 || planID <= 0 {
		return 0, ErrWeakInput
	}
	if !s.MemberEnabled(ctx) {
		return 0, ErrMemberDisabled
	}
	// 频控排在查库之前：兑换会写流水与改到期时间，脚本连点既能刷脏数据，
	// 也会让同一笔兑换在客户端重试时被重复扣分。
	if err := s.cool.Cool(ctx, scopeCooldownOrder, accountID, ""); err != nil {
		return 0, redeemCooldown(err)
	}
	plan, err := s.redeemablePlan(ctx, planID)
	if err != nil {
		return 0, err
	}
	balance, err := s.repo.RedeemPlan(ctx, accountID, plan, s.now())
	if err != nil {
		return 0, redeemErr(err)
	}
	return balance, nil
}

// redeemablePlan 取套餐并确认它这一档真的能用积分换。
//
// 与下单的 pricedPlan 分开：现金定价要求 price_cents > 0，兑换要求 points_price > 0，
// 两个条件互不覆盖（一档可以只卖现金、不开放积分），合在一个函数里迟早会
// 用其中一个条件去挡另一条链路。
func (s *AccountService) redeemablePlan(ctx context.Context, planID int) (mysql.PlanPrice, error) {
	plan, err := s.repo.PlanByID(ctx, planID)
	if errors.Is(err, mysql.ErrNotFound) {
		// 不存在与已下架走同一个出口：客户端都只该做「刷新价目表」。
		return mysql.PlanPrice{}, ErrPlanUnavailable
	}
	if err != nil {
		return mysql.PlanPrice{}, fmt.Errorf("service: 读取套餐失败: %w", err)
	}
	if plan.PointsPrice <= 0 {
		return mysql.PlanPrice{}, ErrPlanNotRedeemable
	}
	// 归组的会员组与天数决定发出去的权益：脏套餐（没人管的后台数据、迁移到一半）
	// 在这里按不可售处理，不能拿积分换到「加了 0 天」或「不归任何组」。
	if plan.GroupID <= 0 || plan.Days <= 0 {
		return mysql.PlanPrice{}, ErrPlanUnavailable
	}
	return plan, nil
}

// redeemErr 把仓库错误归成业务错误。
//
// 不直接透传仓库错误：mysql.ErrInsufficientPoints 的文案带「mysql:」前缀，
// handler 回给用户的 msg 会变成一句机房黑话。
func redeemErr(err error) error {
	switch {
	case errors.Is(err, mysql.ErrInsufficientPoints):
		return ErrInsufficientPoints
	case errors.Is(err, mysql.ErrPlanNotRedeemable):
		// 仓库层（与这里）都会挡 points_price = 0；走到这条说明两处判断不同步，
		// 仍按业务错误回，不至于变成 500 之后再也没人发现。
		return ErrPlanNotRedeemable
	default:
		return fmt.Errorf("service: 积分兑换失败: %w", err)
	}
}

// redeemCooldown 复用下单的冷却桶（同一账号的写操作排队 10 秒），
// 只把 429 文案的动作词从「下单」换成「兑换」。
//
// 桶复用是对的：兑换与下单都是「同一账号、10 秒内只允许一次」的写操作，
// 分成两个桶等于允许用户在一秒内既下单又兑换。但文案必须跟着入口走——
// 用户点的是「积分兑换」，屏幕上出现「下单太频繁」会以为自己误触了支付。
func redeemCooldown(err error) error {
	var te *ContentThrottleError
	if errors.As(err, &te) {
		return &ContentThrottleError{RetryAfter: te.RetryAfter, Action: "兑换"}
	}
	return err
}
