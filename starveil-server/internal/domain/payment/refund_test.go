package payment

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

// 退款请求的签名与字段加固。
//
// 和 epay_test.go 同风格：表驱动 + 断言"缺一个字符就失败"。
// 这里验的不是平台会不会认，而是**我们签出去的东西是否可被篡改**——
// 签名串一旦漏编码，值里的 & 就能多拼一个 money 参数。

func refundForm(cfg RefundEndpoint, cents int64) url.Values {
	return BuildRefundRequest(cfg, "SF20261117000001", "RF20261117000001ABCDEF", cents, testKey)
}

func TestBuildRefundRequestSignsSameFieldsAsVerify(t *testing.T) {
	cfg := RefundEndpoint{PID: "1001", API: "https://pay.example.com"}
	v := refundForm(cfg, 990)
	// 独立复算一遍：字段表来自 RefundSignFields，与构建函数共用同一份白名单。
	want := Sign(RefundPlain(v), testKey)
	if got := v.Get("sign"); got != want {
		t.Fatalf("退款签名与 Sign 口径不一致: got %s want %s", got, want)
	}
	if v.Get("sign_type") != SignType {
		t.Fatalf("sign_type 必须是服务端固定的 %s，实际 %s", SignType, v.Get("sign_type"))
	}
	if v.Get("money") != "9.90" {
		t.Fatalf("金额必须格式化成两位小数，实际 %q", v.Get("money"))
	}
	if v.Get("pid") != cfg.PID {
		t.Fatalf("商户号必须来自配置，实际 %q", v.Get("pid"))
	}
}

func TestBuildRefundRequestSignsOnlyWhitelistedFields(t *testing.T) {
	v := refundForm(RefundEndpoint{PID: "1001"}, 1)
	// act 是 URL 上的动作，不参与签名；它若出现在表单里，平台会拿到两个动作来源。
	if v.Has("act") {
		t.Fatal("act 属于 URL，不该进签名表单")
	}
	allowed := map[string]bool{"sign": true, "sign_type": true}
	for _, name := range RefundSignFields() {
		allowed[name] = true
	}
	for name := range v {
		if !allowed[name] {
			t.Fatalf("表单里出现了白名单外的字段 %q", name)
		}
	}
}

func TestBuildRefundRequestSignatureChangesWithAmount(t *testing.T) {
	cfg := RefundEndpoint{PID: "1001"}
	low, high := refundForm(cfg, 100), refundForm(cfg, 10000)
	if low.Get("sign") == high.Get("sign") {
		t.Fatal("金额不同必须产生不同签名（否则可被改价退款）")
	}
}

func TestBuildRefundRequestSignatureChangesWithRefundNo(t *testing.T) {
	cfg := RefundEndpoint{PID: "1001"}
	a := BuildRefundRequest(cfg, "SF-1", "RF-1", 100, testKey)
	b := BuildRefundRequest(cfg, "SF-1", "RF-2", 100, testKey)
	if a.Get("sign") == b.Get("sign") {
		t.Fatal("退款单号必须参与签名（平台侧靠它做幂等）")
	}
}

func TestValidateRefundRequestAcceptsGeneratedIdentifiers(t *testing.T) {
	if err := ValidateRefundRequest("SF20261117000001", "RF20261117000001ABCDEF", 990); err != nil {
		t.Fatalf("正常单号与金额应通过: %v", err)
	}
}

func TestValidateRefundRequestRejectsBadInput(t *testing.T) {
	cases := []struct {
		name      string
		outTrade  string
		refundNo  string
		cents     int64
		wantIlleg bool
	}{
		{name: "空订单号", outTrade: "", refundNo: "RF-1", cents: 100, wantIlleg: true},
		{name: "空退款单号", outTrade: "SF-1", refundNo: "", cents: 100, wantIlleg: true},
		{name: "订单号含 &", outTrade: "SF&money=1", refundNo: "RF-1", cents: 100, wantIlleg: true},
		{name: "退款单号含 =", outTrade: "SF-1", refundNo: "RF=1", cents: 100, wantIlleg: true},
		{name: "订单号带空格", outTrade: "SF 1", refundNo: "RF-1", cents: 100, wantIlleg: true},
		{name: "订单号带换行", outTrade: "SF\n1", refundNo: "RF-1", cents: 100, wantIlleg: true},
		{name: "订单号过长", outTrade: strings.Repeat("A", refundFieldLimit+1), refundNo: "RF-1", cents: 100, wantIlleg: true},
		{name: "零金额", outTrade: "SF-1", refundNo: "RF-1", cents: 0},
		{name: "负金额", outTrade: "SF-1", refundNo: "RF-1", cents: -100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateRefundRequest(c.outTrade, c.refundNo, c.cents)
			if c.wantIlleg {
				if !errors.Is(err, ErrIllegalValue) {
					t.Fatalf("应拒绝非法字段值，得到 %v", err)
				}
				return
			}
			if !errors.Is(err, ErrBadAmount) {
				t.Fatalf("应拒绝非法金额，得到 %v", err)
			}
		})
	}
}

func TestRefundPlainIgnoresExtraFields(t *testing.T) {
	v := url.Values{}
	v.Set("order_no", "SF-1") // 不在白名单：平台或中间层加了字段也不该进签名
	v.Set("out_trade_no", "SF-1")
	v.Set("refund_no", "RF-1")
	v.Set("money", "1.00")
	v.Set("pid", "1001")
	plain := RefundPlain(v)
	if _, ok := plain["order_no"]; ok {
		t.Fatal("白名单外的字段不得参与签名")
	}
	if plain["refund_no"] != "RF-1" {
		t.Fatalf("白名单字段被漏掉: %v", plain)
	}
}
