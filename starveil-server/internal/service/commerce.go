package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 交易域业务错误。
var (
	// ErrOrderNotFound 订单不存在。
	ErrOrderNotFound = errors.New("service: 订单不存在")
	// ErrCardInvalid 卡密无效/已用/口令错。
	ErrCardInvalid = errors.New("service: 卡密无效")
	// ErrWithdrawTooSmall 低于最低提现额。
	ErrWithdrawTooSmall = errors.New("service: 低于最低提现金额")
	// ErrInsufficientPoints 积分不足。
	ErrInsufficientPoints = errors.New("service: 积分不足")
	// ErrPlanUnavailable 套餐不存在/已下架/配置不完整：客户端需刷新价目表后重选。
	ErrPlanUnavailable = errors.New("service: 套餐不存在或已下架")
	// ErrMemberDisabled 会员体系已关闭：不再接受新下单或积分兑换。
	ErrMemberDisabled = errors.New("service: 会员体系已关闭")
	// ErrPriceChanged 客户端展示价与服务端实价不一致（下单前运营改过价）。
	ErrPriceChanged = errors.New("service: 套餐价格已变更")
	// ErrPayChannelInvalid 请求里的支付渠道不存在或未启用。
	ErrPayChannelInvalid = errors.New("service: 不支持的支付渠道")
	// ErrEpisodeSaleOff 单集购买没开价：付费墙开着但后台没配 `episode_points`。
	// 不能复用 ErrWeakInput——那会让用户看到"参数错误"，以为是自己点错了，
	// 而实际是运营侧少配了一个开关，用户怎么重试都不会好。
	ErrEpisodeSaleOff = errors.New("service: 单集购买未开放")
)

// maxOrderCents 是单笔订单金额上限（10 万元，单位分）。
//
// 套餐价由后台校验（必须 > 0），这里再卡一道上限：后端被写进一条
// 9 位数的脏套餐时，至少不会生成一张没人敢结算的订单。
const maxOrderCents = 100_000 * 100

// NewOrderNo 生成业务单号：时间戳 + 6 位随机。
//
// 不用数据库自增：单号要能直接给支付平台，且跨库导出的历史单不能撞。
func NewOrderNo(now time.Time) string {
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("SF%d000000", now.Unix())
	}
	return fmt.Sprintf("SF%d%s", now.Unix(), strings.ToUpper(hex.EncodeToString(buf)))
}

// CreateOrder 建单：金额、时长、会员组全部取服务端套餐，客户端传来的只做校验。
//
// 旧实现直接拿表单里的 price 当金额、拿 group_id 与 plan 当权益依据——
// 改一个请求就能 price=0.01 建单，回调结算后按 MonthsOf("") 发一个月会员。
// 现在 order 的 amount / plan / plan_id / days / group_id 一律来自 member_plan
// （且只认 published），客户端展示价只在传了的时候用来发现「价格已变」。
//
// 频控放在查库之前：下单会写一行 order，脚本连点既能刷脏数据，
// 也可能把同一笔支付的回调对到多张单上。
func (s *AccountService) CreateOrder(
	ctx context.Context, accountID int64, planID int, payment, priceHint string,
) (mysql.OrderRow, error) {
	// 支付没配好时直接拒：不建单就不会留下"用户付不了、半小时后被关单"的废数据。
	// payReady 为 nil 表示调用方不做这项检查（单测、或只跑非交易功能的装配）。
	if s.payReady != nil && !s.payReady() {
		return mysql.OrderRow{}, ErrPayNotConfigured
	}
	if accountID <= 0 || planID <= 0 {
		return mysql.OrderRow{}, ErrWeakInput
	}
	if !s.MemberEnabled(ctx) {
		return mysql.OrderRow{}, ErrMemberDisabled
	}
	// 下单必须登录，账号维度恒有值；Cool 的游客兜底（按 IP）在这条链路上用不到。
	if err := s.cool.Cool(ctx, scopeCooldownOrder, accountID, ""); err != nil {
		return mysql.OrderRow{}, err
	}
	plan, err := s.pricedPlan(ctx, planID, priceHint)
	if err != nil {
		return mysql.OrderRow{}, err
	}
	channel, err := s.payChannel(ctx, payment)
	if err != nil {
		return mysql.OrderRow{}, err
	}
	// 金额只带整数分：元值由仓库层从分反算（单向），服务层不再把
	// float64(cents)/100 塞回 Amount——那条"元 → 分 → 元"的往返是浮点误差的来源。
	order := mysql.OrderRow{
		OrderNo:    NewOrderNo(s.now()),
		AccountID:  accountID,
		PriceCents: plan.PriceCents,
		Payment:    channel,
		Plan:       plan.Period,
		PlanID:     plan.ID,
		Days:       plan.Days,
		GroupID:    plan.GroupID,
	}
	id, err := s.repo.CreateOrder(ctx, order)
	if err != nil {
		return mysql.OrderRow{}, fmt.Errorf("service: 建单失败: %w", err)
	}
	order.ID = id
	order.Status = "pending"
	return order, nil
}

