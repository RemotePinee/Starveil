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

// 主动查单（reconcile）的时间窗与批量。
const (
	// reconcileMinAge 是"太新不查"的下限：2 分钟内的单用户还在收银台，
	// 平台侧必然未支付；2 分钟也覆盖了微信/支付宝异步通知的正常延迟。
	reconcileMinAge = 2 * time.Minute
	// reconcileMaxAge 是"太老不查"的上限：7 天前的单平台侧多半已过期或被清理，
	// 且几乎都是用户没付；继续每分钟查只是消耗平台配额（易支付有频率限制）。
	reconcileMaxAge = 7 * 24 * time.Hour
	// reconcileMaxBatch 是单轮上限：查单是串行 HTTP（平台按 IP/商户限频，并发只会
	// 更快撞限流），20 单 × 6 秒超时已经两分钟，再多就赶不上下一次 tick。
	reconcileMaxBatch = 20
)

// clampReconcileBatch 兜住调用方传 0 或超大值。
func clampReconcileBatch(limit int) int {
	if limit <= 0 || limit > reconcileMaxBatch {
		return reconcileMaxBatch
	}
	return limit
}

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
	// PendingOrdersForReconcile 取时间窗内仍待支付的订单（主动查单用）。
	PendingOrdersForReconcile(ctx context.Context, newerThan, olderThan time.Time, limit int) ([]mysql.PayOrder, error)
	// SettleOrder 在一个事务里完成「标记已支付 + 发放权益」，返回本次是否发放。
	// days 是本次该发的会员天数（订单上的套餐快照，老订单由调用方回退推月）。
	SettleOrder(ctx context.Context, orderNo, tradeNo string, days int, now time.Time) (bool, error)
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
//  6. 结算：标记已支付与发放权益在同一事务里（SettleOrder），只有 pending→paid 的那次算数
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

	// 查单是唯一不依赖回调的交叉验证：回调可能被伪造，也可能金额被改。
	// 平台返回的金额与本地订单不一致时一律拒绝——宁可人工介入，也不按错的钱发权益。
	qr, qerr := s.queryOrder(ctx, p.OutTradeNo)
	if qerr != nil || !qr.Paid {
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, false, cents, "reject:query-failed")
		return fmt.Errorf("%w: 查单失败", ErrPayRejected)
	}
	if qr.Cents > 0 && qr.Cents != order.AmountCents {
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, false, cents, "reject:query-amount-mismatch")
		return fmt.Errorf("%w: 平台金额与订单不一致", ErrPayRejected)
	}

	// 标记支付与发放权益必须同一个事务：分开提交时后一步失败就是"钱收了会员没发"，
	// 而平台重试会落在 duplicate 分支直接回 success，权益永久丢失。
	// 天数取订单上的套餐快照，不按当前套餐价重算（改价后历史单的时长不能变）。
	applied, err := s.repo.SettleOrder(ctx, p.OutTradeNo, p.TradeNo, memberDaysOf(order), s.now())
	if err != nil {
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, true, cents, "error:settle")
		return fmt.Errorf("service: 订单结算失败: %w", err)
	}
	if !applied {
		// 重复回调，或订单已是 closed/failed：不再发权益，回 success 让平台停止重试
		s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, true, cents, "accept:duplicate")
		return nil
	}
	s.repo.LogCallback(ctx, p.OutTradeNo, p.TradeNo, rawJSON, true, true, cents, "accept")
	return nil
}

// ReconcilePending 对一批 pending 订单主动向平台查单；平台已支付的补结算。
//
// 这是回调丢失时的唯一兜底：平台重试耗尽、回调被网关拦掉、进程重启错过，
// 订单都会永远停在 pending，30 分钟后还会被关单；而 SettleUngranted 只捞
// paid 未发放的单，捞不到它们。主动查单不依赖对方行为，是"钱付了但系统不知道"
// 的最后一道网。
//
// 返回本次补结算成功的单数。未配置支付时直接返回 (0, nil)：没开支付的部署
// 不该让调度器每分钟刷一条失败日志。
func (s *PaymentService) ReconcilePending(ctx context.Context, limit int) (int, error) {
	if !s.cfg.Enabled() {
		return 0, nil
	}
	now := s.now()
	// newerThan 是下界（7 天前的单不再查），olderThan 是上界（2 分钟内的单还在收银台）。
	list, err := s.repo.PendingOrdersForReconcile(ctx,
		now.Add(-reconcileMaxAge), now.Add(-reconcileMinAge), clampReconcileBatch(limit))
	if err != nil {
		return 0, fmt.Errorf("service: 读取待核对订单失败: %w", err)
	}
	settled := 0
	for _, o := range list {
		if s.reconcileOne(ctx, o, now) {
			settled++
		}
	}
	return settled, nil
}

