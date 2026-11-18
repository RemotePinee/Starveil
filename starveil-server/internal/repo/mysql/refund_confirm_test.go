package mysql

import (
	"errors"
	"strings"
	"testing"
)

// 退款落账状态机的逐分支断言。
//
// 不连库：这条判断是纯函数，也正因为纯才值得钉死——它错一次就是
// "钱一分没退、会员天数却被扣回"，而这种错在编译、联调、甚至真退一笔
// 小额单时都不会报错，只有用户来投诉才会暴露。

// TestConfirmGateStateMachine 是 confirmGate 的完整状态表。
//
// 四行结论：
//   - failed 拒绝，且平台回包也不认（钱没退，任何来源都不能推成成功）；
//   - requested 人工确认必须带流水号，平台回包可以不带；
//   - processing / success 放行；
//   - 库里的脏状态一律拒绝，不从"其余都能确认"的默认分支里漏过去。
func TestConfirmGateStateMachine(t *testing.T) {
	cases := []struct {
		name       string
		status     string
		byPlatform bool
		tradeNo    string
		wantReason string
	}{
		{"失败的单必须先重新发起", RefundFailed, false, "", "重新发起"},
		{"失败的单连平台回包也不认", RefundFailed, true, "", "重新发起"},
		{"失败的单带了流水号也不行", RefundFailed, false, "PT-1", "重新发起"},
		{"请求中缺流水号", RefundRequested, false, "", "核对流水"},
		{"请求中流水号只有空白", RefundRequested, false, "   ", "核对流水"},
		{"请求中带流水号", RefundRequested, false, "PT-1", ""},
		{"请求中平台回包确认", RefundRequested, true, "", ""},
		{"处理中", RefundProcessing, false, "", ""},
		{"已成功（幂等重放）", RefundSuccess, false, "", ""},
		{"脏状态不放行", "refunded_by_bank", false, "", "状态异常"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := confirmGate(c.status, c.byPlatform, c.tradeNo)
			if c.wantReason == "" {
				if err != nil {
					t.Fatalf("应放行，实际 %v", err)
				}
				return
			}
			if !errors.Is(err, ErrRefundNotConfirmable) {
				t.Fatalf("拒绝必须是 ErrRefundNotConfirmable，实际 %v", err)
			}
			if !strings.Contains(err.Error(), c.wantReason) {
				t.Fatalf("原因应包含 %q，实际 %q", c.wantReason, err.Error())
			}
		})
	}
}

// TestRefundDoneMsgCarriesTradeNo 锁住"流水号进 platform_msg"的形状。
//
// 为什么先塞 platform_msg 而不是加列：加列要迁移（编号归别人），而这个字段
// 本来就是"平台侧凭据 / 原话"。格式必须固定成 trade_no=<x>，将来回填才有依据。
// 没有人工流水号时保留平台原话——它解释了这张单为什么在 processing 停过。
func TestRefundDoneMsgCarriesTradeNo(t *testing.T) {
	if got := refundDoneMsg(" PT-9 ", ""); got != "trade_no=PT-9" {
		t.Fatalf("流水号应写成 trade_no=<x>，实际 %q", got)
	}
	if got := refundDoneMsg("", "平台已受理"); got != "平台已受理" {
		t.Fatalf("没有流水号要保留平台原话，实际 %q", got)
	}
	long := strings.Repeat("长", 400)
	got := refundDoneMsg(long, "")
	if n := len([]rune(got)); n > refundMsgMax {
		t.Fatalf("超长流水号要按 rune 截断到 %d，实际 %d", refundMsgMax, n)
	}
}

// TestConfirmWritesPlatformMsg 锁住落账语句真的写 platform_msg。
//
// 流水号跟着 success 一起落库，事后才有人能证明这次确认核对过平台流水；
// 锁内必须一并读出旧值，否则没流水号的那次确认会把平台原话清空。
func TestConfirmWritesPlatformMsg(t *testing.T) {
	for _, want := range []string{"status = 'success'", "platform_msg = ?", "operator = ?", "updated_at = ?"} {
		if !strings.Contains(markRefundDoneSQL, want) {
			t.Fatalf("落账语句缺少 %q\n%s", want, markRefundDoneSQL)
		}
	}
	if !strings.Contains(lockRefundSQL, "platform_msg") {
		t.Fatalf("锁内必须一并读出平台原话，否则会把它清空:\n%s", lockRefundSQL)
	}
}
