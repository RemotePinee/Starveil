package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/platform/storage"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// Cookie 名：会话用 HttpOnly（JS 读不到），CSRF 用可读 cookie 做双提交。
const (
	cookieSession = "sf_admin"
	cookieCSRF    = "sf_csrf"
	csrfHeader    = "X-CSRF-Token"
)

// AdminHandler 是后台各资源的处理函数。
type AdminHandler func(w http.ResponseWriter, r *http.Request)

// AdminRouter 负责后台路由、鉴权、CSRF 与审计。
type AdminRouter struct {
	// base 是后台页面与 cookie 的统一前缀（例如 /admin/）。
	base       string
	auth       *admin.Auth
	log        *slog.Logger
	home       *AdminHome
	vod        *AdminVod
	ops        *AdminOps
	manage     *AdminManage
	collect    *AdminCollect
	catalog    *AdminCatalog
	commerce   *AdminCommerce
	cron       *AdminCron
	backdrop   *AdminBackdrop
	trailer    *AdminTrailer
	tasks      *AdminTask
	adminUsers *AdminUsers
	refund     *AdminRefund
	reconcile  *AdminReconcile
	// uploadMax 是后台上传体积上限（配置可覆盖，缺省 12MB）。
	uploadMax int64
	// uploads 是统一对象存储（默认本机目录，可切换 S3/OSS）。
	uploads  storage.Store
	deleters map[string]func(http.ResponseWriter, *http.Request, int)
	table    map[string]map[string]AdminHandler
}

// AdminDeps 是后台路由依赖的各资源处理器。
//
// 打包成结构体而不是十一个位置参数：新增一个后台资源时调用方只改一处，
// 也不会把两个同类型的处理器传反。
type AdminDeps struct {
	Home       *AdminHome
	Vod        *AdminVod
	Ops        *AdminOps
	Manage     *AdminManage
	Collect    *AdminCollect
	Catalog    *AdminCatalog
	Commerce   *AdminCommerce
	Cron       *AdminCron
	AdminUsers *AdminUsers
	Refund     *AdminRefund
	Reconcile  *AdminReconcile
	Backdrop   *AdminBackdrop
	// Trailer 是「新片预告」专属配置（模式 / 服务商 / 透明主视觉）。
	Trailer *AdminTrailer
	Tasks   *AdminTask
}

// NewAdminRouter 装配后台路由。
func NewAdminRouter(auth *admin.Auth, log *slog.Logger, deps AdminDeps, base string) *AdminRouter {
	if base == "" {
		base = "/admin/"
	}
	r := &AdminRouter{base: base, auth: auth, log: log, home: deps.Home, vod: deps.Vod, ops: deps.Ops,
		manage: deps.Manage, collect: deps.Collect, catalog: deps.Catalog,
		commerce: deps.Commerce, cron: deps.Cron, adminUsers: deps.AdminUsers,
		refund: deps.Refund, reconcile: deps.Reconcile, backdrop: deps.Backdrop,
		trailer: deps.Trailer, tasks: deps.Tasks}
	r.deleters = buildDeleters(r)
	r.table = buildTable(r)
	return r
}

// apiPrefix 返回后台接口前缀；页面前缀与接口前缀永远同源。
func (a *AdminRouter) apiPrefix() string {
	return a.cookiePath() + "api/"
}

// cookiePath 是后台 cookie 的 Path：与页面前缀一致，缩小同源脚本的可见范围。
func (a *AdminRouter) cookiePath() string {
	if a.base == "" {
		return "/admin/"
	}
	return a.base
}

// SetUploadMaxBytes 覆盖上传体积上限（来自 config.UPLOAD_MAX_BYTES）。
// 传 0 或负数表示保持缺省值。
func (a *AdminRouter) SetUploadMaxBytes(n int64) {
	if n > 0 {
		a.uploadMax = n
	}
}

// SetUploadStore 注入上传存储后端（本地目录或 S3/OSS 兼容存储）。
func (a *AdminRouter) SetUploadStore(s storage.Store) {
	a.uploads = s
}

func (a *AdminRouter) uploadStore() storage.Store {
	if a.uploads != nil {
		return a.uploads
	}
	return storage.NewLocalFS(transport.UploadRoot)
}

// collectStatus / collectEnqueue 允许 queue 为 nil（未配置 Redis 时返回 enabled=false）。
func (a *AdminRouter) collectStatus(w http.ResponseWriter, r *http.Request) {
	a.collect.Status(w, r)
}

func (a *AdminRouter) collectEnqueue(w http.ResponseWriter, r *http.Request) {
	a.collect.Enqueue(w, r)
}

