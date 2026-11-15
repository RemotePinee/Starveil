package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminCatalog 是分类/会员组/弹幕/评论的后台处理器。
type AdminCatalog struct {
	svc *service.AdminCatalogService
}

// NewAdminCatalog 构造处理器。
func NewAdminCatalog(svc *service.AdminCatalogService) *AdminCatalog {
	return &AdminCatalog{svc: svc}
}

// ---- 分类 ----

// ListCategories 返回分类列表。
func (h *AdminCatalog) ListCategories(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Categories(r.Context())
	if err != nil {
		failInternal(w, r, "分类列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SaveCategory 新增或更新分类。
func (h *AdminCatalog) SaveCategory(w http.ResponseWriter, r *http.Request) {
	var in mysql.CategoryRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveCategory(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteCategory 删除分类。
func (h *AdminCatalog) DeleteCategory(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteCategory(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 会员组 ----

// ListGroups 返回会员组。
func (h *AdminCatalog) ListGroups(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Groups(r.Context())
	if err != nil {
		failInternal(w, r, "会员组列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SaveGroup 新增或更新会员组。
func (h *AdminCatalog) SaveGroup(w http.ResponseWriter, r *http.Request) {
	var in mysql.GroupAdminRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveGroup(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteGroup 删除会员组。
func (h *AdminCatalog) DeleteGroup(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteGroup(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 弹幕 ----

// ListDanmaku 返回弹幕审核列表。
func (h *AdminCatalog) ListDanmaku(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.Danmaku(r.Context(), atoi(q.Get("vod_id")), atoiDefault(q.Get("status"), -1))
	if err != nil {
		failInternal(w, r, "弹幕列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SetDanmakuStatus 审核弹幕：{id, status}。
func (h *AdminCatalog) SetDanmakuStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int `json:"id"`
		Status int `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.SetDanmakuStatus(r.Context(), in.ID, in.Status); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// DeleteDanmaku 删除弹幕。
func (h *AdminCatalog) DeleteDanmaku(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteDanmaku(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 评论 ----

// ListComments 返回评论审核列表。
func (h *AdminCatalog) ListComments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.Comments(r.Context(), q.Get("status"), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "评论列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SetCommentStatus 审核评论：{id, status}。
func (h *AdminCatalog) SetCommentStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.SetCommentStatus(r.Context(), in.ID, in.Status); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// DeleteComment 删除评论。
func (h *AdminCatalog) DeleteComment(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteComment(r.Context(), int64(id)); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ListGbook 留言审核列表。
func (h *AdminCatalog) ListGbook(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.Gbook(r.Context(), q.Get("status"), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "留言列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SetGbookStatus 审核留言：{id, status}。
func (h *AdminCatalog) SetGbookStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.SetGbookStatus(r.Context(), in.ID, in.Status); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// DeleteGbook 删除留言。
func (h *AdminCatalog) DeleteGbook(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteGbook(r.Context(), int64(id)); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}
