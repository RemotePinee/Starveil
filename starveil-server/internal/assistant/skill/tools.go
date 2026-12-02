package skill

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/assistant/kb"
)

// OpsData 为后台运营技能提供只读数据视图；实现留在 app/wiring 层，skill 包不碰 SQL 或密钥。
type OpsData interface {
	SettingsSnapshot(ctx context.Context, group string) string
	VodInspect(ctx context.Context, keyword string) string
	CollectInspect(ctx context.Context) string
	AssistantInsights(ctx context.Context) string
}

// Default 构建后台助手的内置技能集合（兼容无 OpsData 时的纯手册单测）。
func Default(k *kb.KB) *Registry {
	return WithOps(k, nil)
}

// WithOps 构建完整后台运维技能集：手册检索 + 只读配置/片库/采集/求片洞察。
func WithOps(k *kb.KB, ops OpsData) *Registry {
	r := NewRegistry()
	if k != nil {
		r.Register(handbookTool(k))
	}
	if ops != nil {
		r.Register(settingsTool(ops))
		r.Register(vodStatsTool(ops))
		r.Register(collectStatusTool(ops))
		r.Register(assistantInsightsTool(ops))
	}
	return r
}

func handbookTool(k *kb.KB) Tool {
	return Tool{
		Name:        "search_handbook",
		Description: "在后台操作手册里检索相关小节，返回小节名与正文片段。适合回答「某个功能怎么用/怎么配」。",
		Params: []Param{
			{
				Name:        "query",
				Type:        "string",
				Required:    true,
				Description: "检索词，用用户问题里的关键词，不要整句",
			},
		},
		Run: func(_ context.Context, args map[string]string) (string, error) {
			hits := k.Search(strings.TrimSpace(args["query"]), 3)
			if len(hits) == 0 {
				return "手册里没有匹配的小节。", nil
			}
			var b strings.Builder
			for _, h := range hits {
				title := h.Section
				if title == "" {
					title = h.Title
				}
				fmt.Fprintf(&b, "【%s】%s\n", title, h.Snippet)
			}
			return strings.TrimSpace(b.String()), nil
		},
	}
}

func settingsTool(ops OpsData) Tool {
	return Tool{
		Name:        "get_site_settings",
		Description: "读取后台当前生效的只读业务配置（不含任何密钥或口令）。支持 group=assistant|shortplay|pay|cdn|all。",
		Params: []Param{
			{
				Name:        "group",
				Type:        "string",
				Required:    false,
				Description: "配置分组：assistant | shortplay | pay | cdn | all，默认 assistant",
			},
		},
		Run: func(ctx context.Context, args map[string]string) (string, error) {
			g := strings.TrimSpace(args["group"])
			if g == "" {
				g = "assistant"
			}
			return ops.SettingsSnapshot(ctx, g), nil
		},
	}
}

func vodStatsTool(ops OpsData) Tool {
	return Tool{
		Name:        "get_vod_stats",
		Description: "查看片库概览（已上架总数、缺横版图数量），或按片名关键词查询某部片在库内的分类、状态与线路数。",
		Params: []Param{
			{
				Name:        "keyword",
				Type:        "string",
				Required:    false,
				Description: "可选片名关键词；留空则返回整体片库健康概览",
			},
		},
		Run: func(ctx context.Context, args map[string]string) (string, error) {
			return ops.VodInspect(ctx, strings.TrimSpace(args["keyword"])), nil
		},
	}
}

func collectStatusTool(ops OpsData) Tool {
	return Tool{
		Name:        "get_collect_status",
		Description: "查看最近采集任务的状态、已入库/更新条数与失败错误信息，适合排查采集队列异常。",
		Run: func(ctx context.Context, _ map[string]string) (string, error) {
			return ops.CollectInspect(ctx), nil
		},
	}
}

func assistantInsightsTool(ops OpsData) Tool {
	return Tool{
		Name:        "get_assistant_insights",
		Description: "查看近 24 小时 AI 助手调用量、Token 消耗与用户求片榜单（片库未收录的高频片名）。",
		Run: func(ctx context.Context, _ map[string]string) (string, error) {
			return ops.AssistantInsights(ctx), nil
		},
	}
}
