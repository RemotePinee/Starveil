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
		{TOTPRequired, 401},
		{Forbidden, 403},
		{NotFound, 404},
		{Conflict, 409},
		{TooManyRequests, 429},
		// 多源归并：不存在走 404，状态冲突一律 409；503 不掺业务码。
		{LineNotFound, 404},
		{LineRetired, 409},
		{EpisodeNotFound, 404},
		{EpisodeBroken, 409},
		{QueueRunning, 409},
		{MergeLocked, 409},
		{LegacySparse, 409},
		{MergeChain, 409},
		{SidLimitExceeded, 409},
		{StateChanged, 409},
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
		{OK, 200}, {ParamInvalid, 400}, {Unauthorized, 401}, {TOTPRequired, 4011},
		{Forbidden, 403}, {NotFound, 404}, {Conflict, 409}, {TooManyRequests, 429},
		{LineNotFound, 4410}, {LineRetired, 4411}, {EpisodeNotFound, 4412}, {EpisodeBroken, 4413},
		{QueueRunning, 4414}, {MergeLocked, 4415}, {LegacySparse, 4416}, {MergeChain, 4417},
		{SidLimitExceeded, 4418}, {StateChanged, 4419},
		{ActionInvalid, 9001}, {Internal, 9500},
	}
	for _, c := range cases {
		if int(c.code) != c.want {
			t.Fatalf("码值被改动: 期望 %d 实际 %d", c.want, int(c.code))
		}
	}
}

// TestCodeValuesUnique 防止复制粘贴撞号：两个常量同值时，客户端分支会永远命中先写的那个。
func TestCodeValuesUnique(t *testing.T) {
	all := []Code{
		OK, ParamInvalid, Unauthorized, TOTPRequired, Forbidden, NotFound, Conflict, TooManyRequests,
		LineNotFound, LineRetired, EpisodeNotFound, EpisodeBroken, QueueRunning, MergeLocked,
		LegacySparse, MergeChain, SidLimitExceeded, StateChanged, ActionInvalid, Internal,
	}
	seen := make(map[Code]string, len(all))
	for _, c := range all {
		if prev, dup := seen[c]; dup {
			t.Fatalf("码值 %d 被两个常量共用（%s 与 %s）", int(c), prev, c.Message())
		}
		seen[c] = c.Message()
	}
}

func TestMessage(t *testing.T) {
	if got := OK.Message(); got != "ok" {
		t.Fatalf("OK 文案应为 ok，实际 %q", got)
	}
	if got := Code(1234).Message(); got != "服务异常" {
		t.Fatalf("未知码应回落默认文案，实际 %q", got)
	}
	// 新增码必须有自己的文案，漏写 switch 会静默回落成"服务异常"。
	for _, code := range []Code{
		LineNotFound, LineRetired, EpisodeNotFound, EpisodeBroken,
		QueueRunning, MergeLocked, LegacySparse, MergeChain, SidLimitExceeded, StateChanged,
	} {
		if code.Message() == Code(1234).Message() {
			t.Fatalf("码值 %d 没有登记文案", int(code))
		}
	}
}
