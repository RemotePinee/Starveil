package collect

import (
	"net/netip"
	"net/url"
	"testing"
)

// TestValidateSourceURL 覆盖 SSRF 白名单：采集地址由运营手填，
// 填内网字面量就等于让服务端去读内网面板或云主机元数据。
func TestValidateSourceURL(t *testing.T) {
	ok := []string{
		"http://www.example.com/api.php/provide/vod/",
		"https://example.com:8443/api",
	}
	for _, raw := range ok {
		if err := ValidateSourceURL(raw); err != nil {
			t.Fatalf("%q 应放行，实际 %v", raw, err)
		}
	}
	bad := []string{
		"",                             // 空
		"ftp://example.com/a",          // 协议不在白名单
		"file:///etc/passwd",           // 本地文件
		"http://",                      // 缺主机
		"http://127.0.0.1:8080/admin",  // 回环
		"http://10.1.2.3/",             // RFC1918
		"http://169.254.169.254/meta",  // 云主机元数据
		"http://100.64.0.1/",           // CGNAT，云厂商内网常用
		"http://[::1]:6379/",           // IPv6 回环
		"http://192.168.1.1:9200/_cat", // 内网服务
	}
	for _, raw := range bad {
		if err := ValidateSourceURL(raw); err == nil {
			t.Fatalf("%q 应拒绝", raw)
		}
	}
}

func TestBlockedAddr(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1":       true,
		"10.0.0.1":        true,
		"169.254.169.254": true,
		"100.64.0.1":      true,
		"0.0.0.0":         true,
		"255.255.255.255": true,
		"1.1.1.1":         false,
		"8.8.8.8":         false,
		"2001:4860::8888": false,
	}
	for raw, want := range cases {
		addr := netip.MustParseAddr(raw)
		if got := blockedAddr(addr); got != want {
			t.Fatalf("%s 期望 blocked=%v 实际 %v", raw, want, got)
		}
	}
}

// TestConvert 校验转换的边界：空名要报错、名字要 trim、分数解析失败不阻断。
// 另外锁住「时间解析失败留零值」：脏 vod_time 只该丢一个排序字段，不该让整条入库失败。
func TestConvert(t *testing.T) {
	if _, err := Convert(SourceItem{VodName: "   "}); err == nil {
		t.Fatal("空影片名应报错")
	}
	got, err := Convert(SourceItem{
		VodName: "  流浪地球  ", TypeID: 7, VodScore: "8.5",
		VodPlayFrom: "m3u8", VodPlayURL: "第1集$https://cdn.example.com/1.m3u8",
		VodClass: "科幻", VodLang: "国语", VodIsEnd: 1,
		VodPublishTime: "2026-02-01 08:00:00", VodTime: "not-a-time",
	})
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if got.Name != "流浪地球" {
		t.Fatalf("名字未 trim: %q", got.Name)
	}
	if got.Score != 8.5 || got.SourceTypeID != 7 {
		t.Fatalf("分数/分类转换错误: %+v", got)
	}
	if len(got.PlaySources) != 1 || len(got.PlaySources[0].Episodes) != 1 {
		t.Fatalf("播放源解析错误: %+v", got.PlaySources)
	}
	if got.Class != "科幻" || got.Lang != "国语" || !got.IsFinished {
		t.Fatalf("class / lang / isend 未带出: %+v", got)
	}
	if got.PublishedAt.IsZero() {
		t.Fatal("vod_publish_time 应解析出来")
	}
	if !got.SourceUpdatedAt.IsZero() {
		t.Fatalf("vod_time 非法时应留零值，实际 %v", got.SourceUpdatedAt)
	}
}

// TestVodIsEndTolerance 锁住「一个字段的形态不该炸掉整条响应」：
// 有的源站 vod_isend 回字符串 "1"，声明成 int 会让整份 JSON 解析失败。
func TestVodIsEndTolerance(t *testing.T) {
	cases := map[string]bool{
		`{"code":1,"list":[{"vod_name":"a","vod_isend":1}]}`:    true,
		`{"code":1,"list":[{"vod_name":"a","vod_isend":"1"}]}`:  true,
		`{"code":1,"list":[{"vod_name":"a","vod_isend":0}]}`:    false,
		`{"code":1,"list":[{"vod_name":"a","vod_isend":"完结"}]}`: false,
		`{"code":1,"list":[{"vod_name":"a"}]}`:                  false,
	}
	for raw, want := range cases {
		items, _, _, err := parseJSON([]byte(raw))
		if err != nil {
			t.Fatalf("%s 解析失败: %v", raw, err)
		}
		if len(items) != 1 || (items[0].VodIsEnd != 0) != want {
			t.Fatalf("%s 的 vod_isend 解析错误: %+v", raw, items)
		}
	}
}

