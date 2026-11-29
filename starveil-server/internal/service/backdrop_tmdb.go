package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// TMDB 检索与匹配。
//
// 这一段是补图唯一会"补错"的地方：错了会在首页横卡上挂一张别的片子的海报，
// 而且没人会主动发现。所以匹配只认严格相等 + 年份核对，"可能对"的一律放过，
// 宁可 state=2（无匹配）留白——前端空值时会退回竖图，比错图好。

const (
	tmdbAPIBase   = "https://api.themoviedb.org/3"
	tmdbImageBase = "https://image.tmdb.org/t/p/original"
)

// errBackdropKeyRejected 表示 TMDB 认为 key 无效。
//
// 单独一类错误而不是混进"请求失败"：key 错了继续跑，会把剩下每一条的
// 重试次数都烧掉，最后整库一起落到 state=3，运营还以为"都没横图"。
var errBackdropKeyRejected = errors.New("tmdb: api key 被拒绝")

// tmdbSearch 是检索客户端。一次构造复用连接，后台点一次补图要发成百上千个请求。
type tmdbSearch struct {
	client *http.Client
}

func newTMDBSearch() *tmdbSearch {
	// 单次 10 秒：TMDB 偶发慢，但补图是后台任务，一条卡住不该拖死整轮。
	return &tmdbSearch{client: &http.Client{Timeout: 10 * time.Second}}
}

// tmdbCandidate 是 search/multi 的一条结果，只取判定与落库需要的字段。
type tmdbCandidate struct {
	ID            int      `json:"id"`
	MediaType     string   `json:"media_type"`
	OriginCountry []string `json:"origin_country"`
	Title         string   `json:"title"`
	Name          string   `json:"name"`
	OriginalTitle string   `json:"original_title"`
	OriginalName  string   `json:"original_name"`
	ReleaseDate   string   `json:"release_date"`
	FirstAirDate  string   `json:"first_air_date"`
	BackdropPath  string   `json:"backdrop_path"`
	VoteCount     int      `json:"vote_count"`
}

type tmdbSearchResponse struct {
	Results []tmdbCandidate `json:"results"`
}

// search 按片名检索电影与剧集。
func (t *tmdbSearch) search(ctx context.Context, apiKey, query string) ([]tmdbCandidate, error) {
	params := url.Values{}
	params.Set("query", query)
	params.Set("language", "zh-CN")
	params.Set("api_key", apiKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tmdbAPIBase+"/search/multi?"+params.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("tmdb: 构造请求失败: %w", err)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tmdb: 请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, errBackdropKeyRejected
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tmdb: 响应状态 %d", resp.StatusCode)
	}

	// 正常响应只有几十 KB，限 4MB 是双保险：异常大包不该把进程内存吃掉。
	var out tmdbSearchResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("tmdb: 解析响应失败: %w", err)
	}
	return out.Results, nil
}

var (
	// 季数标记：中文采集站习惯把「第二季」「第2季」直接拼在片名里，
	// TMDB 的条目名不带这个后缀，不去掉就是永远"完全不等"。
	backdropSeasonRe = regexp.MustCompile(`第[0-9一二三四五六七八九十百零两]+季`)
	// 成对的括号内容：年份、别名、清晰度、演员表都塞在里面。
	// 全角半角混用是常态，四种括号一起处理。
	backdropBracketRe = regexp.MustCompile(`[【\[（(][^】\]）)]*[】\]）)]`)
	/*
	 * 片名末尾直接粘着的年份：采集站把「打歌2026」「歌手2026」整成一个片名，
	 * 而 TMDB 条目名只有「打歌」「歌手」，不去掉这一截就永远"完全不等"。
	 *
	 * 只剥末尾四位，且剥完为空就还原——《2012》这类片名整个就是年份。
	 */
	backdropTrailingYearRe = regexp.MustCompile(`(?:19|20)\d{2}$`)
)

// backdropNoiseReplacer 是噪声词表：语言、字幕、清晰度、剪辑版本。
//
// 三条规矩：
//  1. 长词写在前面（"中文字幕"先于"中字"、"原声版"先于"原声"），否则先命中的
//     短词会留下残字——"原声版"被"原声"吃掉会剩一个"版"，片名照样对不上。
//  2. 语言词要连"版"一起列（"英语版"），只列"英语"会剩"版"。
//  3. 采集站片名常见的三种尾巴：语言标记、版本标记（完整版/原声版/无删减）、
//     清晰度标记，三类都要覆盖。漏一类就是整批片子「无匹配」。
var backdropNoiseReplacer = strings.NewReplacer( //nolint:gochecknoglobals // 只读片名噪声词表
	"中文字幕", "", "中字", "",
	"国语版", "", "粤语版", "", "英语版", "", "日语版", "", "韩语版", "",
	"原声版", "", "原音版", "", "原声中字", "",
	"国语", "", "国配", "", "粤语", "", "英语", "", "日语", "", "韩语", "",
	"原声", "",
	"无删减", "", "未删减", "", "完整版", "", "抢先版", "",
	"高清", "", "蓝光", "", "4k", "", "hdr", "",
	"hd", "", "bd", "", "dvd", "", "tc", "", "ts", "",
)

