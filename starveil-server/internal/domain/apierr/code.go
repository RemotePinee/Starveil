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
	// ActionInvalid 未知 domain/action（路由层面拒绝）。
	ActionInvalid Code = 9001
	// Internal 服务端内部错误，对外不暴露细节。
	Internal Code = 9500
)

// Message 给出该码的默认文案。
func (c Code) Message() string {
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
	case ActionInvalid:
		return "接口不存在"
	default:
		return "服务异常"
	}
}

// HTTPStatus 把业务码映射到合适的 HTTP 状态；未列出的按 200 返回，
// 因为历史契约里有"HTTP 200 + code=900x"的写法，客户端只看壳。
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
	case ActionInvalid:
		// 路由层面拒绝：HTTP 也给 404，便于网关与日志区分"接口不存在"与"服务内部错"。
		return 404
	case TooManyRequests:
		return 429
	default:
		return 500
	}
}
