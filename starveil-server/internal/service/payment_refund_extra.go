package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 交易域的两块"兜底逻辑"：卡密核销的频控，与后台的关单特批补发。
//
// 为什么单独成文件：commerce.go 已经顶到单文件 450 行的硬闸门，而这两块都属于
// "入口处的防守 / 人工放行"，与定价、建单、提现那条主流程没有耦合；
// 拆出来之后 commerce.go 只剩正常交易路径，改动面更小。

// 卡密核销的两道防线。scope 放在这里而不是 throttle.go：那边是互动内容
// （评论/留言/弹幕/下单）的冷却表，卡密是交易域入口，两者只共用 limiter 实例。
const (
	// scopeCooldownCard 是核销冷却：同一账号 10 秒一次。
	// 窗口取 cooldownWindow 的兜底档（与 scopeCooldownOrder 同为 10 秒），
	// 由 TestCardCooldownWindow 钉住——谁改兜底档，那条测试会先红。
	scopeCooldownCard ratelimit.Scope = "cooldown_card"
	// scopeCardFail 是口令失败计数，必须与冷却分桶：同一个键上既算"每次请求都记
	// 一行"的配额、又算"只记失败"的退避，冷却的计数会把失败率稀释掉，
	// 两边的阈值都不再是配置里写的那个数。
	scopeCardFail ratelimit.Scope = "card_fail"

	// cardFailLimit 是同一账号 1 分钟内允许输错的次数。
	cardFailLimit  = 5
	cardFailWindow = time.Minute
	// cardFailBase 是刚到阈值时暂停 1 分钟，之后每满 5 次失败翻一倍，封顶 15 分钟。
	cardFailBase = time.Minute
	cardFailMax  = 15 * time.Minute
)

// cardFailRules 是卡密口令的失败计数维度（按账号）。
//
// Backoff=true：只统计失败次数并按次数退避；核销成功时 Reset 会把计数清零，
// 手误两次的正常用户不会被一直压着。
func cardFailRules(accountID int64) []ratelimit.Rule {
	return []ratelimit.Rule{{
		Key: ratelimit.User(scopeCardFail, strconv.FormatInt(accountID, 10)),
		Policy: ratelimit.Policy{
			Limit: cardFailLimit, Window: cardFailWindow,
			Backoff: true, Base: cardFailBase, Max: cardFailMax,
		},
	}}
}

// cardFailBlocked 检查"同一账号是不是已经输错太多次"。
func (s *AccountService) cardFailBlocked(ctx context.Context, accountID int64) error {
	wait, err := s.guard.Allow(ctx, cardFailRules(accountID)...)
	if err != nil {
		return fmt.Errorf("service: 频控检查失败: %w", err)
	}
	if wait > 0 {
		return &ThrottleError{RetryAfter: wait}
	}
	return nil
}

// recordCardFailure 记一次口令试错。
//
// 只记"猜口令"型的失败（口令错 / 卡号不存在）：已用过的卡、已停售的卡不是在猜，
// 用户可能只是重复点了一次或试了张作废卡，把它们算进失败次数会误锁正常用户。
func (s *AccountService) recordCardFailure(ctx context.Context, accountID int64, err error) {
	if errors.Is(err, mysql.ErrCardPasswordWrong) || errors.Is(err, mysql.ErrCardNotFound) {
		s.guard.Fail(ctx, cardFailRules(accountID)...)
	}
}

// forceSettleRepo 是「特批补发」需要的仓库能力。
//
// 不写进 AdminManageRepo：那个接口有十来个方法，每个 fake 都要跟着实现一遍，
// 为一条低频后台动作给所有测试加方法是净负担。装配里传的是 *mysql.AdminOpsRepo，
// 断言必然成立；不成立时回一条明确的错误，而不是静默变成"没补发"。
type forceSettleRepo interface {
	ForceSettleClosed(ctx context.Context, orderNo, tradeNo, operator string, now time.Time) (bool, error)
}

// ForceSettle 特批补发：把已关闭/失败、但平台确实收到钱的订单补成 paid 并发放权益。
//
// 只处理 closed/failed（仓库层同样校验）：pending 走正常回调，
// paid 已经发过，refunded 已经退过，再发一次都是白送会员。
func (s *AdminManageService) ForceSettle(
	ctx context.Context, orderNo, tradeNo, operator string,
) (bool, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return false, invalidInput("service: 订单号不能为空")
	}
	repo, ok := s.repo.(forceSettleRepo)
	if !ok {
		return false, errors.New("service: 当前装配不支持特批补发")
	}
	operator = strings.TrimSpace(operator)
	if operator == "" {
		// 后台路由层会把真实 admin id 记进审计；这里只保证订单上能看出"人工放行"，
		// 不留空串——空串在回显时看不出是谁点的。
		operator = "admin"
	}
	applied, err := repo.ForceSettleClosed(ctx, orderNo, strings.TrimSpace(tradeNo), operator, s.now())
	if errors.Is(err, mysql.ErrForceSettleRejected) {
		// 仓库的话形如 "订单 SF1 当前状态为 refunded: mysql: 订单状态不允许特批补发"：
		// 去掉哨兵尾巴与仓库前缀，只把"哪张单、什么状态"这半句给运营——
		// 那正是他下一步要判断的依据。
		msg := strings.TrimSuffix(err.Error(), ": "+mysql.ErrForceSettleRejected.Error())
		return false, invalidInput("service: %s", strings.TrimPrefix(msg, "mysql: "))
	}
	if err != nil {
		return false, fmt.Errorf("service: 特批补发失败: %w", err)
	}
	return applied, nil
}
