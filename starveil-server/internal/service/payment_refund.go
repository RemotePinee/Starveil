package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/payment"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 退款链路的错误。
//
// 只用两个哨兵：其余"参数不对/订单不存在/状态不允许"都走 invalidInput，
// 因为那些文案要原样告诉运营是哪张单、什么状态；这里两个是**流程分叉**，
// 调用方要根据它们选不同的回包，不能靠比字符串。
var (
	// ErrRefundManual 平台没有可用的线上退款接口（或本次请求没送达），
	// 需要到商户后台手动退款后再回来点确认。这不是失败：钱还能退，只是要人操作。
	ErrRefundManual = errors.New("service: 需在商户后台手动退款后确认")
	// ErrRefundFailed 平台明确拒绝退款（余额不足、订单不可退等）。
	ErrRefundFailed = errors.New("service: 平台拒绝退款")
)

// 平台退款请求的超时。
//
// 比查单的 6 秒长：退款是写操作，平台侧可能先落账再回包，
// 过早断开会让"钱退了但我们这边没收到成功"变成必须人工核对的悬案。
const refundTimeout = 10 * time.Second

// RefundRepo 是退款流程需要的仓库能力。
type RefundRepo interface {
	// RefundOrder 取退款决策所需的订单快照（状态、金额、天数、是否发过权益）。
	RefundOrder(ctx context.Context, orderNo string) (mysql.RefundOrder, error)
	RefundByNo(ctx context.Context, refundNo string) (mysql.RefundRow, error)
	RefundByOrderNo(ctx context.Context, orderNo string) (mysql.RefundRow, error)
	CreateRefund(ctx context.Context, in mysql.RefundRow) (int64, error)
	SetRefundState(ctx context.Context, refundNo, status, platformMsg string, now time.Time) error
	ListRefunds(ctx context.Context, status string, page, limit int) ([]mysql.RefundRow, int, error)
	// ConfirmRefund 事务内完成「退款单 success + 订单 refunded + 回退权益」。
	ConfirmRefund(ctx context.Context, refundNo, operator string, now time.Time) (mysql.RefundOutcome, error)
	LogCallback(ctx context.Context, orderNo, tradeNo, raw string, verifyOK, queryOK bool, cents int64, result string)
}

// RefundRequest 是一次后台退款请求。
//
// 用结构体而不是位置参数：Operator 是审计归属、Reason 是给人和平台看的，
// 两个都是字符串，位置传反了编译不会报错，事后却查不出是谁退的。
type RefundRequest struct {
	OrderNo  string
	Reason   string
	Operator string
}

// RefundResult 是一次退款请求的结论。
type RefundResult struct {
	RefundNo string
	Status   string
	// Manual 为 true 表示平台不支持线上退款，需要人工去商户后台退完再确认。
	Manual      bool
	PlatformMsg string
}

// RefundService 处理退款请求与人工确认。
//
// 两条路径共用同一个落账函数（仓库的 ConfirmRefund）：
//   - 平台返回成功 → 直接落账；
//   - 人工确认已退款 → 同样落账。
//
// 分开写两份"退款成功"的逻辑迟早会漏掉其中一个副作用（回退权益 / 订单状态），
// 而那正是最贵的错账。
type RefundService struct {
	repo   RefundRepo
	pay    *PaymentService
	client *http.Client
	now    func() time.Time
}

// NewRefundService 构造服务。
//
// pay 可以为 nil（部署没开支付）：此时一律走"人工退款"分支，
// 不因为拿不到商户配置就把退款入口整个关掉——退钱这件事不能依赖线上能力。
func NewRefundService(repo RefundRepo, pay *PaymentService) *RefundService {
	return &RefundService{
		repo:   repo,
		pay:    pay,
		client: &http.Client{Timeout: refundTimeout},
		now:    time.Now,
	}
}

// ListRefunds 分页查退款单。
func (s *RefundService) ListRefunds(
	ctx context.Context, status string, page, limit int,
) ([]mysql.RefundRow, int, error) {
	status = strings.TrimSpace(status)
	if status != "" && !validRefundStatus(status) {
		return nil, 0, invalidInput("service: 未知的退款状态 %q", status)
	}
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	out, total, err := s.repo.ListRefunds(ctx, status, page, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 退款列表失败: %w", err)
	}
	return out, total, nil
}

// validRefundStatus 只放行库里的四个枚举值：未知状态会让后台列表永远空着，
// 运营却以为是"没有退款"。
func validRefundStatus(status string) bool {
	switch status {
	case mysql.RefundRequested, mysql.RefundProcessing, mysql.RefundSuccess, mysql.RefundFailed:
		return true
	default:
		return false
	}
}

