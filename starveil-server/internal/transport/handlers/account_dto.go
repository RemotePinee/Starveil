package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/service"
)

// accountDTO 对应客户端 UserInfoDto（字段名保持 snake_case）。
type accountDTO struct {
	UserID       int64   `json:"user_id"`
	UserName     string  `json:"user_name"`
	NickName     string  `json:"user_nick_name"`
	Portrait     string  `json:"user_portrait"`
	Email        string  `json:"user_email"`
	Phone        string  `json:"user_phone"`
	Points       float64 `json:"user_points"`
	GroupID      int     `json:"group_id"`
	IsVIP        bool    `json:"is_vip"`
	ExpiresAt    string  `json:"user_end_time"`
	RegisteredAt string  `json:"user_reg_time"`
}

func toAccountDTO(a account.Account) accountDTO {
	out := accountDTO{
		UserID:    a.ID,
		UserName:  a.Username,
		NickName:  a.Nickname,
		Portrait:  a.Avatar,
		Email:     a.Email,
		Phone:     a.Phone,
		Points:    a.Points,
		GroupID:   a.GroupID,
		IsVIP:     a.IsVIP,
		ExpiresAt: formatTime(a.ExpiresAt),
	}
	if !a.CreatedAt.IsZero() {
		out.RegisteredAt = a.CreatedAt.Format(time.DateTime)
	}
	return out
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateTime)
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
