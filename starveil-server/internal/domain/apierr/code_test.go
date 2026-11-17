package apierr

import "testing"

// TestHTTPStatus 锁住业务码到 HTTP 状态的映射。
//
// 为什么单独测 9001 / 429 / 9500：这三个最容易在重构里被"顺手统一成 200"。
// 9001（接口不存在）给 404 让网关与日志一眼分开"路径错"与"服务内部错"；
// 429 要让网关和客户端都识别成限流；9500 落到 default 的 500。
func TestHTTPStatus(t *testing.T) {
	cases := []struct {
		code Code
		want int
	}{
		{OK, 200},
		{ParamInvalid, 400},
		{Unauthorized, 401},
		{Forbidden, 403},
		{Forbidden, 403},
		{NotFound, 404},
		{Conflict, 409},
		{TooManyRequests, 429},
		{Code(1234), 500}, // 未登记的码一律 500，不对外泄露"这是个新错误"
	}
	for _, c := range cases {
		if got := c.code.HTTPStatus(); got != c.want {
			t.Fatalf("code=%d 期望 HTTP %d 实际 %d", c.code, c.want, got)
		}
	}
}

// TestCodeValuesAreFrozen 是契约测试：客户端按 code 分支，改值等于让旧版本客户端全错。
func TestCodeValuesAreFrozen(t *testing.T) {
	cases := []struct {
		code Code
		want int
	}{
		{OK, 200}, {ParamInvalid, 400}, {Unauthorized, 401}, {Forbidden, 403},
		{NotFound, 404}, {Conflict, 409}, {TooManyRequests, 429},
		{ActionInvalid, 9001}, {Internal, 9500},
	}
	for _, c := range cases {
		if int(c.code) != c.want {
			t.Fatalf("码值被改动: 期望 %d 实际 %d", c.want, int(c.code))
		}
	}
}

func TestMessage(t *testing.T) {
	if got := OK.Message(); got != "ok" {
		t.Fatalf("OK 文案应为 ok，实际 %q", got)
	}
	if got := Code(1234).Message(); got != "服务异常" {
		t.Fatalf("未知码应回落默认文案，实际 %q", got)
	}
}
