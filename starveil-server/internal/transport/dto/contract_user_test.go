package dto_test

import dto "github.com/RemotePinee/starveil-server/internal/transport/dto"

// userCases 覆盖 v1.user 活动域：签到、任务、分享、观看时长、收藏、继续观看、试看判定。
//
// 每条用例都是服务端真实下发的 data：value 是 dto 包里对应的 struct，
// probe 用于把快照反解回同一类型再序列化一次，防止 omitempty 把字段漏掉。
func userCases() []contractCase {
	return []contractCase{
		{
			file: "v1.user.sign.get",
			desc: "签到状态：signed 是 Int（1/0）不是布尔，出布尔会让整包解析失败",
			value: dto.SignStateResp{
				Points:     1200,
				Signed:     1,
				SignPoints: 20,
			},
			probe: &dto.SignStateResp{},
		},
		{
			file: "v1.user.sign.post",
			desc: "签到：score 是字符串，客户端用 toIntOrNull 读，出数字会解析失败",
			value: dto.ScoreResp{
				Score: "20",
			},
			probe: &dto.ScoreResp{},
		},
		{
			file: "v1.user.task.get",
			desc: "今日任务：done（今日达标）与 claimed（已领取）是两个 Int，不能合并",
			value: dto.PointsTaskListResp{
				List: []dto.PointsTaskResp{
					{
						Key:      "watch",
						Title:    "观看短剧 10 分钟",
						Points:   10,
						Done:     1,
						Target:   1,
						Progress: 1,
						Claimed:  0,
					},
					{
						Key:      "share",
						Title:    "分享一次",
						Points:   5,
						Done:     0,
						Target:   1,
						Progress: 0,
						Claimed:  1,
					},
				},
			},
			probe: &dto.PointsTaskListResp{},
		},
		{
			file: "v1.user.task.post",
			desc: "领取任务奖励：同样是 ScoreResp",
			value: dto.ScoreResp{
				Score: "10",
			},
			probe: &dto.ScoreResp{},
		},
		{
			file: "v1.user.shareScore",
			desc: "分享奖励：每天首次有效，仍按 ScoreResp 收",
			value: dto.ScoreResp{
				Score: "5",
			},
			probe: &dto.ScoreResp{},
		},
		{
			file: "v1.user.shareInfo",
			desc: "分享信息：只有 share_url 一定非空，logo 允许空串",
			value: dto.ShareInfoResp{
				ShareURL:         "https://example.com/invite?uid=10086",
				ShareLogo:        "",
				ShareTitle:       "星幕，好看短剧随手看",
				ShareDescription: "一起来看短剧吧。",
			},
			probe: &dto.ShareInfoResp{},
		},
		{
			file: "v1.user.viewSeconds",
			desc: "上报观看时长：返回本次发放积分，score 仍是字符串",
			value: dto.ScoreResp{
				Score: "10",
			},
			probe: &dto.ScoreResp{},
		},
		{
			file:  "v1.user.favs",
			desc:  "收藏列表：插件扁平格式直接用 vod_id/title/poster/created_at，不是嵌套 data",
			value: dto.NewPage(2, 1, 20, sampleFavoriteList()),
			probe: &dto.PageResp[dto.FavoriteResp]{},
		},
		{
			file:  "v1.user.ulog.post",
			desc:  "收藏影片：data 为 null，客户端 ApiEnvelopeDto<String> 吃得下",
			value: nil,
			probe: nil,
		},
		{
			file:  "v1.user.ulog.delete",
			desc:  "取消收藏：与收藏同路径不同动词，响应同为 null",
			value: nil,
			probe: nil,
		},
		{
			file: "v1.user.videoProgressList",
			desc: "继续观看：最近 10 条进度，vod_name/vod_pic 来自 join mac_vod",
			value: dto.VideoProgressListResp{
				List: []dto.VideoProgressResp{
					{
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
					{
						VodID:        102,
						VodName:      "星幕短剧：重生之商海",
						VodPic:       "https://cdn.example.com/vod/102.jpg",
						TypeName:     "逆袭",
						VodClass:     "",
						SourceIndex:  1,
						EpisodeIndex: 0,
						ProgressSec:  95,
						UpdatedAt:    1763232000,
					},
				},
			},
			probe: &dto.VideoProgressListResp{},
		},
		{
			file: "v1.user.checkVodTrySee",
			desc: "试看判定：内层 code/msg 是播放页提示码不是成功判定，能力位可空（null 表示老后端）",
			value: dto.TrySeeResp{
				Code:          1,
				Msg:           "开启试看模式",
				Trysee:        0,
				TrySeeSeconds: 360,
				Status:        1,
				UserVideo:     2,
				MemberEnabled: intPtr(1),
				CanVIP:        intPtr(1),
				CanPoints:     intPtr(0),
				CanAd:         nil,
				PointsPrice:   60,
			},
			probe: &dto.TrySeeResp{},
		},
	}
}
