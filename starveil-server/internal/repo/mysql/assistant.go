package mysql

import (
	"context"
	"strings"
	"time"
	"unicode"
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

// AssistantWishlistRow 是未收录求片榜单的一行。
type AssistantWishlistRow struct {
	ID              int64  `json:"id"`
	VodName         string `json:"vod_name"`
	VodYear         string `json:"vod_year"`
	TypeName        string `json:"type_name"`
	Hits            int    `json:"hits"`
	Status          string `json:"status"`
	LastRequestedAt string `json:"last_requested_at"`
}

// AssistantUsageSummary 汇总近期 AI 助手调用量与未收录热词，供后台 ops skill 只读查看。
type AssistantUsageSummary struct {
	Calls24h      int
	InputTokens   int64
	OutputTokens  int64
	PendingWishes int
}

// AssistantRepo 是助手成本、求片与运行洞察的存储。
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

// RecordWishlist 登记或累加一条未收录片名的求片次数。
func (r *AssistantRepo) RecordWishlist(ctx context.Context, name, year, typeName string) (int, error) {
	cleanName := strings.TrimSpace(name)
	norm := normalizeWishName(cleanName)
	if norm == "" {
		return 0, nil
	}
	now := time.Now()
	const q = `INSERT INTO assistant_wishlist
 (vod_name, norm_name, vod_year, type_name, hits, status, last_requested_at, created_at)
 VALUES (?,?,?,?,1,'pending',?,?)
 ON DUPLICATE KEY UPDATE
  hits = hits + 1,
  vod_year = IF(vod_year = '', VALUES(vod_year), vod_year),
  type_name = IF(type_name = '', VALUES(type_name), type_name),
  last_requested_at = VALUES(last_requested_at)`
	if _, err := r.db.db.ExecContext(ctx, q, cleanName, norm, strings.TrimSpace(year), strings.TrimSpace(typeName), now, now); err != nil {
		return 0, err
	}
	var hits int
	_ = r.db.db.QueryRowContext(ctx, `SELECT hits FROM assistant_wishlist WHERE norm_name = ?`, norm).Scan(&hits)
	return hits, nil
}

// ListWishlist 返回按求片热度排序的未收录片单。
func (r *AssistantRepo) ListWishlist(ctx context.Context, status string, limit int) ([]AssistantWishlistRow, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	var q string
	var args []any
	if status != "" && status != "all" {
		q = `SELECT id, vod_name, vod_year, type_name, hits, status,
 DATE_FORMAT(last_requested_at,'%Y-%m-%d %H:%i')
 FROM assistant_wishlist WHERE status = ? ORDER BY hits DESC, last_requested_at DESC LIMIT ?`
		args = []any{status, limit}
	} else {
		q = `SELECT id, vod_name, vod_year, type_name, hits, status,
 DATE_FORMAT(last_requested_at,'%Y-%m-%d %H:%i')
 FROM assistant_wishlist ORDER BY FIELD(status,'pending','fulfilled','ignored'), hits DESC, last_requested_at DESC LIMIT ?`
		args = []any{limit}
	}
	rows, err := r.db.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []AssistantWishlistRow
	for rows.Next() {
		var row AssistantWishlistRow
		if err := rows.Scan(&row.ID, &row.VodName, &row.VodYear, &row.TypeName, &row.Hits, &row.Status, &row.LastRequestedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// SetWishlistStatus 更新求片处理状态（pending / fulfilled / ignored）。
func (r *AssistantRepo) SetWishlistStatus(ctx context.Context, id int64, status string) error {
	switch status {
	case "pending", "fulfilled", "ignored":
	default:
		return ErrNotFound
	}
	res, err := r.db.db.ExecContext(ctx, `UPDATE assistant_wishlist SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteWishlist 删除单条求片记录。
func (r *AssistantRepo) DeleteWishlist(ctx context.Context, id int64) error {
	res, err := r.db.db.ExecContext(ctx, `DELETE FROM assistant_wishlist WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearWishlist 批量清理求片记录：scope=done 仅清已收录/已忽略，scope=all 清空全部。
func (r *AssistantRepo) ClearWishlist(ctx context.Context, scope string) (int64, error) {
	var q string
	switch scope {
	case "done":
		q = `DELETE FROM assistant_wishlist WHERE status IN ('fulfilled', 'ignored')`
	case "all":
		q = `DELETE FROM assistant_wishlist`
	default:
		return 0, ErrNotFound
	}
	res, err := r.db.db.ExecContext(ctx, q)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// UsageSummary 统计近 24h 助手调用量与待处理求片数。
func (r *AssistantRepo) UsageSummary(ctx context.Context) (AssistantUsageSummary, error) {
	var out AssistantUsageSummary
	since := time.Now().Add(-24 * time.Hour)
	err := r.db.db.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0)
 FROM assistant_usage WHERE created_at >= ?`, since).
		Scan(&out.Calls24h, &out.InputTokens, &out.OutputTokens)
	if err != nil {
		return out, err
	}
	_ = r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM assistant_wishlist WHERE status = 'pending'`).
		Scan(&out.PendingWishes)
	return out, nil
}

// CatalogHealth 统计片库总量与缺少横图数量，供后台 ops skill 只读查询。
func (r *AssistantRepo) CatalogHealth(ctx context.Context) (publishedTotal, missingBackdrop int, err error) {
	err = r.db.db.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(CASE WHEN COALESCE(backdrop,'') = '' THEN 1 ELSE 0 END), 0)
 FROM vod WHERE deleted_at IS NULL AND status = 'published'`).
		Scan(&publishedTotal, &missingBackdrop)
	return publishedTotal, missingBackdrop, err
}

func normalizeWishName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
