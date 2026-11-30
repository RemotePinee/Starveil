package mysql

import (
	"context"
	"time"
)

// AssistantUsage 是 assistant_usage 的一行成本记录。
type AssistantUsage struct {
	Caller       string
	AdminID      int64
	SessionID    string
	RequestID    string
	CallType     string
	Tier         string
	Provider     string
	Model        string
	InputTokens  int
	OutputTokens int
	LatencyMS    int
	TTFBMS       int
	FinishReason string
	At           time.Time
}

// AssistantRepo 是助手成本与配置的存储。
type AssistantRepo struct{ db *DB }

// NewAssistantRepo 构造助手仓库。
func NewAssistantRepo(db *DB) *AssistantRepo { return &AssistantRepo{db: db} }

// InsertUsage 写一行成本；at 为零时用当前时间。
func (r *AssistantRepo) InsertUsage(ctx context.Context, u AssistantUsage) error {
	const q = `INSERT INTO assistant_usage
 (caller, admin_id, session_id, request_id, call_type, tier, provider, model,
  input_tokens, output_tokens, latency_ms, ttfb_ms, finish_reason, created_at)
 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`
	at := u.At
	if at.IsZero() {
		at = time.Now()
	}
	var adminID any
	if u.AdminID > 0 {
		adminID = u.AdminID
	}
	var sessionID any
	if u.SessionID != "" {
		sessionID = u.SessionID
	}
	_, err := r.db.db.ExecContext(ctx, q, u.Caller, adminID, sessionID, u.RequestID,
		u.CallType, u.Tier, u.Provider, u.Model,
		u.InputTokens, u.OutputTokens, u.LatencyMS, u.TTFBMS, u.FinishReason, at)
	return err
}
