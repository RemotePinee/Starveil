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
