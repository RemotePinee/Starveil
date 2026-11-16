package handlers

import (
	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
	"net/http"
	"strconv"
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
// 客户端读 user_name/user_id 展示，user_check 由服务端校验；
// 这里刻意不设 HttpOnly：客户端要在 JS/原生侧读取，与旧行为一致。
func setSessionCookies(w http.ResponseWriter, r *http.Request, s service.Session) {
	secure := isHTTPS(r)
	maxAge := 30 * 24 * 3600
	//nolint:gosec // 客户端要在原生侧读这些 cookie；校验权在服务端（user_check 用库里的盐算）
	http.SetCookie(w, &http.Cookie{
		Name: account.CookieUserCheck, Value: s.UserCheck, Path: "/",
		MaxAge: maxAge, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
	//nolint:gosec // 同上：user_name 是展示用，不含敏感信息
	http.SetCookie(w, &http.Cookie{
		Name: account.CookieUserName, Value: s.Username, Path: "/",
		MaxAge: maxAge, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
	//nolint:gosec // 同上：user_id 仅用于拼 user_check
	http.SetCookie(w, &http.Cookie{
		Name: account.CookieUserID, Value: strconv.FormatInt(s.AccountID, 10), Path: "/",
		MaxAge: maxAge, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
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
