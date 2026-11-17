package handlers

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// v1.danmu 的取参与校验。
//
// 单独放一个文件而不是塞进 handler body：handler 只做"取参 → 转发 → 出壳"，
// 而"非数字不能当 0""颜色必须是 #RRGGBB"这类口径用表驱动测试盯住，
// 比在 httptest 里绕一圈更直接，也不会把 client_ops.go 撑到超行数。

const (
	// danmakuMaxText 是单条弹幕的字数上限（按字符数，不是字节），与客户端输入框一致。
	danmakuMaxText = 200
	// danmakuDefaultLimit 是列表缺省条数，与客户端首帧保持一致。
	danmakuDefaultLimit = 200
	// danmakuMaxLimit 是一次最多回多少条：再大就等于允许客户端把整集拉一遍。
	danmakuMaxLimit = 500
	// danmakuDefaultColor 是缺省颜色，与表里 danmaku_color 的列默认值一致。
	danmakuDefaultColor = "#FFFFFF"
	// danmakuMaxClientMsgID 是幂等键长度上限：列 client_msg_id 是 CHAR(36)。
	danmakuMaxClientMsgID = 36
)

// parseDanmakuTarget 解析"定位一集 + 时间点"：列表与发送共用。
//
// vod_id 必填且 > 0；nid 必填（0 表示第一集）；sid 缺省 0（单线路）；
// at/after_time 缺省 0。缺了 nid 不能当第一集处理——客户端某次漏传，
// 用户就会在第一集上看到别集的弹幕。
func parseDanmakuTarget(q url.Values) (mysql.DanmakuSend, error) {
	in := mysql.DanmakuSend{}
	var err error
	if in.VodID, err = parsePositiveInt(q.Get("vod_id")); err != nil {
		return in, err
	}
	if in.NID, err = parseRequiredInt(q.Get("nid")); err != nil {
		return in, err
	}
	if in.SID, err = parseNonNegativeInt(q.Get("sid")); err != nil {
		return in, err
	}
	if in.At, err = parseNonNegativeFloat(q.Get("at")); err != nil {
		return in, err
	}
	return in, nil
}

// parseDanmakuList 解析列表 query：定位字段 + keyset 游标 + 条数。
//
// after_time / after_id 是"上一页最后一条"的游标（keyset），不是偏移量：
// 弹幕是持续增长的，用 offset 翻页会在新弹幕插入后重复或漏条。
func parseDanmakuList(q url.Values) (mysql.DanmakuSend, error) {
	in, err := parseDanmakuTarget(q)
	if err != nil {
		return in, err
	}
	if in.AfterTime, err = parseNonNegativeFloat(q.Get("after_time")); err != nil {
		return in, err
	}
	afterID, err := parseNonNegativeInt(q.Get("after_id"))
	if err != nil {
		return in, err
	}
	in.AfterID = int64(afterID)
	if in.Limit, err = parseDanmakuLimit(q.Get("limit")); err != nil {
		return in, err
	}
	return in, nil
}

// parseDanmakuLimit 归一化每页条数：缺省 200，超过 500 按 500。
//
// 超上限取上限而不是报错：客户端换新版本时会把 limit 调大，为这一个字段让
// 整个列表 400，用户看到的是"弹幕没了"，比"少了 300 条"糟得多。
func parseDanmakuLimit(raw string) (int, error) {
	n, err := parseNonNegativeInt(raw)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return danmakuDefaultLimit, nil
	}
	if n > danmakuMaxLimit {
		return danmakuMaxLimit, nil
	}
	return n, nil
}

// parseDanmakuForm 解析发送表单。accountID 由调用方给（它来自登录态，不属于参数
// 校验）；IP 在这里取，因为 clientIP 要读 X-Forwarded-For，与真实来源绑定。
func parseDanmakuForm(r *http.Request, accountID int64) (mysql.DanmakuSend, error) {
	if err := r.ParseForm(); err != nil {
		return mysql.DanmakuSend{}, errBadParam
	}
	in, err := parseDanmakuTarget(r.PostForm)
	if err != nil {
		return in, err
	}
	in.AccountID = accountID
	in.IP = clientIP(r)
	if in.Content, err = parseDanmakuText(r.PostForm.Get("text")); err != nil {
		return in, err
	}
	if in.Color, err = parseDanmakuColor(r.PostForm.Get("color")); err != nil {
		return in, err
	}
	if in.Type, err = parseDanmakuType(r.PostForm.Get("type")); err != nil {
		return in, err
	}
	in.ClientMsgID = normalizeClientMsgID(r.PostForm.Get("client_msg_id"))
	return in, nil
}

// parseDanmakuText 校验正文：1..200 个字符。
//
// 按 []rune 数而不是 len()：一个汉字 3 字节，按字节算的话 67 个字就满 200 了，
// 用户会莫名其妙被拒。
func parseDanmakuText(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if n := len([]rune(text)); n < 1 || n > danmakuMaxText {
		return "", errBadParam
	}
	return text, nil
}

// parseDanmakuColor 校验颜色：空串回默认白，其余必须是 #RRGGBB 或 #AARRGGBB。
//
// 8 位 ARGB 也放行：列宽与后台历史数据都按 8 位算（见 0031），
// 只认 6 位会把老用户手上的颜色设置判成非法。
func parseDanmakuColor(raw string) (string, error) {
	color := strings.TrimSpace(raw)
	if color == "" {
		return danmakuDefaultColor, nil
	}
	if len(color) != 7 && len(color) != 9 || color[0] != '#' {
		return "", errBadParam
	}
	if !isHexDigits(color[1:]) {
		return "", errBadParam
	}
	return color, nil
}

// parseDanmakuType 解析弹幕类型：缺省 0（滚动），只认 0 滚动 / 1 顶部 / 2 底部。
//
// 超范围回 400 而不是夹成滚动：客户端传 3 说明两边的枚举已经对不上，静默改档
// 会让用户以为"顶部的设置没生效"，报错才定位得到是哪一版客户端发来的。
// 上界取数据层的枚举，避免这里写死一个 2、那边加档之后两边慢慢错开。
func parseDanmakuType(raw string) (int, error) {
	t, err := parseNonNegativeInt(raw)
	if err != nil {
		return 0, err
	}
	if t > mysql.DanmakuTypeBottom {
		return 0, errBadParam
	}
	return t, nil
}

// isHexDigits 判断整段是否都是十六进制数字。
func isHexDigits(s string) bool {
	const hexDigits = "0123456789abcdefABCDEF"
	for _, c := range s {
		if !strings.ContainsRune(hexDigits, c) {
			return false
		}
	}
	return true
}

// normalizeClientMsgID 收幂等键：空串表示不做去重（老客户端不发）。
//
// 只留可见 ASCII 再截到 36 字节：列是 CHAR(36)，超长在严格模式下会让这次发送
// 直接 500；而幂等键只要求同一账号内可比，截断后的碰撞概率可以忽略。
func normalizeClientMsgID(raw string) string {
	id := strings.Map(func(r rune) rune {
		if r <= ' ' || r > '~' {
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	if len(id) > danmakuMaxClientMsgID {
		id = id[:danmakuMaxClientMsgID]
	}
	return id
}