// ServeHTTP 分发后台请求。
func (a *AdminRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, a.apiPrefix())

	// 来源校验先于登录：登录接口本身也是写操作，跨站登录同样不该发生。
	if unsafeMethod(r.Method) && !sameOrigin(r) {
		transport.FailMsg(w, apierr.Forbidden, "跨站请求已被拒绝")
		return
	}
	if a.publicRoute(w, r, path) {
		return
	}
	if !a.authorize(w, r) {
		return
	}
	if r.Method != http.MethodGet && !a.checkCSRF(r) {
		transport.FailMsg(w, apierr.Forbidden, "缺少或错误的 CSRF 令牌")
		return
	}
	resource, idPart := splitAdminPath(path)
	if idPart != "" {
		a.handleDelete(w, r, resource, idPart)
		return
	}
	a.dispatch(w, r, resource)
}

// publicRoute 处理无需令牌的接口（登录 / 登出）。返回 true 表示已处理。
func (a *AdminRouter) publicRoute(w http.ResponseWriter, r *http.Request, path string) bool {
	if r.Method != http.MethodPost {
		return false
	}
	switch path {
	case "login":
		a.login(w, r)
		return true
	case "logout":
		a.logout(w, r)
		return true
	default:
		return false
	}
}

// dispatch 按资源与动词分发，并对写操作记审计。
func (a *AdminRouter) dispatch(w http.ResponseWriter, r *http.Request, resource string) {
	methods, ok := a.table[resource]
	if !ok {
		transport.Fail(w, apierr.ActionInvalid)
		return
	}
	fn, ok := methods[r.Method]
	if !ok {
		transport.Fail(w, apierr.ActionInvalid)
		return
	}
	if r.Method == http.MethodGet {
		fn(w, r)
		return
	}

	// 写操作：用状态码判定结果，handler 本身不需要知道审计存在。
	// 顺手把服务端解析的操作人放进 ctx：operator 只认会话，不信 body。
	r = a.withOperator(r)
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	fn(rec, r)
	a.audit(r, strings.ReplaceAll(resource, "/", ".")+"."+strings.ToLower(r.Method), "", rec.result())
}

// deleter 按资源返回删除函数；未知资源返回 nil。
//
// 用 map 而不是 switch：资源一多 switch 就超圈复杂度阈值，
// 而这里本质是"名字 → 函数"的查表。
func (a *AdminRouter) deleter(resource string) func(http.ResponseWriter, *http.Request, int) {
	return a.deleters[resource]
}

func (a *AdminRouter) handleDelete(w http.ResponseWriter, r *http.Request, resource, idPart string) {
	if r.Method != http.MethodDelete {
		transport.Fail(w, apierr.ActionInvalid)
		return
	}
	if !a.checkCSRF(r) {
		transport.FailMsg(w, apierr.Forbidden, "缺少或错误的 CSRF 令牌")
		return
	}
	id := atoiDigits(idPart)
	fn := a.deleter(resource)
	if id <= 0 || fn == nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}

	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	fn(rec, r, id)
	a.audit(r, strings.ReplaceAll(resource, "/", ".")+".delete", idPart, rec.result())
}

func (a *AdminRouter) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求体不是合法 JSON")
		return
	}
	if in.Username == "" || in.Password == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "账号与口令都要填")
		return
	}
	res, err := a.auth.LoginWithTOTP(r.Context(), in.Username, in.Password, in.TOTPCode, clientIP(r), r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, admin.ErrTooManyAttempts):
			transport.FailMsg(w, apierr.TooManyRequests, "尝试过于频繁，请 15 分钟后再试")
		case errors.Is(err, admin.ErrTOTPRequired):
			transport.FailMsg(w, apierr.TOTPRequired, "请输入动态验证码")
		case errors.Is(err, admin.ErrTOTPInvalid):
			a.log.Warn("admin TOTP rejected",
				slog.String("ip", clientIP(r)), slog.String("user", in.Username))
			transport.FailMsg(w, apierr.Unauthorized, "动态验证码错误")
		case errors.Is(err, admin.ErrUnauthorized):
			a.log.Warn("admin login rejected",
				slog.String("ip", clientIP(r)), slog.String("user", in.Username))
			// 不区分"账号不存在"与"口令错误"，但文案要让人知道是这两个之一
			transport.FailMsg(w, apierr.Unauthorized, "账号或口令错误")
		default:
			// 数据库/存储故障不能伪装成口令错误，否则运营会一直重试
			a.log.Error("admin login failed", "err", err.Error())
			transport.FailMsg(w, apierr.Internal, "登录服务暂不可用，请稍后重试")
		}
		return
	}

	csrf := issueAdminCookies(w, r, res, a.cookiePath())
	transport.OK(w, map[string]any{
		"token":      res.Token,
		"csrf":       csrf,
		"expires_at": res.ExpiresAt.Format(time.RFC3339),
	})
}

