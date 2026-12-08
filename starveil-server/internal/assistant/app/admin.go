package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/agent"
	"github.com/RemotePinee/starveil-server/internal/assistant/kb"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

// ErrAdminDisabled 表示后台模型未启用或未配置。
var ErrAdminDisabled = errors.New("assistant: 后台模型未启用")

const adminPrompt = `你是影视站后台智能运维与运营助手。支持检索操作手册，也支持通过工具实时查看配置快照、片库统计、采集任务状态、AI 消耗与未收录求片热榜。
准则：用中文直接给结论与可操作步骤；不读取用户个人敏感信息、不输出密钥或 SQL；数据以工具返回为准，不确定就说明。`

type adminSettingSpec struct {
	Key      string
	Default  int
	Min, Max int
}

// adminSettingSpecs 必须与 v1 后台设置组一致。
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
		{"assistant.allow_unlisted", 1, 0, 1},
		{"assistant.web_shortplay_filter", 0, 0, 1},
		{"assistant.max_cards", 6, 1, 12},
	}
}

const adminHelp = `帮助：
- C 端额度按窗口小时数统计；guest/user/member 各有账号与 IP 上限，超限降级为关键词搜索。
- allow_unlisted 开启时，片库搜不到的作品允许给出未收录推荐并记录求片需求。
- web_shortplay_filter 控制 Web 端搜到短剧时是标注「仅限 App 观看」还是默认过滤（Android 与 iOS 原生端不受影响）。
- admin.model_enabled 控制后台 Agent 模式；关闭或切换为知识库模式时只查本地操作手册。`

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
	Mode         string        `json:"mode"`
	Text         string        `json:"answer"`
	Sources      []AdminSource `json:"sources,omitempty"`
	InputTokens  int           `json:"input_tokens"`
	OutputTokens int           `json:"output_tokens"`
}

// AdminSource 是本次回答引用的后台手册小节。
type AdminSource struct {
	Title   string `json:"title"`
	Section string `json:"section"`
	Snippet string `json:"snippet"`
}

// AdminAnswer 同步入口（兼容单次调用与测试）。
func (s *Service) AdminAnswer(ctx context.Context, in AdminInput) (AdminAnswer, error) {
	msg := strings.TrimSpace(in.Message)
	if msg == "" || len([]rune(msg)) > 1000 {
		return AdminAnswer{}, ErrInvalidInput
	}
	var hits []kb.Hit
	if s.KB != nil {
		hits = s.KB.Search(msg, 3)
	}
	if s.useAdminKBOnly(in.Mode) {
		ans := s.adminKBAnswer(hits)
		ans.Mode = "kb"
		return ans, nil
	}
	return s.adminModelAnswer(ctx, in, msg, hits)
}

func (s *Service) useAdminKBOnly(mode string) bool {
	if strings.EqualFold(strings.TrimSpace(mode), "kb") {
		return true
	}
	return s.Model.Client == nil || s.settingInt("assistant.admin.model_enabled", 1, 0, 1) != 1
}

func (s *Service) adminModelAnswer(
	ctx context.Context, in AdminInput, msg string, hits []kb.Hit,
) (AdminAnswer, error) {
	mctx, cancel := context.WithTimeout(ctx, modelBudget)
	defer cancel()
	start := s.Now()
	msgs := make([]llm.Message, 0, len(in.History)+2)
	msgs = append(msgs, llm.Message{Role: "system", Content: s.adminSystemFor(hits)})
	msgs = append(msgs, historyMessages(in.History)...)
	msgs = append(msgs, llm.Message{Role: "user", Content: msg})

	res, err := s.Model.Client.Chat(mctx, llm.ChatRequest{
		Messages: msgs, Temperature: 0.3, MaxTokens: 800,
	})
	if err != nil {
		return s.adminKBFallback(hits, err)
	}
	s.recordAdminUsage(ctx, in, res, start)
	return AdminAnswer{
		Mode: "agent", Text: res.Text, Sources: toSources(hits),
		InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens,
	}, nil
}

func (s *Service) adminKBFallback(hits []kb.Hit, cause error) (AdminAnswer, error) {
	if len(hits) == 0 {
		return AdminAnswer{}, cause
	}
	ans := s.adminKBAnswer(hits)
	ans.Mode = "kb"
	var le *llm.Error
	if errors.As(cause, &le) && le.Code == llm.CodeNotConfigured {
		return ans, nil
	}
	return AdminAnswer{
		Mode:    "kb",
		Text:    "模型暂时不可用，以下为后台手册原文：\n\n" + ans.Text,
		Sources: ans.Sources,
	}, nil
}

// AdminAnswerStream 支持 kb / agent 双模式与工具执行步骤回调。
func (s *Service) AdminAnswerStream(
	ctx context.Context, in AdminInput, onDelta func(string), onStep ...func(string),
) (AdminAnswer, error) {
	msg := strings.TrimSpace(in.Message)
	if msg == "" || len([]rune(msg)) > 1000 {
		return AdminAnswer{}, ErrInvalidInput
	}
	var hits []kb.Hit
	if s.KB != nil {
		hits = s.KB.Search(msg, 3)
	}
	if s.useAdminKBOnly(in.Mode) {
		ans := s.adminKBAnswer(hits)
		ans.Mode = "kb"
		emit(onDelta, ans.Text)
		return ans, nil
	}
	streamer, ok := s.Model.Client.(llm.Streamer)
	if !ok {
		ans, err := s.adminModelAnswer(ctx, in, msg, hits)
		if err == nil {
			emit(onDelta, ans.Text)
		}
		return ans, err
	}
	var stepFn func(string)
	if len(onStep) > 0 {
		stepFn = onStep[0]
	}
	return s.adminStreamAnswer(ctx, in, msg, hits, streamer, onDelta, stepFn)
}

