package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

/*
 * 卡片位没配置时的自动切片。
 *
 * 之前「热度榜 / 猜你喜欢」为空时，客户端回退成"主列表从第 4/7 条开始切"——
 * 两排其实是同一份列表的两段，分类扎堆、和轮播/精选大量重复，用户看到的是
 * 三条几乎一样的横滑。这里改成服务端生成：
 *
 * - 按一级分类轮转，保证一排里电影/剧集/动漫/综艺都有；
 * - 避开已经上轮播/精选的片（以及热度榜已经用过的片），三排互不重复；
 * - 短剧与新片预告整体不参与（短剧量级 6 万多，参与就会淹没正片）；
 * - 每 2 分钟缓存一次，算法改动与库变动都能自然生效。
 *
 * 运营只要在后台不配 hot/guess，就自动走这套；配了就以配置为准。
 */
const (
	autoSpotlightTTL     = 2 * time.Minute
	autoSpotlightTimeout = 10 * time.Second
	autoSpotlightLimit   = 12
	autoSpotlightPerTop  = 3
)

type autoSlotKey struct {
	slot       home.Slot
	categoryID int
}

// HomeAutoReader 是「自动切片」需要的可选仓库能力。
//
// 用可选接口而不是直接加到 HomeReader：handler 测试里的假仓库只实现展示需要的方法，
// 给接口加方法会让所有 fake 连锁改动。
type HomeAutoReader interface {
	TopCategoryIDs(ctx context.Context) ([]int, error)
	PromotedVodIDs(ctx context.Context, slots []string) ([]int, error)
	AutoSpotlight(
		ctx context.Context, topID, limit int, mode string,
		excludeCats, excludeVods []int,
	) ([]vod.Item, error)
}

// autoSpotlight 取某个卡片位的自动切片结果（带 2 分钟缓存）。
func (s *HomeService) autoSpotlight(ctx context.Context, slot home.Slot, categoryID int) (home.Spotlight, error) {
	reader, ok := s.repo.(HomeAutoReader)
	if !ok {
		return home.Spotlight{}, fmt.Errorf("service: 仓库不支持自动切片")
	}
	key := autoSlotKey{slot: slot, categoryID: categoryID}
	return s.autoCache.get(ctx, key, func(c context.Context) (home.Spotlight, error) {
		return s.buildAutoSpotlight(c, reader, slot, categoryID)
	})
}