// cleanBackdropTitle 把采集站片名清成可以送去检索的样子。
//
// 顺序有讲究：先剥季数与括号，再转小写后剥噪声词——
// 噪声表里是 "hd"/"bd" 这类小写形式，先转小写才能一次覆盖 HD/Hd/hd。
func cleanBackdropTitle(raw string) string {
	s := backdropSeasonRe.ReplaceAllString(raw, " ")
	s = backdropBracketRe.ReplaceAllString(s, " ")
	s = strings.ToLower(s)
	s = backdropNoiseReplacer.Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	// 末尾粘着的年份：只有在剥完还剩下内容时才接受，否则《2012》会被清成空串
	if stripped := strings.TrimSpace(backdropTrailingYearRe.ReplaceAllString(s, "")); stripped != "" {
		s = stripped
	}
	return s
}

// normalizeBackdropTitle 把片名压到"只比字符"：忽略空格、标点、符号与大小写。
//
// 不能只列几个常见标点：中文片名里的·、：、！与英文的 . : ' 都要算同一个东西，
// 所以按 unicode 分类判断而不是维护一张表。
func normalizeBackdropTitle(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// matchBackdrop 在候选里挑一条：片名完全相等 + 年份差 ≤ 1，多条取投票数最高。
//
// 投票数只在"都通过校验"的候选之间比较：TMDB 同名翻拍很多，
// 投票数高的通常就是运营想补的那一部。
func matchBackdrop(cands []tmdbCandidate, title, year string) (tmdbCandidate, bool) {
	target := normalizeBackdropTitle(title)
	if target == "" {
		return tmdbCandidate{}, false
	}
	wantYear, hasYear := parseBackdropYear(year)

	var best tmdbCandidate
	bestVotes := -1
	for _, c := range cands {
		if c.MediaType == "person" {
			// search/multi 会把同名演员一起返回，他们没有发行日期，
			// 库里有年份时会被年份校验收掉，但库里没年份时会误配。
			continue
		}
		if !backdropNameMatches(c, target) || !backdropYearMatches(c, wantYear, hasYear) {
			continue
		}
		if c.VoteCount > bestVotes {
			best, bestVotes = c, c.VoteCount
		}
	}
	if bestVotes >= 0 {
		return best, true
	}
	/*
	 * 第二步：年份对不上、但片名**完全相等且只有一个候选**时，收下它。
	 *
	 * 综艺/剧集在 TMDB 上的首播年份是"第一季"的年份，而采集站标的是一集一季的
	 * 播出年（《密室大逃脱 第八季》库内 2026，TMDB 剧集首播 2019），差 7 年。
	 * 这种情况自动匹配原来永远失败，只能人工。
	 *
	 * 只在"唯一命中"时才接受：同名片子（翻拍、续集）一旦有两个候选，
	 * 就交回人工判断——补错图会一直挂在首页，比补不到更糟。
	 */
	var only tmdbCandidate
	matched := 0
	for _, c := range cands {
		if c.MediaType == "person" || !backdropNameMatches(c, target) {
			continue
		}
		only = c
		matched++
	}
	if matched == 1 {
		return only, true
	}
	return tmdbCandidate{}, false
}

// backdropNameMatches 要求四个名字里任意一个与目标**完全相等**（规范化后）。
//
// 不做前缀/包含匹配：中文片名包含关系太常见（"流浪地球"与"流浪地球2"），
// 一旦放宽，补到的就是续集的海报。
func backdropNameMatches(c tmdbCandidate, target string) bool {
	for _, name := range []string{c.Title, c.Name, c.OriginalTitle, c.OriginalName} {
		if name != "" && normalizeBackdropTitle(name) == target {
			return true
		}
	}
	return false
}

// backdropYearMatches 核对年份，差 1 年以内算同一部（跨年上映、首播地区不同）。
//
// 库里有年份但 TMDB 没给日期时按"无法核对"拒绝：误配一张别的片子的横图，
// 比这一条补不到更糟——错图会一直挂在首页，而且没人会主动去查。
func backdropYearMatches(c tmdbCandidate, wantYear int, hasYear bool) bool {
	if !hasYear {
		return true
	}
	got, ok := parseBackdropYear(firstNonEmpty(c.ReleaseDate, c.FirstAirDate))
	if !ok {
		return false
	}
	diff := got - wantYear
	return diff >= -1 && diff <= 1
}

// parseBackdropYear 从 "2023" / "2023-05-01" 这类值里取年份。
// 越界的年份当不存在：库里见过 0 与 0000，拿去比对只会误伤。
func parseBackdropYear(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if len(s) < 4 {
		return 0, false
	}
	year, err := strconv.Atoi(s[:4])
	if err != nil || year < 1880 || year > 2200 {
		return 0, false
	}
	return year, true
}

// candidateTitle 取一个给人看的名字，写进进度日志。
func candidateTitle(c tmdbCandidate) string {
	for _, name := range []string{c.Title, c.Name, c.OriginalTitle, c.OriginalName} {
		if strings.TrimSpace(name) != "" {
			return name
		}
	}
	return "未知条目"
}

// tmdbRef 把候选压成 movie:637536 / tv:94686 这种可回溯的引用。
//
// 存进 vod.backdrop_tmdb 之后，后台详情里能直接拼出 TMDB 页面地址核对——
// 只有图片 URL 时，运营看到一张不对的图根本无从查起。
func tmdbRef(c tmdbCandidate) string {
	kind := c.MediaType
	if kind != "tv" {
		kind = "movie"
	}
	return kind + ":" + strconv.Itoa(c.ID)
}

/*
 * 手动指定条目：运营把 TMDB 页面链接粘进来，直接按 id 取横图。
 *
 * 为什么要这条路：自动匹配靠"片名 + 年份"完全相等，而采集站的片名末尾常年
 * 挂着季数、年份、语言版本（「打歌2026」「密室大逃脱第八季」），这类条目
 * 自动匹配基本命中不了；反过来放宽成前缀匹配又会补到续集的海报上。
 * 与其把匹配规则越调越脆，不如给一条"人工点名"的通道。
 */

// tmdbPageRefRe 从 TMDB 页面链接里取 (类型, id)。
//
// 支持这几种形态（前后空格与 query 都容忍）：
//
//	https://www.themoviedb.org/movie/12345-xxx
//	https://www.themoviedb.org/tv/1399-game-of-thrones/season/2
//	tmdb.org/tv/1399
//
// 也接受已经算好的 "tv:1399" / "movie:12345"。
var tmdbPageRefRe = regexp.MustCompile(`(?i)(?:themoviedb\.org/)?(movie|tv)/(\d+)`)

// ParseTMDBRef 把手填的链接或 `tv:1399` 解析成 (kind, id)。
func ParseTMDBRef(raw string) (string, int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0, false
	}
	if m := tmdbPageRefRe.FindStringSubmatch(s); m != nil {
		id, err := strconv.Atoi(m[2])
		if err != nil || id <= 0 {
			return "", 0, false
		}
		return strings.ToLower(m[1]), id, true
	}
	if kind, idText, ok := strings.Cut(s, ":"); ok {
		kind = strings.ToLower(strings.TrimSpace(kind))
		if kind != "movie" && kind != "tv" {
			return "", 0, false
		}
		id, err := strconv.Atoi(strings.TrimSpace(idText))
		if err != nil || id <= 0 {
			return "", 0, false
		}
		return kind, id, true
	}
	return "", 0, false
}

