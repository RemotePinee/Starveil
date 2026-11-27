package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// 批量入队：把一个源按「分类」或按「页码区间」拆成多条任务。
//
// 为什么需要：源站单页要 14~28 秒（越深越慢），而并发只有把任务拆开才有意义。
// 手工对着 89 个分类一个个点、或者算页码区间，运营根本做不了；
// 而两条任务采同一段页码会互相 upsert 同一批片，直接撞死锁。
//
// 两条路都只负责"拆 + 入队"，不碰采集逻辑本身：
//   - 按分类：每个源分类一条任务，天然不重叠（t 参数各翻各的）；
//   - 按区间：把 [from, to] 均分成 N 段，每段一条任务（PageFrom + Pages）。

// EnqueueByTypes 按源站分类批量入队：POST {source_id, pages, recent_hours, type_ids?}
//
// type_ids 为空表示"该源的全部分类"。pages 是每个分类翻几页，0 表示翻到源站末尾。
func (h *AdminCollect) EnqueueByTypes(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	var in struct {
		SourceID    int   `json:"source_id"`
		Pages       int   `json:"pages"`
		RecentHours int   `json:"recent_hours"`
		TypeIDs     []int `json:"type_ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	src, ok := h.batchSource(w, r, in.SourceID)
	if !ok {
		return
	}
	// 二选一：另一套拆法还在排队或运行中就不许再入，否则同一批片会被两套任务重复扫
	if !h.guardSplitMode(w, r, in.SourceID, collect.SplitModeTypes) {
		return
	}
	if in.Pages < 0 || in.Pages > collect.MaxPagesPerJob {
		in.Pages = 0
	}

	typeIDs := in.TypeIDs
	if len(typeIDs) == 0 {
		types, err := h.fetcher.FetchTypes(r.Context(), src.APIURL, src.APIType, src.CollectParam)
		if err != nil {
			transport.FailMsg(w, apierr.ParamInvalid, "拉取源站分类失败："+err.Error())
			return
		}
		for _, t := range types {
			if int(t.ID) > 0 {
				typeIDs = append(typeIDs, int(t.ID))
			}
		}
	}
	if len(typeIDs) == 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "没有可入队的分类")
		return
	}

	queued := 0
	for _, tid := range typeIDs {
		job := h.newJob(src, in.RecentHours, 1, in.Pages, collect.SplitModeTypes)
		job.SourceTypeID = tid
		if err := h.queue.Enqueue(job); err != nil {
			failInternal(w, r, "入队失败", err)
			return
		}
		queued++
	}
	/*
	 * 不在这里清断点。
	 *
	 * 断点是「按采集源」存的一条：批量入队时清掉，会把正在跑的大分类（红果·漫剧
	 * 要 1.9 万页）之前的进度一起抹掉，下一次又从第 1 页开始 —— 表现出来就是
	 * "按分类永远跑不完"。只有单条手动采集（明确要重来）才清。
	 */
	transport.OKMsg(w, "已按分类入队", map[string]any{"queued": queued, "type_ids": typeIDs})
}

// EnqueueRange 按页码区间分片入队：POST {source_id, page_from, page_to, shards, recent_hours}
//
// 每片一条任务，PageFrom 与 Pages 精确切开，两片不会碰到同一页。
func (h *AdminCollect) EnqueueRange(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	var in struct {
		SourceID    int `json:"source_id"`
		PageFrom    int `json:"page_from"`
		PageTo      int `json:"page_to"`
		Shards      int `json:"shards"`
		RecentHours int `json:"recent_hours"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	src, ok := h.batchSource(w, r, in.SourceID)
	if !ok {
		return
	}
	if !h.guardSplitMode(w, r, in.SourceID, collect.SplitModeRange) {
		return
	}
	from := in.PageFrom
	if from < 1 {
		from = 1
	}
	to := in.PageTo
	if to < from {
		transport.FailMsg(w, apierr.ParamInvalid, "结束页要不小于起始页")
		return
	}
	if to-from+1 > collect.MaxPagesPerJob {
		transport.FailMsg(w, apierr.ParamInvalid, "区间超过单任务上限，请缩小范围或增加分片")
		return
	}
	shards := in.Shards
	if shards < 1 {
		shards = 1
	}
	if shards > 8 {
		shards = 8 // 与 collect_supervisor 的 maxConcurrency 对齐，再多也跑不满
	}

	total := to - from + 1
	size := (total + shards - 1) / shards
	queued := 0
	for start := from; start <= to; start += size {
		end := start + size - 1
		if end > to {
			end = to
		}
		job := h.newJob(src, in.RecentHours, start, end-start+1, collect.SplitModeRange)
		if err := h.queue.Enqueue(job); err != nil {
			failInternal(w, r, "入队失败", err)
			return
		}
		queued++
	}
	// 同上：区间入队不清断点，避免把别的任务进度一起抹掉
	transport.OKMsg(w, "已按区间分片入队", map[string]any{
		"queued": queued, "page_from": from, "page_to": to, "shard_size": size,
	})
}

// batchSource 取采集源并校验；失败时已经写过响应。
func (h *AdminCollect) batchSource(w http.ResponseWriter, r *http.Request, sourceID int) (*mysql.CollectSourceRow, bool) {
	if sourceID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少 source_id")
		return nil, false
	}
	src, err := h.svc.SourceByID(r.Context(), sourceID)
	if err != nil || src == nil || src.APIURL == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "采集源不存在或没有地址")
		return nil, false
	}
	if err := collect.ValidateSourceURL(src.APIURL); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return nil, false
	}
	return src, true
}

// guardSplitMode 拦住「两套拆法一起开」；有冲突时已经写过响应。
//
// 放在入队前而不是前端按钮上：接口能被直接调，限制必须落在这里。
// 前端另有二选一的分段控件，但那只是省事，不是防线。
func (h *AdminCollect) guardSplitMode(w http.ResponseWriter, r *http.Request, sourceID int, mode string) bool {
	other, err := h.queue.ConflictingSplitMode(r.Context(), sourceID, mode)
	if err != nil {
		failInternal(w, r, "检查队列冲突失败", err)
		return false
	}
	if other != "" {
		transport.FailMsg(w, apierr.ParamInvalid, collect.SplitConflictError(sourceID, mode, other).Error())
		return false
	}
	return true
}

// newJob 组装一条入队任务：地址/协议/附加参数一律取库里那份，不从请求体读。
func (h *AdminCollect) newJob(src *mysql.CollectSourceRow, recentHours, from, pages int, mode string) collect.Job {
	return collect.Job{
		ID:          time.Now().Format("20060102150405") + "-" + strconv.Itoa(from),
		SourceID:    src.ID,
		SourceURL:   src.APIURL,
		Pages:       pages,
		PageLimit:   pages,
		OrigFrom:    from,
		PageFrom:    from,
		RecentHours: recentHours,
		APIType:     src.APIType,
		Param:       src.CollectParam,
		EnqueuedAt:  time.Now(),
		SplitMode:   mode,
	}
}
