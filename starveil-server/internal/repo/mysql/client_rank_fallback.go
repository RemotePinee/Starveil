package mysql

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// rankFallbackCandidate 是零播放兜底排序时的候选行，附带 year 供 Go 侧剔除未来/异常年份脏数据。
type rankFallbackCandidate struct {
	row  RankRow
	year string
}

// buildRankFallbackVodsQuery 用每个子分类按 (hits, score, year, id) 倒序取前 branchLimit 部的
// UNION ALL 代替跨分类大排序；命中 (category_id, status, deleted_at, hits, score, year, id) 复合索引尾部，
// 兼容 MySQL 5.7（不依赖窗口函数与降序索引语法）。
func buildRankFallbackVodsQuery(catIDs []int, branchLimit, outerLimit int) (string, []any) {
	if len(catIDs) == 1 {
		return `SELECT v.id, v.name, v.poster, v.remarks, v.hits, v.score, v.year
FROM vod v
WHERE v.status = 'published' AND v.deleted_at IS NULL AND v.category_id = ?
ORDER BY v.hits DESC, v.score DESC, v.year DESC, v.id DESC LIMIT ?`, []any{catIDs[0], outerLimit}
	}
	var sb strings.Builder
	args := make([]any, 0, len(catIDs)*2+1)
	for i, cid := range catIDs {
		if i > 0 {
			sb.WriteString(" UNION ALL ")
		}
		sb.WriteString(`(SELECT v.id, v.name, v.poster, v.remarks, v.hits, v.score, v.year FROM vod v
WHERE v.status = 'published' AND v.deleted_at IS NULL AND v.category_id = ?
ORDER BY v.hits DESC, v.score DESC, v.year DESC, v.id DESC LIMIT ?)`)
		args = append(args, cid, branchLimit)
	}
	sb.WriteString(" ORDER BY hits DESC, score DESC, year DESC, id DESC LIMIT ?")
	args = append(args, outerLimit)
	return sb.String(), args
}

// pickFallbackRankVods 对兜底候选做两件 SQL 索引里不方便做（或全做会失效）的收尾：
//  1. 已在 vod_play_daily 出场或无海报的影片排在最后；
//  2. 排除年份字段里的错别/未来值（如 "2066"、"209"），确保 2026/2025 新片排在老旧冷门片前面。
func pickFallbackRankVods(
	candidates []rankFallbackCandidate,
	vods []RankRow,
	seen map[int]bool,
	perCategory int,
	maxYear int,
) []RankRow {
	filtered := make([]rankFallbackCandidate, 0, len(candidates))
	for _, c := range candidates {
		if seen[c.row.VodID] {
			continue
		}
		seen[c.row.VodID] = true
		filtered = append(filtered, c)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		return rankFallbackLess(filtered[i], filtered[j], maxYear)
	})

	for _, c := range filtered {
		if len(vods) >= perCategory {
			break
		}
		vods = append(vods, c.row)
	}
	return vods
}

func rankFallbackLess(a, b rankFallbackCandidate, maxYear int) bool {
	aPoster := strings.TrimSpace(a.row.Poster) != ""
	bPoster := strings.TrimSpace(b.row.Poster) != ""
	if aPoster != bPoster {
		return aPoster
	}
	if a.row.Hits != b.row.Hits {
		return a.row.Hits > b.row.Hits
	}
	if a.row.Score != b.row.Score {
		return a.row.Score > b.row.Score
	}
	aYearOK := isReasonableReleaseYear(a.year, maxYear)
	bYearOK := isReasonableReleaseYear(b.year, maxYear)
	if aYearOK != bYearOK {
		return aYearOK
	}
	if aYearOK && a.year != b.year {
		return a.year > b.year
	}
	return a.row.VodID > b.row.VodID
}

// isReasonableReleaseYear 校验年份是 [1900, maxYear] 区间内的 4 位数字，防止 "2066"/"209" 抢占榜首。
func isReasonableReleaseYear(raw string, maxYear int) bool {
	s := strings.TrimSpace(raw)
	if len(s) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	y, err := strconv.Atoi(s)
	return err == nil && y >= 1900 && y <= maxYear
}

func scanFallbackCandidates(scanRows interface {
	Next() bool
	Scan(...any) error
	Err() error
}, capHint int) ([]rankFallbackCandidate, error) {
	out := make([]rankFallbackCandidate, 0, capHint)
	for scanRows.Next() {
		var it rankFallbackCandidate
		if err := scanRows.Scan(
			&it.row.VodID, &it.row.Name, &it.row.Poster, &it.row.Remarks,
			&it.row.Hits, &it.row.Score, &it.year,
		); err != nil {
			return nil, fmt.Errorf("mysql: 扫描补齐分类榜失败: %w", err)
		}
		out = append(out, it)
	}
	return out, scanRows.Err()
}
