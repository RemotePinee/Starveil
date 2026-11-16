package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// Vod 是内容域 HTTP 处理器。
type Vod struct {
	svc *service.VodService
}

// NewVod 构造处理器。
func NewVod(svc *service.VodService) *Vod { return &Vod{svc: svc} }

// Register 把内容域接口挂到分发器上。
//
// 路径与客户端 ApiPaths 一一对应：`v1.vod`（无 action 段）就是列表/搜索。
func (h *Vod) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.vod", "", h.list)
	d.Handle(http.MethodGet, "v1.vod", "detail", h.detail)
	d.Handle(http.MethodGet, "v1.vod", "types", h.types)
}

func (h *Vod) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := vod.Filter{
		CategoryID: atoi(q.Get("type")),
		TypeIDs:    parseTypeIDs(q.Get("type_ids")),
		Keyword:    q.Get("wd"),
		Area:       q.Get("area"),
		Year:       q.Get("year"),
		Lang:       q.Get("lang"),
		Class:      q.Get("class"),
		Order:      orderOf(q.Get("by")),
		Page:       atoi(q.Get("page")),
		Limit:      atoi(q.Get("limit")),
	}

	page, err := h.svc.List(r.Context(), f)
	if err != nil {
		applog.From(r.Context()).Error("vod 列表失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, dto.NewPage(page.Total, page.Page, page.Limit, toItemsDTO(page.Items)))
}

func (h *Vod) detail(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := atoi(q.Get("vod_id"))
	relLimit := atoi(q.Get("rel_limit"))

	detail, err := h.svc.Detail(r.Context(), id, relLimit)
	if errors.Is(err, mysql.ErrNotFound) {
		transport.Fail(w, apierr.NotFound)
		return
	}
	if err != nil {
		applog.From(r.Context()).Error("vod 详情失败", "err", err.Error(), "vod_id", id)
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, toDetailDTO(detail))
}

func (h *Vod) types(w http.ResponseWriter, r *http.Request) {
	cats, err := h.svc.Categories(r.Context())
	if err != nil {
		applog.From(r.Context()).Error("分类读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	out := make([]dto.VodType, 0, len(cats))
	for _, c := range cats {
		// type_pid 客户端用来拼父分类名；extend 没有配置表，出 null（客户端降级成空列表）
		out = append(out, dto.VodType{TypeID: c.ID, TypeName: c.Name, TypePID: c.ParentID})
	}
	transport.OK(w, dto.VodTypeListResp{List: out})
}

// atoi 解析失败一律当 0（客户端历史行为：缺参即默认值，不报错）。
func atoi(raw string) int {
	if raw == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return v
}
