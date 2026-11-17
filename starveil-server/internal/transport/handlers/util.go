package handlers

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// parseFloat 解析金额；非法值按 0 处理（后续校验会拒绝 0）。
func parseFloat(raw string) float64 {
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// atoiDefault 解析整数，空串或非法值返回默认值（用于"全部"这类筛选）。
func atoiDefault(raw string, def int) int {
	if raw == "" {
		return def
	}
	v := atoi(raw)
	if v == 0 && raw != "0" {
		return def
	}
	return v
}

// errBadParam 是"参数非法"的内部哨兵：只有 handlers 包内部用，
// 对外统一翻成 400 + apierr.ParamInvalid 的默认文案。
//
// 用哨兵而不是把具体原因往上传：错误文案会经 msg 直接弹给用户，
// 而"nid 必须是 >= 0 的整数"这种话只有开发看得懂。
var errBadParam = errors.New("handlers: 参数非法")

// parseNonNegativeInt 解析可选的非负整数：空串当 0（缺参用默认值），
// 非数字或负数返回 errBadParam。
//
// 与 atoi 的区别就是这一点：atoi 把非法值也当 0，读 query 时会把 `nid=abc`
// 认成第一集，把弹幕画到另一集上而客户端毫无察觉。需要"非法就 400"的接口用这个。
func parseNonNegativeInt(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return 0, errBadParam
	}
	return v, nil
}

// parseNonNegativeFloat 解析可选的非负小数（秒）：空串当 0，非法返回 errBadParam。
//
// 弹幕时间点与 after_time 都带小数（客户端内部用毫秒），所以不能走 Atoi。
// Inf/NaN 要单独拦：strconv 认得 "inf"，而它写进 FLOAT 列会让整条 INSERT 失败。
func parseNonNegativeFloat(raw string) (float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, errBadParam
	}
	return v, nil
}

// parseRequiredInt 解析必填的非负整数：缺参与非数字一样算非法。
func parseRequiredInt(raw string) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, errBadParam
	}
	return parseNonNegativeInt(raw)
}

// parsePositiveInt 解析必填的正整数（0 也算非法），用于 vod_id 这类主键。
func parsePositiveInt(raw string) (int, error) {
	n, err := parseRequiredInt(raw)
	if err != nil || n <= 0 {
		return 0, errBadParam
	}
	return n, nil
}
