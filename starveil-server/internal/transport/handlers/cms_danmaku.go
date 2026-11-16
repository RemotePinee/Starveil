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
	nid := atoi(r.FormValue("nid"))
	if vodID <= 0 || nid <= 0 {
		writeCmsJSON(w, 0, "参数不完整", nil)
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
	// CMS 形状是 info:{total, rows}，客户端 CmsDanmakuInfoDto 只认 rows；
	// 同时回一份 list 是因为项目里其它列表统一叫 list（与 LatestVersion
	// 同时回旧键的做法一致），换用通用解析的调用方不用再分叉。
	writeCmsJSON(w, 1, "ok", map[string]any{"total": total, "rows": rows, "list": rows})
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
		writeCmsJSON(w, 0, "请先登录", nil)
		return
	}
	if !h.allowSend(r, accountID) {
		writeCmsJSON(w, 0, "发送过于频繁，请稍后再试", nil)
		return
	}
	_ = r.ParseForm()
	vodID := atoi(r.PostFormValue("vod_id"))
	nid := atoi(r.PostFormValue("nid"))
	text := strings.TrimSpace(r.PostFormValue("text"))
	if vodID <= 0 || nid <= 0 || text == "" {
		writeCmsJSON(w, 0, "参数不完整", nil)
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
func writeCmsJSON(w http.ResponseWriter, code int, msg string, info any) {
	body := map[string]any{"code": code, "msg": msg}
	if info != nil {
		body["info"] = info
	}
	_ = json.NewEncoder(w).Encode(body)
}

// sendFail 把"发得太快"回成 CMS 形状的可读文案，其余错误仍按内部错误处理。
//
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
