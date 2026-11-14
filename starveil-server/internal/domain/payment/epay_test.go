package payment

import (
	"errors"
	"net/url"
	"testing"
)

const testKey = "test-secret-key"

func callbackValues(t *testing.T) url.Values {
	t.Helper()
	v := url.Values{}
	v.Set("pid", "1001")
	v.Set("trade_no", "2026111500001")
	v.Set("out_trade_no", "SFabc123")
	v.Set("type", "alipay")
	v.Set("name", "会员月卡")
	v.Set("money", "9.90")
	v.Set("trade_status", "TRADE_SUCCESS")
	plain := map[string]string{
		"pid": v.Get("pid"), "trade_no": v.Get("trade_no"), "out_trade_no": v.Get("out_trade_no"),
		"type": v.Get("type"), "name": v.Get("name"), "money": v.Get("money"),
		"trade_status": v.Get("trade_status"),
	}
	v.Set("sign", Sign(plain, testKey))
	v.Set("sign_type", "MD5")
	return v
}

func TestSignIsSortedAndEncoded(t *testing.T) {
	got := Sign(map[string]string{"b": "2", "a": "1"}, "k")
	// 排序 + 编码后拼接，末尾追加密钥
	want := Sign(map[string]string{"a": "1", "b": "2"}, "k")
	if got != want {
		t.Fatalf("签名与参数顺序无关: %s != %s", got, want)
	}
	if len(got) != 32 {
		t.Fatalf("md5 应为 32 位: %s", got)
	}
}

func TestSignEscapesInjectionPayload(t *testing.T) {
	evil := map[string]string{"money": "0.01&money=99999"}
	plain := map[string]string{"money": "0.01"}
	if Sign(evil, testKey) == Sign(plain, testKey) {
		t.Fatal("含 & 的值必须产生不同签名（编码缺失会导致签名注入）")
	}
}

func TestParseCallbackRejectsInjectionCharacters(t *testing.T) {
	v := callbackValues(t)
	v.Set("name", "会员&money=99999")
	_, err := ParseCallback(v)
	if !errors.Is(err, ErrIllegalValue) {
		t.Fatalf("值里含 & 必须拒绝，得到 %v", err)
	}
}

func TestParseCallbackRejectsArrayParams(t *testing.T) {
	v := callbackValues(t)
	v["money"] = []string{"0.01", "99999"}
	_, err := ParseCallback(v)
	if !errors.Is(err, ErrIllegalValue) {
		t.Fatalf("重复键/数组必须拒绝，得到 %v", err)
	}
}

func TestParseCallbackRejectsUnknownField(t *testing.T) {
	v := callbackValues(t)
	v.Set("extra", "1")
	_, err := ParseCallback(v)
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("未声明字段必须拒绝，得到 %v", err)
	}
}

func TestParseCallbackRejectsSignTypeDowngrade(t *testing.T) {
	v := callbackValues(t)
	v.Set("sign_type", "RSA")
	if _, err := ParseCallback(v); err == nil {
		t.Fatal("sign_type 与服务端不一致必须拒绝（防降级）")
	}
}

func TestParseCallbackRequiresSign(t *testing.T) {
	v := callbackValues(t)
	v.Del("sign")
	if _, err := ParseCallback(v); !errors.Is(err, ErrMissingSign) {
		t.Fatalf("缺少签名必须拒绝，得到 %v", err)
	}
}

func TestVerifyAcceptsValidCallback(t *testing.T) {
	p, err := ParseCallback(callbackValues(t))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if err := Verify(p, testKey); err != nil {
		t.Fatalf("合法回调应通过: %v", err)
	}
}

func TestVerifyRejectsTamperedAmount(t *testing.T) {
	v := callbackValues(t)
	v.Set("money", "99999.00")
	p, err := ParseCallback(v)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if err := Verify(p, testKey); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("改金额后签名必须失败，得到 %v", err)
	}
}

func TestVerifyRejectsOtherMerchantKey(t *testing.T) {
	p, _ := ParseCallback(callbackValues(t))
	if err := Verify(p, "another-key"); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("换密钥必须验签失败，得到 %v", err)
	}
}

func TestParseAmount(t *testing.T) {
	cases := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"1", 100, false},
		{"0.1", 10, false},
		{"0.01", 1, false},
		{"9.90", 990, false},
		{"99999.99", 9999999, false},
		{"0", 0, true},
		{"0.00", 0, true},
		{"-1", 0, true},
		{"1e10", 0, true},
		{"0.001abc", 0, true},
		{"0.001", 0, true},
		{"abc", 0, true},
		{"", 0, true},
	}
	for _, c := range cases {
		got, err := ParseAmount(c.in)
		if c.wantErr {
			if err == nil {
				t.Fatalf("%q 应报错，得到 %d", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Fatalf("%q → %d, err=%v；期望 %d", c.in, got, err, c.want)
		}
	}
}

func TestFormatAmount(t *testing.T) {
	if got := FormatAmount(1); got != "0.01" {
		t.Fatalf("1 分应格式化为 0.01，得到 %s", got)
	}
	if got := FormatAmount(9999999); got != "99999.99" {
		t.Fatalf("大额格式化错误: %s", got)
	}
}

func TestSubmitForm(t *testing.T) {
	form := SubmitForm("1001", "alipay", "SFabc", "https://n/notify", "https://n/back", "月卡", 990, testKey)
	if form.Get("money") != "9.90" {
		t.Fatalf("提交金额格式错误: %s", form.Get("money"))
	}
	if form.Get("sign_type") != SignType || len(form.Get("sign")) != 32 {
		t.Fatalf("提交参数缺少签名: %v", form)
	}
	// 提交签名必须是对提交字段本身可复算的
	plain := map[string]string{
		"pid": "1001", "type": "alipay", "out_trade_no": "SFabc",
		"notify_url": "https://n/notify", "return_url": "https://n/back",
		"name": "月卡", "money": "9.90", "sitename": "月卡",
	}
	if form.Get("sign") != Sign(plain, testKey) {
		t.Fatal("提交签名与字段不一致")
	}
}

func TestTradeSuccess(t *testing.T) {
	if !TradeSuccess("TRADE_SUCCESS") || TradeSuccess("WAIT_BUYER_PAY") {
		t.Fatal("交易状态判断错误")
	}
}
