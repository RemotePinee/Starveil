package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// MergePreflight 计算合并计划：POST collect/merge/preflight
//
// body: {"target_vod_id":1,"merge_vod_ids":[2,3]}
//
// 只读：不写库、不取锁、不写审计。返回 sid 分配、各引用表搬运行数、冲突清单与
// 指纹；apply 时带上指纹，服务端在事务内重算，不一致返回 state_changed。
func (h *AdminCollect) MergePreflight(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TargetVodID int   `json:"target_vod_id"`
		MergeVodIDs []int `json:"merge_vod_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	plan, err := h.svc.MergePreflight(r.Context(), in.TargetVodID, in.MergeVodIDs)
	if err != nil {
		switch {
		case errors.Is(err, mysql.ErrNotFound):
			transport.Fail(w, apierr.NotFound)
		case errors.Is(err, mysql.ErrMergeBlocked):
			transport.FailMsg(w, apierr.Conflict, "作品不可合并（已删/已合并/legacy_sparse）")
		case errors.Is(err, mysql.ErrWeakMergeInput):
			transport.Fail(w, apierr.ParamInvalid)
		case errors.Is(err, service.ErrWeakInput):
			transport.Fail(w, apierr.ParamInvalid)
		default:
			failInternal(w, r, "合并预检失败", err)
		}
		return
	}
	transport.OK(w, plan)
}

// MergeApply 执行合并：POST collect/merge
//
// body: {"target_vod_id":1,"merge_vod_ids":[2],"fingerprint":"64hex","request_id":"uuid","operator":"name"}
//
// 闸门：队列必须已暂停且在途为 0（fail-closed：快照读失败也拒绝）；
// 随后 repo 在命名锁 + 事务里重算指纹，不一致返回 4419，冲突返回 409。
func (h *AdminCollect) MergeApply(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TargetVodID int    `json:"target_vod_id"`
		MergeVodIDs []int  `json:"merge_vod_ids"`
		Fingerprint string `json:"fingerprint"`
		RequestID   string `json:"request_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	if !h.mergeGate(w, r) {
		return
	}
	res, err := h.svc.MergeApply(r.Context(), in.TargetVodID, in.MergeVodIDs,
		in.Fingerprint, in.RequestID, operatorFrom(r))
	if err != nil {
		mergeApplyFailed(w, r, err)
		return
	}
	transport.OK(w, res)
}

// mergeGateGap 是两次在途判定之间的最小间隔；窗口 60s、心跳 10s，5s 足够抓住
// 「第一次读之后才注册」的 worker。
const mergeGateGap = 5 * time.Second

// mergeGate 是合并/拆分的共同闸门：暂停 + 两次在途为 0；任一 Redis 错误 fail-closed。
func (h *AdminCollect) mergeGate(w http.ResponseWriter, r *http.Request) bool {
	if h.queue == nil {
		transport.FailMsg(w, apierr.MergeLocked, "采集队列不可用，无法确认在途任务")
		return false
	}
	if ok, code, msg := mergePauseState(r, h); !ok {
		transport.FailMsg(w, code, msg)
		return false
	}
	return noInflight(w, r, h)
}

// noInflight 两次读取在途（间隔 mergeGateGap），并检查 DB running 兜底。
func noInflight(w http.ResponseWriter, r *http.Request, h *AdminCollect) bool {
	for i := 0; i < 2; i++ {
		snap, err := h.queue.InflightSnapshot(r.Context())
		if err != nil {
			transport.FailMsg(w, apierr.MergeLocked, "无法确认在途采集任务，已拒绝执行")
			return false
		}
		if snap.Count > 0 {
			transport.FailMsg(w, apierr.QueueRunning,
				fmt.Sprintf("仍有 %d 个在途采集任务（最老 %ds），请等待退出", snap.Count, snap.OldestSeconds))
			return false
		}
		if i == 0 {
			select {
			case <-r.Context().Done():
				return false
			case <-time.After(mergeGateGap):
			}
		}
	}
	running, err := h.svc.RunningJobs(r.Context(), 5)
	if err != nil {
		transport.FailMsg(w, apierr.MergeLocked, "无法确认运行中的采集任务，已拒绝执行")
		return false
	}
	if len(running) > 0 {
		transport.FailMsg(w, apierr.QueueRunning,
			fmt.Sprintf("数据库仍有 %d 个运行中的采集任务，请先停止/中断", len(running)))
		return false
	}
	ok, code, msg := mergePauseState(r, h)
	if !ok {
		transport.FailMsg(w, code, msg)
	}
	return ok
}

// mergePauseState 严格读暂停位：Redis 错误 fail-closed。
func mergePauseState(r *http.Request, h *AdminCollect) (bool, apierr.Code, string) {
	paused, err := h.queue.PauseState(r.Context())
	if err != nil {
		return false, apierr.MergeLocked, "无法确认暂停状态，已拒绝执行"
	}
	if !paused {
		return false, apierr.QueueRunning, "请先暂停采集队列再操作"
	}
	return true, apierr.OK, ""
}

// mergeApplyFailed 把合并错误映射到业务码（blockers 走具体 4416/4418）。
func mergeApplyFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case isBlocker(err):
		transport.FailMsg(w, blockerCode(err), "合并计划存在硬阻断，请按 blockers 处理")
	case errors.Is(err, mysql.ErrMergeStateChanged):
		transport.FailMsg(w, apierr.StateChanged, "数据已变化，请重新预检")
	case errors.Is(err, mysql.ErrMergeBusy):
		transport.FailMsg(w, apierr.MergeLocked, "另一个合并正在进行，请稍后重试")
	case errors.Is(err, mysql.ErrMergeBlocked):
		transport.FailMsg(w, apierr.Conflict, "作品不可合并（已删/已合并/legacy_sparse）")
	case errors.Is(err, mysql.ErrWeakMergeInput), errors.Is(err, service.ErrWeakInput):
		transport.Fail(w, apierr.ParamInvalid)
	case errors.Is(err, mysql.ErrNotFound):
		transport.Fail(w, apierr.NotFound)
	default:
		failInternal(w, r, "合并执行失败", err)
	}
}

