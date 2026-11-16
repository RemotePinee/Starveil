package handlers

import (
	"strconv"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 账号域映射：收藏、播放进度、今日任务、会员价目表。

// toFavoriteDTOs 转收藏列表。
//
// 只填插件扁平格式的四个字段：客户端 mapper 优先读 `vod_id` / `title` /
// `poster` / `created_at`，读不到才退回旧 macCMS 的嵌套 `data`。
// `vod_id` 必须真实，否则所有条目共用一个 id，取消一条看着像取消了一整列。
func toFavoriteDTOs(rows []mysql.FavoriteItem) []dto.FavoriteResp {
	out := make([]dto.FavoriteResp, 0, len(rows))
	for _, it := range rows {
		out = append(out, dto.FavoriteResp{
			VodID: it.VodID, Title: it.Name, Poster: it.Poster,
			CreatedAt: dto.UnixSeconds(it.CreatedAt),
		})
	}
	return out
}

// toProgressDTO 转单条播放进度。
//
// `progress_sec` 是当前播放位置（仓库列叫 progress），客户端按秒直接跳转；
// `updated_at` 必须是秒级时间戳，仓库存的是格式化字符串。
// vod_name / vod_pic 由进度查询 JOIN 影片表带出（软删/下架的不进列表），
// 缺了这两列，"继续观看"就是一排没有名字的卡片。
func toProgressDTO(p mysql.Progress) dto.VideoProgressResp {
	return dto.VideoProgressResp{
		VodID: p.VodID, VodName: p.VodName, VodPic: p.VodPic,
		SourceIndex: p.SourceIndex, EpisodeIndex: p.EpisodeNo,
		ProgressSec: p.Position, UpdatedAt: dto.UnixSecondsOf(p.UpdatedAt),
	}
}

// toProgressDTOs 转"继续观看"列表。
func toProgressDTOs(rows []mysql.Progress) []dto.VideoProgressResp {
	out := make([]dto.VideoProgressResp, 0, len(rows))
	for _, p := range rows {
		out = append(out, toProgressDTO(p))
	}
	return out
}

// toTaskDTOs 转今日任务。
//
// `key` 用任务 id 的字符串形式：客户端领取时把这个值原样回传（表单字段 key），
// 服务端再按数字解析回来，两边靠同一个值闭环。
// `done` 与 `claimed` 分开：进度达标（claimable）但没领，UI 才能显示"领取"按钮。
func toTaskDTOs(rows []service.TaskItem) []dto.PointsTaskResp {
	out := make([]dto.PointsTaskResp, 0, len(rows))
	for _, t := range rows {
		done := 0
		if t.Claimable || t.Claimed {
			done = 1
		}
		claimed := 0
		if t.Claimed {
			claimed = 1
		}
		out = append(out, dto.PointsTaskResp{
			Key: strconv.Itoa(t.TaskID), Title: t.Name, Points: t.Points,
			Done: done, Target: t.Target, Progress: t.Progress, Claimed: claimed,
		})
	}
	return out
}

// toMemberGroupCatalog 转会员价目表。
//
// `list` 是对象不是数组，键是组 id 的字符串——客户端按 `list["3"]` 取 VIP 组，
// 四个时长档的价格都来自 account_group：日价 points_daily，周/月/年价
// points_week|month|year（0011_schema_parity 已建，后台一直在写）。
// 某档为 0 表示没配价：客户端不足 10 分自动不画该档位，比编一个价格安全。
// 周/月/年价 price_week|month|year，见迁移 0030）。
// 某档为 0 表示没配价：客户端不足 10 分自动不画该档位，比编一个价格安全。
func toMemberGroupCatalog(rows []mysql.GroupRow) dto.MemberGroupCatalogResp {
	list := make(map[string]dto.MemberGroupResp, len(rows))
	for _, g := range rows {
		plans := make([]dto.MemberPlanResp, 0, len(g.Plans))
		for _, p := range g.Plans {
			plans = append(plans, dto.MemberPlanResp{
				PlanID:    p.ID,
				Title:     p.Title,
				Period:    p.Period,
				Days:      p.Days,
				PriceYuan: p.PriceYuan,
			})
		}
		list[strconv.Itoa(g.ID)] = dto.MemberGroupResp{
			GroupID: g.ID, GroupName: g.Name, GroupStatus: 1,
			GroupPointsDay:   g.PointsDay,
			GroupPointsWeek:  g.PointsWeek,
			GroupPointsMonth: g.PointsMonth,
			GroupPointsYear:  g.PointsYear,
			Plans:            plans,
		}
	}
	return dto.MemberGroupCatalogResp{List: list}
}
