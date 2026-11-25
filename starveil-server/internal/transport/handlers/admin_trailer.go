package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminTrailer 是后台「新片预告」专属配置的处理器。
//
// 与其他资源分开：这一页配的是"预告板块怎么展示"（是否抠图、服务商、密钥）
// 以及每部片的透明主视觉，跟片库/首页装修的表单没有交集。
type AdminTrailer struct {
	svc *service.TrailerService
}

func NewAdminTrailer(svc *service.TrailerService) *AdminTrailer {
	return &AdminTrailer{svc: svc}
}

// Config 返回当前配置；密钥只回 has_secret。
func (h *AdminTrailer) Config(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.svc.Config(r.Context())
	if err != nil {
		failInternal(w, r, "读取预告配置失败", err)
		return
	}
	transport.OK(w, cfg)
}

type trailerConfigReq struct {
	Mode      string `json:"mode"`
	Provider  string `json:"provider"`
	AccessKey string `json:"access_key"`
	Secret    string `json:"secret"`
	Endpoint  string `json:"endpoint"`
}

// SaveConfig 保存配置。secret 为空表示不修改（后台不回显原值）。
func (h *AdminTrailer) SaveConfig(w http.ResponseWriter, r *http.Request) {
	var req trailerConfigReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求格式不正确")
		return
	}
	pairs := map[string]string{
		"trailer_matting_mode":       req.Mode,
		"trailer_matting_provider":   req.Provider,
		"trailer_matting_access_key": req.AccessKey,
		"trailer_matting_endpoint":   req.Endpoint,
	}
	if req.Secret != "" {
		pairs["trailer_matting_secret"] = req.Secret
	}
	if err := h.svc.SaveConfig(r.Context(), pairs); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	cfg, err := h.svc.Config(r.Context())
	if err != nil {
		failInternal(w, r, "保存后读取预告配置失败", err)
		return
	}
	transport.OK(w, cfg)
}

// Assets 列出预告分类下的片与它们的抠图。
func (h *AdminTrailer) Assets(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.Assets(r.Context())
	if err != nil {
		failInternal(w, r, "读取预告片失败", err)
		return
	}
	list := make([]map[string]any, 0, len(items))
	for _, it := range items {
		row := map[string]any{
			"vod_id":    it.ID,
			"vod_name":  it.Name,
			"vod_year":  it.Year,
			"poster":    it.Poster,
			"backdrop":  it.Backdrop,
			"type_name": it.Category,
			"cutout":    it.Cutout,
			// picked/sort 决定"上不上首页、排第几"；后台列表按 sort 排，
			// 未入选的排在已入选之后（由前端分组显示）。
			"picked": it.Picked,
			"sort":   it.Sort,
		}
		list = append(list, row)
	}
	transport.OK(w, map[string]any{"list": list})
}

type trailerCutoutReq struct {
	VodID  int    `json:"vod_id"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Clear  bool   `json:"clear"`
}

// SavePick 把一部片加入/移出首页展示清单。
type trailerPickReq struct {
	VodID  int  `json:"vod_id"`
	Picked bool `json:"picked"`
}

func (h *AdminTrailer) SavePick(w http.ResponseWriter, r *http.Request) {
	var req trailerPickReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求格式不正确")
		return
	}
	if err := h.svc.SetPicked(r.Context(), req.VodID, req.Picked); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	picked, err := h.svc.PickedIDs(r.Context())
	if err != nil {
		failInternal(w, r, "读取预告清单失败", err)
		return
	}
	transport.OK(w, map[string]any{"picked": toIntList(picked)})
}

// ReorderPicks 按传入顺序重排首页展示清单。
func (h *AdminTrailer) ReorderPicks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求格式不正确")
		return
	}
	if err := h.svc.ReorderPicked(r.Context(), req.IDs); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已调整", map[string]int{"count": len(req.IDs)})
}

// toIntList 保证 JSON 里空清单也是 []，不是 null（前端少一处判空）。
func toIntList(in []int) []int {
	if in == nil {
		return []int{}
	}
	return in
}

// SaveCutout 绑定/清除某部片的透明主视觉。
//
// 只接受本后台上传的 /uploads/ 路径：外链图随时会挂，而且透明通道无法保证，
// 前端拿到的可能是一张带白底的 JPG，羽化后就是一块白斑。
func (h *AdminTrailer) SaveCutout(w http.ResponseWriter, r *http.Request) {
	var req trailerCutoutReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求格式不正确")
		return
	}
	if req.VodID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少影片 id")
		return
	}
	if req.Clear {
		if err := h.svc.ClearCutout(r.Context(), req.VodID); err != nil {
			transport.FailMsg(w, apierr.ParamInvalid, err.Error())
			return
		}
		transport.OK(w, map[string]any{"vod_id": req.VodID, "cutout": ""})
		return
	}
	cutout := service.TrailerCutoutInput{
		VodID:  req.VodID,
		URL:    req.URL,
		Source: "manual",
		Width:  req.Width,
		Height: req.Height,
	}
	if err := h.svc.SaveCutout(r.Context(), cutout); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]any{"vod_id": req.VodID, "cutout": req.URL})
}