func (s *Service) adminStreamAnswer(
	ctx context.Context, in AdminInput, msg string, hits []kb.Hit,
	streamer llm.Streamer, onDelta func(string), onStep func(string),
) (AdminAnswer, error) {
	mctx, cancel := context.WithTimeout(ctx, agentBudget)
	defer cancel()
	start := s.Now()
	var tools []agent.Tool
	if s.Skills != nil {
		tools = s.Skills.Tools()
	}
	runner := &agent.Runner{
		Model:    streamer,
		MaxTurns: agent.DefaultMaxTurns,
		OnToolCall: func(name, _ string) {
			if onStep != nil {
				onStep(adminStepLabel(name))
			}
		},
	}
	out, err := runner.RunWithHistory(mctx, agent.Agent{
		Instructions: s.adminSystemFor(hits),
		Tools:        tools,
	}, historyMessages(in.History), msg, onDelta)
	if err != nil {
		fb, ferr := s.adminKBFallback(hits, err)
		if ferr == nil {
			emit(onDelta, fb.Text)
		}
		return fb, ferr
	}
	if out.Text == "" {
		ans := s.adminKBAnswer(hits)
		ans.Mode = "kb"
		emit(onDelta, ans.Text)
		return ans, nil
	}
	s.recordAdminUsage(ctx, in, llm.Result{
		Text:  out.Text,
		Usage: llm.Usage{InputTokens: out.InputTokens, OutputTokens: out.OutputTokens},
	}, start)
	return AdminAnswer{
		Mode: "agent", Text: out.Text, Sources: toSources(hits),
		InputTokens: out.InputTokens, OutputTokens: out.OutputTokens,
	}, nil
}

func adminStepLabel(name string) string {
	switch name {
	case "search_handbook":
		return "正在查阅操作手册…"
	case "get_site_settings":
		return "正在读取站点配置…"
	case "get_vod_stats":
		return "正在检索片库数据…"
	case "get_collect_status":
		return "正在检查采集任务状态…"
	case "get_assistant_insights":
		return "正在汇总助手统计与求片热榜…"
	default:
		return "正在执行技能诊断…"
	}
}

func (s *Service) adminSystemFor(hits []kb.Hit) string {
	system := s.adminSystemPrompt()
	if s.KB != nil {
		system += "\n\n可用手册目录（需要细节时调用 search_handbook 检索）：\n" + s.KB.Index()
	}
	if len(hits) > 0 {
		system += "\n\n与问题最相关的几节（优先依据它，可引用小节名；实时状态可调用对应工具查询）：\n" +
			renderRefs(hits)
	}
	return system
}

func (s *Service) adminKBAnswer(hits []kb.Hit) AdminAnswer {
	if len(hits) == 0 {
		return AdminAnswer{
			Mode: "kb",
			Text: "知识库里没有找到匹配说明。你可以换个关键词检索，或切换到「Agent 模式」由模型联合站点诊断技能回答。",
		}
	}
	return AdminAnswer{Mode: "kb", Text: renderKB(hits), Sources: toSources(hits)}
}

func (s *Service) recordAdminUsage(ctx context.Context, in AdminInput, res llm.Result, start time.Time) {
	s.recordUsage(ctx, UsageRecord{
		Caller: "admin", CallType: "admin_help", Tier: "admin",
		AdminID: in.AdminID, RequestID: in.RequestID,
		Provider: s.Model.Provider, Model: s.Model.Model,
		InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens,
		LatencyMS: int(s.Now().Sub(start).Milliseconds()), TTFBMS: res.TTFB,
		FinishReason: string(res.FinishReason), At: s.Now(),
	})
}

func emit(onDelta func(string), text string) {
	if onDelta != nil && text != "" {
		onDelta(text)
	}
}

func toSources(hits []kb.Hit) []AdminSource {
	if len(hits) == 0 {
		return nil
	}
	out := make([]AdminSource, 0, len(hits))
	for _, h := range hits {
		out = append(out, AdminSource{Title: h.Title, Section: h.Section, Snippet: h.Snippet})
	}
	return out
}

func renderKB(hits []kb.Hit) string {
	var b strings.Builder
	for i, h := range hits {
		if i > 0 {
			b.WriteString("\n\n")
		}
		header := h.Title
		if h.Section != "" {
			header += " · " + h.Section
		}
		fmt.Fprintf(&b, "【%s】\n%s", header, h.Snippet)
	}
	return b.String()
}

func renderRefs(hits []kb.Hit) string {
	var b strings.Builder
	for _, h := range hits {
		sec := h.Section
		if sec == "" {
			sec = h.Title
		}
		fmt.Fprintf(&b, "- [%s] %s\n", sec, h.Snippet)
	}
	return strings.TrimSpace(b.String())
}