// TestSourceItemFlexTypes 锁住字段类型的容错：各家源站对同一个字段给的类型不一样
// （1080zyku 的 vod_id/type_id 是字符串，量子给数字；vod_score 有的给 "0.0"、有的给 0.0）。
// 任何一侧硬接，撞上反过来的形态都会让整条响应 unmarshal 失败——
// 一个字段的形态问题升级成整次采集失败，所以这几种组合都必须能解析。
func TestSourceItemFlexTypes(t *testing.T) {
	cases := map[string]struct {
		vodID, typeID, hits int
		score               string
	}{
		`{"code":1,"list":[{"vod_name":"a","vod_id":"111008","type_id":"6","vod_hits":"32","vod_score":0}]}`: {111008, 6, 32, "0"},
		`{"code":1,"list":[{"vod_name":"a","vod_id":84646,"type_id":30,"vod_hits":7,"vod_score":"0.0"}]}`:    {84646, 30, 7, "0.0"},
		`{"code":1,"list":[{"vod_name":"a","vod_id":"","type_id":null,"vod_score":null}]}`:                   {0, 0, 0, ""},
		`{"code":1,"list":[{"vod_name":"a"}]}`:                                                               {0, 0, 0, ""},
	}
	for raw, want := range cases {
		items, _, _, err := parseJSON([]byte(raw))
		if err != nil {
			t.Fatalf("%s 解析失败: %v", raw, err)
		}
		if len(items) != 1 {
			t.Fatalf("%s 条数错误: %+v", raw, items)
		}
		got := items[0]
		if int(got.VodID) != want.vodID || int(got.TypeID) != want.typeID || int(got.VodHits) != want.hits {
			t.Fatalf("%s 数字字段解析错误: got id=%d type=%d hits=%d", raw, got.VodID, got.TypeID, got.VodHits)
		}
		if string(got.VodScore) != want.score {
			t.Fatalf("%s 的 vod_score 解析错误: got %q want %q", raw, got.VodScore, want.score)
		}
	}
}

// TestShouldDeadLetter 锁住重试次数边界：MaxAttempts 之内都要能重试。
func TestShouldDeadLetter(t *testing.T) {
	cases := map[int]bool{0: false, 1: false, 2: false, 3: true, 4: true}
	for attempts, want := range cases {
		if got := shouldDeadLetter(attempts); got != want {
			t.Fatalf("attempts=%d 期望 dead=%v 实际 %v", attempts, want, got)
		}
	}
}

// TestJobRoundTripKeepsJobID 锁住"一次采集只占一行"的契约：
// 重试时队列元素必须带回 JobID，否则 worker 会重新建行，又变回多行。
func TestJobRoundTripKeepsJobID(t *testing.T) {
	in := Job{ID: "20261116030000", JobID: 42, SourceID: 3, SourceURL: "https://e.com/a", Pages: 2, Attempts: 2}
	out, err := DecodeJob(in.Encode())
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if out.JobID != in.JobID || out.Attempts != in.Attempts || out.SourceID != in.SourceID {
		t.Fatalf("往返丢失字段: %+v", out)
	}
}

func TestDecodeJobRejectsGarbage(t *testing.T) {
	for _, raw := range []string{"", "not-json", "{", "[]"} {
		if _, err := DecodeJob(raw); err == nil {
			t.Fatalf("%q 应报错", raw)
		}
	}
}

