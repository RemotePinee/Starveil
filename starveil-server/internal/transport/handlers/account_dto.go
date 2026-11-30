package handlers

import (
	"net/http"
	"strconv"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// toUserInfoDTO 把账号视图转成客户端 UserInfoDto（字段名保持 snake_case）。
//
// 几处刻意的换算，都来自客户端声明：
//   - user_points 是 Int：仓库里是 float64（积分按小数扣），出小数会让整包解析失败；
//   - user_end_time / view_seconds 是 Long：出 "2006-01-02 15:04:05" 同样解析失败；
//   - user_gold 是 String：这里只给默认值 "0"，真值由 detail 用 AccountService.Totals
//     补（account.gold，迁移 0030 新增；当前没有发放路径，恒 0 是预期）。
func toUserInfoDTO(a account.Account, groupName string) dto.UserInfoResp {
	out := dto.UserInfoResp{
		UserID:       int(a.ID),
		UserName:     a.Username,
		UserNickName: a.Nickname,
		UserPortrait: a.Avatar,
		GroupID:      a.GroupID,
		Points:       int(a.Points),
		UserPoints:   int(a.Points),
		Gold:         "0",
		IsVIP:        a.IsVIP,
		/*
		 * user_level 是**等级号**，不是组名。
		 *
		 * 客户端这么拼：`"${groupLabel} · Lv.${levelLabel}"`（ProfileSections.kt:89），
		 * levelLabel 为空时退回「普通」。所以这里必须是数字串——下发组名会渲染成
		 * 「月卡会员 · Lv.月卡会员」。
		 *
		 * 当前没有分级体系，等级号直接取会员组 id：不同组天然是不同等级号，
		 * 且与 IsVIP 用同一个字段，不会出现「有等级但不算会员」的矛盾。
		 */
		UserLevel: memberLevel(a.GroupID),
		Status:    statusCode(a.Status),
		EndTime:   dto.UnixSeconds(a.ExpiresAt),
	}
	if a.GroupID > 0 {
		out.Group = &dto.UserGroupResp{GroupID: a.GroupID, GroupName: groupName, GroupStatus: 1}
	}
	return out
}

// statusCode 把账号状态翻成 macCMS 的 user_status：1 正常 / 0 禁用。
// 客户端只拿它判断"能不能用"，不区分 banned 与 deleted。
func statusCode(s account.Status) int {
	if s == account.StatusActive || s == "" {
		return 1
	}
	return 0
}

// setSessionCookies 按旧契约下发三个 cookie。
//
// HttpOnly 对原生 HTTP 客户端没有影响（它们只按 Set-Cookie 存取），
// 但浏览器里的任何脚本都不能再读取或重放 user_check；Web 退出登录
// 必须走服务端 logout，让响应把这三个 cookie 一起清掉。
func setSessionCookies(w http.ResponseWriter, r *http.Request, s service.Session) {
	secure := isHTTPS(r)
	maxAge := 30 * 24 * 3600
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure 由 isHTTPS(r) 按请求协议动态设置；HttpOnly 与 SameSite 已显式开启
		Name: account.CookieUserCheck, Value: s.UserCheck, Path: "/",
		MaxAge: maxAge, Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure 由 isHTTPS(r) 按请求协议动态设置；HttpOnly 与 SameSite 已显式开启
		Name: account.CookieUserName, Value: s.Username, Path: "/",
		MaxAge: maxAge, Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure 由 isHTTPS(r) 按请求协议动态设置；HttpOnly 与 SameSite 已显式开启
		Name: account.CookieUserID, Value: strconv.FormatInt(s.AccountID, 10), Path: "/",
		MaxAge: maxAge, Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	// 登录成功轮换助手会话：上一会话可能属于别的账号或游客。
	expireAssistantCookie(w)
}

// atoi64 解析失败返回 0（cookie 被篡改时按未登录处理）。
func atoi64(raw string) int64 {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

/*
 * memberLevel 把会员组 id 转成客户端要的「等级号」。
 *
 * 客户端渲染成 `"${groupLabel} · Lv.${level}"`，两段是分开的：
 *   groupLabel ← UserGroupResp.GroupName（会员组名，由 group 表提供）
 *   level      ← UserInfoResp.UserLevel（这里，必须是数字串）
 *
 * 所以这里给组 id 的数字串，而不是组名。组 id 为 0（未开通）时给空串，
 * 客户端会退回显示「普通」。
 */
func memberLevel(groupID int) string {
	if groupID <= 0 {
		return ""
	}
	return strconv.Itoa(groupID)
}
