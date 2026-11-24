package mysql

// 弹幕状态值：0 待审 / 1 已通过（可见）/ 2 已拒绝。
//
// 为什么把"拒绝"独立成 2：旧表把"待审"和"屏蔽"挤在同一个 0 上，
// 后台无法回答"这条是还没审、还是已经被驳回"，对一条待审弹幕点"屏蔽"
// 只是把 0 再写成 0（空操作）。现在三态各自有明确含义：
// - 0 待审：新写入，作者本人可见，其他人看不到；
// - 1 已通过：所有人可见；
// - 2 已拒绝：审核结论是不放行，连作者也看不到（不会再出现在任何列表里）。
//
// 可见性条件（danmakuVisibleSQL）在 client_ops.go：它要跟列表、计数共用同一段，
// 单独放这里反而容易被人复制成第二份。
const (
	// DanmakuStatusPending 待审：新写入的弹幕，除作者本人外谁都看不到。
	DanmakuStatusPending = 0
	// DanmakuStatusPublished 已通过：所有人可见。
	DanmakuStatusPublished = 1
	// DanmakuStatusRejected 已拒绝：不通过审核，任何人（含作者）都看不到。
	DanmakuStatusRejected = 2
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
