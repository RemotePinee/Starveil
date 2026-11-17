package mysql

// 弹幕状态值：1 正常可见 / 0 待审或屏蔽（沿用历史列语义，表已不与 macCMS 同步）。
//
// 待审与屏蔽共用一个值（后台"屏蔽"就是把 1 改回 0），这一点从旧表继承而来，
// 客户端与后台都按 0/1 判断，改不动。两个常量各有名字是为了让调用点读得出
// 意图：写入是"待审"，审核是"放行"。
//
// 可见性条件（danmakuVisibleSQL）与读写语句一起在 client_ops.go：它要跟列表、
// 计数共用同一段，单独放这里反而容易被人复制成第二份。
const (
	// DanmakuStatusPending 待审 / 屏蔽（不可见）。
	DanmakuStatusPending = 0
	// DanmakuStatusPublished 过审可见。
	DanmakuStatusPublished = 1
)

// 弹幕类型，与 0011 里 danmaku_type 的列注释一致：0 滚动 / 1 顶部 / 2 底部。
//
// 枚举定义放在数据层而不是 transport：写入（AddDanmaku 的兜底）与取参
// （v1.danmu/add 的 400 判定）必须用同一个上界，各写一份迟早会一边放行
// 一边兜底，客户端就在"发得出去但显示成滚动"之间摇摆。
//
// 只有三档的原因：顶部与底部在画面上是**停住**的，客户端的排版逻辑按
// 这三档写死。多一档既画不出来，也没人能在审核页里认出来。
const (
	// DanmakuTypeScroll 滚动弹幕，也是缺省值（老客户端不发 type）。
	DanmakuTypeScroll = 0
	// DanmakuTypeTop 顶部固定。
	DanmakuTypeTop = 1
	// DanmakuTypeBottom 底部固定。
	DanmakuTypeBottom = 2
)