// pricedPlan 取服务端套餐并核对客户端展示价。
//
// 套餐是这笔钱唯一的定价依据，所以这里比"能查到"更严：group_id / days / 售价
// 任何一项不合理都按不可售处理。后台 SavePlan 已经挡过这三件事，但脏数据（直接改库、
// 迁移到一半）不能变成一张能付钱的订单——钱收了却发不出权益是最贵的一种错。
func (s *AccountService) pricedPlan(
	ctx context.Context, planID int, priceHint string,
) (mysql.PlanPrice, error) {
	plan, err := s.repo.PlanByID(ctx, planID)
	if errors.Is(err, mysql.ErrNotFound) {
		return mysql.PlanPrice{}, ErrPlanUnavailable
	}
	if err != nil {
		return mysql.PlanPrice{}, fmt.Errorf("service: 读取套餐失败: %w", err)
	}
	if plan.GroupID <= 0 || plan.Days <= 0 || plan.PriceCents <= 0 || plan.PriceCents > maxOrderCents {
		return mysql.PlanPrice{}, ErrPlanUnavailable
	}
	if err := checkPriceHint(plan.PriceCents, priceHint); err != nil {
		return mysql.PlanPrice{}, err
	}
	return plan, nil
}

// checkPriceHint 用「分」的整数比对客户端展示价与实价。
//
// 不用 float 相等：29.90 在 float64 里是 29.899999…，跟服务端换算出的 2990 分比，
// 迟早在某档价格上假报「价格已变」。空串表示客户端没传展示价，跳过比对。
func checkPriceHint(actualCents int64, hint string) error {
	hint = strings.TrimSpace(hint)
	if hint == "" {
		return nil
	}
	cents, err := parseYuanCents(hint)
	if err != nil {
		return ErrWeakInput
	}
	if cents != actualCents {
		return fmt.Errorf("%w: 客户端 %d 分，服务端 %d 分", ErrPriceChanged, cents, actualCents)
	}
	return nil
}

// parseYuanCents 把「元」的十进制字符串转成分，全程整数运算。
//
// 只接受非负、最多两位小数：客户端展示价就是两位小数，"30.005" 这种多余精度
// 说明调用方在猜价，按参数错误拒绝比四舍五入后再比对更安全（四舍五入会把
// 30.005 当成 30.01，恰好与 30.00 的实价差一分，把一次改价掩盖过去）。
func parseYuanCents(raw string) (int64, error) {
	whole, frac, hasDot := strings.Cut(strings.TrimSpace(raw), ".")
	if whole == "" {
		whole = "0"
	}
	if hasDot && (frac == "" || len(frac) > 2) {
		return 0, ErrWeakInput
	}
	yuan, ok := parseDecimalDigits(whole)
	if !ok {
		return 0, ErrWeakInput
	}
	cents := yuan * 100
	if frac != "" {
		// "5" 是 5 角 = 50 分；"05" 才是 5 分。补齐到两位再按整数加。
		part, okFrac := parseDecimalDigits(frac + strings.Repeat("0", 2-len(frac)))
		if !okFrac {
			return 0, ErrWeakInput
		}
		cents += part
	}
	if cents > maxOrderCents {
		return 0, ErrWeakInput
	}
	return cents, nil
}

