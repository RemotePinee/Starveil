package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// 广告 / 评论 / 留言 / 弹幕 / 试看。

// RegisterOps 挂载互动类接口。
func (h *ClientContent) RegisterOps(d *transport.Dispatcher) {
	d.Handle(http.MethodPost, "v1.ad", "session", h.adSession)
	d.Handle(http.MethodPost, "v1.ad", "progress", h.adProgress)
	d.Handle(http.MethodPost, "v1.ad", "complete", h.adComplete)

	// 客户端用裸路径 v1.comment / v1.gbook / v1.danmu，动词区分读写
	d.Handle(http.MethodGet, "v1.comment", "", h.comments)
	d.Handle(http.MethodPost, "v1.comment", "", h.addComment)
	d.Handle(http.MethodGet, "v1.comment", "index", h.comments)
	d.Handle(http.MethodPost, "v1.comment", "add", h.addComment)

	d.Handle(http.MethodGet, "v1.gbook", "", h.gbook)
	d.Handle(http.MethodPost, "v1.gbook", "", h.addGbook)
	d.Handle(http.MethodGet, "v1.gbook", "index", h.gbook)
	d.Handle(http.MethodPost, "v1.gbook", "add", h.addGbook)

	d.Handle(http.MethodGet, "v1.danmu", "", h.danmaku)
	d.Handle(http.MethodPost, "v1.danmu", "", h.addDanmaku)
	d.Handle(http.MethodGet, "v1.danmu", "index", h.danmaku)
	d.Handle(http.MethodPost, "v1.danmu", "add", h.addDanmaku)

	d.Handle(http.MethodGet, "v1.user", "checkVodTrySee", h.trySee)
}

func (h *ClientContent) adSession(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	// 客户端契约：表单 vod_id / episode_number，响应 {token, seconds, video_url}
	token, expires, err := h.svc.AdSession(r.Context(), id,
		atoi(r.PostFormValue("vod_id")), atoi(r.PostFormValue("episode_number")), r.PostFormValue("slot"))
	if err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	transport.OK(w, map[string]any{
		"token": token, "seconds": 5, "video_url": "",
		"expires_at": expires.Format("2006-01-02 15:04:05"),
	})
}

// adProgress 记录观看进度（客户端播放广告时上报，服务端只做心跳，不改状态）。
func (h *ClientContent) adProgress(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.accounts.currentAccount(w, r); !ok {
		return
	}
	transport.OKMsg(w, "ok", nil)
}

func (h *ClientContent) adComplete(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if err := h.svc.AdComplete(r.Context(), r.PostFormValue("token"), id); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	transport.OKMsg(w, "已解锁", nil)
}

func (h *ClientContent) comments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.Comments(r.Context(), atoi(q.Get("vod_id")), atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		accountErrOrFail(w, r, "评论列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

func (h *ClientContent) addComment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	cid, err := h.svc.AddComment(r.Context(), atoi(r.PostFormValue("vod_id")), id,
		r.PostFormValue("content"), clientIP(r))
	if err != nil {
		accountErrOrFail(w, r, "发评论失败", err)
		return
	}
	transport.OK(w, map[string]any{"id": cid})
}

func (h *ClientContent) gbook(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Gbook(r.Context(), atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "留言列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *ClientContent) addGbook(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	gid, err := h.svc.AddGbook(r.Context(), id, r.PostFormValue("content"))
	if err != nil {
		accountErrOrFail(w, r, "留言失败", err)
		return
	}
	transport.OK(w, map[string]any{"id": gid})
}

func (h *ClientContent) danmaku(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.Danmaku(r.Context(), atoi(q.Get("vod_id")), atoi(q.Get("episode_index")), atoi(q.Get("limit")))
	if err != nil {
		accountErrOrFail(w, r, "弹幕列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *ClientContent) addDanmaku(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if err := h.svc.AddDanmaku(r.Context(), atoi(r.PostFormValue("vod_id")),
		atoi(r.PostFormValue("episode_index")), id, r.PostFormValue("content"),
		atoi(r.PostFormValue("at")), r.PostFormValue("color")); err != nil {
		accountErrOrFail(w, r, "发弹幕失败", err)
		return
	}
	transport.OKMsg(w, "ok", nil)
}

func (h *ClientContent) trySee(w http.ResponseWriter, r *http.Request) {
	seconds, needPay, err := h.svc.TrySee(r.Context(), atoi(r.URL.Query().Get("vod_id")))
	if err != nil {
		accountErrOrFail(w, r, "试看查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"try_see_seconds": seconds, "need_pay": needPay})
}