// RequestRefund 发起退款：建单 → 尝试平台退款 → 落状态。
//
// 返回 (结果, ErrRefundManual) 时结果里**带退款单号**：运营要靠它回来确认，
// 丢掉单号等于让这半截流程失去入口。
func (s *RefundService) RequestRefund(ctx context.Context, in RefundRequest) (RefundResult, error) {
	order, err := s.refundableOrder(ctx, in)
	if err != nil {
		return RefundResult{}, err
	}
	row := mysql.RefundRow{
		OrderNo: order.OrderNo, RefundNo: s.newRefundNo(),
		AmountCents: order.AmountCents, Reason: truncateRefundMsg(in.Reason, 255),
		Status: mysql.RefundRequested, Operator: strings.TrimSpace(in.Operator),
	}
	if _, err := s.repo.CreateRefund(ctx, row); err != nil {
		if errors.Is(err, mysql.ErrRefundExists) {
			return RefundResult{}, invalidInput("service: 订单 %s 已退过款", order.OrderNo)
		}
		return RefundResult{}, fmt.Errorf("service: 建退款单失败: %w", err)
	}
	return s.drivePlatform(ctx, row)
}

// refundableOrder 校验并取出可退款的订单。
//
// 只允许 paid：pending 是"钱还没到"，closed/failed 是"没收钱"，
// refunded 是"已经退过"——对这几种建退款单都会让账多退或少收。
func (s *RefundService) refundableOrder(ctx context.Context, in RefundRequest) (mysql.RefundOrder, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return mysql.RefundOrder{}, invalidInput("service: 订单号不能为空")
	}
	order, err := s.repo.RefundOrder(ctx, orderNo)
	if errors.Is(err, mysql.ErrNotFound) {
		return mysql.RefundOrder{}, invalidInput("service: 订单 %s 不存在", orderNo)
	}
	if err != nil {
		return mysql.RefundOrder{}, err
	}
	if err := checkRefundableOrder(order); err != nil {
		return mysql.RefundOrder{}, err
	}
	if _, err := s.repo.RefundByOrderNo(ctx, orderNo); err == nil {
		return mysql.RefundOrder{}, invalidInput("service: 订单 %s 已退过款", orderNo)
	} else if !errors.Is(err, mysql.ErrNotFound) {
		return mysql.RefundOrder{}, fmt.Errorf("service: 查询已有退款单失败: %w", err)
	}
	return order, s.crossCheckAmount(ctx, order)
}

// checkRefundableOrder 判断订单状态与金额是否允许退款。
func checkRefundableOrder(order mysql.RefundOrder) error {
	switch order.Status {
	case "paid":
	case "refunded":
		return invalidInput("service: 订单 %s 已退款", order.OrderNo)
	default:
		return invalidInput("service: 订单 %s 状态为 %s，不能退款", order.OrderNo, order.Status)
	}
	if order.AmountCents <= 0 {
		// 0 元订单退不出东西，能走到这里说明订单被人工改过；宁可拒绝也不签一个 0 元请求。
		return invalidInput("service: 订单 %s 金额异常，不能退款", order.OrderNo)
	}
	return nil
}

// crossCheckAmount 用平台查单交叉校验金额。
//
// 只有"平台明确给出金额且与本地不一致"才拒绝——那说明串单或改价，
// 退错钱比退不了更严重。查单接口在标准版不一定开通、也可能超时，
// 拿不到金额不阻断运营已经决定要退的单，只留一条审计。
func (s *RefundService) crossCheckAmount(ctx context.Context, order mysql.RefundOrder) error {
	if !s.enabled() {
		return nil
	}
	qr, err := s.pay.queryOrder(ctx, order.OrderNo)
	if err != nil {
		s.log(ctx, order.OrderNo, order.AmountCents, "refund:query-failed")
		return nil
	}
	if qr.Cents > 0 && qr.Cents != order.AmountCents {
		s.log(ctx, order.OrderNo, order.AmountCents, "refund:amount-mismatch")
		return invalidInput("service: 平台金额 %d 分与订单金额 %d 分不一致，已拒绝退款",
			qr.Cents, order.AmountCents)
	}
	return nil
}

// drivePlatform 按平台能力推进退款单状态。
//
// 三种结局：平台受理（success）、平台没有退款能力（processing + 人工）、
// 平台明确拒绝（failed）。**任何非 code=1 的响应都不会被当成成功**：
// 退款这件事宁可挂起等人确认，也不能凭一句模糊回包就把钱记为已退。
func (s *RefundService) drivePlatform(ctx context.Context, row mysql.RefundRow) (RefundResult, error) {
	if !s.enabled() {
		return s.markManual(ctx, row, "未配置支付商户参数")
	}
	msg, unsupported, err := s.callPlatform(ctx, row)
	if unsupported {
		return s.markManual(ctx, row, msg)
	}
	if err != nil {
		return RefundResult{}, s.markFailed(ctx, row, firstNonEmpty(msg, err.Error()))
	}
	return s.settle(ctx, row)
}

