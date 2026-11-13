// Package transport 实现 HTTP 层：响应壳、中间件、v1.<domain>/<action> 分发。
package transport

import (
	"encoding/json"
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
)

// Envelope 是客户端解析的响应壳，字段名与顺序都不能改。
//
// `data` 允许为 null：客户端有多个接口就是按 null 处理的（评论发布、消息已读）。
type Envelope struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

// WriteJSON 输出一个响应壳。
//
// 统一在这里设置 Content-Type 与 no-store：登录、订单这类接口一旦被中间层缓存，
// 会把别人的登录态或订单状态发出去。
func WriteJSON(w http.ResponseWriter, status int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

// OK 成功响应。
func OK(w http.ResponseWriter, data any) {
	WriteJSON(w, http.StatusOK, Envelope{Code: int(apierr.OK), Msg: apierr.OK.Message(), Data: data})
}

// OKMsg 成功但需要自定义提示（`payTip` / `goldTip` 的文案就在 msg 里）。
func OKMsg(w http.ResponseWriter, msg string, data any) {
	WriteJSON(w, http.StatusOK, Envelope{Code: int(apierr.OK), Msg: msg, Data: data})
}

// Fail 失败响应；对外只给默认文案，真实原因进日志。
func Fail(w http.ResponseWriter, code apierr.Code) {
	WriteJSON(w, code.HTTPStatus(), Envelope{Code: int(code), Msg: code.Message(), Data: nil})
}

// FailMsg 失败但需要给用户看得懂的具体提示（例如"验证码不正确"）。
func FailMsg(w http.ResponseWriter, code apierr.Code, msg string) {
	WriteJSON(w, code.HTTPStatus(), Envelope{Code: int(code), Msg: msg, Data: nil})
}
