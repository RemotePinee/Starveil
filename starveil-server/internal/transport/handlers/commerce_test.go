package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
)

// TestOrderErrOrFail 锁住下单的三类失败状态码。
//
// 这三个码是客户端分支的依据：409 触发"刷新价目表"，429 显示倒计时，
// 400 才提示参数错误。全部归 400（或更糟：500）时，用户看到的是
// "参数错误"却不知道该改什么，脚本连点也被当成参数问题。
func TestOrderErrOrFail(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantHTTP int
		wantCode apierr.Code
	}{
		{
			name:     "价格已变回 409",
			err:      fmt.Errorf("%w: 客户端 1 分，服务端 3000 分", service.ErrPriceChanged),
			wantHTTP: http.StatusConflict,
			wantCode: apierr.Conflict,
		},
		{
			name:     "套餐下架回 400",
			err:      service.ErrPlanUnavailable,
			wantHTTP: http.StatusBadRequest,
			wantCode: apierr.ParamInvalid,
		},
		{
			name:     "渠道失配回 400",
			err:      service.ErrPayChannelInvalid,
			wantHTTP: http.StatusBadRequest,
			wantCode: apierr.ParamInvalid,
		},
		{
			name:     "参数非法回 400",
			err:      service.ErrWeakInput,
			wantHTTP: http.StatusBadRequest,
			wantCode: apierr.ParamInvalid,
		},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		orderErrOrFail(rec, httptest.NewRequest(http.MethodPost, "/", nil), c.err)
		if rec.Code != c.wantHTTP {
			t.Fatalf("%s：期望 HTTP %d，实际 %d", c.name, c.wantHTTP, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), fmt.Sprintf(`"code":%d`, c.wantCode)) {
			t.Fatalf("%s：响应壳缺少 code=%d，实际 %s", c.name, c.wantCode, rec.Body.String())
		}
	}
}

// TestOrderErrOrFailThrottle 验证冷却回 429 且文案是「下单」口径。
//
// 复用互动内容的 ContentThrottleError 时最容易错的地方就是文案：
// 下单页弹一句「发送太频繁」，用户会以为自己的输入被拦截了。
func TestOrderErrOrFailThrottle(t *testing.T) {
	rec := httptest.NewRecorder()
	throttled := &service.ContentThrottleError{RetryAfter: 10 * time.Second, Action: "下单"}
	orderErrOrFail(rec, httptest.NewRequest(http.MethodPost, "/", nil), throttled)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("频控应回 HTTP 429，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"code":429`) {
		t.Fatalf("响应壳缺少 code=429: %s", body)
	}
	if !strings.Contains(body, "下单太频繁") {
		t.Fatalf("429 文案必须是下单口径: %s", body)
	}
	if errors.Is(throttled, service.ErrTooManyAttempts) {
		t.Fatal("ContentThrottleError 不应被误当成登录尝试型错误")
	}
}
