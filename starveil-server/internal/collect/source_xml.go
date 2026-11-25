package collect

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

/*
 * 苹果CMS XML 响应解析。
 *
 * 结构（at=xml）：
 *   <?xml version="1.0" encoding="utf-8"?>
 *   <rss version="5.1">
 *     <list page="1" pagecount="100" pagesize="20" recordcount="1000">
 *       <video>
 *         <id>1</id><tid>1</tid><name>片名</name><type>电影</type>
 *         <pic>图</pic><lang>国语</lang><area>大陆</area><year>2024</year>
 *         <state>0</state><note>备注</note><actor>演员</actor>
 *         <director>导演</director><des>简介</des><last>时间</last>
 *         <dl><dd flag="youku">第1集$url#第2集$url</dd></dl>
 *       </video>
 *     </list>
 *     <class><ty id="1">电影</ty></class>
 *   </rss>
 *
 * 三个坑：
 * 1. 分页信息在 <list> 的**属性**上，不是子元素。
 * 2. 播放地址在 <dl><dd flag="播放器">地址</dd></dl>，flag 就是播放源名；
 *    有些站用 <dt> 表示来源、<dd> 没有 flag，按空源名处理。
 * 3. 源站经常在 <pic> 里塞未转义的 & 或未加 CDATA 的数组，导致 XML 不合法。
 *    苹果CMS 自己也做了容错（把 <pic> 包 CDATA 后重试），这里同样处理。
 */

type xmlRSS struct {
	XMLName xml.Name `xml:"rss"`
	List    xmlList  `xml:"list"`
	Class   xmlClass `xml:"class"`
}

type xmlList struct {
	Page        string     `xml:"page,attr"`
	PageCount   string     `xml:"pagecount,attr"`
	PageSize    string     `xml:"pagesize,attr"`
	RecordCount string     `xml:"recordcount,attr"`
	Videos      []xmlVideo `xml:"video"`
}

type xmlVideo struct {
	ID   string `xml:"id"`
	TID  string `xml:"tid"`
	Name string `xml:"name"`
	// subname 是副标题（别名）：JSON 侧对应 vod_sub，之前 XML 没取，
	// 两种格式入库的字段覆盖就不一致。苹果CMS 的 XML 出口会带这个节点。
	SubName string `xml:"subname"`
	Type    string `xml:"type"`
	Pic     string `xml:"pic"`
	// pic_slide 是横版主视觉（16:9）。苹果CMS 的 XML 出口有这个节点，
	// 之前没取：聚合源只有详情接口给横图，列表里给的是 pic_slide，
	// 结果落库后 backdrop 永远为空，首页那种"整幅剧照"的版式只能退回竖版海报。
	PicSlide string `xml:"pic_slide"`
	Lang     string `xml:"lang"`
	Area     string `xml:"area"`
	Year     string `xml:"year"`
	State    string `xml:"state"`
	Note     string `xml:"note"`
	Actor    string `xml:"actor"`
	Director string `xml:"director"`
	Des      string `xml:"des"`
	Last     string `xml:"last"`
	DT       string `xml:"dt"`
	DL       xmlDL  `xml:"dl"`
}

type xmlDL struct {
	DD []xmlDD `xml:"dd"`
}

type xmlDD struct {
	Flag string `xml:"flag,attr"`
	URL  string `xml:",chardata"`
}

type xmlClass struct {
	TY []xmlTY `xml:"ty"`
}

type xmlTY struct {
	ID   string `xml:"id,attr"`
	Name string `xml:",chardata"`
}

func parseXML(body []byte) ([]SourceItem, SourcePage, []SourceType, error) {
	var doc xmlRSS
	// 第一次按原样解；失败再试一次带容错的版本
	if err := xml.Unmarshal(body, &doc); err != nil {
		fixed := fixXMLPics(body)
		if err2 := xml.Unmarshal(fixed, &doc); err2 != nil {
			return nil, SourcePage{}, nil, fmt.Errorf(
				"collect: XML 解析失败：%w；响应开头：%.60s", err, snippet(body))
		}
	}

	pg := SourcePage{
		Page:        atoiOr0(doc.List.Page),
		PageCount:   atoiOr0(doc.List.PageCount),
		PageSize:    atoiOr0(doc.List.PageSize),
		RecordCount: atoiOr0(doc.List.RecordCount),
	}

	items := make([]SourceItem, 0, len(doc.List.Videos))
	for _, v := range doc.List.Videos {
		items = append(items, xmlVideoToItem(v))
	}

	types := make([]SourceType, 0, len(doc.Class.TY))
	for _, ty := range doc.Class.TY {
		types = append(types, SourceType{ID: flexInt(atoiOr0(ty.ID)), Name: strings.TrimSpace(ty.Name)})
	}
	return items, pg, normalizeTypes(types), nil
}

