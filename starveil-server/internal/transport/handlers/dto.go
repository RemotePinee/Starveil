package handlers

import (
	"fmt"
	"strconv"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 客户端的字段名就是契约：全部 snake_case，逐字段对齐
// core/network/.../dto/VodDto.kt。不改成 camelCase，也不省略字段
// （客户端虽有默认值，但缺字段会掩盖后端 bug）。

// toItemDTO 把领域影片转成客户端 VodItem。
func toItemDTO(it vod.Item) dto.VodItem {
	return dto.VodItem{
		ID:             it.ID,
		Name:           it.Name,
		Poster:         it.Poster,
		VodPicSlide:    it.Backdrop,
		Remarks:        it.Remarks,
		Year:           it.Year,
		Area:           it.Area,
		Score:          it.Score,
		Blurb:          it.Blurb,
		TypeID:         it.CategoryID,
		TypeName:       it.Category,
		TypeParentName: it.ParentName,
		PlayList:       []dto.PlaySource{},
	}
}

// toItemsDTO 供列表、榜单、首页专区共用。
func toItemsDTO(items []vod.Item) []dto.VodItem {
	out := make([]dto.VodItem, 0, len(items))
	for _, it := range items {
		out = append(out, toItemDTO(it))
	}
	return out
}

// toDetailDTO 在列表条目上补三层播放列表。
//
// 每一集的 url / locked 都已经由付费墙判定改写（见 Vod.applyPlayGate）：
// 这里只做映射，不判断能不能播——判定要账号与后台配置，dto 层拿不到也不该拿。
func toDetailDTO(d vod.Detail, pi home.PlayerInfo) dto.VodItem {
	out := toItemDTO(d.Item)
	out.VodPicBanner = d.BannerPic
	sources := make([]dto.PlaySource, 0, len(d.Sources))
	for _, s := range d.Sources {
		urls := make([]dto.PlayURL, 0, len(s.Episodes))
		// 线路级 play_locked：任意一集锁着就出 "1"，播放页据此直接进解锁面板，
		// 不必先遍历 urls 找空地址
		playLocked := "0"
		for _, e := range s.Episodes {
			if e.Locked {
				playLocked = "1"
			}
			urls = append(urls, dto.PlayURL{NID: e.Number, Name: e.Title, URL: e.URL, Locked: e.Locked})
		}
		sources = append(sources, dto.PlaySource{
			SID:  s.Index,
			From: s.From,
			// 显示名与解析方式来自 vodplayer 表，缺配置时 Show 为空、客户端回落显示 From
			Show:         s.Show,
			HasPlayer:    s.HasPlayer,
			NeedParse:    s.NeedParse,
			ParseURL:     s.ParseURL,
			ParseJSONURL: s.ParseJSONURL,
			Tip:          s.Tip,
			URLCount:     len(urls),
			EpisodeCount: s.EpisodeCount,
			BrokenCount:  s.BrokenCount,
			URLs:         urls,
			PlayerInfo: dto.PlayerInfo{
				Parse2:       pi.Parse2,
				Features:     pi.Features,
				IsSetHead:    pi.IsSetHead,
				Headers:      pi.Headers,
				Hongguo:      pi.Hongguo,
				HongguoMatch: pi.HongguoMatch,
				PlayLocked:   playLocked,
			},
		})
	}
	out.PlayList = sources
	if len(d.Related) > 0 {
		out.VodRelated = toItemsDTO(d.Related)
	}
	return out
}

// anyString 把 settings / service 里的 any 转成字符串。
//
// 后台配置是字符串表，但 service 组装时混进了 int（例如 bottom_tab_icons），
// 客户端这些键声明的是 JsonPrimitive，出 "1" 比出 1 更贴近旧后台的存法。
func anyString(v any) string {
	switch s := v.(type) {
	case nil:
		return ""
	case string:
		return s
	case bool:
		if s {
			return "1"
		}
		return "0"
	case int:
		return strconv.Itoa(s)
	case float64:
		return strconv.FormatFloat(s, 'f', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

// anyInt 把 any 转成 int；解析不了出 0（配置缺失按默认值处理，不报错）。
func anyInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		if i, err := strconv.Atoi(n); err == nil {
			return i
		}
	case bool:
		if n {
			return 1
		}
	}
	return 0
}

// parseTypeIDs 把客户端下发的 "25,26" 拆成 id；非法片段直接丢弃。
func parseTypeIDs(raw string) []int {
	if raw == "" {
		return nil
	}
	out := make([]int, 0, 4)
	start := 0
	for i := 0; i <= len(raw); i++ {
		if i != len(raw) && raw[i] != ',' {
			continue
		}
		part := raw[start:i]
		start = i + 1
		if part == "" {
			continue
		}
		if id, err := strconv.Atoi(part); err == nil && id > 0 {
			out = append(out, id)
		}
	}
	return out
}

// orderOf 把客户端的排序串映射成白名单枚举。
//
// 客户端的 `by` 只有这几类取值；其它一律按"最近更新"，不把原始串带进 SQL。
func orderOf(by string) vod.Order {
	switch by {
	case "hits", "vod_hits", "vod_hits desc":
		return vod.OrderHits
	case "score", "vod_score":
		return vod.OrderScore
	default:
		return vod.OrderNewest
	}
}
