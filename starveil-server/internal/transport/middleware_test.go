package transport

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
)

func TestSecurityHeaders(t *testing.T) {
	h := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))

	want := map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "no-referrer",
		"Cross-Origin-Resource-Policy": "same-site",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Fatalf("%s = %q，期望 %q", k, got, v)
		}
	}
}

func TestRecoverTurnsPanicIntoEnvelope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := Recover(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1.vod/detail", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic 应回 500，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"code":9500`) {
		t.Fatalf("panic 应回 9500 壳，实际 %s", rec.Body.String())
	}
}

func TestBodyLimitRejectsOversizedBody(t *testing.T) {
	h := BodyLimit(8)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	body := strings.NewReader(strings.Repeat("x", 64))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1.auth/login", body))

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("超限请求体应被拒，实际 %d", rec.Code)
	}
}

func TestTimeoutCancelsContext(t *testing.T) {
	h := Timeout(20 * time.Millisecond)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1.vod/detail", nil))

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("超时后 context 应被取消，实际 %d", rec.Code)
	}
}

func TestStatusRecorderFlushes(t *testing.T) {
	rec := httptest.NewRecorder()
	w := &statusRecorder{ResponseWriter: rec}
	f, ok := any(w).(http.Flusher)
	if !ok {
		t.Fatal("statusRecorder 必须实现 http.Flusher，否则 SSE 在访问日志后 500")
	}
	f.Flush()
	if !rec.Flushed {
		t.Fatal("Flush 未委托到底层 writer")
	}
}

func TestRequestIDAttachesToContextLogger(t *testing.T) {
	var buf bytes.Buffer
	baseLogger := slog.New(slog.NewJSONHandler(&buf, nil))

	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		applog.From(r.Context()).Info("probe")
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1.main/startup", nil)
	req.Header.Set(RequestIDHeader, "req-trace-42")
	req = req.WithContext(applog.Into(req.Context(), baseLogger))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get(RequestIDHeader); got != "req-trace-42" {
		t.Fatalf("响应头 %s = %q，期望 req-trace-42", RequestIDHeader, got)
	}
	if !strings.Contains(buf.String(), `"request_id":"req-trace-42"`) {
		t.Fatalf("下游 context logger 未携带 request_id：%s", buf.String())
	}
}
