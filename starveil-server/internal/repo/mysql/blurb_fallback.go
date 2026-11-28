package mysql

import (
	"context"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

/*
 * 卡片/精选位的简介兜底。
 *
 * macCMS 那边 vod_blurb 常年为空，正文都在 vod_content（HTML）里：后台配的
 * 编辑精选、热度榜、猜你喜欢走的是 block_vods 这条查询，它直接扫 blurb 列，
 * 于是 App 端拿到的简介全是空——横卡副标题只能退回年份。
 *
 * 这里在扫描完之后只给"空简介"的行补一次正文摘要：条数是个位到十几条，
 * 而且只查空的那几行；详情与批量接口各自的兜底逻辑不动。
 */

/** 副标题长度上限：卡片只显示一行，再长也被省略号截掉，白白撑大响应。 */
const blurbPreviewRunes = 80

// contentBlurbByID 读正文并压成一句可读文本；查不到返回空串。
func contentBlurbByID(ctx context.Context, db *DB, id int) string {
	var raw string
	if err := db.db.QueryRowContext(ctx,
		"SELECT COALESCE(content,'') FROM vod WHERE id = ?", id).Scan(&raw); err != nil {
		return ""
	}
	return stripHTML(raw)
}

// fillBlurbFallback 给简介为空的条目补正文摘要（只补空的，已有值不动）。
func fillBlurbFallback(ctx context.Context, db *DB, items []vod.Item) {
	for i := range items {
		if strings.TrimSpace(items[i].Blurb) != "" {
			continue
		}
		text := strings.TrimSpace(contentBlurbByID(ctx, db, items[i].ID))
		if text == "" {
			continue
		}
		items[i].Blurb = clipRunes(text, blurbPreviewRunes)
	}
}

// clipRunes 按字符截断：中文按字节截会把最后一个字劈成半个。
func clipRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
