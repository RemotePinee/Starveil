package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/payment"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 支付回调的错误：全部映射成对平台回 "fail"。
var (
	// ErrPayRejected 回调不可信（验签/金额/查单任一失败）。
	ErrPayRejected = errors.New("service: 支付回调被拒绝")
	// ErrPayNotConfigured 未配置商户参数。
	ErrPayNotConfigured = errors.New("service: 支付未配置")
)

// PaymentConfig 是易支付商户参数（全部来自环境变量，不落库明文）。
type PaymentConfig struct {
	PID       string
	Key       string
	API       string // 例如 https://pay.example.com/
	NotifyURL string
	ReturnURL string
	SiteName  string
}

// Enabled 判断是否配置完整。
func (c PaymentConfig) Enabled() bool {
	return c.PID != "" && c.Key != "" && c.API != ""
}

// PaymentRepo 是支付流程需要的仓库能力。
type PaymentRepo interface {
	OrderAmount(ctx context.Context, orderNo string) (mysql.PayOrder, error)
	MarkOrderPaid(ctx context.Context, orderNo, tradeNo string, now time.Time) (bool, error)
	GrantMembership(ctx context.Context, accountID int64, groupID, months int, now time.Time) error
	LogCallback(ctx context.Context, orderNo, tradeNo, raw string, verifyOK, queryOK bool, cents int64, result string)
}

// PaymentService 处理易支付回调。
//
// 防御顺序（任何一步失败都回 fail，且都留审计）：
//  1. 严格解析（白名单 / 拒绝数组与 & = ）
//  2. 本地验签（编码后拼接，恒定时间比较）
//  3. 交易状态必须是 TRADE_SUCCESS
//  4. 金额必须与本地订单逐分相等
//  5. 主动查单：平台侧查不到或未支付 → 拒绝（兜住"签名注入"伪造回调）
//  6. 幂等：只有 pending→paid 的那次调用才发权益
type PaymentService struct {
	repo   PaymentRepo
	cfg    PaymentConfig
	client *http.Client
	now    func() time.Time
}

// NewPaymentService 构造服务。
func NewPaymentService(repo PaymentRepo, cfg PaymentConfig) *PaymentService {
	return &PaymentService{
		repo:   repo,
		cfg:    cfg,
		client: &http.Client{Timeout: 6 * time.Second},
		now:    time.Now,
	}
}

// Config 返回商户配置（供下单用）。
func (s *PaymentService) Config() PaymentConfig { return s.cfg }

// Notify 处理回调；返回 nil 表示应当回 "success"。
func (s *PaymentService) Notify(ctx context.Context, raw url.Values) error {
	if !s.cfg.Enabled() {
		return ErrPayNotConfigured
	}
	rawJSON := encodeRaw(raw)

	order, p, cents, err := s.validate(ctx, raw, rawJSON)
	if err != nil {
		return err
	}

	if ok, qerr := s.queryOrder(ctx, p.OutTradeNo); qerr != nil || !ok {
		// 查单兜底：伪造回调在平台侧查不到订单
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, false, cents, "reject:query-failed")
		return fmt.Errorf("%w: 查单失败", ErrPayRejected)
	}

	applied, err := s.repo.MarkOrderPaid(ctx, p.OutTradeNo, p.TradeNo, s.now())
	if err != nil {
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, true, cents, "error:mark")
		return fmt.Errorf("service: 标记支付失败: %w", err)
	}
	if !applied {
		// 重复回调：已处理过，回 success 让平台停止重试
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, true, cents, "accept:duplicate")
		return nil
	}
	if err := s.repo.GrantMembership(ctx, order.AccountID, order.GroupID, monthsOf(order.Plan), s.now()); err != nil {
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, true, cents, "error:grant")
		return fmt.Errorf("service: 发放权益失败: %w", err)
	}
	s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, true, cents, "accept")
	return nil
}

// validate 执行解析 → 验签 → 状态 → 金额比对，任何一步失败都写审计并返回拒绝。
func (s *PaymentService) validate(
	ctx context.Context, raw url.Values, rawJSON string,
) (mysql.PayOrder, payment.Params, int64, error) {
	var zero mysql.PayOrder

	p, err := payment.ParseCallback(raw)
	if err != nil {
		s.repo.LogCallback(ctx, raw.Get("out_trade_no"), raw.Get("trade_no"), rawJSON, false, false, 0, "reject:parse")
		return zero, p, 0, fmt.Errorf("%w: %w", ErrPayRejected, err)
	}
	cents, err := payment.ParseAmount(p.Money)
	if err != nil {
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, false, false, 0, "reject:amount-format")
		return zero, p, 0, fmt.Errorf("%w: %w", ErrPayRejected, err)
	}
	if err := payment.Verify(p, s.cfg.Key); err != nil {
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, false, false, cents, "reject:sign")
		return zero, p, cents, fmt.Errorf("%w: %w", ErrPayRejected, err)
	}
	if !payment.TradeSuccess(p.TradeStatus) {
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, false, cents, "reject:trade-status")
		return zero, p, cents, fmt.Errorf("%w: %s", ErrPayRejected, p.TradeStatus)
	}
	order, err := s.repo.OrderAmount(ctx, p.OutTradeNo)
	if err != nil {
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, false, cents, "reject:order-not-found")
		return zero, p, cents, fmt.Errorf("%w: 订单不存在", ErrPayRejected)
	}
	if order.AmountCents != cents {
		// 用本地金额比对，绝不用回调里的 money 发权益
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, false, cents, "reject:amount-mismatch")
		return zero, p, cents, fmt.Errorf("%w: 金额不一致", ErrPayRejected)
	}
	return order, p, cents, nil
}

// queryOrder 调平台订单查询接口；只有明确"已支付"才返回 true。
func (s *PaymentService) queryOrder(ctx context.Context, orderNo string) (bool, error) {
	q := url.Values{}
	q.Set("act", "order")
	q.Set("pid", s.cfg.PID)
	q.Set("key", s.cfg.Key)
	q.Set("out_trade_no", orderNo)

	endpoint := strings.TrimRight(s.cfg.API, "/") + "/api.php?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()

	var out struct {
		Code int `json:"code"`
		Data struct {
			Status string `json:"status"`
			Money  string `json:"money"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return false, err
	}
	// status=1 表示已支付；部分版本用 TRADE_SUCCESS
	if out.Code != 1 {
		return false, nil
	}
	return out.Data.Status == "1" || payment.TradeSuccess(out.Data.Status), nil
}

// monthsOf 把套餐标识映射成月数；未知按 1 个月。
func monthsOf(plan string) int {
	switch strings.ToLower(strings.TrimSpace(plan)) {
	case "month", "monthly", "m1":
		return 1
	case "quarter", "m3":
		return 3
	case "year", "yearly", "m12":
		return 12
	default:
		return 1
	}
}

func encodeRaw(raw url.Values) string {
	b, err := json.Marshal(raw)
	if err != nil {
		return "{}"
	}
	return string(b)
}
