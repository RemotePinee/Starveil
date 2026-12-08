package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/domain/home"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

type androidVersionLookup interface {
	Version(ctx context.Context, platform string) (map[string]any, error)
}

// Home 是首页运营域的 HTTP 处理器。
type Home struct {
	svc *service.HomeService
	// trailer 只服务 Web 的「新片预告」：模式与透明主视觉都不属于首页通用配置。
	trailer *service.TrailerService
	// versions 为「站点信息」的 Android 下载地址提供默认回落（站点未单独配时取最新已发布版本）。
	versions androidVersionLookup
}

// NewHome 构造处理器。
func NewHome(svc *service.HomeService) *Home { return &Home{svc: svc} }

// WithTrailer 挂上预告模块服务（链式，不改变 NewHome 的现有调用点）。
func (h *Home) WithTrailer(t *service.TrailerService) *Home {
	h.trailer = t
	return h
}

// WithVersions 挂上版本服务，用于 Web 端手机下载二维码默认同步「版本下发」最新 Android 地址。
func (h *Home) WithVersions(v androidVersionLookup) *Home {
	h.versions = v
	return h
}

// Register 把首页相关接口挂到分发器上。
//
// 路径与客户端 ApiPaths 一一对应：`v1.main/<action>`。
func (h *Home) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.main", "startup", h.startup)
	// 站点公开信息：Web/分享页读标题、Logo、备案与 SEO；App 不调用。
	d.Handle(http.MethodGet, "v1.main", "site", h.site)
	d.Handle(http.MethodGet, "v1.main", "banner", h.banner)
	d.Handle(http.MethodGet, "v1.main", "category", h.category)
	d.Handle(http.MethodGet, "v1.main", "links", h.links)
	d.Handle(http.MethodGet, "v1.main", "featured", h.spotlight(home.SlotFeatured))
	d.Handle(http.MethodGet, "v1.main", "hot", h.spotlight(home.SlotHot))
	d.Handle(http.MethodGet, "v1.main", "guess", h.spotlight(home.SlotGuess))
	// 新片预告：只有 Web 用，客户端没有这个模块（HomeModule 映射层会丢弃 trailer）。
	// 标题/副标题来自 home_block 的 trailer 槽位，影片由 setting.filter_type_id
	// 指向的分类决定，通过 v1.vod 的显式 type 参数取——这个接口只出文案。
	d.Handle(http.MethodGet, "v1.main", "trailer", h.trailerBoard)
}

