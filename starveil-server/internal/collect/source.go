package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// SourceItem 是 macCMS 接口返回的单条影片。
type SourceItem struct {
	VodID       int    `json:"vod_id"`
	VodName     string `json:"vod_name"`
	TypeID      int    `json:"type_id"`
	TypeName    string `json:"type_name"`
	VodPic      string `json:"vod_pic"`
	VodRemarks  string `json:"vod_remarks"`
	VodYear     string `json:"vod_year"`
	VodArea     string `json:"vod_area"`
	VodScore    string `json:"vod_score"`
	VodContent  string `json:"vod_content"`
	VodHits     int    `json:"vod_hits"`
	VodTime     string `json:"vod_time"`
	VodPlayURL  string `json:"vod_play_url"`
	VodPlayFrom string `json:"vod_play_from"`
}

// sourceResponse 是接口外壳：{code:1, msg, page, pagecount, total, list:[]}
type sourceResponse struct {
	Code      int          `json:"code"`
	Msg       string       `json:"msg"`
	Page      int          `json:"page"`
	PageCount int          `json:"pagecount"`
	Total     int          `json:"total"`
	List      []SourceItem `json:"list"`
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
		userAgent = "Starveil-Collect/1.0"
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

// FetchPage 抓一页（page 从 1 开始）。
func (f *Fetcher) FetchPage(ctx context.Context, base string, page int) (sourceResponse, error) {
	if err := ValidateSourceURL(base); err != nil {
		return sourceResponse{}, err
	}
	url := strings.TrimRight(base, "/") + "/api.php/provide/vod/?ac=detail&pg=" + strconv.Itoa(page)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return sourceResponse{}, fmt.Errorf("collect: 构造请求失败: %w", err)
	}
	req.Header.Set("User-Agent", f.ua)

	resp, err := f.client.Do(req)
	if err != nil {
		return sourceResponse{}, fmt.Errorf("collect: 请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return sourceResponse{}, fmt.Errorf("collect: 读取响应失败: %w", err)
	}
	var out sourceResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return sourceResponse{}, fmt.Errorf("collect: 解析 JSON 失败: %w", err)
	}
	if out.Code != 1 {
		return sourceResponse{}, fmt.Errorf("collect: 源返回错误 %d %s", out.Code, out.Msg)
	}
	return out, nil
}

// ConvertedVod 是转换成新库模型的影片。
type ConvertedVod struct {
	Name         string
	SourceTypeID int
	CategoryName string
	Poster       string
	Remarks      string
	Year         string
	Area         string
	Score        float64
	Content      string
	Hits         int
	SourceVodID  int
	PlaySources  []vod.Source
}

// Convert 把采集项转成领域模型；时间字段仅用于日志。
func Convert(item SourceItem) (ConvertedVod, time.Time, error) {
	name := strings.TrimSpace(item.VodName)
	if name == "" {
		return ConvertedVod{}, time.Time{}, fmt.Errorf("collect: 影片名为空")
	}
	score := 0.0
	if item.VodScore != "" {
		score, _ = strconv.ParseFloat(item.VodScore, 64)
	}
	// 解析失败不丢数据：影片照样入库，剧集为空，等人工处理
	sources := vod.ParsePlaySources(item.VodPlayFrom, item.VodPlayURL)
	updated := time.Now()
	if t, err := time.Parse("2006-01-02 15:04:05", item.VodTime); err == nil {
		updated = t
	}
	return ConvertedVod{
		Name:         name,
		SourceTypeID: item.TypeID,
		CategoryName: strings.TrimSpace(item.TypeName),
		Poster:       item.VodPic,
		Remarks:      item.VodRemarks,
		Year:         item.VodYear,
		Area:         item.VodArea,
		Score:        score,
		Content:      item.VodContent,
		Hits:         item.VodHits,
		SourceVodID:  item.VodID,
		PlaySources:  sources,
	}, updated, nil
}
