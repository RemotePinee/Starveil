// 采集分类绑定的后台接口。
//
// 对齐苹果 CMS：绑定是「源分类 id → 本地分类 id」的显式映射，
// 采集时查不到就拒收，不按名字猜。这里补上运营需要的三件事：
//  1. 拉源站分类列表（采集接口 ?ac=list 的 <class><ty id>…</ty></class>）
//  2. 查/存/删绑定
//  3. 保存时把源站分类名一起记下来，列表里好认
package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// collectBindIn 是保存绑定的入参。
type collectBindIn struct {
	SourceID       int    `json:"source_id"`
	Cjflag         string `json:"cjflag"`
	SourceTypeID   int    `json:"source_type_id"`
	SourceTypeName string `json:"source_type_name"`
	LocalTypeID    int    `json:"local_type_id"`
}

// ListBinds 列出某个采集源的分类绑定（source_id=0 时列全部）。
func (h *AdminCollect) ListBinds(w http.ResponseWriter, r *http.Request) {
	sourceID := atoi(r.URL.Query().Get("source_id"))
	list, err := h.svc.Binds(r.Context(), sourceID)
	if err != nil {
		failInternal(w, r, "查询采集绑定失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SaveBind 保存一条绑定；local_type_id <= 0 视为解绑。
func (h *AdminCollect) SaveBind(w http.ResponseWriter, r *http.Request) {
	var in collectBindIn
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.SourceID <= 0 || in.SourceTypeID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "source_id 与 source_type_id 都必须大于 0")
		return
	}
	if err := h.svc.SaveBind(r.Context(), mysql.CollectBindRow{
		SourceID:       in.SourceID,
		Cjflag:         in.Cjflag,
		SourceTypeID:   in.SourceTypeID,
		SourceTypeName: in.SourceTypeName,
		LocalTypeID:    in.LocalTypeID,
	}); err != nil {
		failInternal(w, r, "保存采集绑定失败", err)
		return
	}
	transport.OK(w, map[string]any{"ok": true})
}

// DeleteBind 解绑：DELETE collect/binds/{id} 里的 id 是 source_type_id，
// 配合查询参数 source_id 使用（绑定本来就是这两个键唯一确定）。
func (h *AdminCollect) DeleteBind(w http.ResponseWriter, r *http.Request, id int) {
	sourceID := atoi(r.URL.Query().Get("source_id"))
	if sourceID <= 0 || id <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少 source_id 或源分类 id")
		return
	}
	if err := h.svc.DeleteBind(r.Context(), sourceID, id); err != nil {
		failInternal(w, r, "删除采集绑定失败", err)
		return
	}
	transport.OK(w, map[string]any{"ok": true})
}

// sourceTypesXML 是采集接口的分类段；只取 id 与名字。
type sourceTypesXML struct {
	Class struct {
		Ty []sourceType `xml:"ty"`
	} `xml:"class"`
}

// sourceType 是源站 <class> 下的一个分类：id 在属性上，名字是文本。
type sourceType struct {
	ID   string `xml:"id,attr"`
	Name string `xml:",chardata"`
}