// MergeSplit 拆分一次合并：POST collect/merge/split {"merge_id":1,"operator":"name"}
//
// 结构还原（线路/剧集/绑定），归档的收藏/进度/解锁等插回源作品；
// 存活行留在目标；目标线路留 retired 墓碑保持 sid 稠密。
func (h *AdminCollect) MergeSplit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MergeID int64 `json:"merge_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	if !h.mergeGate(w, r) {
		return
	}
	id, err := h.svc.MergeSplit(r.Context(), in.MergeID, operatorFrom(r))
	if err != nil {
		switch {
		case errors.Is(err, mysql.ErrMergeChain):
			transport.Fail(w, apierr.MergeChain)
		case errors.Is(err, mysql.ErrAlreadySplit):
			transport.FailMsg(w, apierr.Conflict, "该合并已拆分")
		case errors.Is(err, mysql.ErrNotFound):
			transport.Fail(w, apierr.NotFound)
		case errors.Is(err, mysql.ErrMergeBusy):
			transport.FailMsg(w, apierr.MergeLocked, "另一个合并正在进行，请稍后重试")
		case errors.Is(err, mysql.ErrWeakMergeInput), errors.Is(err, service.ErrWeakInput):
			transport.Fail(w, apierr.ParamInvalid)
		default:
			failInternal(w, r, "拆分失败", err)
		}
		return
	}
	transport.OK(w, map[string]int{"vod_id": id})
}

// MergeCandidates 列出归并候选：GET collect/merge-candidates?kind=&status=&page=&limit=
func (h *AdminCollect) MergeCandidates(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.MergeCandidates(r.Context(), q.Get("kind"), q.Get("status"),
		atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "候选列表查询失败", err)
		return
	}
	transport.OK(w, out)
}

// MergeAudits 列出合并记录：GET collect/merge-audits?page=&limit=
//
// 审计页的「撤销拆分」按行操作，merge_id 就是 vod_merge_log.id（一次 target<-merged 记录）。
func (h *AdminCollect) MergeAudits(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.MergeAudits(r.Context(), atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "合并审计查询失败", err)
		return
	}
	transport.OK(w, out)
}

// RejectMergeCandidate 驳回候选：POST collect/merge-candidates/reject
// body {"id":1,"reason":"其实是两部剧","operator":"name"}
// 只允许 pending→rejected；非 pending 返回 4419（state_changed）。
func (h *AdminCollect) RejectMergeCandidate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int64  `json:"id"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	if err := h.svc.RejectMergeCandidate(r.Context(), in.ID, in.Reason, operatorFrom(r)); err != nil {
		switch {
		case errors.Is(err, mysql.ErrCandidateNotPending):
			transport.Fail(w, apierr.StateChanged)
		case errors.Is(err, mysql.ErrNotFound):
			transport.Fail(w, apierr.NotFound)
		case errors.Is(err, service.ErrWeakInput):
			transport.Fail(w, apierr.ParamInvalid)
		default:
			failInternal(w, r, "驳回候选失败", err)
		}
		return
	}
	transport.OK(w, map[string]bool{"ok": true})
}

// isBlocker 判断是否为带机器码的硬阻断错误。
func isBlocker(err error) bool {
	var e *mysql.MergeBlockerError
	return errors.As(err, &e)
}

// blockerCode 把阻断码映射到具体业务码：legacy_sparse→4416，sid_limit→4418，其余 409。
func blockerCode(err error) apierr.Code {
	var e *mysql.MergeBlockerError
	if !errors.As(err, &e) {
		return apierr.Conflict
	}
	for _, c := range e.Codes {
		switch c {
		case "legacy_sparse":
			return apierr.LegacySparse
		case "sid_limit_exceeded":
			return apierr.SidLimitExceeded
		}
	}
	return apierr.Conflict
}

// RenumberVod 把 legacy_sparse 作品的 sid 压成 0..n-1：POST collect/renumber {"vod_id":1}
//
// 与合并共用队列闸门；内部用临时 vod_id=0 绕过 uk_ep 的约束，四张表同一事务。
func (h *AdminCollect) RenumberVod(w http.ResponseWriter, r *http.Request) {
	var in struct {
		VodID int `json:"vod_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	if !h.mergeGate(w, r) {
		return
	}
	res, err := h.svc.RenumberVod(r.Context(), in.VodID)
	if err != nil {
		switch {
		case errors.Is(err, mysql.ErrAlreadyDense):
			transport.FailMsg(w, apierr.Conflict, "线路号已稠密，无需重排")
		case errors.Is(err, mysql.ErrNotFound):
			transport.Fail(w, apierr.NotFound)
		case errors.Is(err, mysql.ErrMergeBusy):
			transport.FailMsg(w, apierr.MergeLocked, "另一个重排/合并正在进行")
		case errors.Is(err, mysql.ErrWeakMergeInput), errors.Is(err, service.ErrWeakInput):
			transport.Fail(w, apierr.ParamInvalid)
		default:
			failInternal(w, r, "重排线路失败", err)
		}
		return
	}
	transport.OK(w, res)
}
