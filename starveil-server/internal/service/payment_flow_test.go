package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/payment"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// TestNotifyHappyPath 用本地假平台跑通整条链路：
// 验签 → 金额比对 → 主动查单 → 标记已支付 → 发权益。
//
// 真实商户号还没拿到，但这条测试覆盖了回调成功路径的全部分支，
// 换成真平台只需要把 EPAY_API 指过去。
func TestNotifyHappyPath(t *testing.T) {
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("act") != "order" {
			t.Errorf("期望调查单接口，实际 %s", r.URL.String())
		}
		_, _ = w.Write([]byte(`{"code":1,"msg":"ok","data":{"status":"1","money":"9.90"}}`))
	}))
	defer platform.Close()

	repo := &fakePayRepo{
		order:  mysql.PayOrder{AmountCents: 990, AccountID: 7, GroupID: 3, Plan: "month"},
		marked: true,
	}
	svc := NewPaymentService(repo, PaymentConfig{PID: "1001", Key: payTestKey, API: platform.URL})

	if err := svc.Notify(context.Background(), signedCallback(nil)); err != nil {
		t.Fatalf("合法回调应成功: %v", err)
	}
	if repo.granted != 1 {
		t.Fatalf("应发一次权益，实际 %d", repo.granted)
	}
	if repo.markCall != 1 {
		t.Fatalf("应标记一次订单，实际 %d", repo.markCall)
	}
	if len(repo.logs) == 0 || repo.logs[len(repo.logs)-1] != "accept" {
		t.Fatalf("审计应记录 accept，实际 %v", repo.logs)
	}
}

// TestNotifyDuplicateIsIdempotent 平台重复回调时不能再发一次权益。
func TestNotifyDuplicateIsIdempotent(t *testing.T) {
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"code":1,"data":{"status":"1"}}`))
	}))
	defer platform.Close()

	repo := &fakePayRepo{order: mysql.PayOrder{AmountCents: 990}, marked: false}
	svc := NewPaymentService(repo, PaymentConfig{PID: "1001", Key: payTestKey, API: platform.URL})

	if err := svc.Notify(context.Background(), signedCallback(nil)); err != nil {
		t.Fatalf("重复回调应静默成功: %v", err)
	}
	if repo.granted != 0 {
		t.Fatal("重复回调不能再发权益")
	}
	if got := repo.logs[len(repo.logs)-1]; got != "accept:duplicate" {
		t.Fatalf("审计应标记 duplicate，实际 %s", got)
	}
}

// TestNotifyRejectsPlatformUnpaid 平台说未支付（伪造回调的典型表现）时必须拒绝。
func TestNotifyRejectsPlatformUnpaid(t *testing.T) {
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"code":1,"data":{"status":"0"}}`))
	}))
	defer platform.Close()

	repo := &fakePayRepo{order: mysql.PayOrder{AmountCents: 990}, marked: true}
	svc := NewPaymentService(repo, PaymentConfig{PID: "1001", Key: payTestKey, API: platform.URL})

	if err := svc.Notify(context.Background(), signedCallback(nil)); err == nil {
		t.Fatal("平台未支付时必须拒绝")
	}
	if repo.granted != 0 {
		t.Fatal("拒绝时不能发权益")
	}
}

// 确保签名串与验签端一致（防止两边编码规则漂移）。
func TestSignedCallbackUsesCanonicalSign(t *testing.T) {
	raw := signedCallback(nil)
	plain := map[string]string{}
	for k := range raw {
		if k == "sign" || k == "sign_type" {
			continue
		}
		plain[k] = raw.Get(k)
	}
	if payment.Sign(plain, payTestKey) != raw.Get("sign") {
		t.Fatal("测试夹具的签名必须与服务端规范化一致")
	}
	_ = url.Values{}
}
