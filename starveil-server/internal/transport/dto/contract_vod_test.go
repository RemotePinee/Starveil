package dto_test

import dto "github.com/RemotePinee/starveil-server/internal/transport/dto"

// vodCases 覆盖 v1.vod 域：列表、详情、分类、两种榜单、播放进度读写。
//
// 每条用例都是服务端真实下发的 data：value 是 dto 包里对应的 struct，
// probe 用于把快照反解回同一类型再序列化一次，防止 omitempty 把字段漏掉。
func vodCases() []contractCase {
	return []contractCase{
		{
			file:  "v1.vod",
			desc:  "影片列表（裸分页）：v1.vod 同时承担分类列表与搜索，data 是 total/page/limit/list",
			value: dto.NewPage(128, 1, 20, sampleVodList()),
			probe: &dto.PageResp[dto.VodItem]{},
		},
		{
			file:  "v1.vod.detail",
			desc:  "影片详情：三层播放列表（源 -> 集），player_info 只透传给解析器",
			value: sampleVodDetail(),
			probe: &dto.VodItem{},
		},
		{
			file: "v1.vod.types",
			desc: "分类树：extend 是四维筛选，未配置时出 null",
			value: dto.VodTypeListResp{
				List: []dto.VodType{
					{
						TypeID:   25,
						TypeName: "先婚后爱",
						TypePID:  20,
						Extend: &dto.VodTypeExtend{
							Area:  []string{"内地", "韩国"},
							Year:  []string{"2025", "2026"},
							Class: []string{"甜宠", "虐恋"},
							Lang:  []string{"国语"},
						},
					},
					{
						TypeID:   26,
						TypeName: "逆袭",
						TypePID:  20,
						Extend:   nil,
					},
				},
			},
			probe: &dto.VodTypeListResp{},
		},
		{
			file: "v1.vod.vodphb",
			desc: "榜单：只有 list 没有 total，客户端靠本次条数判断还有没有下一页",
			value: dto.RankBoardResp{
				List: sampleVodList(),
			},
			probe: &dto.RankBoardResp{},
		},
		{
			file: "v1.vod.vodPhbAll",
			desc: "全量榜单：zhui 与 list 都是分类到影片的两层结构",
			value: dto.RankCatalogResp{
				Zhui: []dto.RankGroup{
					{
						TypeID:    20,
						TypeName:  "短剧",
						TypeImage: "https://cdn.example.com/type/20.png",
						Vods:      sampleVodList(),
					},
				},
				List: []dto.RankGroup{
					{
						TypeID:    25,
						TypeName:  "先婚后爱",
						TypeImage: "https://cdn.example.com/type/25.png",
						Vods:      sampleVodList(),
					},
					{
						TypeID:    26,
						TypeName:  "逆袭",
						TypeImage: "https://cdn.example.com/type/26.png",
						Vods:      sampleVodList(),
					},
				},
			},
			probe: &dto.RankCatalogResp{},
		},
		{
			file: "v1.vod.videoProgress.get",
			desc: "读取断点：progress_sec 是当前播放位置（秒），updated_at 是秒级时间戳",
			value: dto.VideoProgressResp{
				VodID:        101,
				VodName:      "星幕短剧：先婚后爱",
				VodPic:       "https://cdn.example.com/vod/101.jpg",
				TypeName:     "先婚后爱",
				VodClass:     "甜宠,虐恋",
				SourceIndex:  0,
				EpisodeIndex: 2,
				ProgressSec:  734,
				UpdatedAt:    1763318400,
			},
			probe: &dto.VideoProgressResp{},
		},
		{
			file:  "v1.vod.videoProgress.post",
			desc:  "写入断点：data 为 null（handlers 用 OKMsg 只给提示），客户端声明 ApiEnvelopeDto<String> 正好吃下 null",
			value: nil,
			probe: nil,
		},
	}
}