// parseDecimalDigits 解析一段纯十进制数字；空串、负数、带符号、指数写法都算非法。
//
// 不用 strconv.ParseInt 直接判断：它会接受 "+19" 与前导空白的变体，
// 而"客户端展示价"只该是 0-9 与小圆点，任何多余字符都说明调用方在拼字符串。
func parseDecimalDigits(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false // 超过 int64 的位数
	}
	return v, true
}

// payChannel 校验支付渠道，空值时回退到「唯一启用通道」。
//
// 价格改由服务端定之后，下单不再依赖客户端选中的渠道：当前部署只配一个渠道，
// 空值直接落到那个渠道；配了多个时仍要求显式选，避免把钱付到用户不认识的通道。
func (s *AccountService) payChannel(ctx context.Context, payment string) (string, error) {
	channels, err := s.repo.PayChannels(ctx)
	if err != nil {
		return "", fmt.Errorf("service: 读取支付渠道失败: %w", err)
	}
	code := strings.TrimSpace(payment)
	if code == "" {
		if len(channels) != 1 {
			return "", ErrPayChannelInvalid
		}
		return channels[0]["code"], nil
	}
	if !hasChannel(channels, code) {
		return "", fmt.Errorf("%w: %q", ErrPayChannelInvalid, code)
	}
	return code, nil
}

func hasChannel(list []map[string]string, code string) bool {
	for _, c := range list {
		if c["code"] == code {
			return true
		}
	}
	return false
}

// PayChannels 返回可用支付渠道。
func (s *AccountService) PayChannels(ctx context.Context) ([]map[string]string, error) {
	out, err := s.repo.PayChannels(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 读取支付渠道失败: %w", err)
	}
	return out, nil
}

// Orders 返回订单分页。
func (s *AccountService) Orders(ctx context.Context, accountID int64, page, limit int) ([]mysql.OrderRow, int, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.repo.ListOrders(ctx, accountID, page, limit)
}

// Order 按单号取订单。
func (s *AccountService) Order(ctx context.Context, accountID int64, orderNo string) (mysql.OrderRow, error) {
	o, err := s.repo.OrderByNo(ctx, orderNo, accountID)
	if errors.Is(err, mysql.ErrNotFound) {
		return mysql.OrderRow{}, ErrOrderNotFound
	}
	if err != nil {
		return mysql.OrderRow{}, fmt.Errorf("service: 查询订单失败: %w", err)
	}
	return o, nil
}

// RedeemCard 核销卡密并延长会员。
//
// 两道频控，顺序固定「先冷却、后失败计数」：
//   - 冷却（10 秒一次）：挡住脚本连点与"换一张卡再试"的批量探测；
//   - 失败计数（1 分钟 5 次）：冷却挡不住"每 10 秒试一次"的慢速爆破，而卡号
//     印在卡上、口令空间不大，慢慢试就是可行的攻击面。
//
// ip 只在 accountID<=0（游客）时被 Cool 用上，登录用户按账号计数。
func (s *AccountService) RedeemCard(
	ctx context.Context, accountID int64, cardNo, cardPwd, ip string,
) (string, int, time.Time, error) {
	cardNo = strings.TrimSpace(cardNo)
	cardPwd = strings.TrimSpace(cardPwd)
	// 单码模型只要求 card_no；card_pwd 仅历史两段卡使用，由仓储层决定是否需要。
	if cardNo == "" {
		return "", 0, time.Time{}, ErrWeakInput
	}
	if err := s.cool.Cool(ctx, scopeCooldownCard, accountID, ip); err != nil {
		return "", 0, time.Time{}, err
	}
	if err := s.cardFailBlocked(ctx, accountID); err != nil {
		return "", 0, time.Time{}, err
	}
	kind, value, expires, err := s.repo.RedeemCard(ctx, accountID, cardNo, cardPwd, s.now())
	if err != nil {
		if isCardRejected(err) {
			s.recordCardFailure(ctx, accountID, err)
			return "", 0, time.Time{}, ErrCardInvalid
		}
		return "", 0, time.Time{}, fmt.Errorf("service: 核销卡密失败: %w", err)
	}
	// 核销成功就清掉失败计数：前几次可能只是手误，这一张才是对的。
	s.guard.Reset(ctx, cardFailRules(accountID)...)
	return kind, value, expires, nil
}