func (s *HomeService) buildAutoSpotlight( //nolint:cyclop,funlen // 基线遗留复杂度；拆分属业务重构，另排任务，本次不动业务逻辑
	ctx context.Context, reader HomeAutoReader, slot home.Slot, categoryID int,
) (home.Spotlight, error) {
	settings, err := s.repo.Settings(ctx)
	if err != nil {
		settings = map[string]string{}
	}
	// 短剧与预告不参与自动位：短剧有独立的 Tab，6 万多部的量级会把正片全挤掉
	blockedTops := make(map[int]bool, 8)
	for _, id := range splitIDs(settings["shortplay_type_id"]) {
		blockedTops[id] = true
	}
	for _, id := range splitIDs(settings["filter_type_id"]) {
		blockedTops[id] = true
	}
	excludeCats := splitIDs(settings["filter_type_id"])

	tops := []int{categoryID}
	if categoryID <= 0 {
		tops, err = reader.TopCategoryIDs(ctx)
		if err != nil {
			return home.Spotlight{}, fmt.Errorf("service: 自动切片取分类失败: %w", err)
		}
	}
	tops = filterInts(tops, func(id int) bool { return !blockedTops[id] })

	// 三排互不重复：轮播 + 编辑精选先占位，猜你喜欢再避开热度榜已经选中的片
	slots := []string{"featured"}
	if slot == home.SlotGuess {
		slots = append(slots, "hot")
	}
	excludeVods := make([]int, 0, 48)
	if ids, perr := reader.PromotedVodIDs(ctx, slots); perr == nil {
		excludeVods = append(excludeVods, ids...)
	}
	if slot == home.SlotGuess {
		// 递归取热度榜（另一个缓存键，不会死锁）；失败就只按运营位去重
		if hot, herr := s.autoSpotlight(ctx, home.SlotHot, categoryID); herr == nil {
			for _, it := range hot.Vods {
				excludeVods = append(excludeVods, it.ID)
			}
		}
	}

	perCat := autoSpotlightPerCat(len(tops))
	mode := mysql.AutoModeHot
	perTop := perCat
	if slot == home.SlotGuess {
		mode = mysql.AutoModeGuess
		// 猜你喜欢取一个宽窗口再按天轮换：只用头部几位的话每人每天看到的都一样
		perTop = maxInt(autoSpotlightPerTop*30, perCat*5)
	}
	day := time.Now().Unix() / 86400

	/*
	 * 五个一级分类并行取：单条查询已经走索引（~几十毫秒），串行仍会把
	 * 五次往返叠成几百毫秒，而首页这几排是首屏内容，值得并发。
	 * 各 goroutine 只写自己那一格，不需要锁。
	 */
	lists := make([][]vod.Item, len(tops))
	var wg sync.WaitGroup
	for i, top := range tops {
		wg.Add(1)
		go func(i, top int) {
			defer wg.Done()
			items, qerr := reader.AutoSpotlight(ctx, top, perTop, mode, excludeCats, excludeVods)
			if qerr != nil || len(items) == 0 {
				return
			}
			if slot == home.SlotGuess {
				items = rotateVods(items, day, top)
				if len(items) > perCat {
					items = items[:perCat]
				}
			}
			lists[i] = items
		}(i, top)
	}
	wg.Wait()

	vods := roundRobinVods(lists, autoSpotlightLimit)
	if len(vods) == 0 {
		return home.Spotlight{}, fmt.Errorf("service: 自动切片没有候选")
	}
	return home.Spotlight{
		Title:    slot.DefaultTitle(),
		Subtitle: autoSubtitle(slot),
		Vods:     vods,
	}, nil
}

func autoSubtitle(slot home.Slot) string {
	if slot == home.SlotHot {
		return "全站近期最热，按分类轮换"
	}
	return "按评分与热度挑的，每天换一批"
}

// roundRobinVods 按分类轮转合并：每轮从各分类各取一部，避免某一类霸屏。
func roundRobinVods(lists [][]vod.Item, limit int) []vod.Item {
	out := make([]vod.Item, 0, limit)
	for i := 0; len(out) < limit; i++ {
		progress := false
		for _, list := range lists {
			if i >= len(list) {
				continue
			}
			out = append(out, list[i])
			progress = true
			if len(out) >= limit {
				return out
			}
		}
		if !progress {
			break
		}
	}
	return out
}

func filterInts(in []int, keep func(int) bool) []int {
	out := make([]int, 0, len(in))
	for _, v := range in {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}

// autoSpotlightPerCat 按参与轮转的分类数分配每类配额：
// 首页多分类轮转时每类取 3 部，切到单个一级分类（电影/剧集/动漫/综艺）时直接拿满 12 部，
// 否则分类 Tab 下的热度榜与猜你喜欢只剩 3 张卡片。
func autoSpotlightPerCat(topCount int) int {
	if topCount <= 0 {
		return autoSpotlightPerTop
	}
	needed := (autoSpotlightLimit + topCount - 1) / topCount
	return maxInt(autoSpotlightPerTop, needed)
}

// rotateVods 把窗口按「天 + 分类」平移：同一天顺序稳定，隔天整体换一批。
func rotateVods(items []vod.Item, day int64, top int) []vod.Item {
	n := len(items)
	if n < 2 {
		return items
	}
	off := int((day + int64(top)) % int64(n))
	if off == 0 {
		return items
	}
	out := make([]vod.Item, 0, n)
	out = append(out, items[off:]...)
	out = append(out, items[:off]...)
	return out
}
