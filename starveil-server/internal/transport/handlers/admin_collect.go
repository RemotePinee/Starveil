package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminCollect 是采集队列与采集源的后台接口。
type AdminCollect struct {
	queue *collect.Queue
	svc   *service.AdminCollectService
	// fetcher 只在"拉分类"和"测试连通性"两处用。
	// 单独持有一个 Fetcher（而不是每次 new）是为了复用同一个 http.Client，
	// 连接池与 SSRF 防护配置都在它身上。
	fetcher *collect.Fetcher
}

// NewAdminCollect 构造处理器；queue 为 nil 表示未配置 Redis。
func NewAdminCollect(q *collect.Queue, svc *service.AdminCollectService, f *collect.Fetcher) *AdminCollect {
	return &AdminCollect{queue: q, svc: svc, fetcher: f}
}

// Status 返回队列状态。
func (h *AdminCollect) Status(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.OK(w, map[string]any{"enabled": false})
		return
	}
	st, err := h.queue.Status(r.Context())
	if err != nil {
		failInternal(w, r, "采集队列状态查询失败", err)
		return
	}
	var last map[string]any
	if st.Last != "" {
		_ = json.Unmarshal([]byte(st.Last), &last)
	}
	payload := map[string]any{
		"enabled": true, "queued": st.Queued, "dead": st.Dead, "last": last,
		"paused": st.Paused,
	}
	// 正在采什么：状态标签用它区分「就绪」与「采集中」
	payload["current"] = h.queue.Current()
	transport.OK(w, payload)
}

// enqueueRequest 是入队参数。
type enqueueRequest struct {
	SourceID  int    `json:"source_id"`
	SourceURL string `json:"source_url"`
	Pages     int    `json:"pages"`
	// RecentHours 最近 N 小时（苹果CMS 的 h）：24 当天、168 本周、0 全量。
	RecentHours int `json:"recent_hours"`
	// Keyword 只采片名含该词的条目（苹果CMS 的 wd）。
	Keyword string `json:"keyword"`
	// PageFrom 起始页（1 起），0 与 1 等价。
	PageFrom int `json:"page_from"`
	// IDs 只采这几部（源站影片 id）；非空时忽略其它采集条件。
	IDs []int `json:"ids"`
	// SourceTypeID 只采该源站分类（苹果CMS 的 t）；0 表示不限制。
	// 与 IDs 互斥：给了 IDs 就按 id 取详情。
	SourceTypeID int `json:"source_type_id"`
	// APIType / Param 由服务端从采集源补齐，不从请求体读。
	APIType int    `json:"-"`
	Param   string `json:"-"`
}

// Enqueue 入队一次采集：{source_id | source_url, pages}。
func (h *AdminCollect) Enqueue(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	in, ok := h.enqueueInput(w, r)
	if !ok {
		return
	}
	job := collect.Job{
		ID:           time.Now().Format("20060102150405"),
		SourceID:     in.SourceID,
		SourceURL:    in.SourceURL,
		Pages:        in.Pages,
		RecentHours:  in.RecentHours,
		Keyword:      in.Keyword,
		PageFrom:     in.PageFrom,
		IDs:          in.IDs,
		SourceTypeID: in.SourceTypeID,
		APIType:      in.APIType,
		Param:        in.Param,
		EnqueuedAt:   time.Now(),
	}
	if err := h.queue.Enqueue(job); err != nil {
		failInternal(w, r, "入队失败", err)
		return
	}
	transport.OKMsg(w, "已入队", map[string]string{"id": job.ID})
}

// enqueueInput 解析并校验入参。
//
// 地址校验放进入队之前：运营填错或被改时立刻报错，不用等 worker
// 把任务跑成失败再回来排查；真正的 SSRF 拦截在拨号阶段（见 collect.safedial）。
func (h *AdminCollect) enqueueInput(w http.ResponseWriter, r *http.Request) (enqueueRequest, bool) {
	var in enqueueRequest
	if !decodeJSON(w, r, &in) {
		return in, false
	}
	/*
	 * 选了采集源就以它为准：地址、协议、附加参数全部取库里那份。
	 *
	 * 之前只取了地址，api_type 与 collect_param 留在入队的 Job 上走默认值——
	 * 后果是后台把源站配成 XML，worker 仍按 auto 先试 JSON，
	 * 报「JSON 解析失败: invalid character '<'」这种与配置相反的错误。
	 */
	if in.SourceID > 0 {
		src, err := h.svc.SourceByID(r.Context(), in.SourceID)
		if err != nil || src == nil {
			transport.FailMsg(w, apierr.ParamInvalid, "采集源不存在")
			return in, false
		}
		in.SourceURL = src.APIURL
		in.APIType = src.APIType
		in.Param = src.CollectParam
	}
	if in.SourceURL == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "采集源地址不能为空")
		return in, false
	}
	if err := collect.ValidateSourceURL(in.SourceURL); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return in, false
	}
	// Pages = 0 表示采到源站末尾（worker 侧有 1000 页硬上限）；
	// 负数与超大值同样归为 0，而不是悄悄改成 1——改成 1 会让
	// 「采全部」只入库 20 条，而按钮上写着「全部」
	if in.Pages < 0 || in.Pages > collect.MaxPagesPerJob {
		in.Pages = 0
	}
	return in, true
}

