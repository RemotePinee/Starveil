package handlers

import "github.com/RemotePinee/starveil-server/internal/domain/home"

// 首页相关 DTO。
//
// 字段名来自客户端 core/network/dto/HomeContentDto.kt 与 StartupDto.kt，
// 一律 snake_case，逐字段显式声明，不依赖命名策略。

// bannerDTO 对应 HomeBannerDto。
type bannerDTO struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Pic      string `json:"pic"`
	VodID    int    `json:"vod_id"`
	URL      string `json:"url"`
	Style    string `json:"style"`
}

// bannerListDTO 对应 HomeBannerListDto。
type bannerListDTO struct {
	List []bannerDTO `json:"list"`
}

// blockDTO 对应 HomeBlockDto。
type blockDTO struct {
	ID       int          `json:"id"`
	Title    string       `json:"title"`
	Subtitle string       `json:"subtitle"`
	Layout   string       `json:"layout"`
	Vods     []vodItemDTO `json:"vods"`
}

// blockListDTO 对应 HomeBlockListDto。
type blockListDTO struct {
	List []blockDTO `json:"list"`
}

// linkDTO 对应 HomeLinkDto。
type linkDTO struct {
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Bg         string `json:"bg"`
	TargetType string `json:"target_type"`
	TargetID   int    `json:"target_id"`
	URL        string `json:"url"`
}

// linkListDTO 对应 HomeLinkListDto。
type linkListDTO struct {
	List []linkDTO `json:"list"`
}

// spotlightDTO 对应 HomeSpotlightDto。
type spotlightDTO struct {
	Title    string       `json:"title"`
	Subtitle string       `json:"subtitle"`
	Vods     []vodItemDTO `json:"vods"`
}

func toBannerDTOs(in []home.Banner) []bannerDTO {
	out := make([]bannerDTO, 0, len(in))
	for _, b := range in {
		out = append(out, bannerDTO{
			ID: b.ID, Title: b.Title, Subtitle: b.Subtitle, Pic: b.Pic,
			VodID: b.VodID, URL: b.URL, Style: b.Style,
		})
	}
	return out
}

func toBlockDTOs(in []home.Block) []blockDTO {
	out := make([]blockDTO, 0, len(in))
	for _, b := range in {
		out = append(out, blockDTO{
			ID: b.ID, Title: b.Title, Subtitle: b.Subtitle, Layout: b.Layout,
			Vods: toItemsDTO(b.Vods),
		})
	}
	return out
}

func toLinkDTOs(in []home.Link) []linkDTO {
	out := make([]linkDTO, 0, len(in))
	for _, l := range in {
		out = append(out, linkDTO{
			Title: l.Title, Subtitle: l.Subtitle, Bg: l.Bg,
			TargetType: l.TargetType, TargetID: l.TargetID, URL: l.URL,
		})
	}
	return out
}

func toSpotlightDTO(s home.Spotlight) spotlightDTO {
	return spotlightDTO{Title: s.Title, Subtitle: s.Subtitle, Vods: toItemsDTO(s.Vods)}
}
