package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/domain/home"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// Home 是首页运营域的 HTTP 处理器。
type Home struct {
	svc *service.HomeService
}

// NewHome 构造处理器。
func NewHome(svc *service.HomeService) *Home { return &Home{svc: svc} }

// Register 把首页相关接口挂到分发器上。
//
// 路径与客户端 ApiPaths 一一对应：`v1.main/<action>`。
func (h *Home) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.main", "startup", h.startup)
	d.Handle(http.MethodGet, "v1.main", "banner", h.banner)
	d.Handle(http.MethodGet, "v1.main", "category", h.category)
	d.Handle(http.MethodGet, "v1.main", "links", h.links)
	d.Handle(http.MethodGet, "v1.main", "featured", h.spotlight(home.SlotFeatured))
	d.Handle(http.MethodGet, "v1.main", "hot", h.spotlight(home.SlotHot))
	d.Handle(http.MethodGet, "v1.main", "guess", h.spotlight(home.SlotGuess))
}

func (h *Home) startup(w http.ResponseWriter, r *http.Request) {
	startup, err := h.svc.Startup(r.Context())
	if err != nil {
		applog.From(r.Context()).Error("配置读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	// 客户端 StartupDto 是扁平对象，直接把键值映射作为 data 下发。
	transport.OK(w, startup.Settings)
}

func (h *Home) banner(w http.ResponseWriter, r *http.Request) {
	categoryID := atoi(r.URL.Query().Get("type_id"))
	banners, err := h.svc.Banners(r.Context(), categoryID)
	if err != nil {
		applog.From(r.Context()).Error("轮播读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, bannerListDTO{List: toBannerDTOs(banners)})
}

func (h *Home) category(w http.ResponseWriter, r *http.Request) {
	categoryID := atoi(r.URL.Query().Get("type_id"))
	blocks, err := h.svc.Blocks(r.Context(), categoryID)
	if err != nil {
		applog.From(r.Context()).Error("专区读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, blockListDTO{List: toBlockDTOs(blocks)})
}

func (h *Home) links(w http.ResponseWriter, r *http.Request) {
	links, err := h.svc.Links(r.Context())
	if err != nil {
		applog.From(r.Context()).Error("快捷入口读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, linkListDTO{List: toLinkDTOs(links)})
}

// spotlight 生成某个固定卡片位的 handler。
func (h *Home) spotlight(slot home.Slot) transport.Handler {
	return func(w http.ResponseWriter, r *http.Request) {
		sp, err := h.svc.Spotlight(r.Context(), slot)
		if err != nil {
			applog.From(r.Context()).Error("卡片位读取失败", "err", err.Error(), "slot", string(slot))
			transport.Fail(w, apierr.Internal)
			return
		}
		transport.OK(w, toSpotlightDTO(sp))
	}
}