// markManual 把退款单挂成 processing，并让调用方知道要去商户后台手动退。
//
// 为什么不直接报错失败：标准版易支付压根没有退款 API，报错会让运营以为
// "系统坏了"，实际只是这一步必须人去点；挂起 + 明确提示才能把流程走完。
func (s *RefundService) markManual(
	ctx context.Context, row mysql.RefundRow, msg string,
) (RefundResult, error) {
	msg = truncateRefundMsg(firstNonEmpty(msg, "平台未提供退款接口"), 255)
	s.advance(ctx, row, mysql.RefundProcessing, msg)
	s.log(ctx, row.OrderNo, row.AmountCents, "refund:manual")
	return RefundResult{
		RefundNo: row.RefundNo, Status: mysql.RefundProcessing, Manual: true, PlatformMsg: msg,
	}, ErrRefundManual
}

// markFailed 记录平台明确拒绝，并返回带平台原话的错误。
func (s *RefundService) markFailed(ctx context.Context, row mysql.RefundRow, msg string) error {
	msg = truncateRefundMsg(msg, 255)
	s.advance(ctx, row, mysql.RefundFailed, msg)
	s.log(ctx, row.OrderNo, row.AmountCents, "refund:failed")
	return fmt.Errorf("%w: %s", ErrRefundFailed, msg)
}

// platformReply 是平台回包的解析结果。
type platformReply struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

// callPlatform 调平台退款接口。
//
// 返回 (平台原话, 平台不支持, 明确失败)。三者组合的含义：
//   - unsupported=true：这个平台版本没有退款能力（404、非 2xx、非 JSON、原因含"不支持"）；
//   - err!=nil：平台收到并明确拒绝（余额不足等），需要人看原话判断；
//   - 都没有：平台受理，可以落账。
func (s *RefundService) callPlatform(
	ctx context.Context, row mysql.RefundRow,
) (string, bool, error) {
	cfg := s.pay.Config()
	if err := payment.ValidateRefundRequest(row.OrderNo, row.RefundNo, row.AmountCents); err != nil {
		// 我们自己的单号/金额不合法属于程序错误，不该拿去请求平台。
		return "", false, err
	}
	form := payment.BuildRefundRequest(
		payment.RefundEndpoint{PID: cfg.PID, API: cfg.API},
		row.OrderNo, row.RefundNo, row.AmountCents, cfg.Key)
	endpoint := strings.TrimRight(cfg.API, "/") + "/api.php?act=refund"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint,
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", true, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.client.Do(req)
	if err != nil {
		// 网络失败对运营的结论与"平台不支持"一样：线上这条路走不通，先挂起。
		return "平台退款请求失败: " + err.Error(), true, nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Sprintf("平台返回 HTTP %d", resp.StatusCode), true, nil
	}
	return s.parseReply(resp.Body)
}

// parseReply 解析平台回包；非 JSON 一律按"没有退款接口"处理。
//
// 标准版的 api.php 对未知 act 常直接吐 HTML 404 页面，不是 JSON——
// 把它当成"平台不支持"比当成"失败"更贴近事实。
func (s *RefundService) parseReply(body io.Reader) (string, bool, error) {
	var out platformReply
	if err := json.NewDecoder(io.LimitReader(body, 64<<10)).Decode(&out); err != nil {
		return "平台回包不是合法 JSON", true, nil
	}
	if out.Code == 1 {
		return out.Msg, false, nil
	}
	if refundUnsupportedMsg(out.Msg) {
		return out.Msg, true, nil
	}
	return out.Msg, false, fmt.Errorf("平台返回 code=%d", out.Code)
}

