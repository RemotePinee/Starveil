package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
)

func TestEnvelopeShape(t *testing.T) {
	rec := httptest.NewRecorder()
	OK(rec, map[string]int{"total": 1})

	// 客户端按固定字段名解析，少一个就是线上解析失败。
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("响应不是 JSON: %v", err)
	}
	for _, key := range []string{"code", "msg", "data"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("响应壳缺字段 %q: %s", key, rec.Body.String())
		}
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("登录与订单类响应必须 no-store，实际 %q", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type 不符: %q", ct)
	}
}

func TestFailUsesCodeAndStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	Fail(rec, apierr.Unauthorized)

	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应不是 JSON: %v", err)
	}
	if env.Code != int(apierr.Unauthorized) || rec.Code != http.StatusUnauthorized {
		t.Fatalf("401 映射不符: code=%d http=%d", env.Code, rec.Code)
	}
	if env.Data != nil {
		t.Fatalf("失败响应 data 必须为 null，实际 %#v", env.Data)
	}
}
