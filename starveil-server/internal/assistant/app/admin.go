package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

// ErrAdminDisabled 表示后台模型未启用或未配置；handler 回明确提示。
var ErrAdminDisabled = errors.New("assistant: 后台模型未启用")

const adminPrompt = `你是影视站后台运营助手。只回答运营、配置、内容相关的问题；用中文，直接给结论。
不读取数据库、不编造数据、不输出任何密钥或凭据；不确定就说不知道。`

// adminSettingSpec 是允许喂给后台模型的设置项白名单（键 + 默认 + 边界）。
type adminSettingSpec struct {
	Key      string
	Default  int
	Min, Max int
}

// adminSettingSpecs 必须与 v1 后台设置组的 11 个 key 完全一致；
// 新增设置项要同步这里，否则模型看不到。
func adminSettingSpecs() []adminSettingSpec {
	return []adminSettingSpec{
		{"assistant.quota.guest.ip_daily", 20, 1, 100000},
		{"assistant.quota.user.account_daily", 50, 1, 100000},
		{"assistant.quota.user.ip_daily", 200, 1, 100000},
		{"assistant.quota.member.account_daily", 50, 1, 100000},
		{"assistant.quota.member.ip_daily", 200, 1, 100000},
		{"assistant.quota.window_hours", 24, 1, 168},
		{"assistant.session.turns", 20, 1, 100},
		{"assistant.response_timeout_ms", 15000, 1000, 15000},
		{"assistant.rerank.enabled", 0, 0, 1},
		{"assistant.rerank.max_candidates", 8, 1, 20},
		{"assistant.admin.model_enabled", 1, 0, 1},
	}
}

const adminHelp = `帮助：
- C 端额度按窗口小时数统计；guest/user/member 各有账号与 IP 上限，超限降级为关键词搜索。
- session.turns 控制多轮上下文轮数；response_timeout_ms 控制单次请求超时。
- rerank.enabled 控制结果重排，max_candidates 控制候选上限。
- admin.model_enabled 控制本后台助手开关。`

// adminSystemPrompt 只拼白名单设置值与固定帮助文档：不带 schema、表名、密钥。
func (s *Service) adminSystemPrompt() string {
	var b strings.Builder
	b.WriteString(adminPrompt)
	b.WriteString("\n\n可用的站点配置（只读，只有这些键）：\n")
	for _, sp := range adminSettingSpecs() {
		fmt.Fprintf(&b, "- %s = %d\n", sp.Key, s.settingInt(sp.Key, sp.Default, sp.Min, sp.Max))
	}
	b.WriteString("\n")
	b.WriteString(adminHelp)
	return b.String()
}

// AdminAnswer 是后台一次问答的结果。
type AdminAnswer struct {
	Text         string
	InputTokens  int
	OutputTokens int
}

// AdminAnswer 调后台专用模型：不限次数，caller=admin 单独计量，不返回卡片。
func (s *Service) AdminAnswer(ctx context.Context, in AdminInput) (AdminAnswer, error) {
	if s.Model.Client == nil || s.settingInt("assistant.admin.model_enabled", 1, 0, 1) != 1 {
		return AdminAnswer{}, ErrAdminDisabled
	}
	msg := strings.TrimSpace(in.Message)
	if msg == "" || len([]rune(msg)) > 1000 {
		return AdminAnswer{}, ErrInvalidInput
	}
	mctx, cancel := context.WithTimeout(ctx, modelBudget)
	defer cancel()
	start := s.Now()
	res, err := s.Model.Client.Chat(mctx, llm.ChatRequest{
		Messages: []llm.Message{
			{Role: "system", Content: s.adminSystemPrompt()},
			{Role: "user", Content: msg},
		},
		Temperature: 0.3, MaxTokens: 800,
	})
	if err != nil {
		return AdminAnswer{}, err
	}
	s.recordUsage(ctx, UsageRecord{
		Caller: "admin", CallType: "admin_help", Tier: "admin",
		AdminID: in.AdminID, RequestID: in.RequestID,
		Provider: s.Model.Provider, Model: s.Model.Model,
		InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens,
		LatencyMS: int(s.Now().Sub(start).Milliseconds()), TTFBMS: res.TTFB,
		FinishReason: string(res.FinishReason), At: s.Now(),
	})
	return AdminAnswer{Text: res.Text, InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens}, nil
}