// ListSources 返回采集源。
/*
 * SourcePreview 拉源站的 ac=list 一页，把「要采什么」先摊开给运营看。
 *
 * 苹果CMS 的采集页就是这个形状：先浏览目录、勾选或按时间一键采，
 * 而不是闭着眼睛填页数入库。之前我们只有后者，运营看不到采进来的是什么。
 */
func (h *AdminCollect) SourcePreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sourceID := atoi(q.Get("source_id"))
	if sourceID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少 source_id")
		return
	}
	src, err := h.svc.SourceByID(r.Context(), sourceID)
	if err != nil {
		failInternal(w, r, "读取采集源失败", err)
		return
	}
	if src == nil || src.APIURL == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "采集源不存在或没有地址")
		return
	}

	page := atoi(q.Get("page"))
	if page <= 0 {
		page = 1
	}
	/*
	 * 关键字搜索：源站优先，取不到结果再本地兜底。
	 *
	 * 源站的 wd 只对 ASCII 生效——中文关键词（如「逆光」）直接返回 0 条，
	 * 而片名里明确含这两个字。运营没法因此就被卡住，所以：
	 *   1. 先带 wd 打一页源站；
	 *   2. 源站返回 0 条时，改为顺序拉关键词扫描的前 searchScanPages 页，
	 *      在内存里按片名过滤，把命中的合并成一页结果返回。
	 * 兜底只在「加了关键词且源站没结果」时发生，正常翻页不受影响。
	 */
	wd := strings.TrimSpace(q.Get("wd"))
	// wd 交给 FetchQuery.Keyword，不要再手动拼进 extra——
	// 拼进 extra 的那份不会被 url.Values.Encode 统一编码，中文要自己转义
	// source_type_id = 只看这个源站分类（苹果CMS 的 t），0 表示全站
	items, pg, err := h.fetcher.FetchPageWith(r.Context(), src.APIURL, src.APIType, collect.FetchQuery{
		Page: page, Keyword: wd, SourceTypeID: atoi(q.Get("source_type_id")), Extra: src.CollectParam,
	})
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "拉取源站目录失败："+err.Error())
		return
	}
	localFiltered := false
	if wd != "" && len(items) == 0 {
		items, localFiltered = h.searchLocally(r, src, wd, page)
	}

	/*
	 * 每条带上「源分类有没有绑本地分类」。
	 *
	 * 没绑定的条目采集时会被 worker 拒收（见 collect.Worker.save 的 errUnbound），
	 * 但运营在预览这一步看不到这个信息，会以为点了采集就能入库。
	 * 这里一次查出该源已绑定的源分类，逐条打标。
	 */
	bound, err := h.svc.BoundTypeIDs(r.Context(), sourceID)
	if err != nil {
		failInternal(w, r, "读取分类绑定失败", err)
		return
	}
	list := make([]map[string]any, 0, len(items))
	for _, it := range items {
		list = append(list, map[string]any{
			"vod_id":    it.VodID,
			"name":      it.VodName,
			"type_id":   it.TypeID,
			"type_name": it.TypeName,
			"remarks":   it.VodRemarks,
			"time":      it.VodTime,
			"bound":     bound[int(it.TypeID)],
		})
	}
	transport.OK(w, map[string]any{
		"list":      list,
		"page":      pg.Page,
		"pagecount": pg.PageCount,
		"pagesize":  pg.PageSize,
		"total":     pg.RecordCount,
		// 命中的是本地兜底结果：客户端据此提示「搜索范围有限」
		"local_filter": localFiltered,
	})
}

// searchScanPages 是本地兜底搜索时顺扫的页数。
//
// 30 页 × 每页 20 条 = 600 条：足以覆盖新入库的热片，又不至于把一次预览
// 变成几百次串行请求。真正的全库搜索要靠源站支持，这里只是兜底。
const searchScanPages = 30

// searchLocally 顺序拉若干页，按片名过滤关键词，返回命中的条目。
//
// 只按片名匹配：简介、演员这类字段在列表接口里未必有，按它们过滤会得到
// 「源站说没结果、本地也搜不到」的双重困惑。
func (h *AdminCollect) searchLocally(
	r *http.Request, src *mysql.CollectSourceRow, wd string, page int,
) ([]collect.SourceItem, bool) {
	perPage := 20
	hits := make([]collect.SourceItem, 0, perPage)
	// 目标区间：第 page 页命中的 [start, end) 条
	start := (page - 1) * perPage
	seen := 0
	for p := 1; p <= searchScanPages; p++ {
		items, _, err := h.fetcher.FetchPageWith(r.Context(), src.APIURL, src.APIType, collect.FetchQuery{
			Page: p, Extra: src.CollectParam,
		})
		if err != nil || len(items) == 0 {
			break
		}
		for _, it := range items {
			if !strings.Contains(it.VodName, wd) {
				continue
			}
			if seen >= start && len(hits) < perPage {
				hits = append(hits, it)
			}
			seen++
		}
	}
	return hits, true
}

