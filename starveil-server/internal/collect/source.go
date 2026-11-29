package collect

import (
	"context"
	"crypto/md5" //nolint:gosec // 苹果CMS 兼容：md5(采集地址) 用作绑定前缀，不是安全摘要
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

/*
 * 采集源协议：一比一对齐苹果 CMS 的 Provide 接口与 Collect 模型。
 *
 * 关键约定（改代码前先读这几行）：
 * 1. api_url 是**完整采集地址**，形如
 *    https://站点/api.php/provide/vod/?key=xxx
 *    代码只往它后面追加 ac/pg/at，**不要拼路径**——拼接会把用户的地址拼成两遍。
 * 2. api_type 三态，对齐 macCMS 的 collect_type：
 *    0 自动（先试 XML，解析失败回退 JSON）/ 1 XML / 2 JSON。
 *    注意苹果CMS 的 1 是 XML、2 是 JSON，与"先 JSON 后 XML"的直觉相反；
 *    自动模式也按这个顺序来——生态的默认出口就是 XML。
 * 3. ac=list 时返回影片列表**外加** class 分类数组；
 *    ac 非 list 时苹果CMS 自己会把它改写成 videolist，这里照做。
 * 4. 附加参数（collect_param）原样拼在末尾，不参与编码——运营填的就是 &ct=1 这种。
 */

// APIType 对齐苹果 CMS 的 collect_type。
const (
	APITypeAuto = 0 // 先试 XML，失败回退 JSON（苹果CMS 生态的默认出口是 XML）
	APITypeXML  = 1
	APITypeJSON = 2
)

// NormalizeAPIType 把任意输入收敛到三态之一；未知值当自动处理。
func NormalizeAPIType(v int) int {
	switch v {
	case APITypeXML, APITypeJSON:
		return v
	default:
		return APITypeAuto
	}
}

// SourceType 是源站返回的一个分类。PID 是父分类，0 表示顶级——
// 苹果CMS 的分类是两级的，绑定页做级联时需要它。
type SourceType struct {
	// ID / PID 用 flexInt：源站给数字还是字符串都不该让整份响应解析失败，
	// 与 SourceItem 的数字字段同一套容错。
	ID   flexInt `json:"type_id"`
	PID  flexInt `json:"type_pid"`
	Name string  `json:"type_name"`
}

// SourcePage 是分页信息，XML 属性与 JSON 字段统一到这一套。
type SourcePage struct {
	Page        int
	PageCount   int
	PageSize    int
	RecordCount int
}

// SourceItem 是 macCMS 接口返回的单条影片。
//
// 后 8 个键一直由 videolist 接口下发，早先没收：缺了它们，客户端「题材 / 语言」
// 两行筛选没有候选值，影片的发布时间也永远是 NULL。键名保持苹果CMS 的大写形式。
//
// VodIsEnd 用 flexInt 收而不是 int：苹果CMS 的 vod_isend 一般回数字 0/1，但确实有站
// 回字符串 "1"，而 int 字段碰上 "1" 会让 json.Unmarshal 整个响应解析失败——一个字段的
// 形态问题升级成整条采集任务失败，比丢一个字段糟得多。flexInt 是包内已有的容错数字类型
// （见 source_json.go 的分页字段），数字与数字字符串都收，认不出来当 0。
type SourceItem struct {
	// 四个数字字段用 flexInt / flexString 收：同一字段在各家源站上的类型不一致
	// （1080zyku 的 vod_id 给字符串 "111008"，量子给数字 84646；vod_score 有的给 "0.0"、
	// 有的给 0.0）。用 int / string 硬接会让整个响应 unmarshal 失败——
	// 一个字段的形态问题升级成整条采集任务失败，比丢一个字段糟得多。
	VodID       flexInt    `json:"vod_id"`
	VodName     string     `json:"vod_name"`
	TypeID      flexInt    `json:"type_id"`
	TypeName    string     `json:"type_name"`
	VodPic      string     `json:"vod_pic"`
	VodRemarks  string     `json:"vod_remarks"`
	VodYear     string     `json:"vod_year"`
	VodArea     string     `json:"vod_area"`
	VodScore    flexString `json:"vod_score"`
	VodContent  string     `json:"vod_content"`
	VodHits     flexInt    `json:"vod_hits"`
	VodTime     string     `json:"vod_time"`
	VodPlayURL  string     `json:"vod_play_url"`
	VodPlayFrom string     `json:"vod_play_from"`

	VodSub         string  `json:"vod_sub"`
	VodClass       string  `json:"vod_class"`
	VodLang        string  `json:"vod_lang"`
	VodActor       string  `json:"vod_actor"`
	VodDirector    string  `json:"vod_director"`
	VodBlurb       string  `json:"vod_blurb"`
	VodPublishTime string  `json:"vod_publish_time"`
	VodPicSlide    string  `json:"vod_pic_slide"`
	VodIsEnd       flexInt `json:"vod_isend"`
}

// Fetcher 拉取采集源数据。
type Fetcher struct {
	client *http.Client
	ua     string
}

// NewFetcher 构造抓取器；timeout 为单次请求上限。
//
// 客户端带三道 SSRF 防护（协议白名单、拨号前 IP 校验、重定向复核），
// 见 safedial.go：采集地址是运营手填的，客户端不能假定它是善意地址。
func NewFetcher(timeout time.Duration, userAgent string) *Fetcher {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	if userAgent == "" {
		/*
		 * 与苹果CMS mac_curl_get 完全一致的浏览器 UA。
		 *
		 * 不能用自己的 "Starveil-Collect/1.0"：大量采集站在 nginx 层按 UA 拦
		 * 非浏览器客户端，实测目标站直接回 403 Forbidden。
		 */
		userAgent = "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 " +
			"(KHTML, like Gecko) Chrome/45.0.2454.101 Safari/537.36"
	}
	return &Fetcher{
		client: &http.Client{
			Timeout:       timeout,
			Transport:     safeTransport(),
			CheckRedirect: redirectGuard(maxRedirects),
		},
		ua: userAgent,
	}
}

// buildURL 在完整采集地址后面追加参数。
//
// 只处理分隔符，不碰路径：用户的地址可能已经带 ?key=xxx，
// 也可能带自己的 query，这里统一判断该用 ? 还是 &。
// extra 是运营填的附加参数（如 &ct=1），原样拼在末尾，不参与编码。
func buildURL(base string, params map[string]string, extra string) string {
	q := url.Values{}
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	var b strings.Builder
	b.WriteString(base)
	if qs := q.Encode(); qs != "" {
		if strings.Contains(base, "?") {
			b.WriteString("&")
		} else {
			b.WriteString("?")
		}
		b.WriteString(qs)
	}
	b.WriteString(extra)
	return b.String()
}

// get 发一次请求并返回响应体。所有请求都必须走这里，SSRF 校验与 UA 才不会被漏掉。
func (f *Fetcher) get(ctx context.Context, target string) ([]byte, error) {
	if err := ValidateSourceURL(target); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("collect: 构造请求失败: %w", err)
	}
	req.Header.Set("User-Agent", f.ua)
	/*
	 * Referer 设成目标 URL 自身 —— 苹果CMS 的 mac_curl_get 就是这么干的
	 * （CURLOPT_REFERER = $url）。部分源站在 nginx 里校验 Referer 来源，
	 * 缺失或空 Referer 一律 403。
	 */
	req.Header.Set("Referer", target)
	req.Header.Set("Accept", "*/*")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("collect: 请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("collect: 源站返回 %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("collect: 读取响应失败: %w", err)
	}
	return body, nil
}

