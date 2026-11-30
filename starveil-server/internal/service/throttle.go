package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
)

// 客户端频控策略。
//
// 阈值的取法：正常用户手误到不了 5 次；而 PBKDF2 10 万次迭代让每次登录尝试
// 都要烧几十毫秒 CPU，5 次 / 15 分钟的窗口足以让爆破在算力上不划算。
// 注册、发短信、弹幕这类"登记型"接口用配额而不是失败退避——它们的滥用形态
// 是量大，不是试错。
const (
	// 登录：IP 与用户名双维度，任一超限即拒。
	loginFailLimit   = 5
	loginFailWindow  = 15 * time.Minute
	loginBackoffBase = 15 * time.Minute
	loginBackoffMax  = time.Hour

	// 注册：同一 IP 每小时 10 个新号。
	registerLimit  = 10
	registerWindow = time.Hour

	// 找回密码：验证码环节按 IP 计失败，起步 5 分钟、封顶 30 分钟。
	findPassFailLimit   = 5
	findPassFailWindow  = 15 * time.Minute
	findPassBackoffBase = 5 * time.Minute
	findPassBackoffMax  = 30 * time.Minute

	// 发短信：单 IP 每小时 20 条；全站日配额默认 500（setting 可覆盖）。
	smsIPHourlyLimit    = 20
	smsIPHourlyWindow   = time.Hour
	smsGlobalDailyLimit = 500
	smsGlobalWindow     = 24 * time.Hour
)

// ErrTooManyAttempts 表示触发频控；handler 据此回 429。
var ErrTooManyAttempts = errors.New("service: 请求过于频繁")

// ThrottleError 携带剩余等待时长，客户端可以拿它做倒计时。
type ThrottleError struct {
	RetryAfter time.Duration
}

func (e *ThrottleError) Error() string {
	return fmt.Sprintf("service: 请求过于频繁，请 %d 秒后再试", int(e.RetryAfter.Seconds()))
}

// Unwrap 让 errors.Is(err, ErrTooManyAttempts) 成立。
func (e *ThrottleError) Unwrap() error { return ErrTooManyAttempts }

// LoginRules 登录的两个维度：同一 IP 换账号、多个 IP 撞同一账号都要拦。
func LoginRules(ip, name string) []ratelimit.Rule {
	p := ratelimit.Policy{
		Limit: loginFailLimit, Window: loginFailWindow, Backoff: true,
		Base: loginBackoffBase, Max: loginBackoffMax,
	}
	return []ratelimit.Rule{
		{Key: ratelimit.IP(ratelimit.ScopeLogin, ip), Policy: p},
		{Key: ratelimit.User(ratelimit.ScopeLogin, name), Policy: p},
	}
}

// RegisterRules 注册按 IP 限次（配额，不看成败）。
func RegisterRules(ip string) []ratelimit.Rule {
	return []ratelimit.Rule{{
		Key:    ratelimit.IP(ratelimit.ScopeRegister, ip),
		Policy: ratelimit.Policy{Limit: registerLimit, Window: registerWindow},
	}}
}

// findPassRules 找回密码按 IP 计失败。
func findPassRules(ip string) []ratelimit.Rule {
	return []ratelimit.Rule{{
		Key: ratelimit.IP(ratelimit.ScopeFindPass, ip),
		Policy: ratelimit.Policy{
			Limit: findPassFailLimit, Window: findPassFailWindow, Backoff: true,
			Base: findPassBackoffBase, Max: findPassBackoffMax,
		},
	}}
}

// smsSendRules 发短信的两道配额：单 IP 小时限额 + 全站日配额。
//
// 只按号码计次时，攻击者换号就能把短信发出去（换号轰炸：既烧短信费，
// 又让被填的号码收到骚扰短信）。全站日配额是最后一道止损：短信网关按条计费，
// 被人刷一晚就是一张账单。
func smsSendRules(ip string, globalLimit int) []ratelimit.Rule {
	return []ratelimit.Rule{
		{
			Key:    ratelimit.IP(ratelimit.ScopeSmsSend, ip),
			Policy: ratelimit.Policy{Limit: smsIPHourlyLimit, Window: smsIPHourlyWindow},
		},
		{
			Key:    ratelimit.Global(ratelimit.ScopeSmsSend),
			Policy: ratelimit.Policy{Limit: globalLimit, Window: smsGlobalWindow},
		},
	}
}

// checkThrottle 检查所有维度；被拦时返回带剩余等待的 429 错误。
func (s *AccountService) checkThrottle(ctx context.Context, rules []ratelimit.Rule) error {
	wait, err := s.guard.Allow(ctx, rules...)
	if err != nil {
		return fmt.Errorf("service: 频控检查失败: %w", err)
	}
	if wait > 0 {
		return &ThrottleError{RetryAfter: wait}
	}
	return nil
}

