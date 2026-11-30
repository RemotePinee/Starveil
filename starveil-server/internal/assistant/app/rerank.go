package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

const rerankPrompt = `你是影视结果重排器。输入候选片单（只有 id/名称/年份/地区/类型），按与用户需求的匹配度排序。
只输出 JSON：{"items":[{"vod_id":数字,"score":0到1,"reason":"不超过30字"}]}。
只能使用输入里出现的 vod_id，不得新增；不要输出 Markdown 或解释。`

type rerankItem struct {
	VodID  int     `json:"vod_id"`
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}

type rerankResp struct {
	Items []rerankItem `json:"items"`
}

// rerank 调模型重排候选；失败保持原顺序，不降级整次回答。
func (s *Service) rerank(ctx context.Context, in intent.Intent, chat ChatInput, tier string, cards []Card) {
	if s.Model.Client == nil || len(cards) == 0 {
		return
	}
	maxCand := s.settingInt("assistant.rerank.max_candidates", 8, 1, 20)
	if len(cards) > maxCand {
		return
	}
	type cand struct {
		VodID int    `json:"vod_id"`
		Name  string `json:"name"`
		Year  string `json:"year"`
		Area  string `json:"area"`
		Type  string `json:"type"`
	}
	list := make([]cand, 0, len(cards))
	for _, c := range cards {
		list = append(list, cand{c.VodID, c.VodName, c.VodYear, c.VodArea, c.TypeName})
	}
	payload, _ := json.Marshal(map[string]any{
		"query":      in.Keyword,
		"candidates": list,
	})
	mctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	start := s.Now()
	res, err := s.Model.Client.Chat(mctx, llm.ChatRequest{
		Messages: []llm.Message{
			{Role: "system", Content: rerankPrompt},
			{Role: "user", Content: string(payload)},
		},
		Temperature: 0, MaxTokens: 500, ResponseFormat: "json_object",
	})
	latency := int(s.Now().Sub(start).Milliseconds())
	if err != nil {
		return
	}
	var out rerankResp
	if json.Unmarshal([]byte(res.Text), &out) != nil {
		return
	}
	if !applyRerank(cards, out.Items) {
		return
	}
	s.recordUsage(ctx, UsageRecord{
		Caller: "c_end", CallType: "rerank", Tier: tier,
		SessionID: sessionDigest(chat.SessionID), RequestID: chat.RequestID,
		Provider: s.Model.Provider, Model: s.Model.Model,
		InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens,
		LatencyMS: latency, TTFBMS: res.TTFB, FinishReason: string(res.FinishReason), At: s.Now(),
	})
}

// applyRerank 按模型输出重排并挂 reason；只接受候选集内 id，未排到的接在后面。
func applyRerank(cards []Card, items []rerankItem) bool {
	byID := make(map[int]Card, len(cards))
	for _, c := range cards {
		byID[c.VodID] = c
	}
	seen := make(map[int]bool, len(items))
	var ordered []Card
	for _, it := range items {
		c, ok := byID[it.VodID]
		if !ok || seen[it.VodID] {
			continue
		}
		seen[it.VodID] = true
		c.Reason = truncRunes(it.Reason, 40)
		ordered = append(ordered, c)
	}
	if len(ordered) == 0 {
		return false
	}
	for _, c := range cards {
		if !seen[c.VodID] {
			ordered = append(ordered, c)
		}
	}
	copy(cards, ordered)
	return true
}
