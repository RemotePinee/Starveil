package mysql

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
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

var vodFulltext fulltextProbe //nolint:gochecknoglobals // 全文索引探测结果缓存，需跨请求共享

// fulltextReady 探测 vod.name 上是否已经有 ngram 全文索引（带 60 秒缓存）。
func fulltextReady(ctx context.Context, db *DB) bool {
	if db == nil {
		return false
	}
	vodFulltext.mu.Lock()
	defer vodFulltext.mu.Unlock()
	if time.Since(vodFulltext.checkedAt) < time.Minute {
		return vodFulltext.ready
	}
	var n int
	err := db.db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'vod' AND INDEX_NAME = 'ft_vod_name'`).Scan(&n)
	vodFulltext.checkedAt = time.Now()
	vodFulltext.ready = err == nil && n > 0
	return vodFulltext.ready
}
