// Package skill 是后台助手可调用的技能（工具）注册表。
//
// 结构对齐 OpenAI / Anthropic 的 tool calling 与 MCP 的 tool 定义：
// 每个技能有 name、description、参数表和一个 Run 函数；模型只看到前三个，
// 由宿主决定是否执行、如何鉴权。这样做的好处是新增能力不需要改 prompt，
// 也不需要把数据库结构、内部接口暴露给模型。
//
// 约定（红线）：
//   - 技能只读或幂等；有副作用的能力（删片、退款）不放进这里，走人工确认。
//   - 技能返回纯文本，长度有上限，不返回密钥、表名、SQL。
//   - 每个技能必须能在没有模型的情况下单独调用与测试。
package skill

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/assistant/agent"
)

// ErrUnknown 表示请求的技能没有注册。
var ErrUnknown = errors.New("skill: 未注册的技能")

// Param 是一个参数声明，用于生成 function schema 与文档。
type Param struct {
	Name        string
	Type        string // string | number | boolean
	Required    bool
	Description string
}

// Tool 是一个技能。
type Tool struct {
	Name        string
	Description string
	Params      []Param
	Run         func(ctx context.Context, args map[string]string) (string, error)
}

// Registry 保存一组技能；并发读安全（注册在启动期完成）。
type Registry struct {
	order []string
	tools map[string]Tool
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{tools: map[string]Tool{}}
}

// Register 注册技能；重名直接覆盖并保留首次注册的顺序。
func (r *Registry) Register(t Tool) {
	if _, ok := r.tools[t.Name]; !ok {
		r.order = append(r.order, t.Name)
	}
	r.tools[t.Name] = t
}

// List 按注册顺序返回技能，供生成 function schema 或文档。
func (r *Registry) List() []Tool {
	out := make([]Tool, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.tools[name])
	}
	return out
}

// Names 返回技能名，排序后用于稳定输出。
func (r *Registry) Names() []string {
	out := append([]string(nil), r.order...)
	sort.Strings(out)
	return out
}

// Run 执行一个技能；参数缺失必填项时报错，不把空串当合法值。
func (r *Registry) Run(ctx context.Context, name string, args map[string]string) (string, error) {
	t, ok := r.tools[name]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknown, name)
	}
	for _, p := range t.Params {
		if p.Required && strings.TrimSpace(args[p.Name]) == "" {
			return "", fmt.Errorf("skill %s: 缺少参数 %s", name, p.Name)
		}
	}
	return t.Run(ctx, args)
}

// Schema 生成 OpenAI 风格的 tools 描述，便于直接塞进 ChatRequest。
func (r *Registry) Schema() []map[string]any {
	out := make([]map[string]any, 0, len(r.order))
	for _, t := range r.List() {
		out = append(out, schemaFor(t))
	}
	return out
}

// schemaFor 是单项 function schema；Tools() 与 Schema() 共用，避免两处漂移。
func schemaFor(t Tool) map[string]any {
	props := map[string]any{}
	required := []string{}
	for _, p := range t.Params {
		props[p.Name] = map[string]any{"type": p.Type, "description": p.Description}
		if p.Required {
			required = append(required, p.Name)
		}
	}
	return map[string]any{
		"type": "function",
		"function": map[string]any{
			"name":        t.Name,
			"description": t.Description,
			"parameters": map[string]any{
				"type": "object", "properties": props, "required": required,
			},
		},
	}
}

// Tools 把注册表适配成 agent.Tool 列表。
//
// 适配而不是让 Registry 直接实现 agent.Tool：Registry 是「技能集合」，
// agent 要的是「单个可调用项」，职责不同，包一层比让两边接口互相迁就干净。
func (r *Registry) Tools() []agent.Tool {
	out := make([]agent.Tool, 0, len(r.order))
	for _, t := range r.List() {
		out = append(out, registryTool{reg: r, tool: t})
	}
	return out
}

type registryTool struct {
	reg  *Registry
	tool Tool
}

func (t registryTool) Name() string { return t.tool.Name }

func (t registryTool) Schema() map[string]any { return schemaFor(t.tool) }

// Invoke 把模型给的 JSON 参数摊平成字符串（skill 的入参契约是 map[string]string）。
// 技能的全部失败都归成 ToolError：参数缺失、查询无结果都是模型能改的，
// 没有「内部故障」这一类——技能是纯读的，出错就是参数或数据的问题。
func (t registryTool) Invoke(ctx context.Context, args string) (string, error) {
	raw := agent.DecodeArgs(args)
	flat := make(map[string]string, len(raw))
	for k, v := range raw {
		if s, ok := v.(string); ok {
			flat[k] = s
			continue
		}
		flat[k] = fmt.Sprint(v)
	}
	out, err := t.reg.Run(ctx, t.tool.Name, flat)
	if err != nil {
		return "", &agent.ToolError{Msg: "工具 " + t.tool.Name + " 执行失败：" + err.Error()}
	}
	return out, nil
}