// 互动内容（评论 / 留言 / 弹幕）的发送冷却。
//
// 三种内容各给一个 scope：与 CMS 弹幕那条"每分钟 5 条"的配额分开计数。
// 混在同一个桶里两个策略会互相吃掉对方的事件——冷却每发一次记一行，
// 正好把声明出来的 5 条/分钟挤成 3 条，额度就不再是配置里写的那个数。
const (
	// 评论：30 秒一条。
	commentCooldown = 30 * time.Second
	// 留言：60 秒一条（留言板整块只有几十条，一条就占掉显眼位置）。
	gbookCooldown = 60 * time.Second
	// 弹幕：10 秒一条（弹幕本身就是高频互动，卡太久播放页会没人说话）。
	danmakuCooldown = 10 * time.Second
	// 播放失败上报：30 秒一次（一次失败只需报一次，客户端自己会换线路）。
	lineFeedbackCooldown = 30 * time.Second
	// 下单：10 秒一次。下单不是高频互动，10 秒足够挡住脚本连点；
	// 也不影响正常用户「发现套餐选错 → 退回去重选」的一次往返。
	orderCooldown = 10 * time.Second

	scopeCooldownComment ratelimit.Scope = "cooldown_comment"
	scopeCooldownGbook   ratelimit.Scope = "cooldown_gbook"
	scopeCooldownDanmaku ratelimit.Scope = "cooldown_danmaku"
	scopeCooldownOrder   ratelimit.Scope = "cooldown_order"
	// 客户端埋点：1 秒一次，fire-and-forget 但不允许脚本刷表。
	scopeCooldownClientEvent ratelimit.Scope = "cooldown_client_event"
	// 播放失败上报：同一账号/IP 30 秒一次，够上报真实失败，又挡住刷接口。
	scopeCooldownLineFeedback ratelimit.Scope = "cooldown_line_feedback"
)

// cooldownWindow 是"内容种类 → 冷却时长"的策略表（唯一出处）。
func cooldownWindow(scope ratelimit.Scope) time.Duration {
	switch scope {
	case scopeCooldownComment:
		return commentCooldown
	case scopeCooldownGbook:
		return gbookCooldown
	case scopeCooldownOrder:
		return orderCooldown
	case scopeCooldownClientEvent:
		return time.Second
	case scopeCooldownLineFeedback:
		return lineFeedbackCooldown
	default:
		return danmakuCooldown
	}
}

// cooldownAction 是 429 文案里的动作词。
//
// 「下单太频繁」和「发送太频繁」不是一回事：同一条 ContentThrottleError 从两个
// 业务入口出来，文案得跟着入口走，否则用户在下单页看到「发送太频繁」只会困惑。
func cooldownAction(scope ratelimit.Scope) string {
	switch scope {
	case scopeCooldownOrder:
		return "下单"
	case scopeCooldownLineFeedback:
		return "上报"
	default:
		return ""
	}
}

// ContentThrottleError 表示互动内容发得太快。
//
// 不复用 ThrottleError：那边是登录 / 短信的"尝试过于频繁"，文案说的是"请求"。
// 这里要的是产品口径「发送太频繁，请 N 秒后再试」，handler 会把 UserMessage
// 原样下发给客户端显示在输入框下方。
type ContentThrottleError struct {
	RetryAfter time.Duration
	// Action 是动作词（「下单」「发送」）；空表示沿用历史文案「发送太频繁」。
	Action string
}

func (e *ContentThrottleError) Error() string { return "service: " + e.UserMessage() }

// UserMessage 是给用户看的文案。
func (e *ContentThrottleError) UserMessage() string {
	action := e.Action
	if action == "" {
		action = "发送"
	}
	return fmt.Sprintf("%s太频繁，请 %d 秒后再试", action, waitSeconds(e.RetryAfter))
}

// waitSeconds 把等待时长向上取整成秒，最少 1 秒（否则会出现"请 0 秒后再试"）。
func waitSeconds(d time.Duration) int {
	n := int((d + time.Second - 1) / time.Second)
	if n < 1 {
		n = 1
	}
	return n
}

// ContentGuard 给互动内容加"同一账号（游客按 IP）冷却"。
type ContentGuard struct {
	lim *ratelimit.Limiter
}

// NewContentGuard 构造冷却器；lim 为 nil 时一律放行（单测里不接库）。
func NewContentGuard(lim *ratelimit.Limiter) *ContentGuard {
	return &ContentGuard{lim: lim}
}

// Cool 检查冷却并记一次配额；被拦时返回 ContentThrottleError。
//
// 键按账号 id 计，账号为 0（游客 / 旧接口没带登录态）时按 IP：
// 所有人都落到 0 的话，全站游客会共用一把钥匙，互相把对方卡住。
func (g *ContentGuard) Cool(ctx context.Context, scope ratelimit.Scope, accountID int64, ip string) error {
	if g == nil {
		return nil
	}
	rules := []ratelimit.Rule{{
		Key:    cooldownKey(scope, accountID, ip),
		Policy: ratelimit.Policy{Limit: 1, Window: cooldownWindow(scope)},
	}}
	wait, err := g.lim.Allow(ctx, rules...)
	if err != nil {
		// 这是**刻意的 fail-open**，不是漏写：频控只是附加防线，它挂掉时正确行为是继续
		// 走业务校验，而不是把发送打死。理由是同一条：所有写入（评论/留言/弹幕）
		// 都落 pending 待审，放行最多让审核队列多几条；fail-closed 则会让全站互动区
		// 在缓存抖动时一起不可用，而且用户看到的是"发不出去"——比多几条待审难排查得多。
		// 如果以后要收紧，别改这里的方向：让 Allow 自己降级成固定窗口计数即可。
		// 但必须留日志——静默吞掉等于"没有冷却"却没人知道。
		applog.From(ctx).Warn("发送冷却检查失败，按放行处理", "err", err.Error())
		return nil
	}
	if wait > 0 {
		return &ContentThrottleError{RetryAfter: wait, Action: cooldownAction(scope)}
	}
	g.lim.Count(ctx, rules...)
	return nil
}

// cooldownKey 决定冷却按什么维度计数：登录用户按账号，游客按 IP。
func cooldownKey(scope ratelimit.Scope, accountID int64, ip string) ratelimit.Key {
	if accountID > 0 {
		return ratelimit.User(scope, strconv.FormatInt(accountID, 10))
	}
	return ratelimit.IP(scope, ip)
}
