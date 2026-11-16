package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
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
)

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

// CreateOrder 建单；金额与渠道必须合法。
func (s *AccountService) CreateOrder(ctx context.Context, accountID int64, amount float64, payment, plan string, groupID int) (mysql.OrderRow, error) {
	if amount <= 0 || amount > 100000 {
		return mysql.OrderRow{}, ErrWeakInput
	}
	channels, err := s.repo.PayChannels(ctx)
	if err != nil {
		return mysql.OrderRow{}, fmt.Errorf("service: 读取支付渠道失败: %w", err)
	}
	if !hasChannel(channels, payment) {
		return mysql.OrderRow{}, fmt.Errorf("service: 不支持的支付渠道 %q", payment)
	}

	order := mysql.OrderRow{
		OrderNo:   NewOrderNo(s.now()),
		AccountID: accountID,
		Amount:    amount,
		Payment:   payment,
		Plan:      plan,
		GroupID:   groupID,
	}
	id, err := s.repo.CreateOrder(ctx, order)
	if err != nil {
		return mysql.OrderRow{}, fmt.Errorf("service: 建单失败: %w", err)
	}
	order.ID = id
	order.Status = "pending"
	return order, nil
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
func (s *AccountService) RedeemCard(ctx context.Context, accountID int64, cardNo, cardPwd string) (string, int, time.Time, error) {
	cardNo = strings.TrimSpace(cardNo)
	cardPwd = strings.TrimSpace(cardPwd)
	if cardNo == "" || cardPwd == "" {
		return "", 0, time.Time{}, ErrWeakInput
	}
	kind, value, expires, err := s.repo.RedeemCard(ctx, accountID, cardNo, cardPwd, s.now())
	if err != nil {
		if isCardRejected(err) {
			return "", 0, time.Time{}, ErrCardInvalid
		}
		return "", 0, time.Time{}, fmt.Errorf("service: 核销卡密失败: %w", err)
	}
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
	in.Points = in.Amount * float64(goldPerYuan)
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
