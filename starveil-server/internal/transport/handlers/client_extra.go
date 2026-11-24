package handlers

import (
	"errors"
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// 播放地址、剧集解锁、广告 SSV 回调。

// RegisterClientExtra 挂载播放与解锁接口。
func (h *ClientContent) RegisterClientExtra(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.vod", "playUrl", h.playURL)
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
		accountErrOrFail(w, r, "播放地址查询失败", err)
		return
	}
	transport.OK(w, info)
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
