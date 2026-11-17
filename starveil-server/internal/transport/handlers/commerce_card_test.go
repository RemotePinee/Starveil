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
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
)

// 交易域的三块映射：订单状态码、金额字符串、卡密核销的错误分流。
//
// 它们都不连库，出错的方式全是"静默显示错东西"：退款单被当成已支付、
// 29.90 显示成 29.899999、频控落到 9500 让用户以为是服务坏了。

// TestOrderStatusCodeMapsAllStates 锁住四态映射（0/1/2/3）。
//
// 旧实现只有 paid 出 1、其余全归 0：退款单与已关闭的单在客户端都显示"未支付"，
// 用户看到的是"我明明付过"，客服也分不出他是没付、退过、还是单被关掉了。
// 未知状态必须归 3：默认成 0 会把脏数据说成"待支付"，默认成 1 更糟——
// 等于告诉用户"你已经买到会员了"。
func TestOrderStatusCodeMapsAllStates(t *testing.T) {
	cases := []struct {
		status string
		want   int
	}{
		{"pending", 0},
		{"paid", 1},
		{"refunded", 2},
		{"closed", 3},
		{"failed", 3},
		{"", 3},
		{"some_future_state", 3},
	}
	for _, c := range cases {
		if got := orderStatusCode(c.status); got != c.want {
			t.Fatalf("orderStatusCode(%q) = %d，期望 %d", c.status, got, c.want)
		}
	}
}

// TestOrderPriceUsesCents 锁住"金额来自整数分"。
//
// amount_cents 是金额的真相（建单按分写、回调按分比对）；用 float64 反算再格式化
// 会出现 29.899999 这种尾巴，而 order_price 是直接展示在支付页上的字符串。
func TestOrderPriceUsesCents(t *testing.T) {
	cases := []struct {
		name string
		row  mysql.OrderRow
		want string
	}{
		{"按分格式化", mysql.OrderRow{PriceCents: 2990}, "29.90"},
		{"整元补两位小数", mysql.OrderRow{PriceCents: 3000}, "30.00"},
		{"一分钱", mysql.OrderRow{PriceCents: 1}, "0.01"},
		// 迁移前的老单没有回填 amount_cents，只能退回 amount。
		{"老单退回 amount", mysql.OrderRow{Amount: 19.9}, "19.90"},
	}
	for _, c := range cases {
		if got := orderPrice(c.row); got != c.want {
			t.Fatalf("%s：orderPrice = %q，期望 %q", c.name, got, c.want)
		}
	}
	if got := centsString(5); got != "0.05" {
		t.Fatalf("centsString(5) = %q，期望 0.05", got)
	}
}

// TestCardErrOrFail 锁住卡密核销的三种结局。
//
// 两道频控必须是 429 且文案对得上（冷却说秒、失败计数说分钟）；
// 卡密无效必须是 400——归 500 会让用户看到"服务异常"，以为是我们坏了，
// 而实际只是口令打错了。
func TestCardErrOrFail(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantHTTP int
		wantCode apierr.Code
		wantBody string
	}{
		{
			name:     "冷却回 429",
			err:      &service.ContentThrottleError{RetryAfter: 10 * time.Second},
			wantHTTP: http.StatusTooManyRequests,
			wantCode: apierr.TooManyRequests,
			wantBody: "核销太频繁，请 10 秒后再试",
		},
		{
			name:     "失败计数回 429",
			err:      &service.ThrottleError{RetryAfter: 90 * time.Second},
			wantHTTP: http.StatusTooManyRequests,
			wantCode: apierr.TooManyRequests,
			wantBody: "卡密错误次数过多，请 2 分钟后再试",
		},
		{
			name:     "卡密无效回 400",
			err:      service.ErrCardInvalid,
			wantHTTP: http.StatusBadRequest,
			wantCode: apierr.ParamInvalid,
			wantBody: "卡密无效或已被使用",
		},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		cardErrOrFail(rec, httptest.NewRequest(http.MethodPost, "/", nil), c.err)
		if rec.Code != c.wantHTTP {
			t.Fatalf("%s：期望 HTTP %d，实际 %d", c.name, c.wantHTTP, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, fmt.Sprintf(`"code":%d`, c.wantCode)) {
			t.Fatalf("%s：响应壳缺少 code=%d，实际 %s", c.name, c.wantCode, body)
		}
		if !strings.Contains(body, c.wantBody) {
			t.Fatalf("%s：文案应为 %q，实际 %s", c.name, c.wantBody, body)
		}
	}
}

// TestCardErrOrFailHidesInternal 锁住"仓库错误不外泄"。
//
// 卡密核销会碰 MySQL，失败信息里带内网地址与表结构：原样下发既没用，
// 也把部署细节告诉了客户端。
func TestCardErrOrFailHidesInternal(t *testing.T) {
	rec := httptest.NewRecorder()
	boom := errors.New("dial tcp 10.0.0.7:3306: connect: connection refused")
	cardErrOrFail(rec, httptest.NewRequest(http.MethodPost, "/", nil), boom)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("仓库错误应回 500，实际 %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "3306") {
		t.Fatalf("内网信息不该出现在响应里: %s", rec.Body.String())
	}
}
