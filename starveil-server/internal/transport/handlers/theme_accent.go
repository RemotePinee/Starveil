package handlers

// themeAccent 把后台 `app_theme_ui` 映射成服务端渲染页可直接写进 CSS 变量的颜色。
//
// 只映射固定枚举，不把配置值原样拼进 style：配置是运营可改的文本，原样拼接
// 等于把 CSS 注入口交给后台表单。Web SPA 的皮肤表在 tokens.css，这里保持同一组值。
func themeAccent(code string) string {
	switch themeCode(code) {
	case "1":
		return "#b4b4b4"
	case "2":
		return "#ffb020"
	case "3":
		return "#ff679a"
	case "4":
		return "#7c5cff"
	case "5":
		return "#03a9f4"
	default:
		return "#25cee8"
	}
}

// themeCode 把后台配置归一成 CSS 里已存在的皮肤编号；未知值一律回到 0。
func themeCode(code string) string {
	switch code {
	case "1", "2", "3", "4", "5":
		return code
	default:
		return "0"
	}
}