// trailerBoard 是「新片预告」的响应：文案来自 home_block，影片由前端按分类取，
// 这里额外带上展示模式与透明主视觉索引——前端据此决定走抠图版还是电影感底纹版。
func (h *Home) trailerBoard(w http.ResponseWriter, r *http.Request) {
	sp, err := h.svc.Spotlight(r.Context(), home.SlotTrailer, 0)
	if err != nil {
		applog.From(r.Context()).Error("预告位读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	out := toSpotlightDTO(sp)
	if h.trailer != nil {
		out.Mode = string(h.trailer.Mode(r.Context()))
		if cuts, cerr := h.trailer.Cutouts(r.Context()); cerr == nil {
			index := make(map[string]string, len(cuts))
			for id, url := range cuts {
				index[strconv.Itoa(id)] = url
			}
			out.Cutouts = index
		}
		// 上首页清单：直接下发清单里的影片本身，顺序即首页顺序。
		//
		// 不让前端拿"分类列表 ∩ picks"过滤：运营可以用「选片上传」把分类外的片
		// 拉进清单，那样它们会整体消失（表现为"勾了 4 部只显示 1 部"）。
		// 清单为空时不覆盖 Vods（omitempty 之外的字段保持 null），前端整块不渲染。
		if items, perr := h.trailer.PickedItems(r.Context()); perr == nil && len(items) > 0 {
			out.Picks = make([]int, 0, len(items))
			vods := make([]dto.VodItem, 0, len(items))
			for _, it := range items {
				out.Picks = append(out.Picks, it.ID)
				// 备注（"已完结"这类）来自正片库存状态：预告片本来就还没上映，
				// 打上"已完结"自相矛盾，这里直接清空，前端不用为预告位特判。
				it.Remarks = ""
				vods = append(vods, toItemDTO(it))
			}
			out.Vods = vods
		}
	}
	transport.OK(w, out)
}

func (h *Home) startup(w http.ResponseWriter, r *http.Request) {
	startup, err := h.svc.StartupPayload(r.Context())
	if err != nil {
		applog.From(r.Context()).Error("配置读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	// 客户端 StartupDto 是扁平对象；service 给的是 map[string]any，
	// 这里收成契约类型，避免 any 里的 int/string 混型流到线上。
	out := toStartupDTO(startup)
	// 渠道图标可能是后台上传的站内相对路径，补成绝对地址客户端才加载得出来
	absolutizePaymentIcons(r, out.Payments)
	// 广告位素材同理：后台图库存的是 /uploads/... 相对路径，不补绝对化客户端加载不出来
	absolutizeAdImages(r, out.Ads)
	// 激励视频片源不在 StartupPayload 的广告位表里：它有两个来源（后台上传 / 外链），
	// 判定口径必须与 v1.ad/session 共用一份（adRewardVideoFrom），所以从原始配置里按
	// 同一组键读。多一次 setting 读取换来"片源只有一处定义"；读失败只影响这一个字段，
	// 不拖垮整个启动配置（客户端会回落到自有广告素材）。
	if out.Ads != nil {
		if cfg, cerr := h.svc.Startup(r.Context()); cerr == nil {
			out.Ads.RewardVideoURL = adRewardVideoFrom(cfg.Settings[adVideoUploadKey], cfg.Settings[adVideoURLKey])
		}
	}
	transport.OK(w, out)
}

// site 下发站点公开信息。
//
// 字段来自后台「站点信息（Web）」分组；没有单独建表，直接读 setting。
// 读失败不降级成空对象：Web 的标题/SEO 全靠它，静默空串会让搜索引擎抓到空标题。
func (h *Home) site(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.svc.Startup(r.Context())
	if err != nil {
		applog.From(r.Context()).Error("站点信息读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	out := toSiteDTO(cfg.Settings)
	// 站点设置留空时，默认回落到「版本下发」最新已发布 Android / iOS 版本的下载地址，
	// 避免运营每次发版都要在两个页面同时改同一条链接。
	if out.AppDownloadAndroidURL == "" && h.versions != nil {
		if v, verr := h.versions.Version(r.Context(), "android"); verr == nil {
			out.AppDownloadAndroidURL = strings.TrimSpace(anyString(v["url"]))
		}
	}
	if out.AppDownloadIosURL == "" && h.versions != nil {
		if v, verr := h.versions.Version(r.Context(), "ios"); verr == nil {
			raw := strings.TrimSpace(anyString(v["url"]))
			if raw == "" {
				raw = strings.TrimSpace(anyString(v["source_url"]))
			}
			out.AppDownloadIosURL = raw
		}
	}
	transport.OK(w, out)
}

// toSiteDTO 是纯映射，单测直接喂 map，不用起 HTTP。
func toSiteDTO(settings map[string]string) dto.SiteResp {
	return dto.SiteResp{
		Name:                  settings["site_name"],
		URL:                   settings["site_url"],
		Logo:                  settings["site_logo"],
		ICP:                   settings["site_icp"],
		Keywords:              settings["site_keywords"],
		Description:           settings["site_description"],
		AppDownloadAndroidURL: strings.TrimSpace(settings["app_download_android_url"]),
		AppDownloadIosURL:     strings.TrimSpace(settings["app_download_ios_url"]),
	}
}

func (h *Home) banner(w http.ResponseWriter, r *http.Request) {
	categoryID := atoi(r.URL.Query().Get("type_id"))
	banners, err := h.svc.Banners(r.Context(), categoryID)
	if err != nil {
		applog.From(r.Context()).Error("轮播读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, dto.BannerListResp{List: toBannerDTOs(banners)})
}

func (h *Home) category(w http.ResponseWriter, r *http.Request) {
	categoryID := atoi(r.URL.Query().Get("type_id"))
	blocks, err := h.svc.Blocks(r.Context(), categoryID)
	if err != nil {
		applog.From(r.Context()).Error("专区读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, dto.BlockListResp{List: toBlockDTOs(blocks)})
}

func (h *Home) links(w http.ResponseWriter, r *http.Request) {
	links, err := h.svc.Links(r.Context(), atoi(r.URL.Query().Get("type_id")))
	if err != nil {
		applog.From(r.Context()).Error("快捷入口读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, dto.LinkListResp{List: toLinkDTOs(links)})
}

// spotlight 生成某个固定卡片位的 handler。
func (h *Home) spotlight(slot home.Slot) transport.Handler {
	return func(w http.ResponseWriter, r *http.Request) {
		sp, err := h.svc.Spotlight(r.Context(), slot, atoi(r.URL.Query().Get("type_id")))
		if err != nil {
			applog.From(r.Context()).Error("卡片位读取失败", "err", err.Error(), "slot", string(slot))
			transport.Fail(w, apierr.Internal)
			return
		}
		// 自动切片失败时服务层会降级成空列表（页面不白屏），但这里必须留痕：
		// 否则接口只是少了一排，日志里什么都看不到。
		if len(sp.Vods) == 0 && (slot == home.SlotHot || slot == home.SlotGuess) {
			applog.From(r.Context()).Warn("卡片位为空（自动切片没出结果）", "slot", string(slot))
		}
		transport.OK(w, toSpotlightDTO(sp))
	}
}
