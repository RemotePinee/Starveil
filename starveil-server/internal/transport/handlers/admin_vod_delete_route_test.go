package handlers

import (
	"io"
	"log/slog"
	"net/http"
	"testing"
)

// TestAdminRouteVodDeleteIsWired 片库硬删除的路由必须挂在 POST 上。
//
// 这条断言挡的是"handler 写了、路由忘加"：后台点删除只会拿到 404/action invalid，
// 而 Go 编译不会报错，运营只能看到按钮没反应。顺带确认它不接受 GET——
// 删除不是幂等读操作，不能通过链接触发。
func TestAdminRouteVodDeleteIsWired(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := NewAdminRouter(nil, logger, AdminDeps{}, "")

	post, ok := r.table["vods/delete"][http.MethodPost]
	if !ok || post == nil {
		t.Fatal("vods/delete 未注册 POST 处理器")
	}
	if get := r.table["vods/delete"][http.MethodGet]; get != nil {
		t.Fatal("vods/delete 不应接受 GET")
	}
	if update := r.table["vods/update"][http.MethodPost]; update == nil {
		t.Fatal("vods/update 丢了：片库上下架会一起失效")
	}
}
