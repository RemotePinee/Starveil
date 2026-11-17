package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/service"
)

// 积分兑换的状态码映射。
//
// 这三类失败的客户端分支完全不同：429 显示「N 秒后再试」并起倒计时，
// 400 提示「积分不够 / 这档不支持积分换」，9500 才走「服务异常，请稍后再试」。
// 全都归 400（或更糟：500），用户既不知道该等还是该换套餐，脚本连点也拦不住。

// TestRedeemErrOrFailBusiness 覆盖两种「用户自己能解决」的失败：都回 400。
func TestRedeemErrOrFailBusiness(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"积分不足", service.ErrInsufficientPoints},
		{"套餐不支持积分兑换", service.ErrPlanNotRedeemable},
		{"套餐不存在或已下架", service.ErrPlanUnavailable},
		{"参数非法", service.ErrWeakInput},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		redeemErrOrFail(rec, httptest.NewRequest(http.MethodPost, "/", nil), c.err)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s：期望 HTTP 400，实际 %d", c.name, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `"code":400`) {
			t.Fatalf("%s：响应壳缺少 code=400，实际 %s", c.name, rec.Body.String())
		}
	}
}

// TestRedeemErrOrFailThrottle 验证冷却回 429 且文案是「兑换」口径。
//
// 冷却桶与下单共用（同一账号的写操作），所以 Action 由服务层改写；
// 这里断言 handler 把这个 Action 原样下发，而不是自己拼一句「下单太频繁」。
func TestRedeemErrOrFailThrottle(t *testing.T) {
	rec := httptest.NewRecorder()
	throttled := &service.ContentThrottleError{RetryAfter: 10 * time.Second, Action: "兑换"}
	redeemErrOrFail(rec, httptest.NewRequest(http.MethodPost, "/", nil), throttled)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("频控应回 HTTP 429，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"code":429`) {
		t.Fatalf("响应壳缺少 code=429: %s", body)
	}
	if !strings.Contains(body, "兑换太频繁") {
		t.Fatalf("文案应是兑换口径: %s", body)
	}
}

// TestRedeemErrOrFailInternalHidesDetail 保证真故障不回显内部细节。
//
// 未识别的错误原文是 %w 包装链（"dial tcp 127.0.0.1:3306: connect: connection
// refused"），回给用户既没用，也把内网拓扑说出去了。
func TestRedeemErrOrFailInternalHidesDetail(t *testing.T) {
	rec := httptest.NewRecorder()
	raw := fmt.Errorf("service: 积分兑换失败: %w", errors.New("dial tcp 127.0.0.1:3306"))
	redeemErrOrFail(rec, httptest.NewRequest(http.MethodPost, "/", nil), raw)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("内部错误应回 HTTP 500，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"code":9500`) {
		t.Fatalf("响应壳缺少 code=9500: %s", body)
	}
	if strings.Contains(body, "127.0.0.1") {
		t.Fatalf("不能回显内网地址: %s", body)
	}
}