// detail 按 id 取单条详情（含 backdrop_path）。
//
// 用详情而不是"搜索后取第一条"：运营点名的是具体条目，同名片子很多，
// 再走一次搜索等于把他的人工判断又交回给自动匹配。
func (t *tmdbSearch) detail(ctx context.Context, apiKey, kind string, id int) (tmdbCandidate, error) {
	if kind != "movie" && kind != "tv" {
		return tmdbCandidate{}, fmt.Errorf("tmdb: 不支持的类型 %q", kind)
	}
	params := url.Values{}
	params.Set("language", "zh-CN")
	params.Set("api_key", apiKey)

	endpoint := tmdbAPIBase + "/" + kind + "/" + strconv.Itoa(id) + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return tmdbCandidate{}, fmt.Errorf("tmdb: 构造请求失败: %w", err)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return tmdbCandidate{}, fmt.Errorf("tmdb: 请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return tmdbCandidate{}, errBackdropKeyRejected
	}
	if resp.StatusCode == http.StatusNotFound {
		return tmdbCandidate{}, fmt.Errorf("tmdb: 该链接指向的条目不存在（%s/%d）", kind, id)
	}
	if resp.StatusCode != http.StatusOK {
		return tmdbCandidate{}, fmt.Errorf("tmdb: 响应状态 %d", resp.StatusCode)
	}

	var c tmdbCandidate
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&c); err != nil {
		return tmdbCandidate{}, fmt.Errorf("tmdb: 解析响应失败: %w", err)
	}
	c.MediaType = kind
	c.ID = id
	return c, nil
}
