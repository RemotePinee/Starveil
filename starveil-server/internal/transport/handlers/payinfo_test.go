package handlers

import (
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/service"
)

// payTestConfig 是一组配置完整的测试商户参数（金额单位是分）。
func payTestConfig() service.PaymentConfig {
	return service.PaymentConfig{
		PID: "1001", Key: "test-key", API: "https://pay.example.com/",
		NotifyURL: "https://api.example.com/v1.Payment/notify",
		ReturnURL: "https://api.example.com/v1.Payment/return",
		SiteName:  "Starveil",
	}
}

// TestCashierTargetRequiresNotifyURL 锁住「回调地址没配就别跳收银台」。
//
// NotifyURL 为空时易支付对空值直接跳过签名、照样收钱，但支付结果一个回调都收不到：
// 用户付完钱会员不开，运营要等客诉才知道。跳过去等于把故障留给用户发现，
// 所以必须在跳转前拦住，并且说清是哪个配置缺了。
func TestCashierTargetRequiresNotifyURL(t *testing.T) {
	for _, notify := range []string{"", "   "} {
		cfg := payTestConfig()
		cfg.NotifyURL = notify
		target, why := cashierTarget(cfg, "202611160001", "alipay", 3000)
		if target != "" {
			// 有地址就一定 302：这里必须是空串，调用方才不会带人离开
			t.Fatalf("回调地址为空时不该拼出收银台地址，实际 %q", target)
		}
		if !strings.Contains(why, "回调地址") {
			t.Fatalf("错误文案要说清是回调地址没配，实际 %q", why)
		}
	}
}

// TestCashierTargetWithoutChannel：通道参数不全时回同一句「支付通道未配置」，
// 与之前的行为一致（客户端只认这句话）。
func TestCashierTargetWithoutChannel(t *testing.T) {
	target, why := cashierTarget(service.PaymentConfig{}, "202611160001", "alipay", 3000)
	if target != "" || why != "支付通道未配置" {
		t.Fatalf("未配置通道不该出地址，实际 target=%q why=%q", target, why)
	}
}

// TestCashierTargetConfigured 是正面用例：配置齐全时仍然拼到 submit.php，
// 且保留签名与金额——校验只是加了一道门，不能顺手改掉收银台地址的形状。
func TestCashierTargetConfigured(t *testing.T) {
	target, why := cashierTarget(payTestConfig(), "202611160001", "alipay", 3000)
	if why != "" {
		t.Fatalf("配置齐全不该报错: %q", why)
	}
	if !strings.HasPrefix(target, "https://pay.example.com/submit.php?") {
		t.Fatalf("应当拼到 submit.php，实际 %q", target)
	}
	if !strings.Contains(target, "sign=") || !strings.Contains(target, "money=30.00") {
		t.Fatalf("地址应带签名与金额，实际 %q", target)
	}
}
