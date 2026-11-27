package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminBackdrop 是横版海报补图的后台处理器。
//
// 五个动作对应面板上的四块：看状态、存配置、开始/停止、增量拉日志。
// 补图本身跑在 service 的常驻 worker 里，这里只负责参数进出与错误翻译。
type AdminBackdrop struct {
	svc *service.BackdropService
}

// NewAdminBackdrop 构造处理器。
func NewAdminBackdrop(svc *service.BackdropService) *AdminBackdrop {
	return &AdminBackdrop{svc: svc}
}

// Status 返回运行标志、key 掩码、选中分类、请求间隔、进度与最近日志。
func (h *AdminBackdrop) Status(w http.ResponseWriter, _ *http.Request) {
	transport.OK(w, h.svc.Status())
}

// SaveConfig 保存 key / 分类 / 间隔。
//
// api_key 传空串表示不修改：面板只回显掩码，运营不重新输入就不该把已存的 key 清掉。
func (h *AdminBackdrop) SaveConfig(w http.ResponseWriter, r *http.Request) {
	var in service.BackdropConfigInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.Configure(r.Context(), in); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]bool{"ok": true})
}

// Run 开始补图；没配 key 时回 400，让面板直接提示去填 key。
func (h *AdminBackdrop) Run(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Start(r.Context()); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]bool{"running": true})
}

// Stop 停止补图。已经停了也回 running=false，前端不必区分。
func (h *AdminBackdrop) Stop(w http.ResponseWriter, r *http.Request) {
	h.svc.Stop(r.Context())
	transport.OK(w, map[string]bool{"running": false})
}

// Log 增量拉日志：?after=N 返回序号大于 N 的行。
func (h *AdminBackdrop) Log(w http.ResponseWriter, r *http.Request) {
	after := atoiDefault(r.URL.Query().Get("after"), 0)
	transport.OK(w, map[string]any{"lines": h.svc.LogAfter(after)})
}

// Reset 把「无匹配」或「失败」的片退回待补。
//
// 匹配规则改过之后必须能重置：否则之前被误判的那批片永远停在 state=2，
// 不管规则怎么调都不会再看它们一眼。
// body: {"state": 2} 或 {"state": 3}；缺省按无匹配(2)处理。
func (h *AdminBackdrop) Reset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		State int `json:"state"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.State == 0 {
		in.State = 2
	}
	n, err := h.svc.ResetState(r.Context(), in.State)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]any{"reset": n})
}

// Once 对指定影片立即补一次横图。
//
// 给「搜索 → 立即补」这条路用：运营在后台搜到某一部，不想等自动队列排队，
// 直接点一次就走完匹配与写库。body: {"vod_id": 408}
func (h *AdminBackdrop) Once(w http.ResponseWriter, r *http.Request) {
	var in struct {
		VodID int `json:"vod_id"`
		// TMDB 非空表示"人工点名"：填 themoviedb.org 的页面链接（或 tv:1399），
		// 直接按 id 取横图，不走片名/年份匹配。
		TMDB string `json:"tmdb"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.TMDB != "" {
		res, err := h.svc.MatchOneRef(r.Context(), in.VodID, in.TMDB)
		if err != nil {
			transport.FailMsg(w, apierr.ParamInvalid, err.Error())
			return
		}
		transport.OK(w, res)
		return
	}
	res, err := h.svc.MatchOne(r.Context(), in.VodID)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, res)
}
