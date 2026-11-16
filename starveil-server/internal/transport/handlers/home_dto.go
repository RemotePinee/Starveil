package handlers

import (
	"github.com/RemotePinee/starveil-server/internal/domain/home"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 首页 DTO 映射。字段名来自客户端 HomeContentDto.kt / StartupDto.kt，
// 一律 snake_case，逐字段显式声明，不依赖命名策略。

func toBannerDTOs(in []home.Banner) []dto.BannerResp {
	out := make([]dto.BannerResp, 0, len(in))
	for _, b := range in {
		out = append(out, dto.BannerResp{
			ID: b.ID, Title: b.Title, Subtitle: b.Subtitle, Pic: b.Pic,
			VodID: b.VodID, URL: b.URL, Style: b.Style,
		})
	}
	return out
}

func toBlockDTOs(in []home.Block) []dto.BlockResp {
	out := make([]dto.BlockResp, 0, len(in))
	for _, b := range in {
		out = append(out, dto.BlockResp{
			ID: b.ID, Title: b.Title, Subtitle: b.Subtitle, Layout: b.Layout,
			Vods: toItemsDTO(b.Vods),
		})
	}
	return out
}

func toLinkDTOs(in []home.Link) []dto.LinkResp {
	out := make([]dto.LinkResp, 0, len(in))
	for _, l := range in {
		out = append(out, dto.LinkResp{
			Title: l.Title, Subtitle: l.Subtitle, Bg: l.Bg,
			TargetType: l.TargetType, TargetID: l.TargetID, URL: l.URL,
		})
	}
	return out
}

func toSpotlightDTO(s home.Spotlight) dto.SpotlightResp {
	return dto.SpotlightResp{Title: s.Title, Subtitle: s.Subtitle, Vods: toItemsDTO(s.Vods)}
}