// fetchOnce 按指定格式拉一次；返回 (列表, 分页, 分类, 错误)。
func (f *Fetcher) fetchOnce(ctx context.Context, base, format, ac string, q FetchQuery) ([]SourceItem, SourcePage, []SourceType, error) {
	params := fetchParams(ac, format, q)
	body, err := f.get(ctx, buildURL(base, params, q.Extra))
	if err != nil {
		return nil, SourcePage{}, nil, err
	}
	if format == "xml" {
		return parseXML(body)
	}
	return parseJSON(body)
}

// FetchPage 抓一页影片。
//
// 苹果CMS 在 ac 非 list 时会把 ac 改写成 videolist，这里保持一致。
func (f *Fetcher) FetchPage(ctx context.Context, base string, apiType, page int) ([]SourceItem, SourcePage, error) {
	items, pg, _, err := f.fetchAuto(ctx, base, apiType, "videolist", FetchQuery{Page: page})
	return items, pg, err
}

// FetchPageWith 按采集条件抓一页：分页 + 时段 + 关键字 + 源附加参数。
func (f *Fetcher) FetchPageWith(ctx context.Context, base string, apiType int, q FetchQuery) ([]SourceItem, SourcePage, error) {
	items, pg, _, err := f.fetchAuto(ctx, base, apiType, "videolist", q)
	return items, pg, err
}