/*
 * QueueLog 返回队列明细：待采与死信的任务原文，以及当前是否暂停。
 *
 * 之前的采集页只有一个「排队中 N / 死信 N」的数字，运营看不到里面是什么任务、
 * 哪个源、什么时候排的——出问题只能翻 Redis。
 */
func (h *AdminCollect) QueueLog(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	limit := atoi(r.URL.Query().Get("limit"))
	pending, err := h.queue.Peek(r.Context(), false, limit)
	if err != nil {
		failInternal(w, r, "读取待采队列失败", err)
		return
	}
	dead, err := h.queue.Peek(r.Context(), true, limit)
	if err != nil {
		failInternal(w, r, "读取死信队列失败", err)
		return
	}
	transport.OK(w, map[string]any{
		"pending": decodeJobs(pending),
		"dead":    decodeJobs(dead),
		"paused":  h.queue.Paused(),
	})
}

// decodeJobs 把队列里的 Job 原文解成结构体，解不开的原样带上原文：
// 死信里可能有旧版本的任务格式，丢掉会让人无从排查。
func decodeJobs(raw []string) []map[string]any {
	out := make([]map[string]any, 0, len(raw))
	for _, s := range raw {
		var j collect.Job
		if err := json.Unmarshal([]byte(s), &j); err != nil {
			out = append(out, map[string]any{"raw": s, "decode_error": err.Error()})
			continue
		}
		out = append(out, map[string]any{
			"id":           j.ID,
			"source_id":    j.SourceID,
			"source_url":   j.SourceURL,
			"pages":        j.Pages,
			"recent_hours": j.RecentHours,
			"keyword":      j.Keyword,
			"ids":          j.IDs,
			"attempts":     j.Attempts,
			"enqueued_at":  j.EnqueuedAt.Format(time.DateTime),
		})
	}
	return out
}

// PauseQueue 暂停 / 恢复消费：body {paused: true}。
func (h *AdminCollect) PauseQueue(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	var in struct {
		Paused bool `json:"paused"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	paused := h.queue.Pause(in.Paused)
	msg := "已恢复消费"
	if paused {
		msg = "已暂停消费，队列里的任务保持不变"
	}
	transport.OKMsg(w, msg, map[string]bool{"paused": paused})
}

// ClearQueue 清空队列：body {"dead": true} 清死信，否则清待采。
//
// 走 POST 而不是 DELETE：后台的 DELETE 分发要求路径里带资源 id
// （DELETE resource/{id}），而「清空整个队列」没有 id 可给，
// 硬塞一个假 id 只会在路由层被 id<=0 拦成「接口不存在」。
func (h *AdminCollect) ClearQueue(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	var in struct {
		Dead bool `json:"dead"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	dead := in.Dead
	n, err := h.queue.Clear(r.Context(), dead)
	if err != nil {
		failInternal(w, r, "清空队列失败", err)
		return
	}
	msg := fmt.Sprintf("已清空 %d 个待采任务", n)
	if dead {
		msg = fmt.Sprintf("已清空 %d 条死信", n)
	}
	transport.OKMsg(w, msg, map[string]int{"cleared": n})
}

func (h *AdminCollect) ListSources(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Sources(r.Context())
	if err != nil {
		failInternal(w, r, "采集源列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SaveSource 新增或更新采集源。
//
// 必填项与地址白名单在服务层校验（采集源地址是 SSRF 的入口）。
func (h *AdminCollect) SaveSource(w http.ResponseWriter, r *http.Request) {
	var in mysql.CollectSourceRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveSource(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteSource 删除采集源。
func (h *AdminCollect) DeleteSource(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteSource(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ListJobs 返回采集任务历史。
func (h *AdminCollect) ListJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := atoi(q.Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	page := atoi(q.Get("page"))
	if page <= 0 {
		page = 1
	}
	list, err := h.svc.Jobs(r.Context(), limit, (page-1)*limit)
	if err != nil {
		failInternal(w, r, "采集任务列表失败", err)
		return
	}
	total, err := h.svc.JobsTotal(r.Context())
	if err != nil {
		failInternal(w, r, "统计采集任务失败", err)
		return
	}
	transport.OK(w, map[string]any{
		"list": list, "page": page, "limit": limit,
		"total": total, "pages": (total + limit - 1) / limit,
	})
}
