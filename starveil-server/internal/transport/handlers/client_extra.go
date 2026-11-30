package handlers

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// 播放地址、剧集解锁、广告 SSV 回调。

// RegisterClientExtra 挂载播放与解锁接口。
func (h *ClientContent) RegisterClientExtra(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.vod", "playUrl", h.playURL)
	d.Handle(http.MethodGet, "v1.vod", "trailerUrl", h.trailerURL)
	d.Handle(http.MethodPost, "v1.vod", "lineFeedback", h.lineFeedback)
	d.Handle(http.MethodPost, "v1.client", "event", h.clientEvent)
	d.Handle(http.MethodGet, "v1.vod", "trailerStream", h.trailerStream)
	d.Handle(http.MethodPost, "v1.shortPlay", "unlock", h.unlockEpisode)
	d.Handle(http.MethodGet, "v1.ad", "ssv", h.adSsvGet)
	d.Handle(http.MethodPost, "v1.ad", "ssv", h.adSsvPost)
}

// playURL 按集取播放地址：?vod_id=&sid=&nid=
func (h *ClientContent) playURL(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	accountID := int64(0)
	if id, ok := h.accounts.currentAccountOrZero(r); ok {
		accountID = id
	}
	info, err := h.accounts.svc.PlayURL(r.Context(), accountID,
		atoi(q.Get("vod_id")), atoi(q.Get("sid")), atoi(q.Get("nid")))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrEpisodeBroken):
			transport.Fail(w, apierr.EpisodeBroken)
		case errors.Is(err, service.ErrOrderNotFound):
			transport.Fail(w, apierr.NotFound)
		default:
			accountErrOrFail(w, r, "播放地址查询失败", err)
		}
		return
	}
	transport.OK(w, info)
}

// lineFeedback 上报播放失败：POST v1.vod/lineFeedback（form: vod_id,sid,nid）
//
// 匿名也能报（免费集没有登录态），按账号/IP 做 30 秒冷却；
// 连续失败到阈值后该集置 broken，下次 playUrl 的 lines 里自然排到后面。
func (h *ClientContent) lineFeedback(w http.ResponseWriter, r *http.Request) {
	accountID := int64(0)
	if id, ok := h.accounts.currentAccountOrZero(r); ok {
		accountID = id
	}
	_ = r.ParseForm()
	out, err := h.accounts.svc.ReportLineFailure(r.Context(), accountID, clientIP(r),
		atoi(r.PostFormValue("vod_id")), atoi(r.PostFormValue("sid")), atoi(r.PostFormValue("nid")))
	if err != nil {
		var te *service.ContentThrottleError
		switch {
		case errors.As(err, &te):
			transport.FailMsg(w, apierr.TooManyRequests, te.UserMessage())
		case errors.Is(err, service.ErrWeakInput):
			transport.Fail(w, apierr.ParamInvalid)
		case errors.Is(err, service.ErrOrderNotFound):
			transport.Fail(w, apierr.NotFound)
		default:
			failInternal(w, r, "记录播放失败失败", err)
		}
		return
	}
	transport.OK(w, map[string]any{"ok": true, "fail_count": out.FailCount, "status": out.Status})
}

