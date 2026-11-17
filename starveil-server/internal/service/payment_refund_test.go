package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/payment"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 退款链路的三种结局，以及每一种对数据库与权益的影响。
//
// 平台侧走真实 httptest + 真实的 form 编解码：签名这类"错一个字符就静默失效"
// 的东西，只有经过 net/url 才验得出来；落库换成 fake，
// 断言的是"该不该调 ConfirmRefund"，而不是 SQL 本身（那是 repo 测试的事）。

// 编译期断言：仓库实现满足退款契约。
//
// 放在测试里而不是业务文件：仓库侧少一个方法，本包先跑红，不必等 main.go 装配完才发现。
var _ RefundRepo = (*mysql.AccountRepo)(nil)

type fakeRefundRepo struct {
	order      mysql.RefundOrder
	orderErr   error
	byOrder    map[string]*mysql.RefundRow
	byNo       map[string]*mysql.RefundRow
	created    []mysql.RefundRow
	logs       []string
	confirmNos []string
	confirmErr error
	listErr    error
}

func newFakeRefundRepo() *fakeRefundRepo {
	return &fakeRefundRepo{
		byOrder: map[string]*mysql.RefundRow{},
		byNo:    map[string]*mysql.RefundRow{},
	}
}

func (f *fakeRefundRepo) RefundOrder(context.Context, string) (mysql.RefundOrder, error) {
	return f.order, f.orderErr
}

func (f *fakeRefundRepo) RefundByNo(_ context.Context, refundNo string) (mysql.RefundRow, error) {
	if row, ok := f.byNo[refundNo]; ok {
		return *row, nil
	}
	return mysql.RefundRow{}, mysql.ErrNotFound
}

func (f *fakeRefundRepo) RefundByOrderNo(_ context.Context, orderNo string) (mysql.RefundRow, error) {
	if row, ok := f.byOrder[orderNo]; ok {
		return *row, nil
	}
	return mysql.RefundRow{}, mysql.ErrNotFound
}

func (f *fakeRefundRepo) CreateRefund(_ context.Context, in mysql.RefundRow) (int64, error) {
	if _, ok := f.byOrder[in.OrderNo]; ok {
		return 0, mysql.ErrRefundExists
	}
	row := in
	f.created = append(f.created, in)
	f.byOrder[in.OrderNo] = &row
	f.byNo[in.RefundNo] = &row
	return int64(len(f.created)), nil
}

func (f *fakeRefundRepo) SetRefundState(_ context.Context, refundNo, status, msg string, _ time.Time) error {
	if row, ok := f.byNo[refundNo]; ok {
		row.Status, row.PlatformMsg = status, msg
	}
	return nil
}

func (f *fakeRefundRepo) ListRefunds(context.Context, string, int, int) ([]mysql.RefundRow, int, error) {
	return nil, 0, f.listErr
}

// ConfirmRefund 模拟仓库事务：置 success，并只在发过权益时回退天数。
func (f *fakeRefundRepo) ConfirmRefund(
	_ context.Context, refundNo, operator string, _ time.Time,
) (mysql.RefundOutcome, error) {
	f.confirmNos = append(f.confirmNos, refundNo)
	if f.confirmErr != nil {
		return mysql.RefundOutcome{}, f.confirmErr
	}
	row, ok := f.byNo[refundNo]
	if !ok {
		return mysql.RefundOutcome{}, mysql.ErrNotFound
	}
	out := mysql.RefundOutcome{
		OrderNo: row.OrderNo, RefundNo: refundNo,
		AmountCents: row.AmountCents, Status: mysql.RefundSuccess,
	}
	if row.Status == mysql.RefundSuccess {
		out.Already = true
		return out, nil
	}
	row.Status, row.Operator = mysql.RefundSuccess, operator
	if f.order.Granted {
		out.Revoked = true
		out.Days = payment.MemberDays(f.order.Days, f.order.Plan)
	}
	return out, nil
}

func (f *fakeRefundRepo) LogCallback(_ context.Context, _, _, _ string, _, _ bool, _ int64, result string) {
	f.logs = append(f.logs, result)
}

// refundPlatform 是假易支付：act=order 回金额，act=refund 先验签再回指定内容。
type refundPlatform struct {
	amountCents int64
	reply       string
	// status 是退款接口回的 HTTP 状态码，0 表示 200。
	status int
	// payStatus 是查单接口回的 data.status；空串按已支付（"1"），"0" 是明确未支付。
	payStatus string
	// queryFail 让查单接口回 500 + 非 JSON，模拟超时 / 查单接口未开通。
	queryFail    bool
	payKey       string
	signOK       bool
	seenRefundNo string
	calls        int
}

