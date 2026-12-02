// Package kb 是后台助手的知识库。
//
// 结构：data/*.md 每个文件是一篇功能说明，按 `## ` 切成小节建立索引。
// 检索：中文按 2-gram、英文按词切，标题命中权重高于正文；不做 embedding，
// 语料只有几十个小节，倒排足够，且部署不依赖外部服务。
//
// 约束：知识条目必须与后台真实路由/设置项一致（见 internal/transport/handlers/admin_routes.go
// 与 frontend/admin/src/features/settings/schema），改功能要同步改条目。
package kb

import (
	"embed"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

//go:embed data/*.md
var dataFS embed.FS

// Entry 是一个可检索的最小单元：某一篇文档里的一个小节。
type Entry struct {
	Doc     string // 文件名（不含 .md），用于去重与展示来源
	Title   string // 文档标题（frontmatter `title`，缺省回退文件名）
	Section string // 小节标题（`## `）；为空表示文档开头部分
	Kind    string // frontmatter `kind`：howto（怎么做）/ reference（字段字典）
	// Description 是 LLM 的触发条件（Agent Skills 规范）：写清「做什么 + 什么时候用」，
	// 它进 system prompt 的目录，模型据此决定要不要检索这篇。
	Description string
	Body        string
}

// Hit 是检索结果；Snippet 已截断，可直接展示。
type Hit struct {
	Doc     string
	Title   string
	Section string
	Snippet string
	Score   float64
}

// KB 是内存知识库：entries 顺序稳定，index 是 gram → 条目下标的倒排表。
type KB struct {
	entries []Entry
	index   map[string][]int
}

// Load 解析内嵌的 markdown，构建倒排索引。空数据不报错，检索返回空。
func Load() (*KB, error) {
	files, err := dataFS.ReadDir("data")
	if err != nil {
		return nil, fmt.Errorf("kb: 读取知识目录失败: %w", err)
	}
	k := &KB{index: map[string][]int{}}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
			continue
		}
		raw, err := dataFS.ReadFile("data/" + f.Name())
		if err != nil {
			return nil, fmt.Errorf("kb: 读取 %s 失败: %w", f.Name(), err)
		}
		doc := strings.TrimSuffix(f.Name(), ".md")
		meta, body := frontmatter(string(raw))
		k.entries = append(k.entries, split(doc, meta, body)...)
	}
	for i, e := range k.entries {
		for _, gram := range grams(e.Title + " " + e.Section + " " + e.Body) {
			k.index[gram] = append(k.index[gram], i)
		}
	}
	return k, nil
}

// maxHitsPerDoc 是单个文档在结果里的上限。
//
// 借鉴 khoj 的 collate/dedupe：同一篇文档的多个小节往往讲同一件事，
// limit=3 时三条都来自一篇等于只检索到一篇。按文档摊开，结果才有覆盖面。
const maxHitsPerDoc = 2

