package mysql

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

/*
 * 列表 / 卡片 / 精选位的简介兜底。
 *
 * macCMS 那边 vod_blurb 常年为空，正文都在 vod_content（HTML）里：
 * - 首页编辑精选、热度榜、猜你喜欢走 block_vods，blurb 为空会让横卡副标题退回年份；
 * - 短剧信息流走 v1.vod 列表，blurb 为空会让切到下一部短剧时简介缺席、等详情回来才闪出。
 *
 * 这里用单次主键 IN 查询只给“空简介”的行批量补正文摘要（LEFT 截取前缀，避免拖整段长 HTML），
 * 既消除 N+1 往返，又不把大字段带进列表排序临时表。详情接口的完整兜底逻辑不动。
 */

/** 列表/卡片简介字符上限：两行简介与单行副标题都够用，避免把整篇 HTML 放进列表响应。 */
const blurbPreviewRunes = 80

/** 批量摘要读取的原始正文前缀上限：512 字符远超 80 字可见摘要，省传输也不截短有效文本。 */
const blurbRawPrefixChars = 512

// contentBlurbByID 读正文并压成一句可读文本；查不到返回空串。
func contentBlurbByID(ctx context.Context, db *DB, id int) string {
	var raw string
	if err := db.db.QueryRowContext(ctx,
		"SELECT COALESCE(content,'') FROM vod WHERE id = ?", id).Scan(&raw); err != nil {
		return ""
	}
	return stripHTML(raw)
}

// fillBlurbFallback 给简介为空的条目批量补正文摘要（只补空的，已有值不动）。
func fillBlurbFallback(ctx context.Context, db *DB, items []vod.Item) {
	if db == nil || len(items) == 0 {
		return
	}
	missingIdx, args := collectMissingBlurbIDs(items)
	if len(missingIdx) == 0 {
		return
	}
	//nolint:gosec // 占位符数量来自切片长度，值全部走参数
	sqlText := "SELECT id, LEFT(COALESCE(content,''), ?) FROM vod WHERE id IN (" + placeholders(len(missingIdx)) + ")"
	queryArgs := make([]any, 0, len(args)+1)
	queryArgs = append(queryArgs, blurbRawPrefixChars)
	queryArgs = append(queryArgs, args...)
	rows, err := db.db.QueryContext(ctx, sqlText, queryArgs...)
	if err != nil {
		return
	}
	defer func() { _ = rows.Close() }()

	byID := scanBlurbPreviews(rows, len(missingIdx))
	for _, idx := range missingIdx {
		if text := byID[items[idx].ID]; text != "" {
			items[idx].Blurb = text
		}
	}
}

func collectMissingBlurbIDs(items []vod.Item) ([]int, []any) {
	missingIdx := make([]int, 0, len(items))
	args := make([]any, 0, len(items))
	for i := range items {
		if strings.TrimSpace(items[i].Blurb) != "" || items[i].ID <= 0 {
			continue
		}
		missingIdx = append(missingIdx, i)
		args = append(args, items[i].ID)
	}
	return missingIdx, args
}

func scanBlurbPreviews(rows interface {
	Next() bool
	Scan(dest ...any) error
}, capacity int) map[int]string {
	byID := make(map[int]string, capacity)
	for rows.Next() {
		var id int
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return byID
		}
		if text := previewBlurbFromHTML(raw); text != "" {
			byID[id] = text
		}
	}
	return byID
}

// previewBlurbFromHTML 将可能被前缀截断的正文 HTML 转成不超过 blurbPreviewRunes 字的纯文本摘要。
func previewBlurbFromHTML(raw string) string {
	trimmed := trimTruncatedOpenTag(raw)
	text := strings.TrimSpace(stripHTML(trimmed))
	if text == "" {
		return ""
	}
	return clipRunes(text, blurbPreviewRunes)
}

// trimTruncatedOpenTag 仅在达到前缀截取上限且尾部存在未闭合标签时丢弃半截 `<...`。
func trimTruncatedOpenTag(raw string) string {
	if utf8.RuneCountInString(raw) < blurbRawPrefixChars {
		return raw
	}
	lastLT := strings.LastIndexByte(raw, '<')
	if lastLT >= 0 && strings.IndexByte(raw[lastLT:], '>') < 0 {
		return raw[:lastLT]
	}
	return raw
}

// clipRunes 按字符截断：中文按字节截会把最后一个字劈成半个。
func clipRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
