package account

import (
	"encoding/json"
	"sort"
	"strings"
)

/*
 * 会员组权限。
 *
 * 存法：account_group.popedom 是 JSON 对象，键是下面的常量，值是 true/false。
 * 缺键按 false 处理——「没授权」永远在安全的一侧，加新权限时老数据自然收紧。
 *
 * 为什么不用逗号串：权限会随版本增加，逗号串无法表达「显式关闭」，
 * 也无法区分「这个键不认识」和「这个键被关掉了」。
 *
 * ⚠️ 只有客户端**真正实现且需要区分身份**的功能才配列在这里。
 * 当前只有一项：免广告（AdGateway 读 vip_close_ad）。
 * 高清、超前点播、下载、离线在客户端都没有实现；投屏虽然完整实现了五个文件，
 * 但当前决定全员开放，所以也不作为权限项。
 * 加新权限的前提是：客户端那个功能已经做完、且入口处有判定代码。
 */

// 权限键。与后台「会员组 → 权限」的勾选项一一对应，改名等于改协议。
const (
	// PopedomAdFree 免广告：开屏、暂停、信息流广告全部跳过。
	PopedomAdFree = "ad_free"
)

// PopedomItem 是一项权限的展示信息，后台据此渲染勾选框。
type PopedomItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
}

// AllPopedoms 是全量权限清单，顺序即后台展示顺序。
//
// 加新权限只改这里：后台勾选框、JSON 解析、下发给客户端的对象都会自动带上。
func AllPopedoms() []PopedomItem {
	return []PopedomItem{
		{Key: PopedomAdFree, Label: "免广告", Desc: "开屏、暂停、信息流广告全部跳过"},
	}
}

// ParsePopedom 把存储的 JSON 解析成「键 → 是否授权」。
//
// 容错策略：解析失败返回空 map（等于全部拒绝），而不是报错——
// 权限串坏了应该收紧而不是放开；未知键原样保留，降级回滚时旧版本的权限不丢。
func ParsePopedom(raw string) map[string]bool {
	out := make(map[string]bool, len(AllPopedoms()))
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return out
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
		return out
	}
	for k, v := range decoded {
		if b, ok := v.(bool); ok {
			out[k] = b
			continue
		}
		// 老数据可能存成 0/1
		if f, ok := v.(float64); ok {
			out[k] = f != 0
		}
	}
	return out
}

// EncodePopedom 把「键 → 是否授权」编码成存储用的 JSON。
//
// 只写 true 的键：false 是默认值，省下的字节也让「这个组有哪些权限」一眼看得完。
// 键按字典序，避免每次保存产生无意义的 diff。
func EncodePopedom(values map[string]bool) string {
	keys := make([]string, 0, len(values))
	for k, v := range values {
		if v {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "{}"
	}
	sort.Strings(keys)
	b := strings.Builder{}
	b.WriteString("{")
	for i, k := range keys {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`"`)
		b.WriteString(k)
		b.WriteString(`":true`)
	}
	b.WriteString("}")
	return b.String()
}

// PopedomOf 判断某个权限键是否授权；解析失败或键缺失一律 false。
func PopedomOf(raw, key string) bool {
	return ParsePopedom(raw)[key]
}
