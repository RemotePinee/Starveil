package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
)

// CmsDanmaku 兼容苹果CMS 内置弹幕接口（`/api.php/danmaku/...`）。
//
// 客户端弹幕走的是这套路径而不是 v1.*，成功码是 `code == 1`（不是 200），
// 响应形状也完全不同（`info.rows`）。独立后端要接管弹幕库，必须原样实现这两条。
type CmsDanmaku struct {
	svc      *service.CmsDanmakuService
	accounts *Account
	lim      *ratelimit.Limiter
}

// NewCmsDanmaku 构造处理器。
//
// accounts 与 lim 是补上去的：这条写接口原先既没有登录校验也没有频控，
// 谁都能往任意剧集塞任意文字，刷屏成本为零。
func NewCmsDanmaku(svc *service.CmsDanmakuService, accounts *Account, lim *ratelimit.Limiter) *CmsDanmaku {
	return &CmsDanmaku{svc: svc, accounts: accounts, lim: lim}
}

// danmakuPolicies 返回弹幕发送的频控策略：账号维度管"一个人刷"，
// IP 维度管"一个人开一堆小号刷"。
//
// 用函数返回而不是包级变量：策略一旦能被运行时改写，刷屏成本就归零。
func danmakuPolicies() (account, byIP ratelimit.Policy) {
	return ratelimit.Policy{Limit: 5, Window: time.Minute},
		ratelimit.Policy{Limit: 20, Window: time.Minute}
}

// ServeHTTP 分发 /api.php/danmaku/get_list 与 /api.php/danmaku/send。
func (h *CmsDanmaku) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	action := strings.TrimPrefix(r.URL.Path, "/api.php/danmaku/")
	switch action {
	case "send":
		h.send(w, r)
	case "get_list":
		h.list(w, r)
	default:
		writeCmsJSON(w, 0, "接口不存在", nil)
	}
}

// list 返回某集弹幕：{code:1, msg, info:{total, rows}}。
//
// page/limit 由调用方给（limit 上限 100）：total 是筛选后的真实总数，
// 不是本页条数——客户端拿它显示「共 N 条」，翻页时数字不该变小。
// accountID 让作者看到自己刚发的待审弹幕（未登录为 0，只剩过审的）。
func (h *CmsDanmaku) list(w http.ResponseWriter, r *http.Request) {
	vodID := atoi(r.FormValue("vod_id"))
	// nid 用 0 起下标（PlayerViewModel 的 episodeIndex 原值），所以 0 是合法集号。
	// 之前写的是 nid <= 0，导致每部剧第一集两条链路都不可用。
	nidRaw := r.FormValue("nid")
	nid := atoi(nidRaw)
	if vodID <= 0 {
		writeCmsJSON(w, 0, "缺少参数 vod_id（影片 id）", nil)
		return
	}
	if nidRaw == "" {
		writeCmsJSON(w, 0, "缺少参数 nid（集下标，从 0 开始）", nil)
		return
	}
	if nid < 0 {
		writeCmsJSON(w, 0, "参数 nid 不能为负（集下标从 0 开始）", nil)
		return
	}
	accountID, _ := h.accounts.currentAccountOrZero(r)
	rows, total, err := h.svc.Episode(r.Context(), mysql.DanmakuQuery{
		VodID:     vodID,
		SID:       atoi(r.FormValue("sid")),
		NID:       nid,
		Page:      atoiDefault(r.FormValue("page"), 1),
		Limit:     danmakuPageLimit(r.FormValue("limit")),
		AccountID: accountID,
	})
	if err != nil {
		failInternal(w, r, "读取弹幕失败", err)
		return
	}
	/*
	 * 只回 rows：曾经同时回一份 list（同一个切片），
	 * 响应体直接翻倍，而项目里没有任何解析方读 list。
	 * total 保留——客户端要判断还有没有下一页就得靠它。
	 */
	writeCmsJSON(w, 1, "ok", map[string]any{"total": total, "rows": rows})
}

// danmakuPageLimit 归一化每页条数：缺省与越界都按 100。
//
// 形状仍用 info.rows：客户端 CmsDanmakuInfoDto 只认 rows，
// 改成通用的 list 会让播放器一条弹幕都画不出来。
func danmakuPageLimit(raw string) int {
	limit := atoi(raw)
	if limit <= 0 || limit > 100 {
		return 100
	}
	return limit
}

