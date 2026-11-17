package mysql

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// 积分兑换套餐：同一档套餐既有现金价也有积分价，兑换与支付发的权益必须一致。
//
// 单独成文件而不是继续写在 account_extra.go 里：那边留着的是旧模型的会员组
// （按 account_group 的整月升级），而兑换的口径是按 member_plan.days 发。
// 两种口径挨在一起，后来的人照着上面的旧代码改回去几乎不可避免。

// ErrPlanNotRedeemable 表示这档套餐没有可用的积分价，不能积分兑换。
//
// 与 ErrInsufficientPoints 分开：前者是「这档不支持积分换」（换一档就行），
// 后者是「积分不够」（去赚积分或改用现金）。两者的用户提示完全不同，
// 合成一个错误就只能给一句含糊的「兑换失败」。
var ErrPlanNotRedeemable = errors.New("mysql: 套餐不支持积分兑换")

// planRedeemReason 是积分兑换在 points_ledger 里的事由。
//
// 不能沿用 group_upgrade：那条事由属于旧模型（按 account_group.points_* 计价、
// 按整月发放），与现在「member_plan.points_price 计价 + 按天发放」不是同一件事。
// 流水按 reason 统计兑换量时混用，会把两套定价算进同一个口径，对账永远差一截。
const planRedeemReason = "plan_redeem"

// RedeemPlan 用积分兑换套餐：扣积分 + 按套餐天数加会员，同一个事务。
// 返回兑换后剩余积分（客户端据此直接刷新余额，不必再请求一次 detail）。
//
// 为什么按 plan.Days 而不是月数：现金支付那条链路发的是 INTERVAL ? DAY
// （GrantMembershipTx）。7 天体验卡、90 天季卡这类非整月套餐按 MONTH 发会被
// 抹成整月——同一档套餐，花现金与花积分拿到不同天数，是用户能直接看见的不公平。
func (r *AccountRepo) RedeemPlan(
	ctx context.Context, accountID int64, plan PlanPrice, now time.Time,
) (float64, error) {
	// 服务层已经判过积分价与天数，这里再挡一次：漏判的后果是
	// 「0 积分换到一整年会员」，代价太高，不值得为省两行冒这个险。
	if plan.PointsPrice <= 0 || plan.Days <= 0 || plan.GroupID <= 0 {
		return 0, ErrPlanNotRedeemable
	}
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 与支付回调共用账号行的串行点：同一账号上并发的两笔兑换必须排队，
	// 否则两笔都基于同一个到期时间加天数，后提交的覆盖前一笔（少发一份）。
	if err := lockAccountTx(ctx, tx, accountID); err != nil {
		return 0, err
	}
	balance, err := addPointsTx(ctx, tx, redeemPointsDelta(accountID, plan, now))
	if err != nil {
		return 0, err
	}
	if err := GrantMembershipTx(ctx, tx, redeemMembership(accountID, plan), now); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交积分兑换失败: %w", err)
	}
	return balance, nil
}

// redeemPointsDelta 把套餐翻译成一条扣分流水。
//
// ref 写 plan:<套餐 id>:<纳秒时间戳>，不写裸 plan id：points_ledger 上有
// uk_award(account_id, reason, ref)（迁移 0026），同一账号第二次兑换同一档套餐
// （也就是续费）会撞唯一键，整笔事务回滚——续费直接变成「服务异常」。
//
// 为什么精度要到纳秒：日期、秒这些粗粒度同样会撞键。第一笔兑换成功之后，
// 用户马上续一个月是很正常的动作，两笔可能落在同一秒里；纳秒是 time.Now 能给到的
// 最高精度，同一账号的两次独立请求撞上同一纳秒在单进程上不会发生。
//
// 为什么不能干脆留空（落 NULL，旧写法）：points_ledger 里就只剩 reason=plan_redeem
// 与时间，事后问「这 500 积分换的是哪一档」只能靠会员变更记录反推，而会员变更是
// 累加到期时间的，根本反推不出档位。单号里带上套餐 id，这笔账才对得上。
func redeemPointsDelta(accountID int64, plan PlanPrice, at time.Time) pointsDelta {
	return pointsDelta{
		accountID: accountID,
		delta:     -float64(plan.PointsPrice),
		reason:    planRedeemReason,
		ref:       planRedeemRef(plan.ID, at),
	}
}

// planRedeemRef 生成积分兑换的流水单号：plan:<套餐 id>:<纳秒时间戳>。
//
// 前缀 plan: 让它和卡密、订单的 ref 一眼分得开；套餐 id 放中间，
// 对账时按 : 切开第二段就是档位，不必再回表关联 order。
// 长度固定远小于 points_ledger.ref 的 VARCHAR(64)。
func planRedeemRef(planID int, at time.Time) string {
	return fmt.Sprintf("plan:%d:%d", planID, at.UnixNano())
}

// redeemMembership 把套餐翻译成发放请求。
//
// 只填 Days，不填 Months：Months 是给改版前的老订单兜底的字段
// （member_plan 出现之前只有月数），这里填了反而会让 membershipDays 走错分支。
func redeemMembership(accountID int64, plan PlanPrice) Membership {
	return Membership{AccountID: accountID, GroupID: plan.GroupID, Days: plan.Days}
}
