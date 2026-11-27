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

// ListCategories 返回分类列表；with_count=0 时跳过 31 万行影片计数，供下拉选择器秒开。
func (h *AdminCatalog) ListCategories(w http.ResponseWriter, r *http.Request) {
	var (
		list []mysql.CategoryRow
		err  error
	)
	if r.URL.Query().Get("with_count") == "0" {
		list, err = h.svc.CategoriesLite(r.Context())
	} else {
		list, err = h.svc.Categories(r.Context())
	}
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
//
// force=1 走硬删除：连分类下的影片和所有引用一起清掉。前端在分类里有片时
// 会先提示「会连数据一起删」，用户确认后才带这个参数。
func (h *AdminCatalog) DeleteCategory(w http.ResponseWriter, r *http.Request, id int) {
	force := r.URL.Query().Get("force") == "1"
	if err := h.svc.DeleteCategory(r.Context(), id, force); err != nil {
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

// SaveGroupDefaults 设置两个全局归入组：注册归入 / 设备登录归入。
//
// 后台用两个下拉框提交，因此单独一条接口；复用 SaveGroup 会让"编辑 A 组"
// 顺手带上两个全局角色，语义更绕。
func (h *AdminCatalog) SaveGroupDefaults(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RegisterID int `json:"register_id"`
		GuestID    int `json:"guest_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.SetGroupDefaults(r.Context(), in.RegisterID, in.GuestID); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已保存", nil)
}

// DeleteGroup 删除会员组。
func (h *AdminCatalog) DeleteGroup(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteGroup(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 播放器 ----

// ListPlayers 分页查播放器，wd 同时匹配编码与显示名。
func (h *AdminCatalog) ListPlayers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.Players(r.Context(), q.Get("wd"), atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "播放器列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// SavePlayer 新增或更新播放器配置。
func (h *AdminCatalog) SavePlayer(w http.ResponseWriter, r *http.Request) {
	var in mysql.PlayerAdminRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SavePlayer(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeletePlayer 删除播放器配置。
func (h *AdminCatalog) DeletePlayer(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeletePlayer(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 会员套餐 ----

// ListPlans 返回全部会员套餐。
func (h *AdminCatalog) ListPlans(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Plans(r.Context())
	if err != nil {
		failInternal(w, r, "会员套餐列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SavePlan 新增或更新会员套餐。
func (h *AdminCatalog) SavePlan(w http.ResponseWriter, r *http.Request) {
	var in mysql.PlanAdminRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SavePlan(r.Context(), in)
	if err != nil {
		// 校验文案要原样给运营看，不能走 failInternal（那会藏成 500）
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeletePlan 删除会员套餐。
func (h *AdminCatalog) DeletePlan(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeletePlan(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ---- 弹幕 ----

// ListDanmaku 返回弹幕审核列表（page/limit 分页，响应带 total）。
func (h *AdminCatalog) ListDanmaku(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.Danmaku(r.Context(), atoi(q.Get("vod_id")),
		atoiDefault(q.Get("status"), -1), atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "弹幕列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// SetDanmakuStatus 审核弹幕：{id,status} 单条，或 {ids:[...],status} 批量。
//
// 两种入参都收：单条是后台单行下拉框的调用形状，批量是列表多选；
// 返回统一 {applied:N}（实际改动行数），前端只认这一个数。
func (h *AdminCatalog) SetDanmakuStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int64   `json:"id"`
		IDs    []int64 `json:"ids"`
		Status int     `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	applied, err := h.reviewDanmaku(r, in.ID, in.IDs, in.Status)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"applied": applied})
}

func (h *AdminCatalog) reviewDanmaku(r *http.Request, id int64, ids []int64, status int) (int, error) {
	if len(ids) > 0 {
		return h.svc.SetDanmakuStatusBatch(r.Context(), ids, status)
	}
	return h.svc.SetDanmakuStatus(r.Context(), id, status)
}

// DeleteDanmaku 删除弹幕。
func (h *AdminCatalog) DeleteDanmaku(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteDanmaku(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// DeleteDanmakuBatch 批量删除弹幕：{ids:[...]}，返回 {applied:N}。
//
// 与批量审核同一形状，但**不提供撤销**：后台必须先二次确认，
// 文案要说清"删除后不可恢复"。
func (h *AdminCatalog) DeleteDanmakuBatch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	applied, err := h.svc.DeleteDanmakuBatch(r.Context(), in.IDs)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"applied": applied})
}

// ---- 评论 ----

// ListComments 返回评论审核列表（page/limit 分页，响应带 total）。
//
// 后台前端此前只能看到「最近 N 条」，正是因为这里既不读 page 也不回 total。
func (h *AdminCatalog) ListComments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.Comments(r.Context(), q.Get("status"),
		atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "评论列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// SetCommentStatus 审核评论：{id,status} 单条，或 {ids:[...],status} 批量。
func (h *AdminCatalog) SetCommentStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int64   `json:"id"`
		IDs    []int64 `json:"ids"`
		Status string  `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	applied, err := h.reviewComment(r, in.ID, in.IDs, in.Status)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"applied": applied})
}

func (h *AdminCatalog) reviewComment(r *http.Request, id int64, ids []int64, status string) (int, error) {
	if len(ids) > 0 {
		return h.svc.SetCommentStatusBatch(r.Context(), ids, status)
	}
	return h.svc.SetCommentStatus(r.Context(), id, status)
}

// DeleteComment 删除评论。
func (h *AdminCatalog) DeleteComment(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteComment(r.Context(), int64(id)); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ListGbook 留言审核列表（page/limit 分页，响应带 total）。
func (h *AdminCatalog) ListGbook(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.Gbook(r.Context(), q.Get("status"),
		atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "留言列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// SetGbookStatus 审核留言：{id,status} 单条，或 {ids:[...],status} 批量。
func (h *AdminCatalog) SetGbookStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int64   `json:"id"`
		IDs    []int64 `json:"ids"`
		Status string  `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	applied, err := h.reviewGbook(r, in.ID, in.IDs, in.Status)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"applied": applied})
}

func (h *AdminCatalog) reviewGbook(r *http.Request, id int64, ids []int64, status string) (int, error) {
	if len(ids) > 0 {
		return h.svc.SetGbookStatusBatch(r.Context(), ids, status)
	}
	return h.svc.SetGbookStatus(r.Context(), id, status)
}

// DeleteGbook 删除留言。
func (h *AdminCatalog) DeleteGbook(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteGbook(r.Context(), int64(id)); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}