// reconcileOne 对单笔订单查一次平台并按回调同款路径结算；返回是否真的补发了权益。
//
// 单笔失败只写审计并返回 false，不把错误抛给调用方：一批里有一张单的平台请求
// 超时，不该让其余订单跟着等下一轮。串行而不是并发同样是这个道理——
// 易支付按 IP/商户限频，并发只会更快撞限流，把"偶发丢失"变成"整批失败"。
func (s *PaymentService) reconcileOne(ctx context.Context, o mysql.PayOrder, now time.Time) bool {
	qr, err := s.queryOrder(ctx, o.OrderNo)
	if err != nil {
		s.logReconcile(ctx, o, false, "reconcile:query-failed")
		return false
	}
	// 未支付是常态，不写审计：否则每轮都会把还开着收银台的 pending 单刷进
	// payment_log，真正的异常反而被淹没。
	if !qr.Paid {
		return false
	}
	// 金额交叉校验：查单也会被平台侧改价/串单影响，与订单金额不符时只记审计不动账。
	if qr.Cents > 0 && qr.Cents != o.AmountCents {
		s.logReconcile(ctx, o, false, "reject:reconcile-amount-mismatch")
		return false
	}
	applied, err := s.repo.SettleOrder(ctx, o.OrderNo, "", memberDaysOf(o), now)
	if err != nil {
		s.logReconcile(ctx, o, true, "error:reconcile-settle")
		return false
	}
	if !applied {
		// 回调或另一轮 reconcile 已经结算过：留一条跳过审计，对账时能解释"查到了但没动作"。
		s.logReconcile(ctx, o, true, "accept:reconcile-skipped")
		return false
	}
	s.logReconcile(ctx, o, true, "accept:reconcile")
	return true
}

// logReconcile 写一条主动查单的审计，与回调审计落同一张 payment_log。
//
// verify_ok 恒为 1：这里没有回调、也就没有签名可验；置 0 会让"验签失败"的巡检
// 条件把所有对账行都当成攻击。真正区分动作的是 result 前缀
// （accept:reconcile* / reconcile:query-failed / error:reconcile-*）。
func (s *PaymentService) logReconcile(ctx context.Context, o mysql.PayOrder, queryOK bool, result string) {
	s.repo.LogCallback(ctx, o.OrderNo, "", "", true, queryOK, o.AmountCents, result)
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

// QueryResult 是平台查单的结论。
//
// 除了"是否已支付"，还带平台声明的金额：回调可以被伪造，查单也会被平台侧的
// 改价/串单影响，两条路径都拿它跟本地订单交叉校验，任何一边对不上都不动账。
type QueryResult struct {
	Paid bool
	// Cents 是平台返回的金额（分）。解析失败或平台没给时是 0——此时只跳过金额校验，
	// 不因为"拿不到金额"就拒绝一笔已经确认支付的订单。
	Cents int64
}

// queryOrder 调平台订单查询接口；只有明确"已支付"才认为 Paid。
func (s *PaymentService) queryOrder(ctx context.Context, orderNo string) (QueryResult, error) {
	var fail QueryResult
	q := url.Values{}
	q.Set("act", "order")
	q.Set("pid", s.cfg.PID)
	q.Set("key", s.cfg.Key)
	q.Set("out_trade_no", orderNo)

	endpoint := strings.TrimRight(s.cfg.API, "/") + "/api.php?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fail, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fail, err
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
		return fail, err
	}
	// status=1 表示已支付；部分版本用 TRADE_SUCCESS
	if out.Code != 1 {
		return fail, nil
	}
	paid := out.Data.Status == "1" || payment.TradeSuccess(out.Data.Status)
	var cents int64
	if out.Data.Money != "" {
		if parsed, perr := payment.ParseAmount(out.Data.Money); perr == nil {
			cents = parsed
		}
	}
	return QueryResult{Paid: paid, Cents: cents}, nil
}
func memberDaysOf(o mysql.PayOrder) int { return payment.MemberDays(o.Days, o.Plan) }

func encodeRaw(raw url.Values) string {
	b, err := json.Marshal(raw)
	if err != nil {
		return "{}"
	}
	return string(b)
}
