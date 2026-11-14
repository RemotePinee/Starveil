package handlers

import (
	"errors"
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// ClientContent 承载榜单 / 专题 / 直播 / 消息 / 版本。
//
// 账号相关接口（消息）复用 Account 的 cookie 校验，避免复制一套鉴权。
type ClientContent struct {
	accounts *Account
	svc      *service.ClientContentService
}

// NewClientContent 构造处理器。
func NewClientContent(accounts *Account, svc *service.ClientContentService) *ClientContent {
	return &ClientContent{accounts: accounts, svc: svc}
}

// Register 挂载接口。
func (h *ClientContent) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.vod", "vodphb", h.rank)
	d.Handle(http.MethodGet, "v1.vod", "vodPhbAll", h.rankAll)

	// 客户端契约：v1.topic/topicList、v1.topic/topicDetail；旧名保留为别名
	d.Handle(http.MethodGet, "v1.topic", "topicList", h.topics)
	d.Handle(http.MethodGet, "v1.topic", "topicDetail", h.topicDetail)
	d.Handle(http.MethodGet, "v1.topic", "index", h.topics)
	d.Handle(http.MethodGet, "v1.topic", "detail", h.topicDetail)

	// v1.zhibo 是裸路径（客户端 ApiPaths.LIVE_LIST），同时保留 zhibo/index
	d.Handle(http.MethodGet, "v1.zhibo", "", h.lives)
	d.Handle(http.MethodGet, "v1.zhibo", "index", h.lives)
	d.Handle(http.MethodGet, "v1.zhibo", "group", h.liveGroups)

	d.Handle(http.MethodGet, "v1.main", "push", h.push)
	d.Handle(http.MethodGet, "v1.main", "messages", h.messages)
	d.Handle(http.MethodPost, "v1.main", "messageRead", h.messageRead)
	d.Handle(http.MethodGet, "v1.main", "version", h.version)
	h.RegisterOps(d)
	h.RegisterClientExtra(d)
}

func (h *ClientContent) rank(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.Rank(r.Context(), atoi(q.Get("type_id")), atoi(q.Get("limit")), atoi(q.Get("days")))
	if err != nil {
		failInternal(w, r, "榜单查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *ClientContent) rankAll(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.Rank(r.Context(), 0, atoi(q.Get("limit")), atoi(q.Get("days")))
	if err != nil {
		failInternal(w, r, "总榜查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *ClientContent) topics(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Topics(r.Context(), atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "专题列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *ClientContent) topicDetail(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.TopicDetail(r.Context(), atoi(q.Get("id")), atoi(q.Get("limit")))
	if err != nil {
		accountErrOrFail(w, r, "专题详情失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *ClientContent) lives(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.Lives(r.Context(), atoi(q.Get("group_id")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "直播列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *ClientContent) liveGroups(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.LiveGroups(r.Context())
	if err != nil {
		failInternal(w, r, "直播分组失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *ClientContent) messages(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Messages(r.Context(), id, atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "消息列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *ClientContent) push(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	n, err := h.svc.Unread(r.Context(), id)
	if err != nil {
		failInternal(w, r, "未读统计失败", err)
		return
	}
	transport.OK(w, map[string]int{"count": n})
}

func (h *ClientContent) messageRead(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if err := h.svc.MarkRead(r.Context(), id, atoi(r.PostFormValue("message_id"))); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	transport.OKMsg(w, "已读", nil)
}

func (h *ClientContent) version(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Version(r.Context(), r.URL.Query().Get("platform"))
	if err != nil {
		failInternal(w, r, "版本查询失败", err)
		return
	}
	transport.OK(w, v)
}

// accountErrOrFail 把参数错误映射成 400，其余按 500 处理。
func accountErrOrFail(w http.ResponseWriter, r *http.Request, msg string, err error) {
	if errors.Is(err, service.ErrWeakInput) {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	failInternal(w, r, msg, err)
}