// SourceTypes 拉取采集源的分类列表，供绑定页做下拉。
//
// 走 collect.Fetcher 而不是这里自己发请求：格式分派（XML / JSON / 自动）
// 与 SSRF 防护都在 Fetcher 里，两套实现迟早会漂移。
// 苹果CMS 的分类只随 ac=list 返回：JSON 在 class[]，XML 在 <class>。
func (h *AdminCollect) SourceTypes(w http.ResponseWriter, r *http.Request) {
	sourceID := atoi(r.URL.Query().Get("source_id"))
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
	types, err := h.fetcher.FetchTypes(r.Context(), src.APIURL, src.APIType, src.CollectParam)
	if err != nil {
		// 源站的原始错误要带给运营：403、证书过期、返回 HTML 都靠它定位
		transport.FailMsg(w, apierr.ParamInvalid, "拉取源站分类失败："+err.Error())
		return
	}
	if len(types) == 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "源站返回了 0 个分类：检查采集地址是否指向 api.php/provide/vod/")
		return
	}
	/*
	 * 顺带把「这个分类绑没绑 / 已入库多少」带回去。
	 *
	 * 批量入队面板要一次拿到，之前前端是 types + binds 两个请求，
	 * 还要自己拼；数据量一大（89 个分类 × 每次打开）就白多一次往返。
	 */
	stats, serr := h.svc.BindStats(r.Context(), sourceID)
	if serr != nil {
		// 统计失败不影响分类列表本身：运营至少要能看到分类、能绑定
		stats = nil
	}
	imported := make(map[int]int, len(stats))
	bound := make(map[int]int, len(stats))
	for _, st := range stats {
		imported[st.SourceTypeID] = st.Imported
		bound[st.SourceTypeID] = st.LocalTypeID
	}
	enriched := make([]map[string]any, 0, len(types))
	for _, t := range types {
		id := int(t.ID)
		enriched = append(enriched, map[string]any{
			"type_id":   strconv.Itoa(id),
			"type_name": t.Name,
			"bound":     bound[id] > 0,
			"imported":  imported[id],
		})
	}
	transport.OK(w, map[string]any{"list": enriched, "count": len(enriched)})
}

// TestSource 探测采集源是否可用，并回报它实际支持哪种格式。
//
// 苹果CMS 的探测方式：先按 JSON 打一次 ac=list，解析失败再按 XML 打一次。
// 测出来之后前端把 format 写回 api_type，后续采集就不用再猜。
//
// 支持两种入参，覆盖"先填地址再测"和"保存后测"两条路径：
//   - source_id：测已保存的源
//   - api_url + api_type + collect_param：测还没保存的地址
func (h *AdminCollect) TestSource(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SourceID     int    `json:"source_id"`
		APIURL       string `json:"api_url"`
		CollectParam string `json:"collect_param"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}

	target := strings.TrimSpace(in.APIURL)
	extra := in.CollectParam
	if in.SourceID > 0 {
		src, err := h.svc.SourceByID(r.Context(), in.SourceID)
		if err != nil {
			failInternal(w, r, "读取采集源失败", err)
			return
		}
		if src == nil {
			transport.FailMsg(w, apierr.ParamInvalid, "采集源不存在")
			return
		}
		target = src.APIURL
		extra = src.CollectParam
	}
	if target == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少采集地址")
		return
	}

	format, types, err := h.fetcher.DetectFormat(r.Context(), target, extra)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "采集源不可用："+err.Error())
		return
	}
	// 把探测结果映射回 collect_type，前端直接写进下拉框
	apiType := collect.APITypeJSON
	if format == "xml" {
		apiType = collect.APITypeXML
	}
	// 只回前 10 条做预览，分类多的站点一次几百条没必要全传
	preview := types
	if len(preview) > 10 {
		preview = preview[:10]
	}
	transport.OK(w, map[string]any{
		"format":     format,
		"api_type":   apiType,
		"type_count": len(types),
		"types":      preview,
	})
}

// sourceTypeRows 把源站分类转成下拉选项；id 或名字缺失的条目直接跳过，
// 免得运营在绑定页选中一个空值。
func sourceTypeRows(types []sourceType) []map[string]any {
	out := make([]map[string]any, 0, len(types))
	for _, ty := range types {
		name := strings.TrimSpace(ty.Name)
		if ty.ID == "" || name == "" {
			continue
		}
		out = append(out, map[string]any{"type_id": ty.ID, "type_name": name})
	}
	return out
}

// withListParam 给采集地址补 ac=list；已经有 ac 参数就原样用。
func withListParam(raw string) string {
	if strings.Contains(raw, "ac=") {
		return raw
	}
	if strings.Contains(raw, "?") {
		return raw + "&ac=list"
	}
	return raw + "?ac=list"
}

// ClearBinds 清空某个采集源的全部绑定（苹果 CMS 的 clearbind）。
func (h *AdminCollect) ClearBinds(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SourceID int `json:"source_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.SourceID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少 source_id")
		return
	}
	n, err := h.svc.ClearBinds(r.Context(), in.SourceID)
	if err != nil {
		failInternal(w, r, "清空采集绑定失败", err)
		return
	}
	transport.OK(w, map[string]any{"deleted": n})
}
