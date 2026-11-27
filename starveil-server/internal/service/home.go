package service

import (
	"context"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
)

// 首页专区默认最多下发的影片数：客户端列表按单行/双列渲染，20 已足够。
const defaultPerBlock = 20

// HomeReader 是首页内容的读取抽象，便于 handler 测试注入假实现。
type HomeReader interface {
	Banners(ctx context.Context, categoryID int) ([]home.Banner, error)
	Blocks(ctx context.Context, slot home.Slot, categoryID, perBlock int) ([]home.Block, error)
	Links(ctx context.Context, categoryID int) ([]home.Link, error)
	Settings(ctx context.Context) (map[string]string, error)
	PayChannels(ctx context.Context) ([]map[string]string, error)
	// HomeCategories 返回全部分类（含父子），启动配置据此拼短剧的三份分类数据。
	HomeCategories(ctx context.Context) ([]home.CategoryNode, error)
}

// HomeService 是首页运营域服务。
type HomeService struct {
	repo HomeReader
	// autoCache 缓存「后台没配卡片位」时的自动切片，2 分钟一轮。
	autoCache *ttlCache[autoSlotKey, home.Spotlight]
}

// NewHomeService 构造服务。
func NewHomeService(repo HomeReader) *HomeService {
	return &HomeService{
		repo: repo,
		autoCache: newTTLCache[autoSlotKey, home.Spotlight](
			autoSpotlightTTL, autoSpotlightTimeout, time.Now,
		),
	}
}

// Banners 返回轮播。
func (s *HomeService) Banners(ctx context.Context, categoryID int) ([]home.Banner, error) {
	out, err := s.repo.Banners(ctx, maxInt(categoryID, 0))
	if err != nil {
		return nil, fmt.Errorf("service: 轮播失败: %w", err)
	}
	return out, nil
}

// Blocks 返回首页专区列表。
func (s *HomeService) Blocks(ctx context.Context, categoryID int) ([]home.Block, error) {
	out, err := s.repo.Blocks(ctx, home.SlotHome, maxInt(categoryID, 0), defaultPerBlock)
	if err != nil {
		return nil, fmt.Errorf("service: 专区失败: %w", err)
	}
	return out, nil
}

// Spotlight 返回固定卡片位。
//
// 同一 slot 每个分类最多渲染一组：分类 Tab 优先用该分类自己的组，没有才回落到全局组。
// 组不存在或组内没有已上架影片时返回空列表 + 默认标题，客户端按"没有这个卡片位"降级。
// categoryID 与轮播/专区同口径：0 只取首页全局组，>0 额外带上该分类。
func (s *HomeService) Spotlight(ctx context.Context, slot home.Slot, categoryID int) (home.Spotlight, error) {
	if !slot.Valid() || slot == home.SlotHome {
		return home.Spotlight{}, fmt.Errorf("service: 非法卡片位 %q", slot)
	}
	blocks, err := s.repo.Blocks(ctx, slot, maxInt(categoryID, 0), defaultPerBlock)
	if err != nil {
		return home.Spotlight{}, fmt.Errorf("service: 卡片位失败: %w", err)
	}
	if len(blocks) == 0 {
		// 后台没配 hot/guess 时走自动切片（服务端算法），客户端不再自己从主列表硬切
		if slot == home.SlotHot || slot == home.SlotGuess {
			if auto, aerr := s.autoSpotlight(ctx, slot, maxInt(categoryID, 0)); aerr == nil && len(auto.Vods) > 0 {
				return auto, nil
			}
		}
		return home.Spotlight{Title: slot.DefaultTitle()}, nil
	}
	// 分类 Tab 优先用该分类自己的组；没有再回落到首页/全局组。
	// 只按 sort 取第一条会让全局组（通常 id 更小）永远压住分类组。
	first := blocks[0]
	if categoryID > 0 {
		for _, b := range blocks {
			if b.CategoryID == categoryID {
				first = b
				break
			}
		}
	}
	title := first.Title
	if title == "" {
		title = slot.DefaultTitle()
	}
	return home.Spotlight{Title: title, Subtitle: first.Subtitle, Vods: first.Vods}, nil
}

// PlayerInfo 返回播放器全局配置（setting.player_info）。
//
// 读不到就按"没配置"下发，不让详情页因为一个展示型配置报错；
// 但要把错误带出去给 handler 记日志——红果这类开关失效时，日志是唯一线索。
func (s *HomeService) PlayerInfo(ctx context.Context) (home.PlayerInfo, error) {
	settings, err := s.repo.Settings(ctx)
	if err != nil {
		return home.PlayerInfo{Hongguo: "0"}, fmt.Errorf("service: 播放器配置失败: %w", err)
	}
	return home.ParsePlayerInfo(settings["player_info"]), nil
}

// Links 返回快捷入口。
func (s *HomeService) Links(ctx context.Context, categoryID int) ([]home.Link, error) {
	out, err := s.repo.Links(ctx, maxInt(categoryID, 0))
	if err != nil {
		return nil, fmt.Errorf("service: 快捷入口失败: %w", err)
	}
	return out, nil
}

// Startup 返回站点配置。
//
// 客户端对未知键宽容（ignoreUnknownKeys=true），所以这里原样下发全部键，
// 不做白名单过滤——运营新增配置项不需要后端发版。
func (s *HomeService) Startup(ctx context.Context) (home.Startup, error) {
	settings, err := s.repo.Settings(ctx)
	if err != nil {
		return home.Startup{}, fmt.Errorf("service: 配置失败: %w", err)
	}
	return home.Startup{Settings: settings}, nil
}

// FilterTypeIDs 返回「过滤分类」id 列表（setting.filter_type_id，逗号分隔），
// 空切片表示不过滤。
//
// 这些分类的片子从片库视图里整体消失：列表、搜索、筛选分类树都拿不到，
// 只有显式按分类取（首页某个模块带 type/type_ids）才看得见。
//
// 名字刻意不叫 trailer：预告只是当前唯一的使用者。以后要藏「测试片」「内部片」
// 也是同一个开关，不该为每种用途各加一个键。写多个用逗号分隔，与
// shortplay_type_id 的存法一致。
//
// 读不到或整串都是垃圾值一律当空——配置写错不该让整个片库退化成「什么都看不到」。
func (s *HomeService) FilterTypeIDs(ctx context.Context) ([]int, error) {
	settings, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 过滤分类读取失败: %w", err)
	}
	return splitIDs(settings["filter_type_id"]), nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
