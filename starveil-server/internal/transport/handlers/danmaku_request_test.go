package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 列表参数校验。重点是"非法不能当 0"：atoi 的旧口径会把 nid=abc 认成第一集，
// 于是弹幕被画到另一集上，而客户端与用户都看不出来。
func TestParseDanmakuListParams(t *testing.T) {
	cases := []struct {
		name    string
		query   string
		wantErr bool
		want    mysql.DanmakuSend
	}{
		{name: "最小合法参数", query: "vod_id=7&nid=0",
			want: mysql.DanmakuSend{VodID: 7, NID: 0, Limit: danmakuDefaultLimit}},
		{name: "游标与条数", query: "vod_id=7&sid=1&nid=3&limit=50&after_time=12.5&after_id=7001",
			want: mysql.DanmakuSend{VodID: 7, SID: 1, NID: 3, Limit: 50, AfterTime: 12.5, AfterID: 7001}},
		{name: "limit 超上限按上限取", query: "vod_id=7&nid=0&limit=1000",
			want: mysql.DanmakuSend{VodID: 7, Limit: danmakuMaxLimit}},
		{name: "vod_id 为 0", query: "vod_id=0&nid=0", wantErr: true},
		{name: "缺 vod_id", query: "nid=0", wantErr: true},
		{name: "vod_id 非数字", query: "vod_id=abc&nid=0", wantErr: true},
		{name: "缺 nid", query: "vod_id=7", wantErr: true},
		{name: "nid 为负", query: "vod_id=7&nid=-1", wantErr: true},
		{name: "nid 非数字（旧口径会当第一集）", query: "vod_id=7&nid=abc", wantErr: true},
		{name: "sid 非数字", query: "vod_id=7&nid=0&sid=x", wantErr: true},
		{name: "limit 非数字", query: "vod_id=7&nid=0&limit=x", wantErr: true},
		{name: "after_time 为负", query: "vod_id=7&nid=0&after_time=-1", wantErr: true},
		{name: "after_id 非数字", query: "vod_id=7&nid=0&after_id=x", wantErr: true},
	}
	for _, c := range cases {
		q, err := url.ParseQuery(c.query)
		if err != nil {
			t.Fatalf("%s：测试自身的 query 不合法: %v", c.name, err)
		}
		in, err := parseDanmakuList(q)
		if c.wantErr {
			if err == nil {
				t.Fatalf("%s：应当拒绝，实际接受为 %+v", c.name, in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s：不该拒绝: %v", c.name, err)
		}
		if in != c.want {
			t.Fatalf("%s：得到 %+v，期望 %+v", c.name, in, c.want)
		}
	}
}

// 发送参数校验：正文 1..200 字、颜色 #RRGGBB、类型 0/1/2、at 非负、幂等键透传。
func TestParseDanmakuFormLimits(t *testing.T) {
	cases := []struct {
		name     string
		form     url.Values
		wantErr  bool
		color    string
		typeRaw  string // 空表示不传 type，覆盖老客户端不发这个字段的路径
		wantType int
	}{
		{name: "缺省颜色回默认白", form: form("名场面", "", "1.5"), color: danmakuDefaultColor},
		{name: "正文 200 字是上限", form: form(strings.Repeat("好", danmakuMaxText), "#FF6600", "0"), color: "#FF6600"},
		{name: "正文 201 字拒收", form: form(strings.Repeat("好", danmakuMaxText+1), "", "0"), wantErr: true},
		{name: "正文为空", form: form("   ", "", "0"), wantErr: true},
		{name: "颜色 6 位", form: form("a", "#ff6600", "0"), color: "#ff6600"},
		{name: "颜色 8 位 ARGB 放行（0031 起列宽按 8 位）", form: form("a", "#80FF0000", "0"), color: "#80FF0000"},
		{name: "颜色半截值", form: form("a", "#FFF", "0"), wantErr: true},
		{name: "颜色非十六进制", form: form("a", "#GGGGGG", "0"), wantErr: true},
		{name: "at 为负", form: form("a", "", "-0.5"), wantErr: true},
		{name: "at 非数字", form: form("a", "", "abc"), wantErr: true},
		{name: "nid 非数字", form: form("a", "", "0"), wantErr: true},
		{name: "type 缺省是滚动", form: form("a", "", "0"), color: danmakuDefaultColor, wantType: mysql.DanmakuTypeScroll},
		{name: "type=1 顶部", form: form("a", "", "0"), color: danmakuDefaultColor, typeRaw: "1", wantType: mysql.DanmakuTypeTop},
		{name: "type=2 底部", form: form("a", "", "0"), color: danmakuDefaultColor, typeRaw: "2", wantType: mysql.DanmakuTypeBottom},
		{name: "type=3 越界拒收", form: form("a", "", "0"), typeRaw: "3", wantErr: true},
		{name: "type 非数字", form: form("a", "", "0"), typeRaw: "top", wantErr: true},
		{name: "type 为负", form: form("a", "", "0"), typeRaw: "-1", wantErr: true},
	}
	for _, c := range cases {
		if c.name == "nid 非数字" {
			c.form.Set("nid", "abc")
		}
		if c.typeRaw != "" {
			c.form.Set("type", c.typeRaw)
		}
		req := httptest.NewRequest(http.MethodPost, "/icciu_api.php/v1.danmu/add", strings.NewReader(c.form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		in, err := parseDanmakuForm(req, 9)
		if c.wantErr {
			if err == nil {
				t.Fatalf("%s：应当拒绝，实际接受为 %+v", c.name, in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s：不该拒绝: %v", c.name, err)
		}
		if in.Color != c.color {
			t.Fatalf("%s：颜色得到 %q，期望 %q", c.name, in.Color, c.color)
		}
		if in.Type != c.wantType {
			t.Fatalf("%s：类型得到 %d，期望 %d", c.name, in.Type, c.wantType)
		}
		if in.AccountID != 9 {
			t.Fatalf("%s：账号没带进去：%d", c.name, in.AccountID)
		}
		if in.VodID != 7 || in.SID != 1 || in.NID != 0 {
			t.Fatalf("%s：定位字段串了：%+v", c.name, in)
		}
	}
}

// 幂等键：空串表示不去重，长度按列宽（CHAR(36)）截断，非 ASCII 丢掉——
// 超长在多字节被截断处会留下半个字符，写库直接报错。
func TestNormalizeClientMsgID(t *testing.T) {
	long := strings.Repeat("a", 40)
	cases := []struct{ name, in, want string }{
		{"空串保留为不去重", "", ""},
		{"UUID 原样", "0f8fad5b-d9cb-469f-a165-70867728950e", "0f8fad5b-d9cb-469f-a165-70867728950e"},
		{"首尾空白裁掉", "  abc-123  ", "abc-123"},
		{"超长截到 36", long, long[:36]},
		{"非 ASCII 丢弃", "ab弹幕cd", "abcd"},
	}
	for _, c := range cases {
		if got := normalizeClientMsgID(c.in); got != c.want {
			t.Fatalf("%s：得到 %q，期望 %q", c.name, got, c.want)
		}
	}
}

// form 拼一份发送表单；text/color/at 三个字段按参数覆盖，其余用合法值。
func form(text, color, at string) url.Values {
	v := url.Values{"vod_id": {"7"}, "sid": {"1"}, "nid": {"0"}, "text": {text}, "at": {at}}
	if color != "" {
		v.Set("color", color)
	}
	return v
}