// send 写入弹幕：要求登录态 + 按账号/IP 限频 + 默认待审。
func (h *CmsDanmaku) send(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeCmsJSON(w, 0, "只接受 POST", nil)
		return
	}
	// 匿名不收：弹幕会带 user_id 落库，运营要能追到人，也让刷屏有成本。
	accountID, ok := h.accounts.currentAccountOrZero(r)
	if !ok {
		/*
		 * 401 而不是 200+code:0：客户端靠 HTTP 状态触发登录流程，
		 * code 0 会被归成业务错误，用户只看到一行「请先登录」却弹不出登录页。
		 * 响应体仍是 CMS 形状，兼容层不需要为此拆两套解析。
		 */
		writeCmsUnauthorized(w)
		return
	}
	if !h.allowSend(r, accountID) {
		writeCmsJSON(w, 0, "发送过于频繁，请稍后再试", nil)
		return
	}
	_ = r.ParseForm()
	vodID := atoi(r.PostFormValue("vod_id"))
	nidRaw := r.PostFormValue("nid")
	nid := atoi(nidRaw)
	text := strings.TrimSpace(r.PostFormValue("text"))
	if vodID <= 0 {
		writeCmsJSON(w, 0, "缺少参数 vod_id（影片 id）", nil)
		return
	}
	if nidRaw == "" {
		writeCmsJSON(w, 0, "缺少参数 nid（集下标，从 0 开始）", nil)
		return
	}
	// 0 是合法集号：客户端用 0 起下标，第一集就是 0。
	if nid < 0 {
		writeCmsJSON(w, 0, "参数 nid 不能为负（集下标从 0 开始）", nil)
		return
	}
	if text == "" {
		writeCmsJSON(w, 0, "缺少参数 text（弹幕内容）", nil)
		return
	}
	at, _ := strconv.ParseFloat(r.PostFormValue("time"), 64)
	err := h.svc.Send(r.Context(), mysql.DanmakuPending{
		VodID:  vodID,
		VodSid: atoi(r.PostFormValue("sid")),
		VodNid: nid,
		UserID: accountID,
		Time:   at,
		Type:   atoi(r.PostFormValue("type")),
		Color:  r.PostFormValue("color"),
		Text:   text,
		// 客户端可选的幂等键；不发就按不去重处理（老客户端行为不变）
		ClientMsgID: strings.TrimSpace(r.PostFormValue("client_msg_id")),
		IP:          clientIP(r),
	}, clientIP(r))
	if err != nil {
		sendFail(w, r, err)
		return
	}
	writeCmsJSON(w, 1, "ok", nil)
}

// allowSend 按账号与 IP 限频；放行时记一次配额。
func (h *CmsDanmaku) allowSend(r *http.Request, accountID int64) bool {
	accountPolicy, ipPolicy := danmakuPolicies()
	rules := []ratelimit.Rule{
		{
			Key:    ratelimit.User(ratelimit.ScopeDanmaku, strconv.FormatInt(accountID, 10)),
			Policy: accountPolicy,
		},
		{Key: ratelimit.IP(ratelimit.ScopeDanmaku, clientIP(r)), Policy: ipPolicy},
	}
	wait, err := h.lim.Allow(r.Context(), rules...)
	if err != nil {
		// 频控挂了不该把弹幕整体打掉：写入口袋里还有"默认待审"兜底，
		// 运营放行前没人看得见。留日志而不是静默放行。
		applog.From(r.Context()).Warn("弹幕频控检查失败，按放行处理", "err", err.Error())
		return true
	}
	if wait > 0 {
		return false
	}
	h.lim.Count(r.Context(), rules...)
	return true
}

// writeCmsJSON 输出 CMS 风格响应（code 1=成功）。
/*
 * writeCmsJSON 写 CMS 兼容响应。
 *
 * 三个细节都是必须的：
 *   - Content-Type：不设时 Go 会嗅探成 text/plain，部分代理与播放器按 MIME 处理会出问题；
 *   - Cache-Control: no-store：响应里可能带调用者自己的待审弹幕，绝不能进中间层缓存；
 *   - code 只有 0/1：这是 macCMS 的契约，客户端按 1 判成功。
 */
func writeCmsJSON(w http.ResponseWriter, code int, msg string, info any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	body := map[string]any{"code": code, "msg": msg}
	if info != nil {
		body["info"] = info
	}
	_ = json.NewEncoder(w).Encode(body)
}

// sendFail 把"发得太快"回成 CMS 形状的可读文案，其余错误仍按内部错误处理。
//

// writeCmsUnauthorized 回 401 但保持 CMS 响应体形状。
//
// 客户端看到 HTTP 401 会走登录流程；只用 code:0 时它被当成普通业务失败，
// 用户只看到一句「请先登录」却没有任何可操作的入口。
func writeCmsUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "请先登录"})
}

// code 只能是 0（CMS 契约只有 1/0），但文案照旧给全句：客户端把 msg
// 直接弹给用户，写成"ok"或通用错误都会让"10 秒冷却"变成未知失败。
func sendFail(w http.ResponseWriter, r *http.Request, err error) {
	var te *service.ContentThrottleError
	if errors.As(err, &te) {
		writeCmsJSON(w, 0, te.UserMessage(), nil)
		return
	}
	failInternal(w, r, "写弹幕失败", err)
}