// isCardRejected 判断"这张卡现在不能用"：不存在 / 已用 / 口令错 / 停售。
//
// 用仓库的哨兵错误判定，不再匹配中文文案：文案改一个字，错误就会
// 从"卡密无效"静默变成 500，还查不出原因。
func isCardRejected(err error) bool {
	switch {
	case errors.Is(err, mysql.ErrCardNotFound),
		errors.Is(err, mysql.ErrCardUsed),
		errors.Is(err, mysql.ErrCardPasswordWrong),
		errors.Is(err, mysql.ErrCardStopped):
		return true
	default:
		return false
	}
}

// ApplyWithdraw 提交提现：校验最低金额与积分余额，扣分与建单同事务。
func (s *AccountService) ApplyWithdraw(ctx context.Context, in mysql.WithdrawRow) (int64, error) {
	minYuan, goldPerYuan, err := s.withdrawRates(ctx)
	if err != nil {
		return 0, err
	}
	if err := validateWithdraw(in, minYuan); err != nil {
		return 0, err
	}
	profile, err := s.repo.Profile(ctx, in.AccountID, s.now())
	if err != nil {
		return 0, fmt.Errorf("service: 读取账号失败: %w", err)
	}
	// 兑换步长按整积分：1.55 元 × 10 = 15.5 积分落进流水后，"为什么扣了 15.5"
	// 对用户和客服都解释不清，而半积分只能靠下次提现凑整。向下取整而不是四舍五入：
	// 宁少不多——多扣的半分是用户的，少扣的半分是我们自己的。
	in.Points = math.Floor(in.Amount * float64(goldPerYuan))
	if profile.Points < in.Points {
		return 0, ErrInsufficientPoints
	}
	id, err := s.repo.CreateWithdraw(ctx, in)
	if err != nil {
		return 0, fmt.Errorf("service: 提交提现失败: %w", err)
	}
	return id, nil
}

// withdrawRates 读取后台可配的最低头金额与积分兑换比例。
func (s *AccountService) withdrawRates(ctx context.Context) (int, int, error) {
	minYuan, err := s.repo.SettingInt(ctx, "withdraw_min_yuan", 1)
	if err != nil {
		return 0, 0, fmt.Errorf("service: 读取最低提现失败: %w", err)
	}
	goldPerYuan, err := s.repo.SettingInt(ctx, "gold_per_yuan", 10)
	if err != nil {
		return 0, 0, fmt.Errorf("service: 读取兑换比例失败: %w", err)
	}
	return minYuan, goldPerYuan, nil
}

// validateWithdraw 校验提现金额下限与收款信息必填项。
func validateWithdraw(in mysql.WithdrawRow, minYuan int) error {
	if in.Amount <= 0 || in.Amount < float64(minYuan) {
		return ErrWithdrawTooSmall
	}
	if strings.TrimSpace(in.AccountInfo) == "" || strings.TrimSpace(in.Realname) == "" {
		return ErrWeakInput
	}
	return nil
}

// Withdraws 返回提现记录。
func (s *AccountService) Withdraws(ctx context.Context, accountID int64, limit int) ([]mysql.WithdrawRow, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.repo.ListWithdraws(ctx, accountID, limit)
}
