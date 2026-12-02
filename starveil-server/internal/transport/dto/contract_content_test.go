package dto_test

import dto "github.com/RemotePinee/starveil-server/internal/transport/dto"

// contentCases 覆盖内容域：专题、直播、评论、留言、CMS 弹幕。
//
// 每条用例都是服务端真实下发的 data：value 是 dto 包里对应的 struct，
// probe 用于把快照反解回同一类型再序列化一次，防止 omitempty 把字段漏掉。
func contentCases() []contractCase {
	return []contractCase{
		{
			file:  "v1.topic.topicList",
			desc:  "专题列表：分页壳里套 topic 条目，topic_id 在客户端是 String",
			value: dto.NewPage(6, 1, 20, sampleTopicList()),
			probe: &dto.PageResp[dto.TopicResp]{},
		},
		{
			file: "v1.topic.topicDetail",
			desc: "专题详情：vod_list 直接内嵌影片数组，没有分页",
			value: dto.TopicDetailResp{
				TopicName:    "甜宠专题",
				TopicPic:     "https://cdn.example.com/topic/11.jpg",
				TopicBlurb:   "糖分超标",
				TopicContent: "糖分超标的十部短剧。",
				TopicTag:     "甜宠",
				VodList:      sampleVodList(),
			},
			probe: &dto.TopicDetailResp{},
		},
		{
			file: "v1.zhibo",
			desc: "直播列表：比通用分页多 groups（左侧分类栏一次拿全），id 是 int64 频道号",
			value: dto.LivePageResp{
				Total: 42,
				Page:  1,
				Limit: 30,
				Groups: []dto.LiveGroup{
					{
						Group: "",
						Count: 42,
					},
					{
						Group: "央视频道",
						Count: 8,
					},
				},
				List: []dto.LiveResp{
					{
						ID:    6000000001,
						Name:  "CCTV-1 综合",
						Img:   "https://cdn.example.com/live/cctv1.png",
						URL:   "https://live.example.com/cctv1.m3u8",
						Group: "央视频道",
					},
					{
						ID:    42,
						Name:  "凤凰中文",
						Img:   "https://cdn.example.com/live/fh.png",
						URL:   "https://live.example.com/fh.m3u8",
						Group: "港澳台",
					},
				},
			},
			probe: &dto.LivePageResp{},
		},
		{
			file: "v1.zhibo.group",
			desc: "直播分类（旧路径）：**客户端未消费**——客户端只有 LiveGroupDto 元素、没有 list 壳，" +
				"分类栏已合并进 v1.zhibo；服务端保留 LiveGroupListResp 供旧版本调用",
			value: dto.LiveGroupListResp{
				List: []dto.LiveGroup{
					{
						Group: "",
						Count: 42,
					},
					{
						Group: "央视频道",
						Count: 8,
					},
				},
			},
			probe: &dto.LiveGroupListResp{},
		},
		{
			file: "v1.comment.get",
			desc: "评论列表：user_nick_name/user_portrait 是 join 后的展示字段，不是嵌套 user 对象",
			value: dto.CommentListResp{
				Total: 37,
				Page:  1,
				Limit: 20,
				List: []dto.CommentResp{
					{
						CommentID:      9001,
						Content:        "第 3 集反转太狠了。",
						UserNickName:   "追剧的猫",
						UserPortrait:   "https://cdn.example.com/avatar/1001.jpg",
						CreatedAt:      1763318400,
						ReplyTo:        0,
						ReplyToName:    "",
						ReplyToContent: "",
						UpCount:        12,
						DownCount:      1,
						MyVote:         1,
					},
					{
						CommentID:      9002,
						Content:        "配乐加分。",
						UserNickName:   "游客",
						UserPortrait:   "",
						CreatedAt:      1763232000,
						ReplyTo:        9001,
						ReplyToName:    "追剧的猫",
						ReplyToContent: "第 3 集反转太狠了。",
						UpCount:        3,
						DownCount:      0,
						MyVote:         0,
					},
				},
			},
			probe: &dto.CommentListResp{},
		},
		{
			file:  "v1.comment.post",
			desc:  "发布评论：data 为 null，客户端用 ApiEnvelopeDto<Unit> 接",
			value: nil,
			probe: nil,
		},
		{
			file: "v1.comment.vote",
			desc: "评论赞踩：返回更新后的 up_count/down_count 与当前账号态度 my_vote",
			value: dto.CommentVoteResp{
				CommentID: 9001,
				UpCount:   13,
				DownCount: 1,
				MyVote:    1,
			},
			probe: &dto.CommentVoteResp{},
		},
		{
			file: "v1.gbook.get",
			desc: "留言列表：**客户端未消费**——GbookApi.kt 只有 POST、没有 list DTO；" +
				"字段名跟留言板走，是 gbook_id 不是 comment_id，服务端保持现状",
			value: dto.GbookListResp{
				List: []dto.GbookResp{
					{
						GbookID:      501,
						Content:      "希望记住倍速设置。",
						UserNickName: "追剧的猫",
						UserPortrait: "https://cdn.example.com/avatar/1001.jpg",
						CreatedAt:    1763318400,
					},
					{
						GbookID:      502,
						Content:      "投屏找不到设备。",
						UserNickName: "游客",
						UserPortrait: "",
						CreatedAt:    1763232000,
					},
				},
			},
			probe: &dto.GbookListResp{},
		},
		{
			file:  "v1.gbook.post",
			desc:  "提交留言：data 必须是字符串，出对象会让客户端解析失败",
			value: "留言已提交",
			probe: new(string),
		},
		{
			file: "v1.danmu.list",
			desc: "弹幕列表：{total,list} 壳；pending 表示「这条是我自己待审的」，" +
				"客户端据此显示审核中而不是重发",
			value: dto.DanmuListResp{
				Total: 1234,
				List: []dto.DanmuResp{
					{
						ID:       7001,
						Time:     12.5,
						Type:     0,
						Color:    "#FFFFFF",
						Text:     "名场面",
						UserName: "追剧的猫",
						SendTime: 1763318400,
						Pending:  false,
					},
					{
						ID:       7002,
						Time:     88.25,
						Type:     1,
						Color:    "#FF6600",
						Text:     "前方高能",
						UserName: "游客",
						SendTime: 1763232000,
						Pending:  true,
					},
				},
			},
			probe: &dto.DanmuListResp{},
		},
		{
			file:  "v1.danmu.add",
			desc:  "发弹幕：data 为 null，提示语在 msg（「审核通过后可见」）",
			value: nil,
			probe: nil,
		},
	}
}