// Search 返回得分最高的小节；query 为空或没有命中时返回空。
//
// 两阶段（对齐 khoj 的 retrieve → rerank）：
//  1. 粗排：倒排命中次数 + 标题/小节整词命中加权；
//  2. 精排：查询 gram 在正文中的覆盖率，再按文档去重，避免一篇占满结果。
func (k *KB) Search(query string, limit int) []Hit {
	qs := grams(query)
	if len(qs) == 0 || len(k.entries) == 0 {
		return nil
	}
	scores := map[int]float64{}
	for _, gram := range qs {
		for _, idx := range k.index[gram] {
			scores[idx] += 1
		}
	}
	hits := make([]Hit, 0, len(scores))
	for idx, score := range scores {
		e := k.entries[idx]
		// 标题/小节命中额外加权：问「怎么加采集源」时，标题就叫「采集源」的那节应该排前面
		if strings.Contains(e.Section, query) || strings.Contains(e.Title, query) {
			score += 3
		}
		// 精排：查询里的 gram 有多少出现在该节正文，覆盖率越高越贴近问题。
		covered := 0
		for _, g := range qs {
			if strings.Contains(e.Body, g) {
				covered++
			}
		}
		score += float64(covered) / float64(len(qs))
		hits = append(hits, Hit{
			Doc: e.Doc, Title: e.Title, Section: e.Section,
			Snippet: snippet(e.Body), Score: score,
		})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Section < hits[j].Section
	})
	perDoc := map[string]int{}
	out := hits[:0]
	for _, h := range hits {
		if perDoc[h.Doc] >= maxHitsPerDoc {
			continue
		}
		perDoc[h.Doc]++
		out = append(out, h)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// split 按 `## ` 切小节；`# ` 行不再改写标题——frontmatter 是权威，
// 正文标题只作阅读用，避免两处不一致时检索结果和目录对不上。
func split(doc string, meta map[string]string, raw string) []Entry {
	lines := strings.Split(raw, "\n")
	title := meta["title"]
	if title == "" {
		title = doc
	}
	kind, desc := meta["kind"], meta["description"]
	if kind == "" {
		kind = "howto"
	}
	section := ""
	var body strings.Builder
	var out []Entry
	flush := func() {
		text := strings.TrimSpace(body.String())
		if text != "" {
			out = append(out, Entry{
				Doc: doc, Title: title, Section: section,
				Kind: kind, Description: desc, Body: text,
			})
		}
		body.Reset()
	}
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "# "):
			// 正文 H1 只是人读的标题，索引与检索以 frontmatter 为准。
		case strings.HasPrefix(line, "## "):
			flush()
			section = strings.TrimSpace(strings.TrimPrefix(line, "## "))
		default:
			body.WriteString(line)
			body.WriteByte('\n')
		}
	}
	flush()
	return out
}

// frontmatter 只解析单层 `key: value`：知识库语料是自家人写的，
// 不需要完整 YAML。没有 frontmatter 时返回空 map 与原文。
func frontmatter(raw string) (map[string]string, string) {
	meta := map[string]string{}
	if !strings.HasPrefix(raw, "---\n") {
		return meta, raw
	}
	end := strings.Index(raw[4:], "\n---\n")
	if end < 0 {
		return meta, raw
	}
	for _, line := range strings.Split(raw[4:4+end], "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		meta[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return meta, raw[4+end+5:]
}

// Index 生成 llms.txt 风格的目录：标题 + 一句话定位 + 每篇一行。
//
// 规范见 llmstxt.org：H1 唯一、blockquote 摘要、分区用 H2、条目是
// `[名称](位置): 说明`。这里不列 URL——语料在二进制里，位置就是文件名。
func (k *KB) Index() string {
	var b strings.Builder
	b.WriteString("# 后台操作手册\n\n")
	b.WriteString("> 按功能分篇的 how-to（怎么做）与自动生成的 reference（字段字典）。\n")
	b.WriteString("> 查具体配置项看 reference；想完成一件事看 howto。\n\n")
	seen := map[string]bool{}
	for _, e := range k.entries {
		if seen[e.Doc] {
			continue
		}
		seen[e.Doc] = true
		desc := e.Description
		if desc == "" {
			desc = e.Kind
		}
		fmt.Fprintf(&b, "- [%s](%s.md): %s\n", e.Title, e.Doc, desc)
	}
	return b.String()
}

// grams 切检索单元：连续汉字取 2-gram，ASCII 单词整体保留。
func grams(s string) []string {
	var out []string
	var cjk []rune
	var word []rune
	flushWord := func() {
		if len(word) > 1 {
			out = append(out, strings.ToLower(string(word)))
		}
		word = word[:0]
	}
	flushCJK := func() {
		for i := 0; i+1 < len(cjk); i++ {
			out = append(out, string(cjk[i:i+2]))
		}
		cjk = cjk[:0]
	}
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			flushWord()
			cjk = append(cjk, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			word = append(word, r)
		default:
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()
	return out
}

// snippet 取正文前 160 个字符，够展示一行半，不把整节塞进响应。
func snippet(body string) string {
	flat := strings.Join(strings.Fields(body), " ")
	runes := []rune(flat)
	if len(runes) <= 160 {
		return flat
	}
	return string(runes[:160]) + "…"
}