func (p *refundPlatform) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("act") {
		case "order":
			if p.queryFail {
				http.Error(w, "query boom", http.StatusInternalServerError)
				return
			}
			payStatus := p.payStatus
			if payStatus == "" {
				payStatus = "1"
			}
			_, _ = fmt.Fprintf(w, `{"code":1,"data":{"status":"%s","money":"%s"}}`,
				payStatus, payment.FormatAmount(p.amountCents))
		case "refund":
			p.calls++
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			p.seenRefundNo = r.PostForm.Get("refund_no")
			p.signOK = r.PostForm.Get("sign") == payment.Sign(payment.RefundPlain(r.PostForm), p.payKey)
			status := p.status
			if status == 0 {
				status = http.StatusOK
			}
			w.WriteHeader(status)
			_, _ = io.WriteString(w, p.reply)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// refundService 拼一个指向假平台的退款服务。
func refundService(t *testing.T, repo *fakeRefundRepo, p *refundPlatform) *RefundService {
	t.Helper()
	srv := p.start(t)
	pay := NewPaymentService(&fakePayRepo{}, PaymentConfig{
		PID: "1001", Key: p.payKey, API: srv.URL,
	})
	return NewRefundService(repo, pay)
}

func paidOrder(cents int64, days int) mysql.RefundOrder {
	return mysql.RefundOrder{
		OrderNo: "SF-20261117000001", AccountID: 7, AmountCents: cents,
		Status: "paid", Plan: "month", Days: days, GroupID: 3, Granted: true,
	}
}

func hasLog(logs []string, want string) bool {
	for _, v := range logs {
		if v == want {
			return true
		}
	}
	return false
}

// TestRequestRefundWhenPlatformHasNoRefundAPI：标准版没有退款接口时，
// 单子挂成 processing 并回 ErrRefundManual，**不动权益**——钱还没退。
func TestRequestRefundWhenPlatformHasNoRefundAPI(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	platform := &refundPlatform{amountCents: 990, status: http.StatusNotFound,
		reply: "<html>404 Not Found</html>", payKey: payTestKey}
	svc := refundService(t, repo, platform)

	res, err := svc.RequestRefund(context.Background(), RefundRequest{
		OrderNo: "SF-20261117000001", Reason: "用户申请退款", Operator: "admin:1",
	})
	if !errors.Is(err, ErrRefundManual) {
		t.Fatalf("平台不支持线上退款应返回 ErrRefundManual，得到 %v", err)
	}
	if !res.Manual || res.Status != mysql.RefundProcessing {
		t.Fatalf("结果应为 processing+manual，实际 %+v", res)
	}
	if !strings.HasPrefix(res.RefundNo, "RF") || len(res.RefundNo) != 22 {
		t.Fatalf("退款单号格式不对: %q", res.RefundNo)
	}
	if len(repo.confirmNos) != 0 {
		t.Fatalf("钱没退之前不能回退权益，实际调了 ConfirmRefund %v", repo.confirmNos)
	}
	if row := repo.byNo[res.RefundNo]; row == nil || row.Status != mysql.RefundProcessing {
		t.Fatalf("退款单应停在 processing，实际 %+v", row)
	}
	if !hasLog(repo.logs, "refund:manual") {
		t.Fatalf("缺 refund:manual 审计，实际 %v", repo.logs)
	}
}

// TestRequestRefundWhenPlatformRefusesWithUnsupportedText：有的版本用 code=0
// + "不支持退款"表达同一件事，同样按人工处理而不是失败。
func TestRequestRefundWhenPlatformRefusesWithUnsupportedText(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	platform := &refundPlatform{amountCents: 990, reply: `{"code":0,"msg":"该版本不支持退款"}`, payKey: payTestKey}
	svc := refundService(t, repo, platform)

	res, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo})
	if !errors.Is(err, ErrRefundManual) || res.Status != mysql.RefundProcessing {
		t.Fatalf("应转人工，得到 %v / %+v", err, res)
	}
	if !strings.Contains(res.PlatformMsg, "不支持") {
		t.Fatalf("平台原话要带回来，实际 %q", res.PlatformMsg)
	}
}

