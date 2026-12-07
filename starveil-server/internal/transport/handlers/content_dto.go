package handlers

import (
	"strconv"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 内容域映射：榜单 / 专题 / 直播 / 消息 / 评论 / 留言 / 弹幕。
//
// 这几个接口的仓库结构体字段名与客户端不同（cover→img、username→user_nick_name、
// created_at 字符串→秒级时间戳），必须逐字段搬，不能把仓库结构体直接编码出去。

// toRankVods 把榜单行转成客户端 VodItem。
//
// `vod_score` 客户端是 String?，仓库是 float64：0 表示"没评分"，出空串而不是 "0.0"，
// 否则每张没评分的卡片都会挂一个 0.0。
func toRankVods(rows []mysql.RankRow) []dto.VodItem {
	out := make([]dto.VodItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, dto.VodItem{
			ID: r.VodID, Name: r.Name, Poster: r.Poster, Remarks: r.Remarks,
			Score: scoreString(r.Score), Hits: r.Hits, PlayList: []dto.PlaySource{},
		})
	}
	return out
}

// scoreString 保留一位小数，与 macCMS 前台展示同口径。
func scoreString(v float64) string {
	if v <= 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

// toTopicDTOs 把专题行转成客户端 TopicDto。
//
// `topic_id` 在客户端是 String（详情页把它塞进 Intent），表里是 int：
// 出数字会让分页壳整体解析失败，必须转字符串。
func toTopicDTOs(rows []mysql.TopicBrief) []dto.TopicResp {
	out := make([]dto.TopicResp, 0, len(rows))
	for _, t := range rows {
		out = append(out, dto.TopicResp{
			TopicID: strconv.Itoa(t.ID), TopicName: t.Title,
			TopicPic: t.Cover, TopicBlurb: t.Blurb,
		})
	}
	return out
}

// toLivePage 组装直播分页。
//
// `group` 是分组**名字**而不是 id：客户端左侧分类栏直接展示这个字符串，
// 出 id 会显示成一串数字。分组名来自 live_group 表，条数按本次结果统计
// （仓库的分组查询只给 id/name，没有 count）。
func toLivePage(items []mysql.LiveItem, raw []map[string]any, page, limit int) dto.LivePageResp {
	names := make(map[int]string, len(raw))
	order := make([]int, 0, len(raw))
	for _, g := range raw {
		id := anyInt(g["group_id"])
		names[id] = anyString(g["group_name"])
		order = append(order, id)
	}
	counts := make(map[int]int, len(order))
	list := make([]dto.LiveResp, 0, len(items))
	for _, it := range items {
		counts[it.GroupID]++
		list = append(list, dto.LiveResp{
			ID: int64(it.ID), Name: it.Name,
			Img: it.Cover, URL: it.URL, Group: names[it.GroupID],
		})
	}
	groups := make([]dto.LiveGroup, 0, len(order))
	for _, id := range order {
		groups = append(groups, dto.LiveGroup{Group: names[id], Count: counts[id]})
	}
	return dto.LivePageResp{Total: len(list), Page: page, Limit: limit, Groups: groups, List: list}
}

// toLiveGroupDTOs 只给旧路径 v1.zhibo/group 用（客户端已合并进 LivePageResp）。
func toLiveGroupDTOs(raw []map[string]any) []dto.LiveGroup {
	out := make([]dto.LiveGroup, 0, len(raw))
	for _, g := range raw {
		out = append(out, dto.LiveGroup{Group: anyString(g["group_name"])})
	}
	return out
}

// toMessageDTOs 转消息列表；`created_at` 仓库是 "2006-01-02 15:04" 字符串。
func toMessageDTOs(rows []mysql.MessageItem) []dto.MessageResp {
	out := make([]dto.MessageResp, 0, len(rows))
	for _, m := range rows {
		out = append(out, dto.MessageResp{
			ID: m.ID, Kind: m.Kind, Template: m.Template, Title: m.Title,
			Content: m.Content, Cover: m.Cover, Icon: m.Icon, Badge: m.Badge,
			CTA: m.CTA, ActionType: m.ActionType, ActionValue: m.ActionValue,
			CreatedAt: dto.UnixSecondsOf(m.CreatedAt), Read: m.Read, Force: m.Force,
		})
	}
	return out
}

// toCommentDTOs 转评论：仓库的 username/avatar 是 join 出来的展示字段。
func toCommentDTOs(rows []mysql.CommentItem) []dto.CommentResp {
	out := make([]dto.CommentResp, 0, len(rows))
	for _, c := range rows {
		out = append(out, dto.CommentResp{
			CommentID: int(c.ID), Content: c.Content,
			UserNickName: c.Username, UserPortrait: c.Avatar,
			CreatedAt: dto.UnixSecondsOf(c.CreatedAt),
			ReplyTo:   c.ReplyTo, ReplyToName: c.ReplyToName, ReplyToContent: c.ReplyToContent,
			UpCount: c.UpCount, DownCount: c.DownCount, MyVote: c.MyVote,
		})
	}
	return out
}

// toGbookDTOs 转留言（与评论同表，字段名前缀换成 gbook_）。
func toGbookDTOs(rows []mysql.CommentItem) []dto.GbookResp {
	out := make([]dto.GbookResp, 0, len(rows))
	for _, g := range rows {
		out = append(out, dto.GbookResp{
			GbookID: int(g.ID), Content: g.Content,
			UserNickName: g.Username, UserPortrait: g.Avatar,
			CreatedAt: dto.UnixSecondsOf(g.CreatedAt),
		})
	}
	return out
}

// toDanmuDTOs 转弹幕：`danmaku_time` 是秒（可带小数），`pending` 原样透传。
//
// 仓库那层把"是不是我自己的待审弹幕"算好了（要账号 id 与行上的 user_id 比对），
// 这里只搬字段——映射层再算一次口径，就会和仓库的可见性条件各说各话。
func toDanmuDTOs(rows []mysql.DanmakuItem) []dto.DanmuResp {
	out := make([]dto.DanmuResp, 0, len(rows))
	for _, d := range rows {
		out = append(out, dto.DanmuResp{
			ID: int(d.ID), Time: d.Time, Type: d.Type, Color: d.Color, Text: d.Text,
			UserName: d.UserName, SendTime: d.SendTime, Pending: d.Pending,
		})
	}
	return out
}

// groupIDByName 把客户端传的分组名换成 id；空名或找不到出 0（= 不过滤）。
func groupIDByName(raw []map[string]any, name string) int {
	if name == "" {
		return 0
	}
	for _, g := range raw {
		if anyString(g["group_name"]) == name {
			return anyInt(g["group_id"])
		}
	}
	return 0
}

// toVersionDTO 把仓库的版本 map 收成客户端 VersionDto。
//
// LatestVersion 为兼容旧调用方同时返回 code/build 与 name/version 两组键，
// 客户端只读 code/name/url/sha256/force/changelog。
func toVersionDTO(m map[string]any) dto.VersionResp {
	force, _ := m["force"].(bool)
	return dto.VersionResp{
		Code: anyInt(m["code"]), Name: anyString(m["name"]), URL: anyString(m["url"]),
		SHA256: anyString(m["sha256"]), Force: force, Changelog: anyString(m["changelog"]),
		InstallMode: anyString(m["install_mode"]),
	}
}
