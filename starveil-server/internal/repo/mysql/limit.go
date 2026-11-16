package mysql

// 后台列表的兜底上限。
//
// 后台这些表格页（轮播、快捷入口、直播、专题、消息、版本、分类）没有翻页控件，
// 接口原本一次返回全表：运营误配、或采集写进一批脏数据时，响应体没有上界，
// 后台页面会被拖死，DB 端也白扫一遍。
//
// 取值口径：
//   - 默认 100 条：正常后台的配置量远小于这个数（轮播十来条、分类几十条）。
//   - 上限 500 条：调用方将来透传 ?limit= 时不允许突破。没有翻页就意味着给多大
//     都能被一次请求吃满，所以必须有个硬顶。
//   - 传 0 或负数按默认值处理（handler 解析失败时的零值）。
//
// 仍在服务的 ListXxx(ctx) 保持原签名（service 侧的接口就写死了 ctx），内部一律走
// ListXxxLimit(ctx, adminListDefaultLimit)；要显式控制条数的方法见各自的 *Limit 版本。
const (
	adminListDefaultLimit = 100
	adminListMaxLimit     = 500
)

// adminListLimit 把调用方给的条数收敛到 [1, adminListMaxLimit]，未给时用默认值。
func adminListLimit(limit int) int {
	if limit <= 0 {
		return adminListDefaultLimit
	}
	if limit > adminListMaxLimit {
		return adminListMaxLimit
	}
	return limit
}