// TestRequestRefundPlatformSuccessRevokesBenefits：平台明确受理 → success，
// 并且必须走 ConfirmRefund（回退权益与订单状态都在那一步）。
func TestRequestRefundPlatformSuccessRevokesBenefits(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	platform := &refundPlatform{amountCents: 990, reply: `{"code":1,"msg":"ok"}`, payKey: payTestKey}
	svc := refundService(t, repo, platform)

	res, err := svc.RequestRefund(context.Background(), RefundRequest{
		OrderNo: repo.order.OrderNo, Operator: "admin:2",
	})
	if err != nil {
		t.Fatalf("平台受理应成功: %v", err)
	}
	if res.Status != mysql.RefundSuccess {
		t.Fatalf("状态应为 success，实际 %+v", res)
	}
	if !platform.signOK {
		t.Fatal("退款请求必须带可用签名（平台侧验签失败）")
	}
	if len(repo.confirmNos) != 1 || repo.confirmNos[0] != res.RefundNo {
		t.Fatalf("平台成功后必须落账一次，实际 %v", repo.confirmNos)
	}
	if repo.byNo[res.RefundNo].Operator != "admin:2" {
		t.Fatalf("操作人要落到退款单上，实际 %q", repo.byNo[res.RefundNo].Operator)
	}
	if !hasLog(repo.logs, "refund:success") {
		t.Fatalf("缺 refund:success 审计，实际 %v", repo.logs)
	}
}

// TestRequestRefundPlatformRefusalMarksFailed：平台收到并明确拒绝（余额不足），
// 记 failed 并把原话给运营——这种情况既不能重试成功，也不能当人工退款。
func TestRequestRefundPlatformRefusalMarksFailed(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	platform := &refundPlatform{amountCents: 990, reply: `{"code":0,"msg":"账户余额不足"}`, payKey: payTestKey}
	svc := refundService(t, repo, platform)

	_, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo})
	if !errors.Is(err, ErrRefundFailed) {
		t.Fatalf("平台明确拒绝应返回 ErrRefundFailed，得到 %v", err)
	}
	if len(repo.confirmNos) != 0 {
		t.Fatalf("拒绝时不能落账，实际 %v", repo.confirmNos)
	}
	if !hasLog(repo.logs, "refund:failed") {
		t.Fatalf("缺 refund:failed 审计，实际 %v", repo.logs)
	}
	row := repo.byOrder[repo.order.OrderNo]
	if row == nil || row.Status != mysql.RefundFailed {
		t.Fatalf("退款单应为 failed，实际 %+v", row)
	}
}

// TestRequestRefundRejectsDuplicate：一张单只能退一次（uk_order_no）。
func TestRequestRefundRejectsDuplicate(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	row := mysql.RefundRow{OrderNo: repo.order.OrderNo, RefundNo: "RF-OLD", Status: mysql.RefundSuccess}
	repo.byOrder[row.OrderNo] = &row
	platform := &refundPlatform{amountCents: 990, reply: `{"code":1}`, payKey: payTestKey}
	svc := refundService(t, repo, platform)

	_, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo})
	var invalid InvalidInput
	if !errors.As(err, &invalid) || !strings.Contains(invalid.Msg, "已退款完成") {
		t.Fatalf("已退款的单再发起应被拒并说明已退款完成，得到 %v", err)
	}
	if len(repo.created) != 0 || platform.calls != 0 {
		t.Fatalf("重复退款不该建单或请求平台: created=%d calls=%d", len(repo.created), platform.calls)
	}
}

// TestRequestRefundRejectsUnpaidOrder：pending/closed 的单不能退（钱还没到）。
func TestRequestRefundRejectsUnpaidOrder(t *testing.T) {
	for _, status := range []string{"pending", "closed", "failed"} {
		repo := newFakeRefundRepo()
		repo.order = paidOrder(990, 30)
		repo.order.Status = status
		platform := &refundPlatform{amountCents: 990, reply: `{"code":1}`, payKey: payTestKey}
		svc := refundService(t, repo, platform)

		var invalid InvalidInput
		if _, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo}); !errors.As(err, &invalid) {
			t.Fatalf("%s 状态的订单不该能退款，得到 %v", status, err)
		}
		if len(repo.created) != 0 {
			t.Fatalf("%s 状态不该建退款单", status)
		}
	}
}