// xmlVideoToItem 把 XML 字段映射成内部结构。
//
// 播放地址按苹果CMS 的约定拼：多组源用 $$$ 分隔，组内分集用 # 分隔。
// <dd> 的 flag 就是播放源名；没有 <dd> 时退回 <dt>，两者都没有就留空——
// 留空比编一个假源名好，入库后能一眼看出这家站没给播放地址。
func xmlVideoToItem(v xmlVideo) SourceItem {
	froms := make([]string, 0, len(v.DL.DD))
	urls := make([]string, 0, len(v.DL.DD))
	for i, dd := range v.DL.DD {
		flag := strings.TrimSpace(dd.Flag)
		if flag == "" && i == 0 {
			flag = strings.TrimSpace(v.DT)
		}
		if flag == "" {
			flag = "unknown"
		}
		froms = append(froms, flag)
		urls = append(urls, strings.TrimSpace(dd.URL))
	}
	/*
	 * XML 只给 lang / actor / director / state：没有 class、sub、blurb、publish_time，
	 * 这几项留空，不编。state 多为 0/1，也有站写「完结」，交给 endFlagFromState 兜。
	 */
	return SourceItem{
		VodID:       flexInt(atoiOr0(v.ID)),
		VodName:     strings.TrimSpace(v.Name),
		VodSub:      strings.TrimSpace(v.SubName),
		TypeID:      flexInt(atoiOr0(v.TID)),
		TypeName:    strings.TrimSpace(v.Type),
		VodPic:      strings.TrimSpace(v.Pic),
		VodPicSlide: strings.TrimSpace(v.PicSlide),
		VodRemarks:  strings.TrimSpace(v.Note),
		VodYear:     strings.TrimSpace(v.Year),
		VodArea:     strings.TrimSpace(v.Area),
		VodLang:     strings.TrimSpace(v.Lang),
		VodActor:    strings.TrimSpace(v.Actor),
		VodDirector: strings.TrimSpace(v.Director),
		VodIsEnd:    endFlagFromState(v.State),
		VodContent:  strings.TrimSpace(v.Des),
		VodTime:     strings.TrimSpace(v.Last),
		VodPlayFrom: strings.Join(froms, "$$$"),
		VodPlayURL:  strings.Join(urls, "$$$"),
	}
}

// endFlagFromState 把 XML 的 <state> 收敛成 0/1。
//
// 苹果CMS 的 XML 出口这里通常是 "0"/"1"，也有站写「完结」「已完结」这类词。
// 认不出来一律当未完结：这一列只影响详情页的一个标签，不值得让整份 XML 解析失败。
func endFlagFromState(raw string) flexInt {
	s := strings.TrimSpace(raw)
	if n, err := strconv.Atoi(s); err == nil {
		if n == 0 {
			return 0
		}
		return 1
	}
	if strings.Contains(s, "完结") || strings.Contains(s, "完結") || strings.Contains(s, "全集") {
		return 1
	}
	return 0
}

// picRe 匹配未包 CDATA 的 <pic> 文本节点。
var picRe = regexp.MustCompile(`<pic>([^<]*)</pic>`)

// fixXMLPics 给未包 CDATA 的 <pic> 内容补一层，与苹果CMS 的处理一致。
//
// 有些源站会把不合法字符（裸 & 、空格、控制字符）直接塞进 <pic>，
// 整份 XML 因此不是良构文档，simplexml / encoding/xml 都会直接拒收。
// 先用正则把这类文本节点包进 CDATA，再解析一次即可。
func fixXMLPics(body []byte) []byte {
	return picRe.ReplaceAllFunc(body, func(m []byte) []byte {
		inner := m[len("<pic>") : len(m)-len("</pic>")]
		if bytes.Contains(inner, []byte("<![CDATA[")) {
			return m
		}
		var b bytes.Buffer
		b.WriteString("<pic><![CDATA[")
		b.Write(inner)
		b.WriteString("]]></pic>")
		return b.Bytes()
	})
}

func atoiOr0(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}
