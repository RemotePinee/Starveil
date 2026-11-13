package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseRoute(t *testing.T) {
	ok := []struct {
		method, path string
		want         Route
	}{
		{"GET", "/icciu_api.php/v1.vod/detail", Route{Verb: "GET", Domain: "v1.vod", Action: "detail"}},
		{"post", "/icciu_api.php/v1.user/order", Route{Verb: "POST", Domain: "v1.user", Action: "order"}},
		{"GET", "/icciu_api.php/v1.ad/ssv/", Route{Verb: "GET", Domain: "v1.ad", Action: "ssv"}},
		// 客户端有多个"域名即接口"的路径（v1.vod / v1.zhibo / v1.gbook / v1.comment），
		// 没有 action 段，必须解析成默认动作。
		{"GET", "/icciu_api.php/v1.vod", Route{Verb: "GET", Domain: "v1.vod", Action: ""}},
	}
	for _, c := range ok {
		got, err := ParseRoute(c.method, c.path)
		if err != nil {
			t.Fatalf("%s %s 应解析成功: %v", c.method, c.path, err)
		}
		if got != c.want {
			t.Fatalf("%s %s 解析结果不符: got=%+v want=%+v", c.method, c.path, got, c.want)
		}
	}

	bad := []string{
		"/v1.vod/detail",                  // 缺前缀
		"/icciu_api.php/",                 // 空
		"/icciu_api.php/v2.vod/detail",    // 非 v1
		"/icciu_api.php/v1.vod/../../etc", // 路径穿越
	}
	for _, p := range bad {
		if _, err := ParseRoute(http.MethodGet, p); err == nil {
			t.Fatalf("%s 应解析失败", p)
		}
	}
}

func TestDispatcherUnknownActionIs9001(t *testing.T) {
	d := NewDispatcher()
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/icciu_api.php/v1.vod/detail", nil))

	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应不是 JSON: %v", err)
	}
	if env.Code != 9001 {
		t.Fatalf("未注册 action 应回 9001，实际 %d", env.Code)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("HTTP 状态应为 404，实际 %d", rec.Code)
	}
}

func TestDispatcherRoutesByVerb(t *testing.T) {
	d := NewDispatcher()
	d.Handle(http.MethodGet, "v1.user", "order", func(w http.ResponseWriter, _ *http.Request) {
		OKMsg(w, "查单", nil)
	})
	d.Handle(http.MethodPost, "v1.user", "order", func(w http.ResponseWriter, _ *http.Request) {
		OKMsg(w, "下单", nil)
	})

	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/icciu_api.php/v1.user/order", nil))

	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应不是 JSON: %v", err)
	}
	if env.Msg != "下单" {
		t.Fatalf("应按动词分派到 POST，实际 msg=%q", env.Msg)
	}
}

func TestDuplicateRoutePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("重复注册必须 panic，否则装配错误会被静默吞掉")
		}
	}()
	d := NewDispatcher()
	h := func(http.ResponseWriter, *http.Request) {}
	d.Handle(http.MethodGet, "v1.vod", "detail", h)
	d.Handle(http.MethodGet, "v1.vod", "detail", h)
}
