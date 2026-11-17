package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminReconcile 是支付日对账的后台处理器：看差异、手动跑一次。
//
// 读侧（差异列表）只需要仓库，写侧（跑对账）需要支付服务——两者分开注入，
// 是因为差异列表在未配置支付的部署上也该能看（历史差异仍然存在），
// 而对账本身必须有商户参数才能向平台查单。
type AdminReconcile struct {
	svc  *service.PaymentService
	diff DiffLister
}

// DiffLister 是差异列表需要的只读能力，由 *mysql.AccountRepo 实现。
//
// 用接口而不是直接写 *mysql.AccountRepo：后台处理器不该被具体仓库实现绑死，
// 也便于装配里换成带缓存的实现。
type DiffLister interface {
	ReconcileDiffs(ctx context.Context, f mysql.ReconcileDiffFilter) ([]mysql.ReconcileDiffRow, int, error)
}

// NewAdminReconcile 构造处理器；svc 为 nil 表示未配置支付（只能查列表，不能跑）。
func NewAdminReconcile(svc *service.PaymentService, diff DiffLister) *AdminReconcile {
	return &AdminReconcile{svc: svc, diff: diff}
}

// ListDiffs 差异列表：GET reconcile?day=2026-11-16&kind=missing_paid&page=1&limit=20。
//
// day 与 kind 都可不传：不传 day 看全部历史，不传 kind 看全部类型。
// 先看"哪类问题最多"再点进某一天，是运营处置这类账的实际顺序。
func (h *AdminReconcile) ListDiffs(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.diff == nil {
		transport.Fail(w, apierr.Internal)
		return
	}
	q := r.URL.Query()
	day := q.Get("day")
	if _, err := parseDiffDay(day); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "day 需为 YYYY-MM-DD")
		return
	}
	kind := q.Get("kind")
	if kind != "" && !mysql.ValidDiffKind(kind) {
		transport.FailMsg(w, apierr.ParamInvalid, "kind 取值非法")
		return
	}
	list, total, err := h.diff.ReconcileDiffs(r.Context(), mysql.ReconcileDiffFilter{
		Day: day, Kind: kind, Page: atoi(q.Get("page")), Limit: atoi(q.Get("limit")),
	})
	if err != nil {
		failInternal(w, r, "对账差异列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// RunReconcile 手动跑一天的对账：{day:"2026-11-16"}，day 为空按昨天。
//
// 同步执行：查单是串行 HTTP，一天的正常单量几十秒内跑完，返回 {checked, diffs, remaining}
// 比"丢进队列再回来翻日志"少一整条异步链路。批量由服务层夹取，
// 后台多发几个请求也不会把平台接口打穿——重跑本身幂等（uk_order_day_kind）。
//
// remaining 为 true 表示这一天超过单批上限（2000 单）没核完：把响应里的 after_id
// 当成下一次请求的入参再点一次，就能接着核后面的单；不带 after_id 则从当天第一条
// 开始（重跑幂等，uk_order_day_kind 保证差异不会重复）。
// 忽略 remaining 是 P1-6 的老毛病：把被截断的一天当成已核完，剩下的单再没人看。
func (h *AdminReconcile) RunReconcile(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.svc == nil {
		transport.FailMsg(w, apierr.Internal, "支付未配置，无法对账")
		return
	}
	var in struct {
		Day string `json:"day"`
		// AfterID 是续跑游标，取上一次响应的 after_id；0 = 从当天第一条开始。
		AfterID int64 `json:"after_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	day, err := parseDiffDay(in.Day)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "day 需为 YYYY-MM-DD")
		return
	}
	// 空 day 默认昨天：昨天的账才是完整的，今天还在收单的过程中。
	if in.Day == "" {
		day = time.Now().AddDate(0, 0, -1)
	}
	res, err := h.svc.DailyReconcile(r.Context(), day, 0, in.AfterID)
	if err != nil {
		failInternal(w, r, "日对账失败", err)
		return
	}
	transport.OK(w, map[string]any{
		"checked": res.Checked, "diffs": res.Diffs,
		"remaining": res.Remaining, "after_id": res.AfterID,
	})
}

// parseDiffDay 解析 YYYY-MM-DD（本地时区）；空串返回零值日期，表示"不按天过滤"。
func parseDiffDay(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	return time.ParseInLocation("2006-01-02", raw, time.Local)
}