// clientEvent 客户端埋点：POST v1.client/event（form: event,vod_id,target,position,platform）
//
// 白名单事件 + 按账号/IP 1 秒冷却；成功回 204，body 为空，不阻塞客户端跳转。
func (h *ClientContent) clientEvent(w http.ResponseWriter, r *http.Request) {
	if !eventOriginAllowed(r) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	accountID := int64(0)
	if id, ok := h.accounts.currentAccountOrZero(r); ok {
		accountID = id
	}
	err := h.accounts.svc.ReportClientEvent(r.Context(), accountID, clientIP(r),
		r.PostFormValue("event"), r.PostFormValue("target"), r.PostFormValue("position"),
		r.PostFormValue("platform"), atoi(r.PostFormValue("vod_id")))
	if err != nil {
		var te *service.ContentThrottleError
		switch {
		case errors.As(err, &te):
			transport.FailMsg(w, apierr.TooManyRequests, te.UserMessage())
		case errors.Is(err, service.ErrWeakInput):
			transport.Fail(w, apierr.ParamInvalid)
		default:
			failInternal(w, r, "记录埋点失败", err)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// eventOriginAllowed 校验埋点来源：环境变量白名单优先，否则要求同源。
func eventOriginAllowed(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	// 原生 App（Android）没有 Origin；浏览器把 file:// 等场景发成 "null"。
	// 两者都放行，存在真实 Origin 时才校验白名单。
	if origin == "" || strings.EqualFold(origin, "null") {
		return true
	}
	if allow := strings.TrimSpace(os.Getenv("ASSISTANT_EVENT_ORIGINS")); allow != "" {
		for _, item := range strings.Split(allow, ",") {
			if strings.EqualFold(strings.TrimSpace(item), origin) {
				return true
			}
		}
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// trailerURL 取预告片的首条地址：?vod_id=
//
// 源站的预告是多分P（预告1/预告2/…），首页那块只播一支，
// 所以这里直接按「播放源顺序 + 集号」取第一条，前端不需要知道集号。
func (h *ClientContent) trailerURL(w http.ResponseWriter, r *http.Request) {
	vodID := atoi(r.URL.Query().Get("vod_id"))
	if vodID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少影片 id")
		return
	}
	url, err := h.accounts.svc.TrailerURL(r.Context(), vodID)
	if err != nil {
		accountErrOrFail(w, r, "预告地址查询失败", err)
		return
	}
	transport.OK(w, map[string]string{"url": url})
}

// trailerStream 同源代理预告片：?vod_id=
//
// 为什么必须代理，而不是把源站地址直接丢给 <video>：
//  1. 源站外链不带 Access-Control-Allow-Origin，浏览器按 CORS 直接拦掉；
//  2. 直连还要求源站对 Range 友好，且暴露了它的域名给终端。
//
// 代理后前端只认自己的域名，Range 也由这里透传，播放器的 seek 仍然可用。
func (h *ClientContent) trailerStream(w http.ResponseWriter, r *http.Request) {
	vodID := atoi(r.URL.Query().Get("vod_id"))
	if vodID <= 0 {
		http.Error(w, "缺少影片 id", http.StatusBadRequest)
		return
	}
	src, err := h.accounts.svc.TrailerURL(r.Context(), vodID)
	if err != nil {
		http.Error(w, "预告地址不存在", http.StatusNotFound)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, src, nil) //nolint:gosec // src 是库内剧集地址（采集写入），不是请求参数

	if err != nil {
		http.Error(w, "代理请求构造失败", http.StatusBadGateway)
		return
	}
	// 部分源站按 UA / Referer 过滤：透传浏览器的 UA，Referer 用源站自身根路径。
	if ua := r.Header.Get("User-Agent"); ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	req.Header.Set("Referer", refererOf(src))
	if rg := r.Header.Get("Range"); rg != "" {
		req.Header.Set("Range", rg)
	}

	resp, err := trailerHTTPClient.Do(req) //nolint:gosec // 同上：仅代理库内地址

	if err != nil {
		http.Error(w, "源站不可达", http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	// 只透传播放必需的头：Content-Length 交给 Go 按实际写入量处理，
	// 免得源站给了个对不上的值导致浏览器提前判定结束。
	for _, k := range []string{"Content-Type", "Content-Range", "Accept-Ranges", "Cache-Control"} {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// trailerHTTPClient 只用于代理预告流：不设整体超时（长视频要连续读），
// 只限制"多久内必须拿到响应头"，否则源站挂起会把连接一直占着。
var trailerHTTPClient = &http.Client{ //nolint:gochecknoglobals // 共享 HTTP 客户端，连接池需复用
	Transport: &http.Transport{ResponseHeaderTimeout: 15 * time.Second, ForceAttemptHTTP2: true},
}

// refererOf 取 URL 的 scheme://host/ —— 源站的防盗链只校验域名级前缀。
func refererOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	return u.Scheme + "://" + u.Host + "/"
}

// unlockEpisode 解锁单集：表单 vod_id / episode_index
func (h *ClientContent) unlockEpisode(w http.ResponseWriter, r *http.Request) {
	accountID, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	info, err := h.accounts.svc.UnlockEpisode(r.Context(), accountID,
		atoi(r.PostFormValue("vod_id")), atoi(r.PostFormValue("episode_index")))
	if err != nil {
		// 这两个失败都要给**用户能照着做**的话：默认 ParamInvalid 只会回一句"参数错误"，
		// 用户不知道自己缺的是积分、还是运营没开价。
		switch {
		case errors.Is(err, service.ErrEpisodeSaleOff):
			// 单价没配属于运营缺口：让用户停手，别去重试
			transport.FailMsg(w, apierr.ParamInvalid, "单集购买暂未开放")
		case errors.Is(err, service.ErrInsufficientPoints):
			// 只说结论，别引到"充值"：积分没有直充入口，让用户去充值等于指一条死路
			transport.FailMsg(w, apierr.ParamInvalid, "积分不足，无法兑换本集")
		default:
			transport.Fail(w, accountErrCode(err))
		}
		return
	}
	transport.OK(w, info)
}

// adSsvGet / adSsvPost 广告平台服务端回调（无登录态，靠签名）。
func (h *ClientContent) adSsvGet(w http.ResponseWriter, r *http.Request) {
	params := make(map[string]string, len(r.URL.Query()))
	for k, v := range r.URL.Query() {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	h.adSsv(r, w, params)
}

func (h *ClientContent) adSsvPost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	params := make(map[string]string, len(r.Form))
	for k, v := range r.Form {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	h.adSsv(r, w, params)
}

func (h *ClientContent) adSsv(r *http.Request, w http.ResponseWriter, params map[string]string) {
	secret, err := h.accounts.svc.Setting(r.Context(), "ad_ssv_secret", "")
	if err != nil {
		failInternal(w, r, "读取 SSV 密钥失败", err)
		return
	}
	if err := h.accounts.svc.AdSsv(r.Context(), params, secret); err != nil {
		transport.Fail(w, apierr.Forbidden)
		return
	}
	transport.OKMsg(w, "ok", nil)
}
