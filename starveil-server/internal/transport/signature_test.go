package transport

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSignRequestDeterministicCrossPlatformVector(t *testing.T) {
	// 跨端固定测试向量：Android ApiSignatureTest 校验完全一致的密文，防止两端拼接漂移。
	const want = "94da044dfb0153fb24c43a94982f4c310bdddc2cadaf0542fd611a6282ead1d6"
	got := SignRequest("test-secret", "GET", "/api/v1.vod", 1700000000)
	if got != want {
		t.Fatalf("跨端 HMAC-SHA256 向量不匹配:\n got: %s\nwant: %s", got, want)
	}
}

func TestSignatureGateMandatoryEnforcement(t *testing.T) {
	fixedNow := time.Unix(1700000000, 0).UTC()
	const secret = "prod-secret-at-least-16"
	gate := NewSignatureGate(secret).WithClock(func() time.Time { return fixedNow })

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := gate.Middleware(okHandler)

	validSig := SignRequest(secret, http.MethodGet, "/api/v1.vod", fixedNow.Unix())
	validURL := "/api/v1.vod?type=1&apikey=" + validSig + "&keytime=" + strconv.FormatInt(fixedNow.Unix(), 10)

	cases := []struct {
		name    string
		method  string
		target  string
		headers map[string]string
		want    int
	}{
		{
			name:   "合法 HMAC-SHA256 签名放行",
			method: http.MethodGet,
			target: validURL,
			want:   http.StatusOK,
		},
		{
			name:   "时间窗边界 299 秒内放行",
			method: http.MethodGet,
			target: "/api/v1.vod?apikey=" + SignRequest(secret, "GET", "/api/v1.vod", fixedNow.Unix()-299) + "&keytime=1699999701",
			want:   http.StatusOK,
		},
		{
			name:   "未签名客户端（含未同步 iOS/老包）无条件拦截",
			method: http.MethodGet,
			target: "/api/v1.vod",
			want:   http.StatusForbidden,
		},
		{
			name:   "旧版 32 位 MD5 签名被拦截",
			method: http.MethodGet,
			target: "/api/v1.vod?apikey=0123456789abcdef0123456789abcdef&keytime=1700000000",
			want:   http.StatusForbidden,
		},
		{
			name:   "超过 5 分钟重放窗口（301s）拦截",
			method: http.MethodGet,
			target: "/api/v1.vod?apikey=" + SignRequest(secret, "GET", "/api/v1.vod", fixedNow.Unix()-301) + "&keytime=1699999699",
			want:   http.StatusForbidden,
		},
		{
			name:   "跨接口重放（拿 /api/v1.vod 签名访问 /api/v1.user/detail）拦截",
			method: http.MethodGet,
			target: "/api/v1.user/detail?apikey=" + validSig + "&keytime=1700000000",
			want:   http.StatusForbidden,
		},
		{
			name:   "跨方法重放（GET 签名改 POST）拦截",
			method: http.MethodPost,
			target: validURL,
			want:   http.StatusForbidden,
		},
		{
			name:    "同源 Web 浏览器 GET（Sec-Fetch-Site: same-origin）放行",
			method:  http.MethodGet,
			target:  "/api/v1.main/startup",
			headers: map[string]string{"Sec-Fetch-Site": "same-origin"},
			want:    http.StatusOK,
		},
		{
			name:    "同源 Web 浏览器 POST（Origin + Sec-Fetch-Site 同源）放行",
			method:  http.MethodPost,
			target:  "/api/v1.auth/login",
			headers: map[string]string{"Origin": "https://starveil.example.com", "X-Forwarded-Proto": "https", "Sec-Fetch-Site": "same-origin"},
			want:    http.StatusOK,
		},
		{
			name:    "跨站浏览器（Origin 不匹配）拦截",
			method:  http.MethodPost,
			target:  "/api/v1.auth/login",
			headers: map[string]string{"Origin": "https://evil.example.com", "X-Forwarded-Proto": "https", "Sec-Fetch-Site": "cross-site"},
			want:    http.StatusForbidden,
		},
		{
			name:    "伪造 Sec-Fetch-Site 但带跨站 Referer 拦截",
			method:  http.MethodGet,
			target:  "/api/v1.vod",
			headers: map[string]string{"Sec-Fetch-Site": "same-origin", "Referer": "https://evil.example.com/p"},
			want:    http.StatusForbidden,
		},
		{
			name:   "第三方易支付回调豁免",
			method: http.MethodGet,
			target: "/api/v1.Payment/notify?out_trade_no=1",
			want:   http.StatusOK,
		},
		{
			name:   "第三方广告 SSV 回调豁免",
			method: http.MethodPost,
			target: "/api/v1.ad/ssv",
			want:   http.StatusOK,
		},
		{
			name:   "公开 iOS 软件源与 OTA 清单豁免",
			method: http.MethodGet,
			target: "/api/v1.main/iosSource.json",
			want:   http.StatusOK,
		},
		{
			name:   "非 /api/ 路由（健康检查与后台）不经过客户端签名门",
			method: http.MethodGet,
			target: "/readyz",
			want:   http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			req.Host = "starveil.example.com"
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("HTTP 状态不符: got=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestSignatureGateEmptySecretFailsClosed(t *testing.T) {
	h := NewSignatureGate("").Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1.vod?apikey=abc&keytime=1700000000", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "未配置") {
		t.Fatalf("空 secret 必须 fail-closed 403，实际 code=%d body=%s", rec.Code, rec.Body.String())
	}
}
