package account

import (
	//nolint:gosec // 旧契约 user_check = md5(salt-用户名-id-)，客户端已按此实现；
	// 这里它只是"由服务端盐派生的校验串"，不是加密原语，安全性来自盐不下发。
	"crypto/md5"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// 客户端登录态沿用旧契约：cookie `user_check = md5(salt-用户名-用户id-)`。
//
// 为什么不换成 JWT：客户端已经按这套 cookie 判断登录态，换协议要改客户端并
// 处理新旧版本共存；这里保留公式，服务端仍然掌握全部校验权（盐在库里，
// 不随响应下发，客户端无法伪造）。
const (
	// CookieUserCheck 是登录态 cookie 名。
	CookieUserCheck = "user_check"
	// CookieUserName 是用户名 cookie（客户端读它做展示）。
	CookieUserName = "user_name"
	// CookieUserID 是用户 id cookie。
	CookieUserID = "user_id"
)

// SessionSalt 生成 32 位十六进制盐（旧库 user_random 同长度）。
func SessionSalt() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("account: 生成会话盐失败: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// UserCheck 计算旧契约的 user_check 值。
//
// 公式与旧插件完全一致：md5(salt-username-id-)，**末尾的短横线不能省**，
// 客户端与旧库都按这个串比对。
func UserCheck(salt, username string, id int64) string {
	raw := salt + "-" + username + "-" + strconv.FormatInt(id, 10) + "-"
	//nolint:gosec // 见文件头：md5 是旧契约的校验串算法，不是口令存储
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// VerifyUserCheck 校验客户端带来的 cookie 值。
func VerifyUserCheck(got, salt, username string, id int64) bool {
	want := UserCheck(salt, username, id)
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(got)), []byte(want)) == 1
}