// FetchByIDs 按源站影片 id 精确拉取（ac=detail&ids=）。
//
// 与分页采集的区别：这是「我要这几部」，源站按 ids 回详情，
// 不受页码、更新时间、关键字影响。
func (f *Fetcher) FetchByIDs(ctx context.Context, base string, apiType int, ids []int, extra string) ([]SourceItem, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.Itoa(id))
	}
	param := extra
	if param != "" {
		param += "&"
	}
	param += "ids=" + strings.Join(parts, ",")
	/*
	 * 走 fetchAuto 而不是 fetchOnce：自动模式（api_type=0）要能先 JSON、失败再退 XML。
	 * 之前这里用 apiFormat(apiType) 拼格式，而 apiFormat 在自动模式下恒返回 "json"，
	 * 等于详情接口被钉死在 JSON 上——同一个 Fetcher 两套行为，分页采集能回退、
	 * 按 id 采就直接整条失败。
	 */
	items, _, _, err := f.fetchAuto(ctx, base, apiType, "detail", FetchQuery{Page: 1, Extra: param})
	return items, err
}

// FetchTypes 拉分类列表（ac=list）。
//
// 苹果CMS 的分类只随 ac=list 返回：JSON 在 class[]，XML 在 <class>。
// 这里只取分类，影片列表顺手拿到就丢掉。
//
// 强制 JSON 时补一次 XML 回退：有些源站（包括本项目的 shortplay）
// ac=list 的 JSON 分支把 class 写成空数组，分类只在 XML 里出现。
// 苹果CMS 默认走 XML 所以能正常拉，而这里配了 api_type=2 就一条分类都拿不到。
// 回退只在「JSON 成功但 0 个分类」时发生，正常的 JSON 源不受影响。
func (f *Fetcher) FetchTypes(ctx context.Context, base string, apiType int, extra string) ([]SourceType, error) {
	_, _, types, err := f.fetchAuto(ctx, base, apiType, "list", FetchQuery{Page: 1, Extra: extra})
	if err == nil && len(types) > 0 {
		return types, nil
	}
	if NormalizeAPIType(apiType) == APITypeJSON {
		if _, _, xmlTypes, xmlErr := f.fetchOnce(ctx, base, "xml", "list", FetchQuery{Page: 1, Extra: extra}); xmlErr == nil && len(xmlTypes) > 0 {
			return xmlTypes, nil
		}
	}
	return types, err
}

// DetectFormat 探测源站支持的格式，返回 "json" 或 "xml"。
//
// 先按 XML 打一次 ac=list，解析失败再按 JSON 打——与 [fetchAuto] 的自动模式同序。
// 测试按钮用它告诉运营"这个源是什么类型"，测出来写回 api_type 就不会再猜。
func (f *Fetcher) DetectFormat(ctx context.Context, base, extra string) (string, []SourceType, error) {
	_, _, types, xmlErr := f.fetchOnce(ctx, base, "xml", "list", FetchQuery{Page: 1, Extra: extra})
	if xmlErr == nil {
		return "xml", types, nil
	}
	_, _, types, jsonErr := f.fetchOnce(ctx, base, "json", "list", FetchQuery{Page: 1, Extra: extra})
	if jsonErr == nil {
		return "json", types, nil
	}
	return "", nil, fmt.Errorf("collect: XML 与 JSON 都解析失败；xml: %w；json: %w", xmlErr, jsonErr)
}

// fetchAuto 按 apiType 分派；自动模式先 XML 后 JSON。
//
// 两个错误都要带出去：只报一个会让运营猜不到真实原因
// （常见是"JSON 解析失败"但源站其实回了 403 HTML）。
func (f *Fetcher) fetchAuto(ctx context.Context, base string, apiType int, ac string, q FetchQuery) ([]SourceItem, SourcePage, []SourceType, error) {
	switch NormalizeAPIType(apiType) {
	case APITypeXML:
		return f.fetchOnce(ctx, base, "xml", ac, q)
	case APITypeJSON:
		return f.fetchOnce(ctx, base, "json", ac, q)
	default:
		/*
		 * 自动模式先打 XML。苹果CMS 生态的默认出口就是 XML，而 JSON 各家字段残缺
		 * （实测 1080zyku 只给 9 个键、dyttzy 8 个、量子 19 个），先打一次 JSON
		 * 在多数站上是白费一次请求。
		 */
		items, pg, types, xmlErr := f.fetchOnce(ctx, base, "xml", ac, q)
		if xmlErr == nil {
			return items, pg, types, nil
		}
		items, pg, types, jsonErr := f.fetchOnce(ctx, base, "json", ac, q)
		if jsonErr == nil {
			return items, pg, types, nil
		}
		return nil, SourcePage{}, nil, fmt.Errorf(
			"collect: XML 与 JSON 都解析失败；xml: %w；json: %w", xmlErr, jsonErr)
	}
}

