package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminOps 是专题 / 直播 / 消息 / 版本的后台处理器。
type AdminOps struct {
	svc *service.AdminOpsService
}

// NewAdminOps 构造处理器。
func NewAdminOps(svc *service.AdminOpsService) *AdminOps { return &AdminOps{svc: svc} }

// ---- 专题 ----

// ListTopics 返回全部专题。
func (h *AdminOps) ListTopics(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Topics(r.Context())
	if err != nil {
		failInternal(w, r, "后台专题列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": out})
}

// topicIn 是专题保存入参：只含后台表单能写的字段。
//
// 不解码 mysql.TopicRow：仓库行一旦多了列，后台就自动变成可写，
// 越权字段是"悄悄多出来的"，review 时看不出来。
type topicIn struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Cover    string `json:"cover"`
	Blurb    string `json:"blurb"`
	Sort     int    `json:"sort"`
	Status   string `json:"status"`
	VodIDs   []int  `json:"vod_ids"`
}

// row 转成仓库行；字段一一对应，服务层拿到的仍是完整专题。
func (in topicIn) row() mysql.TopicRow {
	return mysql.TopicRow{
		ID: in.ID, Title: in.Title, Subtitle: in.Subtitle, Cover: in.Cover,
		Blurb: in.Blurb, Sort: in.Sort, Status: in.Status, VodIDs: in.VodIDs,
	}
}

// SaveTopic 新增或更新专题。
func (h *AdminOps) SaveTopic(w http.ResponseWriter, r *http.Request) {
	var in topicIn
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveTopic(r.Context(), in.row())
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteTopic 删除专题。
func (h *AdminOps) DeleteTopic(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteTopic(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 直播分组 ----

// ListLiveGroups 返回全部分组。
func (h *AdminOps) ListLiveGroups(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.LiveGroups(r.Context())
	if err != nil {
		failInternal(w, r, "后台直播分组失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": out})
}

// SaveLiveGroup 新增或更新分组。
func (h *AdminOps) SaveLiveGroup(w http.ResponseWriter, r *http.Request) {
	var in mysql.LiveGroupRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveLiveGroup(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteLiveGroup 删除分组。
func (h *AdminOps) DeleteLiveGroup(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteLiveGroup(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 直播源 ----

// ListLives 返回全部直播。
func (h *AdminOps) ListLives(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Lives(r.Context())
	if err != nil {
		failInternal(w, r, "后台直播列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": out})
}

// SaveLive 新增或更新直播。
func (h *AdminOps) SaveLive(w http.ResponseWriter, r *http.Request) {
	var in mysql.LiveRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveLive(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteLive 删除直播。
func (h *AdminOps) DeleteLive(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteLive(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 消息 ----

// ListMessages 返回全部消息。
func (h *AdminOps) ListMessages(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Messages(r.Context())
	if err != nil {
		failInternal(w, r, "后台消息列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": out})
}

// SaveMessage 新增或更新消息。
func (h *AdminOps) SaveMessage(w http.ResponseWriter, r *http.Request) {
	var in mysql.MessageRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveMessage(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteMessage 删除消息。
func (h *AdminOps) DeleteMessage(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteMessage(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 版本 ----

// ListVersions 返回全部版本。
func (h *AdminOps) ListVersions(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Versions(r.Context())
	if err != nil {
		failInternal(w, r, "后台版本列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": out})
}

// SaveVersion 新增或更新版本。
func (h *AdminOps) SaveVersion(w http.ResponseWriter, r *http.Request) {
	var in mysql.VersionRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveVersion(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteVersion 删除版本。
func (h *AdminOps) DeleteVersion(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteVersion(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// InspectVersion 发起 APK 下载地址自动解析与 SHA-256 校验任务。
func (h *AdminOps) InspectVersion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL string `json:"url"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	status, err := h.svc.StartVersionInspect(in.URL)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, status)
}

// InspectVersionStatus 查询 APK 自动校验任务进度与结果。
func (h *AdminOps) InspectVersionStatus(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少任务 id")
		return
	}
	status, ok := h.svc.VersionInspectStatus(id)
	if !ok {
		transport.FailMsg(w, apierr.ParamInvalid, "校验任务不存在或已过期，请重新触发")
		return
	}
	transport.OK(w, status)
}
