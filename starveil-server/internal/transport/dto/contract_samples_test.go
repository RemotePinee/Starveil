package dto_test

import dto "github.com/RemotePinee/starveil-server/internal/transport/dto"

// 本文件是契约快照共用的样本值：Go 侧用例与 testdata 下的快照都由这些值生成，
// 改这里必须重新跑 TestContract -update，否则快照会红。

func sampleVodList() []dto.VodItem {
	return []dto.VodItem{
		{
			ID:             101,
			Name:           "星幕短剧：先婚后爱",
			Poster:         "https://cdn.example.com/vod/101.jpg",
			Remarks:        "全24集",
			Year:           "2026",
			Area:           "内地",
			Score:          "8.6",
			Blurb:          "一纸婚约，两颗心的博弈。",
			TypeID:         25,
			TypeName:       "先婚后爱",
			TypeParentName: "短剧",
			PlayList:       []dto.PlaySource{},
		},
		{
			ID:             102,
			Name:           "星幕短剧：重生之商海",
			Poster:         "https://cdn.example.com/vod/102.jpg",
			Remarks:        "更新至12集",
			Year:           "2025",
			Area:           "内地",
			Score:          "9.1",
			Blurb:          "重来一次，他要把失去的拿回来。",
			TypeID:         26,
			TypeName:       "逆袭",
			TypeParentName: "短剧",
			PlayList:       []dto.PlaySource{},
		},
	}
}

func sampleVodDetail() dto.VodItem {
	return dto.VodItem{
		ID:             101,
		Name:           "星幕短剧：先婚后爱",
		Poster:         "https://cdn.example.com/vod/101.jpg",
		Remarks:        "全24集",
		Year:           "2026",
		Area:           "内地",
		Score:          "8.6",
		Blurb:          "一纸婚约，两颗心的博弈。",
		TypeID:         25,
		TypeName:       "先婚后爱",
		TypeParentName: "短剧",
		PlayList: []dto.PlaySource{
			{
				SID:          0,
				From:         "ffm3u8",
				URLCount:     2,
				EpisodeCount: 2,
				BrokenCount:  0,
				URLs: []dto.PlayURL{
					{
						NID:  1001,
						Name: "第1集",
						URL:  "https://play.example.com/101/1.m3u8",
					},
					{
						NID:  1002,
						Name: "第2集",
						URL:  "https://play.example.com/101/2.m3u8",
					},
				},
				PlayerInfo: dto.PlayerInfo{
					Parse2:       "https://jiexi.example.com/?url=",
					Features:     "",
					IsSetHead:    "1",
					Headers:      "",
					Hongguo:      "0",
					HongguoMatch: "",
				},
			},
			{
				// 3 集里 1 集坏了：详情只下发 2 条可播地址，BrokenCount 是客户端排序的依据。
				SID:          1,
				From:         "hk",
				URLCount:     2,
				EpisodeCount: 3,
				BrokenCount:  1,
				URLs: []dto.PlayURL{
					{
						NID:  2001,
						Name: "第1集",
						URL:  "https://play.example.com/101/hk1.m3u8",
					},
					{
						NID:  2002,
						Name: "第2集",
						URL:  "https://play.example.com/101/hk2.m3u8",
					},
				},
				PlayerInfo: dto.PlayerInfo{
					Parse2:       "",
					Features:     "",
					IsSetHead:    "1",
					Headers:      "",
					Hongguo:      "0",
					HongguoMatch: "",
				},
			},
			/*
			 * 退役线：线路行还在、剧集为空，必须照常出现在 vod_play_list 里。
			 * urls 是 []（不是 null）：客户端按 sid 找线路，缺一条就会串线；
			 * 空 tab 由客户端隐藏，但数据不能少。
			 */
			{
				SID:      2,
				From:     "legacy",
				URLCount: 0,
				URLs:     []dto.PlayURL{},
			},
		},
	}
}

func sampleUserInfo() dto.UserInfoResp {
	return dto.UserInfoResp{
		UserID:        10086,
		UserName:      "starveil_10086",
		UserNickName:  "星幕用户",
		UserPortrait:  "https://cdn.example.com/avatar/10086.jpg",
		PortraitThumb: "https://cdn.example.com/avatar/10086_thumb.jpg",
		GroupID:       3,
		UserLevel:     "VIP3",
		Points:        1200,
		UserPoints:    1200,
		PointsFrozen:  50,
		Gold:          "880",
		ViewSeconds:   45210,
		IsVIP:         true,
		Status:        1,
		EndTime:       1763318400,
		ViewCount:     "128",
		IsAgents:      "0",
		Group: &dto.UserGroupResp{
			GroupID:          3,
			GroupName:        "年度会员",
			GroupStatus:      1,
			GroupType:        ",1,3,7,",
			GroupPointsDay:   30,
			GroupPointsWeek:  150,
			GroupPointsMonth: 500,
			GroupPointsYear:  1800,
			GroupPointsFree:  0,
		},
	}
}

func sampleFreshUser() dto.UserInfoResp {
	return dto.UserInfoResp{
		UserID:        10087,
		UserName:      "starveil_10087",
		UserNickName:  "新用户10087",
		UserPortrait:  "",
		PortraitThumb: "",
		GroupID:       0,
		UserLevel:     "",
		Points:        0,
		UserPoints:    0,
		PointsFrozen:  0,
		Gold:          "0",
		ViewSeconds:   0,
		IsVIP:         false,
		Status:        1,
		EndTime:       0,
		ViewCount:     "0",
		IsAgents:      "0",
		Group:         nil,
	}
}

func sampleFavoriteList() []dto.FavoriteResp {
	return []dto.FavoriteResp{
		{
			VodID:     101,
			Title:     "星幕短剧：先婚后爱",
			Poster:    "https://cdn.example.com/vod/101.jpg",
			CreatedAt: 1763318400,
		},
		{
			VodID:     102,
			Title:     "星幕短剧：重生之商海",
			Poster:    "https://cdn.example.com/vod/102.jpg",
			CreatedAt: 1763232000,
		},
	}
}

func sampleTopicList() []dto.TopicResp {
	return []dto.TopicResp{
		{
			TopicID:      "11",
			TopicName:    "甜宠专题",
			TopicPic:     "https://cdn.example.com/topic/11.jpg",
			TopicBlurb:   "糖分超标",
			TopicContent: "糖分超标的十部短剧。",
		},
		{
			TopicID:      "12",
			TopicName:    "逆袭专题",
			TopicPic:     "",
			TopicBlurb:   "",
			TopicContent: "从底层到巅峰。",
		},
	}
}
