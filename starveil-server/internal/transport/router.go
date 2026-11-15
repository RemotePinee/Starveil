package transport

import (
	"context"
	"log/slog"
	"net/http"
)

// Readiness 是就绪检查：返回 nil 表示可接流量。
type Readiness func(ctx context.Context) error

// AdminPrefix 是后台接口前缀，与客户端 /icciu_api.php/ 完全隔离。
const AdminPrefix = "/admin/api/"

// NewRouter 组装 mux：健康检查 + API 分发。
//
// 这里只放"与业务无关"的入口；具体 action 由 cmd/api 装配 Dispatcher 时注入。
//
// adminHandler 为空表示未配置后台口令，此时 /admin/api/ 整块不挂载——
// 宁可 404，也不要留一个"能进但没数据"的后台。
func NewRouter(logger *slog.Logger, dispatcher *Dispatcher, ready Readiness, adminHandler http.Handler,
	cms http.Handler) *http.ServeMux {
	mux := http.NewServeMux()

	if adminHandler != nil {
		mux.Handle(AdminPrefix, adminHandler)
	}

	// 存活探针：只要进程能处理请求就返回 200，不碰 DB。
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})

	// 就绪探针：依赖未接好时返回 503，让网关把流量摘走。
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if ready != nil {
			if err := ready(r.Context()); err != nil {
				logger.Warn("not ready", slog.String("err", err.Error()))
				Fail(w, 9500)
				return
			}
		}
		OK(w, map[string]string{"status": "ok"})
	})

	if dispatcher != nil {
		// 前缀必须与客户端写死的入口一致，见 APIPrefix。
		mux.Handle(APIPrefix, dispatcher)

		// 苹果CMS 内置弹幕接口：客户端走 /api.php/danmaku/*，成功码是 code==1
		if cms != nil {
			mux.Handle("/api.php/", cms)
		}

		// 用户上传（头像等）走静态目录；目录不存在时由服务端在首次上传时创建
		uploads := http.FileServer(http.Dir("data/uploads"))
		mux.Handle("/uploads/", http.StripPrefix("/uploads/", uploads))
		// 客户端契约里提现二维码是 /upload/withdraw/...（单数），两个前缀都给上
		mux.Handle("/upload/", http.StripPrefix("/upload/", uploads))
	}
	return mux
}