// TestRequestRefundRejectsAmountMismatch：平台查单金额与订单不符（串单/改价），
// 先停手，不签退款请求。
func TestRequestRefundRejectsAmountMismatch(t *testing.T) {
	repo := newFakeRefundRepo()
	// 订单 12.00、平台只查到 5.00：典型串单/改价，必须先停手。
	repo.order = paidOrder(1200, 30)
	platform := &refundPlatform{amountCents: 500, reply: `{"code":1}`, payKey: payTestKey}
	svc := refundService(t, repo, platform)

	var invalid InvalidInput
	_, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo})
	if !errors.As(err, &invalid) || !strings.Contains(invalid.Msg, "不一致") {
		t.Fatalf("金额不一致必须拒绝，得到 %v", err)
	}
	if platform.calls != 0 || len(repo.created) != 0 {
		t.Fatalf("金额不一致时不该请求平台或建单: calls=%d created=%d", platform.calls, len(repo.created))
	}
	if !hasLog(repo.logs, "refund:amount-mismatch") {
		t.Fatalf("缺金额不一致审计，实际 %v", repo.logs)
	}
}

// TestRequestRefundWithoutPaymentConfig：没配商户参数（pay=nil）也能退，
// 只是走人工分支——退钱这件事不能依赖线上能力。
func TestRequestRefundWithoutPaymentConfig(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	svc := NewRefundService(repo, nil)

	res, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo})
	if !errors.Is(err, ErrRefundManual) || res.Status != mysql.RefundProcessing {
		t.Fatalf("未配置支付应转人工，得到 %v / %+v", err, res)
	}
	if len(repo.confirmNos) != 0 {
		t.Fatal("未配置支付时不该落账")
	}
}

func TestConfirmRefundRevokesOnlyGrantedOrders(t *testing.T) {
	cases := []struct {
		name    string
		granted bool
		days    int
	}{
		// 7 天体验卡：回退必须扣 7 天，不是"一个月 30 天"。
		{"发过权益：扣回本单天数", true, 7},
		{"没发过权益：不动账号", false, 30},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := newFakeRefundRepo()
			repo.order = paidOrder(990, c.days)
			repo.order.Granted = c.granted
			row := mysql.RefundRow{OrderNo: repo.order.OrderNo, RefundNo: "RF-1", Status: mysql.RefundProcessing}
			repo.byNo[row.RefundNo] = &row
			svc := NewRefundService(repo, nil)

			out, err := svc.ConfirmRefund(context.Background(), row.RefundNo, "admin:9")
			if err != nil {
				t.Fatalf("确认退款失败: %v", err)
			}
			want := c.days
			if !c.granted {
				want = 0
			}
			if out.Days != want || out.Revoked != c.granted {
				t.Fatalf("回退天数应为 %d（revoked=%v），实际 %d/%v", want, c.granted, out.Days, out.Revoked)
			}
			if !hasLog(repo.logs, "refund:success") {
				t.Fatalf("缺 refund:success 审计，实际 %v", repo.logs)
			}
		})
	}
}

// TestConfirmRefundIsIdempotent：后台点两次不该重复扣权益。
func TestConfirmRefundIsIdempotent(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	row := mysql.RefundRow{OrderNo: repo.order.OrderNo, RefundNo: "RF-1", Status: mysql.RefundProcessing}
	repo.byNo[row.RefundNo] = &row
	svc := NewRefundService(repo, nil)

	if _, err := svc.ConfirmRefund(context.Background(), row.RefundNo, "admin:9"); err != nil {
		t.Fatalf("首次确认失败: %v", err)
	}
	out, err := svc.ConfirmRefund(context.Background(), row.RefundNo, "admin:9")
	if err != nil {
		t.Fatalf("重复确认不该报错: %v", err)
	}
	if !out.Already {
		t.Fatal("重复确认应返回 Already=true")
	}
	if !hasLog(repo.logs, "refund:success") {
		t.Fatal("首次确认必须留 success 审计")
	}
}

// TestConfirmRefundRejectsUnknownNo：单号打错要给出可读提示，而不是 500。
func TestConfirmRefundRejectsUnknownNo(t *testing.T) {
	repo := newFakeRefundRepo()
	svc := NewRefundService(repo, nil)

	var invalid InvalidInput
	if _, err := svc.ConfirmRefund(context.Background(), "RF-NOPE", "admin:9"); !errors.As(err, &invalid) {
		t.Fatalf("未知退款单应返回参数错误，得到 %v", err)
	}
}
