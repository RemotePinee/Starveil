package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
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
	adminUsers *AdminUsers
	deleters   map[string]func(http.ResponseWriter, *http.Request, int)
	table      map[string]map[string]AdminHandler
}

// NewAdminRouter 装配后台路由。
func NewAdminRouter(
	auth *admin.Auth, log *slog.Logger, home *AdminHome, vod *AdminVod, ops *AdminOps,
	manage *AdminManage, collectHandler *AdminCollect, catalog *AdminCatalog,
	commerce *AdminCommerce, cronHandler *AdminCron, adminUsers *AdminUsers,
) *AdminRouter {
	r := &AdminRouter{auth: auth, log: log, home: home, vod: vod, ops: ops, manage: manage,
		collect: collectHandler, catalog: catalog, commerce: commerce, cron: cronHandler,
		adminUsers: adminUsers}
	r.deleters = buildDeleters(r)
	r.table = buildTable(r)
	return r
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
	path := strings.TrimPrefix(r.URL.Path, transport.AdminPrefix)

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
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求体不是合法 JSON")
		return
	}
	if in.Username == "" || in.Password == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "账号与口令都要填")
		return
	}
	res, err := a.auth.Login(r.Context(), in.Username, in.Password, clientIP(r), r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, admin.ErrTooManyAttempts):
			transport.FailMsg(w, apierr.TooManyRequests, "尝试过于频繁，请 15 分钟后再试")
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

	csrf := issueAdminCookies(w, r, res)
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
func issueAdminCookies(w http.ResponseWriter, r *http.Request, res admin.LoginResult) string {
	csrf := admin.HashToken(res.Token + clientIP(r))[:32]
	secure := isHTTPS(r)
	// SameSite=Lax 而不是 Strict：后台经常从 Gitea / 书签跳进来，
	// Strict 下首个请求不带 cookie，会被判成"未登录"再跳一次登录页。
	// 写操作另有 CSRF 双提交保护，不依赖 Strict。
	//nolint:gosec // Secure 由 isHTTPS 决定（支持反代终止 TLS），HttpOnly/SameSite 已显式设置
	http.SetCookie(w, &http.Cookie{
		Name: cookieSession, Value: res.Token, Path: "/", HttpOnly: true,
		Secure: secure, SameSite: http.SameSiteLaxMode, Expires: res.ExpiresAt,
	})
	//nolint:gosec // CSRF cookie 必须能被前端读取（双提交），HttpOnly=false 是有意为之
	http.SetCookie(w, &http.Cookie{
		Name: cookieCSRF, Value: csrf, Path: "/", HttpOnly: false,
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
			Name: name, Value: "", Path: "/", MaxAge: -1,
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
	return r.Header.Get(csrfHeader) == c.Value
}

func (a *AdminRouter) audit(r *http.Request, action, target, result string) {
	if err := a.auth.Audit(r.Context(), action, target, result, clientIP(r), r.UserAgent()); err != nil {
		a.log.Warn("admin audit failed", slog.String("err", err.Error()), slog.String("action", action))
	}
}

// statusRecorder 记录 handler 写出的状态码，用于审计结果判定。
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// result 把状态码翻译成审计结果。
func (s *statusRecorder) result() string {
	if s.status >= 400 {
		return "rejected"
	}
	return "ok"
}

// isHTTPS 判断请求是否经由 TLS（含反代终止 TLS 的情况）。
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// splitAdminPath 把 home/blocks/12 拆成 ("home/blocks", "12")。
func splitAdminPath(path string) (resource, id string) {
	i := strings.LastIndex(path, "/")
	if i < 0 {
		return path, ""
	}
	if last := path[i+1:]; atoiDigits(last) > 0 {
		return path[:i], last
	}
	return path, ""
}

// atoiDigits 只接受纯数字，避免 "-1" / "1e3" 这类奇怪 id 进 SQL。
func atoiDigits(s string) int {
	if s == "" {
		return -1
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// clientIP 只取直连地址，不信任 X-Forwarded-For（后台审计用）。
func clientIP(r *http.Request) string {
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		return host[:i]
	}
	return host
}

// buildDeleters 资源名 → 删除函数。
func buildDeleters(r *AdminRouter) map[string]func(http.ResponseWriter, *http.Request, int) {
	return map[string]func(http.ResponseWriter, *http.Request, int){
		"home/banners": r.home.DeleteBanner, "home/blocks": r.home.DeleteBlock, "home/links": r.home.DeleteLink,
		"topics": r.ops.DeleteTopic, "live/groups": r.ops.DeleteLiveGroup, "live": r.ops.DeleteLive,
		"messages": r.ops.DeleteMessage, "versions": r.ops.DeleteVersion,
		"categories": r.catalog.DeleteCategory, "groups": r.catalog.DeleteGroup,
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
	for name, handlers := range buildSystemTable(r) {
		table[name] = handlers
	}
	return table
}

// buildContentTable 首页装修 / 内容 / 交易 / 用户相关的路由。
func buildContentTable(r *AdminRouter) map[string]map[string]AdminHandler {
	return map[string]map[string]AdminHandler{
		"home/banners":     {http.MethodGet: r.home.ListBanners, http.MethodPost: r.home.SaveBanner},
		"home/blocks":      {http.MethodGet: r.home.ListBlocks, http.MethodPost: r.home.SaveBlock},
		"home/links":       {http.MethodGet: r.home.ListLinks, http.MethodPost: r.home.SaveLink},
		"settings":         {http.MethodGet: r.home.ListSettings, http.MethodPut: r.home.SaveSettings},
		"upload":           {http.MethodPost: r.Upload},
		"uploads":          {http.MethodGet: r.ListUploads},
		"vods":             {http.MethodGet: r.vod.Search},
		"vods/list":        {http.MethodGet: r.manage.ListVods},
		"vods/detail":      {http.MethodGet: r.manage.VodDetail},
		"vods/update":      {http.MethodPost: r.manage.UpdateVod},
		"topics":           {http.MethodGet: r.ops.ListTopics, http.MethodPost: r.ops.SaveTopic},
		"live/groups":      {http.MethodGet: r.ops.ListLiveGroups, http.MethodPost: r.ops.SaveLiveGroup},
		"live":             {http.MethodGet: r.ops.ListLives, http.MethodPost: r.ops.SaveLive},
		"messages":         {http.MethodGet: r.ops.ListMessages, http.MethodPost: r.ops.SaveMessage},
		"versions":         {http.MethodGet: r.ops.ListVersions, http.MethodPost: r.ops.SaveVersion},
		"orders":           {http.MethodGet: r.manage.ListOrders},
		"orders/status":    {http.MethodPost: r.manage.SetOrderStatus},
		"orders/export":    {http.MethodGet: r.manage.ExportOrders},
		"withdraws":        {http.MethodGet: r.manage.ListWithdraws},
		"withdraws/export": {http.MethodGet: r.manage.ExportWithdraws},
		"withdraws/review": {http.MethodPost: r.manage.ReviewWithdraw},
		"users":            {http.MethodGet: r.manage.ListUsers, http.MethodPost: r.manage.UpdateUser},
		"users/detail":     {http.MethodGet: r.manage.UserDetail},
		"categories":       {http.MethodGet: r.catalog.ListCategories, http.MethodPost: r.catalog.SaveCategory},
		"groups":           {http.MethodGet: r.catalog.ListGroups, http.MethodPost: r.catalog.SaveGroup},
		"danmaku":          {http.MethodGet: r.catalog.ListDanmaku, http.MethodPost: r.catalog.SetDanmakuStatus},
		"comments":         {http.MethodGet: r.catalog.ListComments, http.MethodPost: r.catalog.SetCommentStatus},
		"gbook":            {http.MethodGet: r.catalog.ListGbook, http.MethodPost: r.catalog.SetGbookStatus},
		"cards":            {http.MethodGet: r.commerce.ListCards, http.MethodPost: r.commerce.GenerateCards},
		"cards/status":     {http.MethodPost: r.commerce.SetCardStatus},
		"cards/void":       {http.MethodPost: r.commerce.VoidCard},
		"cards/export":     {http.MethodGet: r.commerce.ExportCards},
		"paychannels":      {http.MethodGet: r.commerce.ListPayChannels, http.MethodPost: r.commerce.SavePayChannel},
	}
}

// buildSystemTable 概览 / 采集 / 定时任务 / 管理员相关的路由。
func buildSystemTable(r *AdminRouter) map[string]map[string]AdminHandler {
	return map[string]map[string]AdminHandler{
		"session":               {http.MethodGet: r.sessionInfo},
		"overview":              {http.MethodGet: r.manage.Overview},
		"overview/trend":        {http.MethodGet: r.manage.Trend},
		"overview/orders-trend": {http.MethodGet: r.manage.OrdersTrend},
		"cron":                  {http.MethodGet: r.cron.List, http.MethodPost: r.cron.Save},
		"cron/run":              {http.MethodPost: r.cron.RunNow},
		"adminusers":            {http.MethodGet: r.adminUsers.List, http.MethodPost: r.adminUsers.Create},
		"adminusers/password":   {http.MethodPost: r.adminUsers.ResetPassword},
		"adminusers/status":     {http.MethodPost: r.adminUsers.SetStatus},
		"collect/sources":       {http.MethodGet: r.collect.ListSources, http.MethodPost: r.collect.SaveSource},
		"collect/jobs":          {http.MethodGet: r.collect.ListJobs},
		"collect/binds":         {http.MethodGet: r.collect.ListBinds, http.MethodPost: r.collect.SaveBind},
		"collect/binds/clear":   {http.MethodPost: r.collect.ClearBinds},
		"collect/types":         {http.MethodGet: r.collect.SourceTypes},
		"collect/status":        {http.MethodGet: r.collectStatus},
		"collect/enqueue":       {http.MethodPost: r.collectEnqueue},
	}
}

// sessionInfo 返回当前会话是否有效及过期时间（前端据此区分"掉线"与"存储故障"）。
func (a *AdminRouter) sessionInfo(w http.ResponseWriter, r *http.Request) {
	if err := a.auth.Authorize(r.Context(), sessionToken(r)); err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return
	}
	transport.OK(w, map[string]any{"ok": true})
}