// issueAdminCookies 下发会话与 CSRF cookie，返回 CSRF 值。
//
// 会话 cookie 必须 HttpOnly（脚本读不到），CSRF cookie 必须可读（双提交要取出来），
// 两者都用 SameSite=Strict：后台没有跨站场景。
func issueAdminCookies(w http.ResponseWriter, r *http.Request, res admin.LoginResult, path string) string {
	csrf := admin.HashToken(res.Token + clientIP(r))[:32]
	secure := isHTTPS(r)
	// SameSite=Lax 而不是 Strict：后台经常从 Gitea / 书签跳进来，
	// Strict 下首个请求不带 cookie，会被判成"未登录"再跳一次登录页。
	// 写操作另有 CSRF 双提交保护，不依赖 Strict。
	//nolint:gosec // Secure 由 isHTTPS 决定（支持反代终止 TLS），HttpOnly/SameSite 已显式设置
	http.SetCookie(w, &http.Cookie{
		Name: cookieSession, Value: res.Token, Path: path, HttpOnly: true,
		Secure: secure, SameSite: http.SameSiteLaxMode, Expires: res.ExpiresAt,
	})
	//nolint:gosec // CSRF cookie 必须能被前端读取（双提交），HttpOnly=false 是有意为之
	http.SetCookie(w, &http.Cookie{
		Name: cookieCSRF, Value: csrf, Path: path, HttpOnly: false,
		Secure: secure, SameSite: http.SameSiteLaxMode, Expires: res.ExpiresAt,
	})
	return csrf
}

// logout 吊销会话并清 cookie。
func (a *AdminRouter) logout(w http.ResponseWriter, r *http.Request) {
	if raw := sessionToken(r); raw != "" {
		if err := a.auth.Logout(r.Context(), raw); err != nil {
			a.log.Warn("admin logout failed", slog.String("err", err.Error()))
		}
	}
	clear := func(name string, httpOnly bool) *http.Cookie {
		//nolint:gosec // 清理 cookie：属性与签发时保持一致，避免浏览器拒绝覆盖
		return &http.Cookie{
			Name: name, Value: "", Path: a.cookiePath(), MaxAge: -1,
			HttpOnly: httpOnly, Secure: isHTTPS(r), SameSite: http.SameSiteStrictMode,
		}
	}
	http.SetCookie(w, clear(cookieSession, true))
	http.SetCookie(w, clear(cookieCSRF, false))
	transport.OKMsg(w, "已退出", nil)
}

// authorize 校验令牌；失败时已写响应。
func (a *AdminRouter) authorize(w http.ResponseWriter, r *http.Request) bool {
	err := a.auth.Authorize(r.Context(), sessionToken(r))
	switch {
	case err == nil:
		return true
	case errors.Is(err, admin.ErrUnauthorized):
		transport.Fail(w, apierr.Unauthorized)
		return false
	default:
		// 存储故障（数据库抖动/连接池耗尽）不能当成"没登录"，
		// 否则运营正在编辑的内容一刷新就被踢回登录页。
		a.log.Error("后台会话校验失败", "err", err.Error(), "path", r.URL.Path)
		transport.Fail(w, apierr.Internal)
		return false
	}
}

// sessionToken 优先取 HttpOnly cookie，其次取 Bearer（给脚本用）。
func sessionToken(r *http.Request) string {
	if c, err := r.Cookie(cookieSession); err == nil && c.Value != "" {
		return c.Value
	}
	if tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return strings.TrimSpace(tok)
	}
	return ""
}

// checkCSRF 校验双提交：请求头必须与 cookie 一致。
func (a *AdminRouter) checkCSRF(r *http.Request) bool {
	c, err := r.Cookie(cookieCSRF)
	if err != nil || c.Value == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get(csrfHeader)), []byte(c.Value)) == 1
}

// buildDeleters 资源名 → 删除函数。
func buildDeleters(r *AdminRouter) map[string]func(http.ResponseWriter, *http.Request, int) {
	return map[string]func(http.ResponseWriter, *http.Request, int){
		"home/banners": r.home.DeleteBanner, "home/blocks": r.home.DeleteBlock, "home/links": r.home.DeleteLink,
		"topics": r.ops.DeleteTopic, "live/groups": r.ops.DeleteLiveGroup, "live": r.ops.DeleteLive,
		"messages": r.ops.DeleteMessage, "versions": r.ops.DeleteVersion,
		"categories": r.catalog.DeleteCategory, "groups": r.catalog.DeleteGroup,
		"plans":   r.catalog.DeletePlan,
		"tasks":   r.tasks.Delete,
		"danmaku": r.catalog.DeleteDanmaku, "comments": r.catalog.DeleteComment,
		"cards": r.commerce.DeleteCard, "paychannels": r.commerce.DeletePayChannel,
		"cron": r.cron.Delete, "gbook": r.catalog.DeleteGbook,
		"adminusers": r.adminUsers.Delete,
		// 解绑：DELETE collect/binds/{源分类id}?source_id=N
		"collect/binds": r.collect.DeleteBind,
	}
}

// buildTable 资源名 + 方法 → 处理器。
//
// 拆成两张表再合并：单函数塞四十多条会因为超长被闸门拦下，
// 按"内容/交易"与"系统/采集"分组也更接近后台菜单的划分。
func buildTable(r *AdminRouter) map[string]map[string]AdminHandler {
	table := buildContentTable(r)
	for k, v := range buildAssistantTable(r) {
		table[k] = v
	}
	for name, handlers := range buildSystemTable(r) {
		table[name] = handlers
	}
	return table
}