func TestFetchParams(t *testing.T) {
	t.Run("时段进 h、关键字进 wd", func(t *testing.T) {
		p := fetchParams("videolist", "xml", FetchQuery{Page: 3, RecentHours: 24, Keyword: "逆袭"})
		if p["pg"] != "3" {
			t.Errorf("pg = %q", p["pg"])
		}
		if p["h"] != "24" {
			t.Errorf("h = %q, want 24", p["h"])
		}
		if p["wd"] != "逆袭" {
			t.Errorf("wd = %q, want 逆袭", p["wd"])
		}
	})

	t.Run("不填就不带这两个参数", func(t *testing.T) {
		p := fetchParams("videolist", "xml", FetchQuery{Page: 1})
		if _, ok := p["h"]; ok {
			t.Error("h 不该出现")
		}
		if _, ok := p["wd"]; ok {
			t.Error("wd 不该出现")
		}
	})

	t.Run("关键字走 URL 编码后能原样带回", func(t *testing.T) {
		// 中文与空格都必须由 url.Values.Encode 处理，手工拼接会漏转义
		u := buildURL("https://x.test/api.php/provide/vod/", fetchParams("videolist", "xml",
			FetchQuery{Page: 1, Keyword: "逆袭 之路"}), "")
		got, err := url.Parse(u)
		if err != nil {
			t.Fatalf("生成的 URL 解析失败: %v", err)
		}
		if v := got.Query().Get("wd"); v != "逆袭 之路" {
			t.Errorf("wd 往返后 = %q", v)
		}
	})
}

// TestParseXMLSubname 锁住 XML 出口里 <subname> 的取值：
// JSON 侧对应 vod_sub，之前 XML 没取，两种格式入库的字段覆盖就不一致。
func TestParseXMLSubname(t *testing.T) {
	raw := `<rss><list page="1" pagecount="1" pagesize="1" recordcount="1"><video>
		<last>2024-01-01</last><id>10</id><tid>1</tid>
		<name><![CDATA[正片名]]></name><subname><![CDATA[别名]]></subname>
		<type>电影</type><pic>x</pic><note></note><year>2024</year>
		<area>中</area><lang>汉</lang><state>0</state>
		<actor></actor><director></director><des></des>
		<dl><dd flag="hema">e1</dd></dl>
		</video></list></rss>`
	items, _, _, err := parseXML([]byte(raw))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("条数 = %d, want 1", len(items))
	}
	if items[0].VodSub != "别名" {
		t.Fatalf("subname 解析错误: %q", items[0].VodSub)
	}
}

// TestSourceTypeFlexID 锁住分类 id 的类型容错：与 vod_id 同一个原因，
// 源站给数字还是字符串都不该让整份响应解析失败。
func TestSourceTypeFlexID(t *testing.T) {
	cases := map[string]int{
		`{"code":1,"class":[{"type_id":1,"type_name":"电影"}]}`:   1,
		`{"code":1,"class":[{"type_id":"6","type_name":"剧集"}]}`: 6,
	}
	for raw, want := range cases {
		_, _, types, err := parseJSON([]byte(raw))
		if err != nil {
			t.Fatalf("%s 解析失败: %v", raw, err)
		}
		if len(types) != 1 || int(types[0].ID) != want {
			t.Fatalf("%s 分类解析错误: %+v", raw, types)
		}
	}
}

// TestProgressAddPageLinear 回归保护：addPage 只能传入本页增量，不能按 O(N^2) 二次累加。
func TestProgressAddPageLinear(t *testing.T) {
	p := &progress{jobID: 1, id: "t1", nextPage: 1}
	p.addPage(10, 50, 2, 2)
	p.addPage(5, 55, 1, 3)
	p.addPage(0, 60, 0, 4)
	if p.pages != 3 || p.added != 15 || p.updated != 165 || p.skip != 3 || p.nextPage != 4 {
		t.Fatalf("进度计数错误: pages=%d next=%d added=%d updated=%d skip=%d",
			p.pages, p.nextPage, p.added, p.updated, p.skip)
	}
	if got := pageTarget(Job{Pages: 0, PageFrom: 1}, 7500); got != 7500 {
		t.Fatalf("pageTarget(0, 7500) = %d, want 7500", got)
	}
	if got := jobEndPage(Job{OrigFrom: 10, PageLimit: 20, PageFrom: 16}, 16); got != 29 {
		t.Fatalf("jobEndPage(orig=10,limit=20,from=16) = %d, want 29", got)
	}
	wantLog := "第 2/7500 页：新增 5 部，更新 55 部，跳过 1 部（累计新增 15 部 · 更新 165 部）"
	if got := formatPageLog(2, 7500, 5, 55, 1, 15, 165); got != wantLog {
		t.Fatalf("formatPageLog = %q", got)
	}
}
