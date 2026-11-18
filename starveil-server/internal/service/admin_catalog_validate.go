// 后台资源表单的地址校验。
//
// 单独成文件：这些规则说明的是"运营填的字符串会被谁消费"（WebView、iframe、播放器），
// 和增删改查不是一类东西；放在 catalog 主文件里会把篇幅挤到硬上限。
package service

import (
	"fmt"
	"net/url"
	"strings"
)

// validateParseURL 校验解析模板地址。
//
// 这个地址最终会被客户端拼进 WebView 打开：后台填什么，用户的浏览器就加载什么。
// 所以只放行 http/https，且必须能解析出主机名——
// file: 读本机文件、javascript: 执行脚本、data: 载入内联 HTML，
// 任何一种都等于把设备交给一个后台表单。
// 文案要带原因（收到的是什么 scheme）：这是运营自己填错，说得清才改得对。
func validateParseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("解析地址格式不合法：%v", err)
	}
	// url.Parse 对 "pay.example.com/?url=" 这种漏写 scheme 的串不报错，只给空 scheme，
	// 拼进 WebView 会被当成相对路径，播不出来也看不出是地址写错了。
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("解析地址必须以 http:// 或 https:// 开头（收到的是 %q）", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("解析地址缺少主机名：%s", raw)
	}
	return nil
}
