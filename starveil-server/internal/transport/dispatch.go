package transport

import (
	"net/http"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
)

// APIPrefix 是客户端接口的入口前缀（与 `ApiPaths.PREFIX` 一字不差）。
//
// `/api/` 是两端共同的契约：客户端按 `ApiPaths.PREFIX` 拼、nginx 把 `/api/*`
// 反代到本服务。上传接口也在同一前缀下（见 cmd/api/main.go 的静态段）。
// 后台接口不走这里，它在 `/admin/api/`（[AdminPrefix]）。
const APIPrefix = "/api/"

// Route 是从 URL 解析出的目标。
//
// 形态固定为 `v1.<domain>/<action>`，例如 `v1.vod/detail`、`v1.user/order`。
// 同一路径按 HTTP 方法区分：`GET v1.user/order` 查单、`POST v1.user/order` 下单。
type Route struct {
	Verb   string
	Domain string
	Action string
}

// Key 作为 handler 注册表的键；方法大写，避免大小写漂移。
func (r Route) Key() string { return r.Verb + " " + r.Domain + "/" + r.Action }

// ParseRoute 解析路径。
//
// 接受两种形态：
//   - `/api/v1.<domain>`：domain 自带的默认动作（客户端的 `v1.vod`、`v1.zhibo` 都是这种）；
//   - `/api/v1.<domain>/<action>`：显式动作，如 `v1.vod/detail`。
//
// domain 必须以 `v1.` 开头，避免把未来的 `v2` 静默当成 v1；
// action 允许子路径，但拒绝 `..` 与 `//`。
func ParseRoute(method, path string) (Route, error) {
	rest, ok := strings.CutPrefix(path, APIPrefix)
	if !ok {
		return Route{}, apierr.ErrBadRoute
	}
	rest = strings.Trim(rest, "/")
	if rest == "" {
		return Route{}, apierr.ErrBadRoute
	}

	domain, action := rest, ""
	if slash := strings.Index(rest, "/"); slash >= 0 {
		domain, action = rest[:slash], rest[slash+1:]
		if action == "" {
			return Route{}, apierr.ErrBadRoute
		}
	}
	if !strings.HasPrefix(domain, "v1.") {
		return Route{}, apierr.ErrBadRoute
	}
	if strings.Contains(action, "..") || strings.Contains(action, "//") {
		return Route{}, apierr.ErrBadRoute
	}
	return Route{
		Verb:   strings.ToUpper(method),
		Domain: domain,
		Action: action,
	}, nil
}

// Handler 是业务处理器；参数校验与响应写出都由它自己负责。
type Handler http.HandlerFunc

// Dispatcher 按 Route 分发。**没注册的 action 一律 9001**，不落默认页，
// 避免客户端把 404 当成"业务失败"。
type Dispatcher struct {
	routes map[string]Handler
}

// NewDispatcher 建一个空分发器。
func NewDispatcher() *Dispatcher {
	return &Dispatcher{routes: make(map[string]Handler)}
}

// Handle 注册一个处理器；重复注册直接 panic（装配期错误，早失败）。
func (d *Dispatcher) Handle(verb, domain, action string, h Handler) {
	key := Route{Verb: strings.ToUpper(verb), Domain: domain, Action: action}.Key()
	if _, exists := d.routes[key]; exists {
		panic("transport: 重复注册路由 " + key)
	}
	d.routes[key] = h
}

// Lookup 供测试与自检使用。
func (d *Dispatcher) Lookup(verb, domain, action string) (Handler, bool) {
	h, ok := d.routes[Route{Verb: strings.ToUpper(verb), Domain: domain, Action: action}.Key()]
	return h, ok
}

// ServeHTTP 实现 http.Handler。
func (d *Dispatcher) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if browserCrossSiteWrite(r) {
		FailMsg(w, apierr.Forbidden, "跨站请求已被拒绝")
		return
	}
	route, err := ParseRoute(r.Method, r.URL.Path)
	if err != nil {
		Fail(w, apierr.ActionInvalid)
		return
	}
	h, ok := d.routes[route.Key()]
	if !ok {
		Fail(w, apierr.ActionInvalid)
		return
	}
	h(w, r)
}
