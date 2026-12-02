package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
	"github.com/RemotePinee/starveil-server/internal/platform/redisx"
)

// RedisSessions 把会话历史存在 Redis，TTL 30 分钟。
type RedisSessions struct{ Client *redisx.Client }

// sessionData 是 Redis 里的信封：账号归属 + 最近轮次摘要。
type sessionData struct {
	Owner int64  `json:"owner"`
	Turns []Turn `json:"turns"`
}

// Load 读会话；键不存在返回 (0,nil,nil)。兼容旧版裸数组（owner=0）。
func (s RedisSessions) Load(ctx context.Context, id string) (int64, []Turn, error) {
	if s.Client == nil || id == "" {
		return 0, nil, errors.New("assistant: 会话存储不可用")
	}
	raw, err := s.Client.Do(ctx, "GET", "assistant:session:"+id)
	if errors.Is(err, redisx.ErrNil) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	b, ok := raw.(string)
	if !ok || b == "" {
		return 0, nil, nil
	}
	var data sessionData
	if json.Unmarshal([]byte(b), &data) == nil && data.Turns != nil {
		return data.Owner, data.Turns, nil
	}
	var turns []Turn
	if json.Unmarshal([]byte(b), &turns) == nil {
		return 0, turns, nil
	}
	return 0, nil, nil
}

// Save 覆盖写会话与账号归属，并续 TTL。
func (s RedisSessions) Save(ctx context.Context, id string, owner int64, turns []Turn) error {
	if s.Client == nil || id == "" {
		return errors.New("assistant: 会话存储不可用")
	}
	b, err := json.Marshal(sessionData{Owner: owner, Turns: turns})
	if err != nil {
		return err
	}
	_, err = s.Client.Do(ctx, "SET", "assistant:session:"+id, string(b), "EX", "1800")
	return err
}

func (s *Service) loadHistory(ctx context.Context, tier string, in ChatInput) []Turn {
	if tier == TierGuest || s.Sessions == nil || in.SessionID == "" {
		return nil
	}
	owner, turns, err := s.Sessions.Load(ctx, in.SessionID)
	if err != nil || owner != in.AccountID {
		return nil
	}
	return trimHistory(turns, s.settingInt("assistant.session.turns", 20, 1, 100), maxHistoryRunes)
}

// SessionValid 报告当前 cookie 能否继续用于该账号；换号时由 handler 重发 cookie。
func (s *Service) SessionValid(ctx context.Context, accountID int64, sessionID string) bool {
	if accountID <= 0 || s.Sessions == nil || sessionID == "" {
		return true
	}
	owner, _, err := s.Sessions.Load(ctx, sessionID)
	if err != nil {
		return true
	}
	return owner == accountID
}

func (s *Service) saveSession(ctx context.Context, in ChatInput, msg string, out intent.Intent, history []Turn, tier string) {
	if tier == TierGuest || s.Sessions == nil {
		return
	}
	turns := append(history,
		Turn{Role: "user", Content: msg},
		Turn{Role: "assistant", Content: intentSummary(out)},
	)
	turns = trimHistory(turns, s.settingInt("assistant.session.turns", 20, 1, 100), maxHistoryRunes)
	_ = s.Sessions.Save(ctx, in.SessionID, in.AccountID, turns)
}

func (s *Service) saveAgentSession(ctx context.Context, in ChatInput, msg, answer string, history []Turn, tier string) {
	if tier == TierGuest || s.Sessions == nil {
		return
	}
	turns := append(history,
		Turn{Role: "user", Content: msg},
		Turn{Role: "assistant", Content: truncRunes(answer, 240)},
	)
	turns = trimHistory(turns, s.settingInt("assistant.session.turns", 20, 1, 100), maxHistoryRunes)
	_ = s.Sessions.Save(ctx, in.SessionID, in.AccountID, turns)
}

func trimHistory(turns []Turn, maxTurns, maxRunes int) []Turn {
	if len(turns) > maxTurns {
		turns = turns[len(turns)-maxTurns:]
	}
	total := 0
	for _, t := range turns {
		total += len([]rune(t.Content))
	}
	for len(turns) > 0 && total > maxRunes {
		total -= len([]rune(turns[0].Content))
		turns = turns[1:]
	}
	for len(turns) > 0 && turns[0].Role != "user" {
		turns = turns[1:]
	}
	return turns
}

func historyMessages(turns []Turn) []llm.Message {
	out := make([]llm.Message, 0, len(turns))
	for _, t := range turns {
		if t.Role != "user" && t.Role != "assistant" {
			continue
		}
		c := truncRunes(t.Content, 400)
		out = append(out, llm.Message{Role: t.Role, Content: c})
	}
	return out
}

func intentSummary(in intent.Intent) string {
	return "intent=" + in.Intent + "; keyword=" + in.Keyword +
		"; category=" + in.Category + "; area=" + in.Area + "; year=" + in.Year +
		"; language=" + in.Language + "; quality=" + in.Quality
}

func sessionDigest(id string) string {
	if id == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])[:32]
}
