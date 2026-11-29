// Package apierr 定义对外错误码。
//
// 码值是**契约**：客户端按 `code` 分支（401 跳登录、403 禁用、900x 视为服务端异常），
// 所以只允许新增，不允许改已有值。HTTP 状态码单独给，二者不强制一致（历史契约如此）。
package apierr

import "errors"

// ErrBadRoute 表示请求路径不符合 `v1.<domain>/<action>` 形态。
var ErrBadRoute = errors.New("apierr: 非法路由")

// Code 是响应壳里的业务码。
type Code int

const (
	// OK 成功。
	OK Code = 200
	// ParamInvalid 参数缺失或非法。
	ParamInvalid Code = 400
	// Unauthorized 未登录 / 登录态失效（客户端据此弹登录）。
	Unauthorized Code = 401
	// TOTPRequired 后台口令已通过，但账号启用了两步验证，需要提交动态码。
	TOTPRequired Code = 4011
	// Forbidden 已登录但无权限（含封禁）。
	Forbidden Code = 403
	// NotFound 资源不存在。
	NotFound Code = 404
	// Conflict 客户端看到的价格/状态已过时，刷新后重试（下单价格校验用）。
	Conflict Code = 409
	// TooManyRequests 触发限流。
	TooManyRequests Code = 429
	// LineNotFound 播放线路不存在（sid 不在该作品的 vod_line 里）。
	LineNotFound Code = 4410
	// LineRetired 线路已人工下线；客户端应提示换线路，而不是重试。
	LineRetired Code = 4411
	// EpisodeNotFound 线路正常但该集号没有记录。
	EpisodeNotFound Code = 4412
	// EpisodeBroken 该集存在但状态不可播（源站失效/待修复）。
	EpisodeBroken Code = 4413
	// QueueRunning 采集队列有在途任务，合并/拆分需先暂停并等在途清零。
	QueueRunning Code = 4414
	// MergeLocked 合并锁被另一个操作占用，或依赖不可用时的 fail-closed 结果。
	MergeLocked Code = 4415
	// LegacySparse 作品是存量稀疏 sid，未重排前禁止合并。
	LegacySparse Code = 4416
	// MergeChain 目标作品已被二次合并，这段合并链不能再单独拆。
	MergeChain Code = 4417
	// SidLimitExceeded 追加线路会超过 sid 上限（200）。
	SidLimitExceeded Code = 4418
	// StateChanged dry_run 之后数据发生变化，apply 拒绝执行，需重新预览。
	StateChanged Code = 4419
	// ActionInvalid 未知 domain/action（路由层面拒绝）。
	ActionInvalid Code = 9001
	// Internal 服务端内部错误，对外不暴露细节。
	Internal Code = 9500
)

// Message 给出该码的默认文案。
//
// 4410-4419 的文案只给客户端兜底；真正的用户提示（换线路/换集）由客户端按码决定，
// 服务端不要在这里写操作指引。
func (c Code) Message() string { //nolint:cyclop // 纯错误码文案表：一码一行便于和契约对照，无嵌套分支
	switch c {
	case OK:
		return "ok"
	case ParamInvalid:
		return "参数错误"
	case Unauthorized:
		return "请先登录"
	case TOTPRequired:
		return "请输入动态验证码"
	case Forbidden:
		return "无权限"
	case NotFound:
		return "资源不存在"
	case Conflict:
		return "数据已变更"
	case TooManyRequests:
		return "请求过于频繁"
	case LineNotFound:
		return "线路不存在"
	case LineRetired:
		return "线路已下线"
	case EpisodeNotFound:
		return "剧集不存在"
	case EpisodeBroken:
		return "该集暂不可播"
	case QueueRunning:
		return "采集任务正在运行"
	case MergeLocked:
		return "合并操作被占用"
	case LegacySparse:
		return "存量稀疏线路需先重排"
	case MergeChain:
		return "合并链已变化，不能拆分"
	case SidLimitExceeded:
		return "线路数已达上限"
	case StateChanged:
		return "数据已变化，请重新预览"
	case ActionInvalid:
		return "接口不存在"
	default:
		return "服务异常"
	}
}

// HTTPStatus 把业务码映射到合适的 HTTP 状态；未列出的按 200 返回，
// 因为历史契约里有"HTTP 200 + code=900x"的写法，客户端只看壳。
//
// 4410-4419 只用 404/409 两档：404=不存在，409=状态冲突（含队列/锁/稀疏/链/上限/漂移）。
// 503 留给依赖不可用（由 Internal 或中间件决定），不掺业务码，避免客户端进全局不可用态。
func (c Code) HTTPStatus() int {
	switch c {
	case OK:
		return 200
	case ParamInvalid:
		return 400
	case Unauthorized:
		return 401
	case TOTPRequired:
		return 401
	case Forbidden:
		return 403
	case NotFound:
		return 404
	case Conflict:
		// 409 而不是 400：网关与客户端据此知道"参数没错，是数据变了"，
		// 下单页可以提示刷新价目表，而不是让用户重填表单。
		return 409
	case LineNotFound, EpisodeNotFound:
		return 404
	case LineRetired, EpisodeBroken, QueueRunning, MergeLocked, LegacySparse, MergeChain,
		SidLimitExceeded, StateChanged:
		return 409
	case ActionInvalid:
		// 路由层面拒绝：HTTP 也给 404，便于网关与日志区分"接口不存在"与"服务内部错"。
		return 404
	case TooManyRequests:
		return 429
	default:
		return 500
	}
}
