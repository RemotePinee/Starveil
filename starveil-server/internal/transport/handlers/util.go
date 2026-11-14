package handlers

import "strconv"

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
