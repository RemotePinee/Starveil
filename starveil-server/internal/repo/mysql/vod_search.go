package mysql

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

/*
 * 片名搜索的两条路径。
 *
 * 生产口径：中文片名走 ngram 全文索引（migrations/0084），单字关键词仍走 LIKE。
 *
 * 为什么不能一律 LIKE：前置通配符 '%%kw%%' 用不上 B+Tree，32 万行（还在涨）
 * 每次都是全表扫 + 逐行比较，后台选片与 Web 搜索都要等几百毫秒到几秒。
 *
 * 为什么不能一律 MATCH：ngram 的 token 大小固定为 2，单个汉字在索引里不存在，
 * MATCH 会返回空集——搜索框敲一个字就没结果，比慢更糟。
 *
 * 索引是否就绪用 60 秒 TTL 探测一次缓存：部署时经常"先换二进制、后跑迁移"，
 * 探测让这两种顺序都能用，而不是让搜索接口直接 500。
 */

// nameSearch 返回片名匹配条件与参数；alias 是表别名（如 "v"）。
func nameSearch(alias, keyword string, fulltext bool) (string, any) {
	kw := strings.TrimSpace(keyword)
	if fulltext && utf8.RuneCountInString(kw) >= 2 {
		return "MATCH(" + alias + ".name) AGAINST (? IN BOOLEAN MODE)", kw
	}
	return alias + ".name LIKE ?", "%" + escapeLike(kw) + "%"
}

// wantFulltext 判断这个关键词是否够长到能走 ngram。
func wantFulltext(keyword string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(keyword)) >= 2
}

type fulltextProbe struct {
	mu        sync.Mutex
	checkedAt time.Time
	ready     bool
}

var vodFulltext fulltextProbe         //nolint:gochecknoglobals // 全文索引探测结果缓存，需跨请求共享
var vodActorFulltext fulltextProbe    //nolint:gochecknoglobals // ft_vod_actor 探测缓存
var vodDirectorFulltext fulltextProbe //nolint:gochecknoglobals // ft_vod_director 探测缓存

// fulltextReady 探测 vod.name 上是否已经有 ngram 全文索引（带 60 秒缓存）。
func fulltextReady(ctx context.Context, db *DB) bool {
	return indexReady(ctx, db, &vodFulltext, "ft_vod_name")
}

func indexReady(ctx context.Context, db *DB, cache *fulltextProbe, indexName string) bool {
	if db == nil {
		return false
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if time.Since(cache.checkedAt) < time.Minute {
		return cache.ready
	}
	var n int
	err := db.db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'vod' AND INDEX_NAME = ?`, indexName).Scan(&n)
	cache.checkedAt = time.Now()
	cache.ready = err == nil && n > 0
	return cache.ready
}

// SearchByText 在片名/简介/正文/演职员中按关键词模糊检索，供 AI 助手兜底。
func (r *VodRepo) SearchByText(ctx context.Context, f vod.Filter, term string) ([]vod.Item, error) {
	term = strings.TrimSpace(term)
	if term == "" {
		return nil, nil
	}
	f.Keyword, f.TypeIDs, f.CategoryID = "", nil, 0
	f = f.Normalized()
	joins, joinArgs, where, whereArgs := vodFilterSQL(ctx, r.db, f)
	like := "%" + escapeLike(term) + "%"
	where += " AND (v.name LIKE ? OR v.blurb LIKE ? OR v.content LIKE ? OR v.actor LIKE ? OR v.director LIKE ?)"
	args := make([]any, 0, len(joinArgs)+len(whereArgs)+7)
	args = append(args, joinArgs...)
	args = append(args, whereArgs...)
	args = append(args, like, like, like, like, like, f.Limit, f.Offset())
	//nolint:gosec // 只拼常量列名与白名单排序，所有值走占位符
	sqlText := injectJoins(query(qVodList), joins) + where + " ORDER BY " + orderClause(f.Order) + " LIMIT ? OFFSET ?"
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 文本检索失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanItems(rows)
}

// SearchByCredit 仅按演员/导演字段检索片库，避免片名碰巧含同字（如搜“成龙”误中“鲤跃成龙”）。
func (r *VodRepo) SearchByCredit(ctx context.Context, f vod.Filter, actor, director string) ([]vod.Item, error) {
	actor = strings.TrimSpace(actor)
	director = strings.TrimSpace(director)
	if actor == "" && director == "" {
		return nil, nil
	}
	f.Keyword = ""
	f = f.Normalized()
	joins, joinArgs, where, whereArgs := vodFilterSQL(ctx, r.db, f)
	extraWhere, extraArgs := creditClause(ctx, r.db, actor, director)
	where += extraWhere
	args := make([]any, 0, len(joinArgs)+len(whereArgs)+len(extraArgs)+2)
	args = append(args, joinArgs...)
	args = append(args, whereArgs...)
	args = append(args, extraArgs...)
	args = append(args, f.Limit, f.Offset())
	//nolint:gosec // 只拼常量列名与白名单排序，所有值走占位符
	sqlText := injectJoins(query(qVodList), joins) + where + " ORDER BY " + orderClause(f.Order) + " LIMIT ? OFFSET ?"
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 演职员检索失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanItems(rows)
}

func creditClause(ctx context.Context, db *DB, actor, director string) (string, []any) {
	actorFt := wantFulltext(actor) && indexReady(ctx, db, &vodActorFulltext, "ft_vod_actor")
	directorFt := wantFulltext(director) && indexReady(ctx, db, &vodDirectorFulltext, "ft_vod_director")
	if actor != "" && director != "" && strings.EqualFold(actor, director) {
		aExpr, aArg := creditFieldExpr("v.actor", actor, actorFt)
		dExpr, dArg := creditFieldExpr("v.director", director, directorFt)
		return " AND (" + aExpr + " OR " + dExpr + ")", []any{aArg, dArg}
	}
	var sb strings.Builder
	var args []any
	if actor != "" {
		expr, arg := creditFieldExpr("v.actor", actor, actorFt)
		sb.WriteString(" AND " + expr)
		args = append(args, arg)
	}
	if director != "" {
		expr, arg := creditFieldExpr("v.director", director, directorFt)
		sb.WriteString(" AND " + expr)
		args = append(args, arg)
	}
	return sb.String(), args
}

func creditFieldExpr(col, term string, fulltext bool) (string, any) {
	kw := strings.TrimSpace(term)
	if fulltext && wantFulltext(kw) {
		return "MATCH(" + col + ") AGAINST (? IN BOOLEAN MODE)", kw
	}
	return col + " LIKE ?", "%" + escapeLike(kw) + "%"
}
