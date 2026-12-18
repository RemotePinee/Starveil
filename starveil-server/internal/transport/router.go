package transport

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/storage"
	"github.com/RemotePinee/starveil-server/internal/web/playpage"
)

// Readiness 是就绪检查：返回 nil 表示可接流量。
type Readiness func(ctx context.Context) error

// AdminPrefix 是后台接口默认前缀，与客户端 /api/ 完全隔离。
const AdminPrefix = "/admin/api/"

// AdminAPIPrefix 由后台基础路径派生接口前缀：`/ops/` → `/ops/api/`。
func AdminAPIPrefix(base string) string {
	if base == "" || base == "/" {
		return AdminPrefix
	}
	return base + "api/"
}

// Deps 是新路由需要的依赖。
//
// 用结构体而不是参数列表：入口已经有 5 个以上可选依赖，
// 继续加参会把"哪个 nil 表示什么"变成需要数位置的知识。
type Deps struct {
	// Logger 用于健康检查等入口日志。
	Logger *slog.Logger
	// Dispatcher 是客户端 v1.* 分发器；nil 表示只跑健康检查。
	Dispatcher *Dispatcher
	// Ready 是就绪检查；nil 表示永远就绪。
	Ready Readiness
	// Admin 是后台路由；nil 表示未配置后台口令，整块不挂载。
	Admin http.Handler
	// AdminPrefix 是后台接口前缀；为空时用 AdminPrefix 默认值。
	AdminPrefix string
	// Owner 解析客户端登录态，供 /upload/withdraw/ 归属校验使用。
	Owner OwnerFunc
	// UploadStore 是上传文件存储后端；为空时默认使用本机 UploadRoot。
	UploadStore storage.Store
	// WebPlay 是 Web 播放页（/play/{vod}/{sid}/{nid}）；nil 表示不挂载。
	// 与客户端 API 分开：它是 HTML 页面，不进 v1.* 分发器。
	WebPlay http.Handler
	// SEO 提供 /robots.txt、/sitemap.xml 与 /vod/{id} 的服务端渲染页。
	SEO http.Handler
}

// NewRouter 组装 mux：健康检查 + API 分发 + 上传文件。
//
// 这里只放"与业务无关"的入口；具体 action 由 cmd/api 装配 Dispatcher 时注入。
//
// Admin 为空表示未配置后台口令，此时 /admin/api/ 整块不挂载——
// 宁可 404，也不要留一个"能进但没数据"的后台。
func NewRouter(deps Deps) *http.ServeMux {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	mux := http.NewServeMux()

	if deps.Admin != nil {
		prefix := deps.AdminPrefix
		if prefix == "" {
			prefix = AdminPrefix
		}
		mux.Handle(prefix, deps.Admin)
	}

	// 存活探针：只要进程能处理请求就返回 200，不碰 DB。
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})

	// 就绪探针：依赖未接好时必须给 503——网关与负载均衡按 HTTP 状态摘流量，
	// 500 只会被当成"业务报错"继续转发。响应壳里的 code 仍是 9500（服务端异常），
	// 与其它错误响应保持同一套码。
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if deps.Ready != nil {
			if err := deps.Ready(r.Context()); err != nil {
				logger.Warn("not ready", slog.String("err", err.Error()))
				WriteJSON(w, http.StatusServiceUnavailable,
					Envelope{Code: int(apierr.Internal), Msg: apierr.Internal.Message(), Data: nil})
				return
			}
		}
		OK(w, map[string]string{"status": "ok"})
	})

	if deps.Dispatcher != nil {
		// 前缀必须与客户端写死的入口一致，见 APIPrefix。
		mux.Handle(APIPrefix, deps.Dispatcher)

		// 用户上传（头像、提现收款码）：自定义 handler 而不是 FileServer，
		// 因为后者会把目录列成 HTML 索引，全站头像与收款码一览无余。
		uploads := Uploads{Store: deps.UploadStore, Root: UploadRoot, Owner: deps.Owner}
		mux.Handle("/uploads/", http.StripPrefix("/uploads/", uploads))
		// 客户端契约里提现二维码是 /upload/withdraw/...（单数），两个前缀都给上
		mux.Handle("/upload/", http.StripPrefix("/upload/", uploads))
	}

	if deps.SEO != nil {
		mux.Handle("GET /robots.txt", deps.SEO)
		mux.Handle("GET /sitemap.xml", deps.SEO)
		mux.Handle("GET /vod/{vod}", deps.SEO)
	}

	if deps.WebPlay != nil {
		// 播放页静态资源：hls.js（Apache-2.0，见 assets/hls.LICENSE.txt）、play.js、play.css
		// 静态资源放在独立前缀：与 /play/{vod}/{sid}/{nid} 同前缀时，
		// Go 1.22 的 mux 会判定两条模式互相冲突（assets 也能匹配成 vod=assets）。
		mux.Handle("GET /play-static/", http.StripPrefix("/play-static/", http.FileServerFS(playpage.Assets)))
		// 路径参数由 mux 解析（Go 1.22 模式）：处理函数直接用 r.PathValue，
		// 不再自己切字符串——切错一个下标就是"打开任何一集都放第 1 集"。
		mux.Handle("GET /play/{vod}/{sid}/{nid}", deps.WebPlay)
	}
	return mux
}