// ConvertedVod 是转换成新库模型的影片；时间零值表示「源站没给」，写库时落 NULL。
type ConvertedVod struct {
	Name            string
	SubName         string
	SourceTypeID    int
	CategoryName    string
	Class           string
	Lang            string
	Poster          string
	Backdrop        string
	Remarks         string
	Year            string
	Area            string
	Actor           string
	Director        string
	Blurb           string
	IsFinished      bool
	Score           float64
	Content         string
	Hits            int
	SourceUpdatedAt time.Time
	PublishedAt     time.Time
	SourceVodID     int
	PlaySources     []vod.Source
}

// Convert 把采集项转成领域模型。
//
// 时间解析失败留零值，不拿 time.Now() 兜底：源站没给时间就是「不知道」，
// 用采集时间冒充会让每次重采都把老片顶到「最近更新」最前面。
func Convert(item SourceItem) (ConvertedVod, error) {
	name := clip(item.VodName, maxName)
	if name == "" {
		return ConvertedVod{}, fmt.Errorf("collect: 影片名为空")
	}
	score := 0.0
	// flexString 是 string 的具名类型，转回 string 才能交给 ParseFloat
	if raw := string(item.VodScore); raw != "" {
		score, _ = strconv.ParseFloat(raw, 64)
	}
	// 解析失败不丢数据：影片照样入库，剧集为空，等人工处理
	sources := vod.ParsePlaySources(item.VodPlayFrom, item.VodPlayURL)
	return ConvertedVod{
		Name:            name,
		SubName:         clip(item.VodSub, maxSubName),
		SourceTypeID:    int(item.TypeID),
		CategoryName:    clip(item.TypeName, maxName),
		Class:           clip(item.VodClass, maxClass),
		Lang:            clip(item.VodLang, maxLang),
		Poster:          clip(item.VodPic, maxURL),
		Backdrop:        clip(item.VodPicSlide, maxURL),
		Remarks:         clip(item.VodRemarks, maxRemarks),
		Year:            clip(item.VodYear, maxYear),
		Area:            clip(item.VodArea, maxArea),
		Actor:           clip(item.VodActor, maxPerson),
		Director:        clip(item.VodDirector, maxPerson),
		Blurb:           clip(item.VodBlurb, maxBlurb),
		IsFinished:      item.VodIsEnd != 0,
		Score:           score,
		Content:         item.VodContent,
		Hits:            int(item.VodHits),
		SourceUpdatedAt: macTime(item.VodTime),
		PublishedAt:     macTime(item.VodPublishTime),
		SourceVodID:     int(item.VodID),
		PlaySources:     sources,
	}, nil
}

/*
 * 文本字段上限，与 migrations/0079_widen_vod_text.sql 的列宽一一对应。
 *
 * 为什么必须有这一层：聚合源的 lang 见过「国语,英语,粤语,日语,韩语,泰语…」一整串，
 * 而 vod.lang 只有 32 字符。MySQL 严格模式（5.7 与 8.0 默认都是）遇到超长直接
 * 1406 拒收整条 —— 不是"这条少个字段"，是这条片永远进不去，采集任务在它身上
 * 重试三次进死信，后面的页全都不再处理（线上就停在 5515 部）。
 *
 * 苹果CMS 看起来"没这个限制"，是因为它的列更窄（vod_lang varchar(10)）
 * 且常跑在非严格模式下：超长被静默截断，而不是报错。我们不接受静默丢数据，
 * 所以显式截断 + 加宽列，两边任一条都能兜住。
 */
const (
	maxName    = 128
	maxSubName = 255
	maxClass   = 128
	maxLang    = 128
	maxArea    = 64
	maxYear    = 16
	maxRemarks = 128
	maxPerson  = 255
	maxBlurb   = 1024
	maxURL     = 512
)

// clip 先 TrimSpace，再按**字符**截断到上限。
//
// 按 rune 而不是 byte：中文一个字 3 字节，按字节切会切出半个字，
// 写进 utf8mb4 列要么报错要么变成替换符。
func clip(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// macTime 解析苹果CMS 的时间串；解析不出来返回零值。
//
// vod_time 与 vod_publish_time 同格式，且脏时间只该少一个排序字段，
// 不该让整条采集失败，所以统一在这一处容错。
func macTime(raw string) time.Time {
	t, _ := time.Parse("2006-01-02 15:04:05", strings.TrimSpace(raw))
	return t
}

// BindFlag 返回苹果CMS 同款的绑定键前缀：md5(采集地址)。
//
// 苹果CMS 用 md5($cjurl) 当前缀（Collect::check_flag），绑定表的键是
// "<flag>_<源站分类id>"。这里保持一致，便于两端数据互通。
func BindFlag(apiURL string) string {
	sum := md5.Sum([]byte(apiURL)) //nolint:gosec // 同上：绑定前缀需与苹果CMS 互通，非安全用途
	return hex.EncodeToString(sum[:])
}
