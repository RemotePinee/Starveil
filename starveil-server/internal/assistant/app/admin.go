package app

import (
	"context"
	"errors"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

// ErrAdminDisabled 表示后台模型未启用或未配置；handler 回明确提示。
var ErrAdminDisabled = errors.New("assistant: 后台模型未启用")

const adminPrompt = `你是影视站后台运营助手。只回答运营、配置、内容相关的问题；用中文，直接给结论。
不读取数据库、不编造数据、不输出任何密钥或凭据；不确定就说不知道。`

// AdminAnswer 是后台一次问答的结果。
type AdminAnswer struct {
	Text         string
	InputTokens  int
	OutputTokens int
}

// AdminAnswer 调后台专用模型：不限次数，caller=admin 单独计量，不返回卡片。
func (s *Service) AdminAnswer(ctx context.Context, message string) (AdminAnswer, error) {
	if s.Model.Client == nil || s.settingInt("assistant.admin.model_enabled", 1, 0, 1) != 1 {
		return AdminAnswer{}, ErrAdminDisabled
	}
	msg := strings.TrimSpace(message)
	if msg == "" || len([]rune(msg)) > 1000 {
		return AdminAnswer{}, ErrInvalidInput
	}
	mctx, cancel := context.WithTimeout(ctx, modelBudget)
	defer cancel()
	start := s.Now()
	res, err := s.Model.Client.Chat(mctx, llm.ChatRequest{
		Messages: []llm.Message{
			{Role: "system", Content: adminPrompt},
			{Role: "user", Content: msg},
		},
		Temperature: 0.3, MaxTokens: 800,
	})
	if err != nil {
		return AdminAnswer{}, err
	}
	s.recordUsage(ctx, UsageRecord{
		Caller: "admin", CallType: "admin_help", Tier: "admin",
		Provider: s.Model.Provider, Model: s.Model.Model,
		InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens,
		LatencyMS: int(s.Now().Sub(start).Milliseconds()), TTFBMS: res.TTFB,
		FinishReason: string(res.FinishReason), At: s.Now(),
	})
	return AdminAnswer{Text: res.Text, InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens}, nil
}
