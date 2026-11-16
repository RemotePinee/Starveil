// 采集分类绑定的后台接口。
//
// 对齐苹果 CMS：绑定是「源分类 id → 本地分类 id」的显式映射，
// 采集时查不到就拒收，不按名字猜。这里补上运营需要的三件事：
//  1. 拉源站分类列表（采集接口 ?ac=list 的 <class><ty id>…</ty></class>）
//  2. 查/存/删绑定
//  3. 保存时把源站分类名一起记下来，列表里好认
package handlers

import (
	"encoding/xml"
	"net/http"
	"strings"
	"time"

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
// 苹果 CMS 采集接口都是 `?ac=list` 返回 <class>，这里直接取；
// 拉不到就如实报错，不拿空列表糊弄。
func (h *AdminCollect) SourceTypes(w http.ResponseWriter, r *http.Request) {
	sourceID := atoi(r.URL.Query().Get("source_id"))
	if sourceID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少 source_id")
		return
	}
	url, err := h.svc.SourceAPIURL(r.Context(), sourceID)
	if err != nil {
		failInternal(w, r, "读取采集源失败", err)
		return
	}
	if url == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "采集源不存在或没有地址")
		return
	}
	// 地址来自采集源表（保存时经 collect.ValidateSourceURL 校验过），
	// 不是请求体里拼出来的串；这里再校验一次会把历史脏数据变成新的报错口径。
	//nolint:gosec // G704: 目标由运营在后台配置，来源不是用户可控输入
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, withListParam(url), nil)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "采集地址不可用")
		return
	}
	client := &http.Client{Timeout: 15 * time.Second}
	//nolint:gosec // G704: 同上，URL 取自采集源表
	resp, err := client.Do(req)
	if err != nil {
		failInternal(w, r, "拉取源站分类失败", err)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		transport.FailMsg(w, apierr.ParamInvalid, "源站返回 "+resp.Status)
		return
	}
	var doc sourceTypesXML
	if err := xml.NewDecoder(resp.Body).Decode(&doc); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "源站返回的不是采集 XML")
		return
	}
	transport.OK(w, map[string]any{"list": sourceTypeRows(doc.Class.Ty)})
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
