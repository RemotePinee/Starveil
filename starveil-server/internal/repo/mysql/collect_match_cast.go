package mysql

import "strings"

// 本文件是匹配的纯文本打分：与库、事务无关，便于单测。
// 匹配流程与候选落库见 collect_match.go。

// candidateScore 是入候选表的置信度：片名+年份是前提（60），交集每命中一个 +10。
func candidateScore(hits int) int {
	score := 60 + hits*10
	if score > 100 {
		score = 100
	}
	return score
}

// castOverlap 返回演员/导演交集命中数（0 表示没有硬证据）。
//
// 只有 >0 才算强匹配；零交集或任一侧字段缺失都只进候选表。
// 片段按中英文标点拆，大小写不敏感。
func castOverlap(aActor, aDirector, bActor, bDirector string) int {
	aAct, bAct := castTokens(aActor), castTokens(bActor)
	aDir, bDir := castTokens(aDirector), castTokens(bDirector)
	return len(castIntersect(aAct, bAct)) + len(castIntersect(aDir, bDir))
}

// castTokens 拆分演员/导演串，去掉空项与空格。
func castTokens(s string) map[string]struct{} {
	out := make(map[string]struct{}, 4)
	fields := strings.FieldsFunc(s, func(r rune) bool {
		switch r {
		case ',', '，', '、', '/', '|', ';', '；':
			return true
		}
		return false
	})
	for _, f := range fields {
		f = strings.ToLower(strings.TrimSpace(f))
		if f != "" {
			out[f] = struct{}{}
		}
	}
	return out
}

func castIntersect(a, b map[string]struct{}) map[string]struct{} {
	out := make(map[string]struct{})
	for k := range a {
		if _, ok := b[k]; ok {
			out[k] = struct{}{}
		}
	}
	return out
}
