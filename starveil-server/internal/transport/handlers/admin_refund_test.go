package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
)

// 后台退款的错误分流。
//
// 这条路上有两类"不是 500"的失败，混在一起就丢信息：
//   - 平台拒绝过 / 本地没核对流水 → 400 + 一句操作指令（运营照做就能继续）；
//   - 平台已受理、本地落账失败 → 409 + 单号（钱已经离开平台，本地还停在 requested）。
//
// 特别是 409：回成 500 时前端只剩一句"发起退款失败"，而这张单此后没有任何
// 可点的按钮（确认只给可确认的状态放行），等于把这个入口整个丢掉。

// TestSettleFailedReplyKeepsRefundNo：409 回包必须带单号、状态与原因。
func TestSettleFailedReplyKeepsRefundNo(t *testing.T) {
	rec := httptest.NewRecorder()
	res := service.RefundResult{
		RefundNo: "RF-20261117000001", Status: mysql.RefundRequested,
		PlatformMsg: "平台已受理但本地未落账，请先到商户后台核对流水，再点确认",
	}
	err := fmt.Errorf("%w: mysql: dial tcp 10.0.0.1:3306", service.ErrRefundSettleFailed)
	if !settleFailedReply(rec, res, err) {
		t.Fatal("落账失败必须由这条分支处理，不能落到 500")
	}
	if rec.Code != http.StatusConflict {
		t.Fatalf("应回 409，实际 %d", rec.Code)
	}
	var env struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			RefundNo string `json:"refund_no"`
			Status   string `json:"status"`
			Reason   string `json:"reason"`
		} `json:"data"`
	}
	if e := json.Unmarshal(rec.Body.Bytes(), &env); e != nil {
		t.Fatalf("回包不是合法 JSON: %v", e)
	}
	if env.Code != int(apierr.Conflict) {
		t.Fatalf("业务码应为 409，实际 %d", env.Code)
	}
	if env.Data.RefundNo != "RF-20261117000001" || env.Data.Status != mysql.RefundRequested {
		t.Fatalf("回包必须带单号与 requested 状态，实际 %+v", env.Data)
	}
	if strings.TrimSpace(env.Data.Reason) == "" {
		t.Fatal("回包要带一句原因，运营才知道下一步做什么")
	}
}

// TestSettleFailedReplyIgnoresOtherErrors：别的失败照旧走 500 分支。
//
// 只认这一个哨兵：把"任何错误都回 409"会让真正的故障（连不上库）变成
// "数据已变更"，运营以为是状态问题，反复重试也没人去看日志。
func TestSettleFailedReplyIgnoresOtherErrors(t *testing.T) {
	for _, err := range []error{nil, fmt.Errorf("service: 退款列表失败: %w", mysql.ErrNotFound)} {
		rec := httptest.NewRecorder()
		res := service.RefundResult{RefundNo: "RF-1", Status: mysql.RefundRequested}
		if settleFailedReply(rec, res, err) {
			t.Fatalf("非落账失败不该走 409，err=%v", err)
		}
		if rec.Body.Len() != 0 || rec.Code != http.StatusOK {
			t.Fatalf("不该写响应，实际 code=%d body=%q", rec.Code, rec.Body.String())
		}
	}
}
