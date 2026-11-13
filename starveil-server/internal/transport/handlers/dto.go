package handlers

import (
	"strconv"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// 客户端 DTO 的字段名是契约：全部 snake_case，逐字段与
// core/network/.../dto/VodDto.kt、ApiEnvelopeDto.kt:PageDto 对齐。
// 不改成 camelCase，也不省略字段（客户端虽有默认值，但缺字段会掩盖后端 bug）。

// vodItemDTO 是列表条目。
type vodItemDTO struct {
	ID             int         `json:"vod_id"`
	Name           string      `json:"vod_name"`
	Poster         string      `json:"vod_pic"`
	Remarks        string      `json:"vod_remarks"`
	Year           string      `json:"vod_year"`
	Area           string      `json:"vod_area"`
	Score          string      `json:"vod_score"`
	Blurb          string      `json:"vod_blurb"`
	TypeID         int         `json:"type_id"`
	TypeName       string      `json:"type_name"`
	TypeParentName string      `json:"type_parent_name"`
	PlayList       []sourceDTO `json:"vod_play_list"`
}

// sourceDTO 是一个播放源。
type sourceDTO struct {
	SID        int       `json:"sid"`
	From       string    `json:"from"`
	URLCount   int       `json:"url_count"`
	URLs       []urlDTO  `json:"urls"`
	PlayerInfo playerDTO `json:"player_info"`
}

// urlDTO 是单集。
type urlDTO struct {
	NID  int    `json:"nid"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// playerDTO 目前只回默认值；解析器配置在 M2 接设置表后接入。
type playerDTO struct {
	Parse2       string `json:"parse2"`
	Features     string `json:"features"`
	IsSetHead    string `json:"issethead"`
	Headers      string `json:"headers"`
	Hongguo      string `json:"hongguo"`
	HongguoMatch string `json:"hongguo_match"`
}

// pageDTO 是分页壳。
type pageDTO struct {
	Total int `json:"total"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
	List  any `json:"list"`
}

// typeDTO 是分类节点。
type typeDTO struct {
	TypeID   int    `json:"type_id"`
	TypeName string `json:"type_name"`
}

func toItemDTO(it vod.Item) vodItemDTO {
	return vodItemDTO{
		ID:             it.ID,
		Name:           it.Name,
		Poster:         it.Poster,
		Remarks:        it.Remarks,
		Year:           it.Year,
		Area:           it.Area,
		Score:          it.Score,
		Blurb:          it.Blurb,
		TypeID:         it.CategoryID,
		TypeName:       it.Category,
		TypeParentName: it.ParentName,
		PlayList:       []sourceDTO{},
	}
}

func toItemsDTO(items []vod.Item) []vodItemDTO {
	out := make([]vodItemDTO, 0, len(items))
	for _, it := range items {
		out = append(out, toItemDTO(it))
	}
	return out
}

func toDetailDTO(d vod.Detail) vodItemDTO {
	out := toItemDTO(d.Item)
	sources := make([]sourceDTO, 0, len(d.Sources))
	for _, s := range d.Sources {
		urls := make([]urlDTO, 0, len(s.Episodes))
		for _, e := range s.Episodes {
			urls = append(urls, urlDTO{NID: e.Number, Name: e.Title, URL: e.URL})
		}
		sources = append(sources, sourceDTO{
			SID:        s.Index,
			From:       s.From,
			URLCount:   len(urls),
			URLs:       urls,
			PlayerInfo: playerDTO{Hongguo: "0"},
		})
	}
	out.PlayList = sources
	return out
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