// refundUnsupportedMsg 判断平台拒绝原因是不是"这个版本没有退款接口"。
//
// 关键字而不是枚举 code：易支付各定制版的错误码完全不统一，
// 唯一稳定可用的信号只有文案。命中就挂起等人工，不会误记为失败。
func refundUnsupportedMsg(msg string) bool {
	lower := strings.ToLower(msg)
	for _, kw := range []string{"不支持", "未开通", "无此", "不存在", "no such", "not support", "unsupported"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// settle 落账：退款单 success + 订单 refunded + 回退权益（同一事务）。
func (s *RefundService) settle(ctx context.Context, row mysql.RefundRow) (RefundResult, error) {
	out, err := s.repo.ConfirmRefund(ctx, row.RefundNo, row.Operator, s.now())
	if err != nil {
		// 平台说退了但本地没落上：这是必须人工核对的账，日志里留全。
		s.log(ctx, row.OrderNo, row.AmountCents, "refund:confirm-failed")
		return RefundResult{}, fmt.Errorf("service: 平台已受理但本地落账失败: %w", err)
	}
	s.log(ctx, out.OrderNo, out.AmountCents, "refund:success")
	return RefundResult{RefundNo: row.RefundNo, Status: mysql.RefundSuccess}, nil
}

// ConfirmRefund 人工确认退款已完成，随后回退权益。
//
// 标准版只能手动退，所以这个入口不是"备选方案"而是主路径之一；
// 重复确认是幂等的（返回 Already=true），后台点两次不会重复扣权益。
func (s *RefundService) ConfirmRefund(
	ctx context.Context, refundNo, operator string,
) (mysql.RefundOutcome, error) {
	refundNo = strings.TrimSpace(refundNo)
	if refundNo == "" {
		return mysql.RefundOutcome{}, invalidInput("service: 退款单号不能为空")
	}
	out, err := s.repo.ConfirmRefund(ctx, refundNo, operator, s.now())
	if errors.Is(err, mysql.ErrNotFound) {
		return mysql.RefundOutcome{}, s.notFoundReason(ctx, refundNo)
	}
	if err != nil {
		return mysql.RefundOutcome{}, fmt.Errorf("service: 确认退款失败: %w", err)
	}
	if !out.Already {
		s.log(ctx, out.OrderNo, out.AmountCents, "refund:success")
	}
	return out, nil
}

// notFoundReason 把仓库的 ErrNotFound 拆成两句运营能看懂的提示。
//
// 仓库层的同一个哨兵对应两种完全不同的现场：单号打错了，或订单在确认前
// 被并发改成了别的状态（后台关单、另一笔退款先落账）。回一句笼统的
// "不存在"会让运营一直重试，而真正的原因其实需要他去查订单。
func (s *RefundService) notFoundReason(ctx context.Context, refundNo string) error {
	if _, err := s.repo.RefundByNo(ctx, refundNo); errors.Is(err, mysql.ErrNotFound) {
		return invalidInput("service: 退款单 %s 不存在", refundNo)
	}
	return invalidInput("service: 退款单 %s 的订单已不是已支付状态", refundNo)
}

// advance 推进退款单状态；写失败只留审计、不打断主流程。
//
// 退款单本身已经落库，运营仍可按单号确认；因为一次状态写失败就丢掉
// 这次退款（并让前端收到 500）反而是更大的损失。
func (s *RefundService) advance(ctx context.Context, row mysql.RefundRow, status, msg string) {
	if err := s.repo.SetRefundState(ctx, row.RefundNo, status, msg, s.now()); err != nil {
		s.log(ctx, row.OrderNo, row.AmountCents, "refund:state-failed")
	}
}

// log 写一条退款审计（与回调审计落同一张 payment_log）。
//
// verify_ok / query_ok 恒为 1：退款这条路上没有平台回调、也就没有签名可验，
// 置 0 会让"验签失败"巡检把这行当成攻击。区分动作靠 result 的 refund:* 前缀。
func (s *RefundService) log(ctx context.Context, orderNo string, cents int64, result string) {
	s.repo.LogCallback(ctx, orderNo, "", "", true, true, cents, result)
}

// enabled 判断是否配好商户参数；pay 为 nil 时按未配置处理。
func (s *RefundService) enabled() bool {
	return s.pay != nil && s.pay.Config().Enabled()
}

// newRefundNo 生成退款单号：RF + 秒级时间 + 6 位随机十六进制。
//
// 必须我们自己生成：各版本退款接口的返回字段不一致，有的根本不回退款号，
// 确认时只能靠本地单号找回这笔退款。随机段用 crypto/rand，
// 同一秒内的两笔退款才不会撞 uk_refund_no。
func (s *RefundService) newRefundNo() string {
	now := s.now()
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		// 熵源异常只可能发生在极端环境；退回纳秒仍能保证进程内唯一，
		// 比让退款入口整体不可用更可接受。
		return fmt.Sprintf("RF%s%09d", now.Format("20060102150405"), now.Nanosecond())
	}
	return "RF" + now.Format("20060102150405") + strings.ToUpper(hex.EncodeToString(buf))
}

// truncateRefundMsg 按 rune 截断，避免把多字节字符切成半个写进 VARCHAR。
func truncateRefundMsg(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

// firstNonEmpty 取第一个非空串，用于"平台原话优先、否则用错误文本"。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
