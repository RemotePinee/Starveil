package geoip

import "testing"

// TestParseRegion 只测解析规则本身，不依赖 data/ip2region.xdb：
// xdb 不入库，测试跑在没有该文件的 CI 上也要能过。
func TestParseRegion(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"广东", "中国|0|广东省|深圳市|电信", "广东"},
		{"北京", "中国|0|北京市|北京市|联通", "北京"},
		{"内蒙古", "中国|0|内蒙古自治区|呼和浩特市|电信", "内蒙古"},
		{"广西", "中国|0|广西壮族自治区|南宁市|移动", "广西"},
		{"新疆", "中国|0|新疆维吾尔自治区|乌鲁木齐市|电信", "新疆"},
		{"香港", "中国|0|香港特别行政区|香港|电讯", "香港"},
		{"省份为空退回区域段", "中国|云南|0|昆明市|电信", "云南"},
		{"境外", "美国|0|加利福尼亚州|洛杉矶|电信", "境外"},
		{"境外无省市", "日本|0|0|0|0", "境外"},
		{"全国兜底为空", "中国|0|0|0|0", Unknown},
		{"空串", "", Unknown},
		{"全是分隔符", "||||", Unknown},
		{"纯空白", "   ", Unknown},
		{"字段不足", "中国", Unknown},
		{"零值记录", "0|0|0|0|0", Unknown},
		{"带空白", " 中国 | 0 | 广东省 | 深圳市 | 电信 ", "广东"},
	}
	for _, c := range cases {
		if got := parseRegion(c.raw); got != c.want {
			t.Errorf("%s: parseRegion(%q) = %q, 期望 %q", c.name, c.raw, got, c.want)
		}
	}
}

// TestProvinceWithoutDB 覆盖「没有地区库」时调用方会走到的路径：
// nil Resolver 不能 panic，内网/空/非法 IP 在查库之前就得出结果。
func TestProvinceWithoutDB(t *testing.T) {
	var r *Resolver
	cases := []struct {
		ip   string
		want string
	}{
		{"127.0.0.1", Intranet},
		{"192.168.1.1", Intranet},
		{"10.0.0.5", Intranet},
		{"172.16.3.4", Intranet},
		{"169.254.1.1", Intranet},
		{"::1", Intranet},
		{"", Unknown},
		{"  ", Unknown},
		{"not-an-ip", Unknown},
		{"999.1.1.1", Unknown},
		{"8.8.8.8", Unknown}, // 没有 xdb：公网 IP 降级为未知，而不是 panic
		{"2408:8000::1", Unknown},
	}
	for _, c := range cases {
		if got := r.Province(c.ip); got != c.want {
			t.Errorf("nil Resolver: Province(%q) = %q, 期望 %q", c.ip, got, c.want)
		}
	}
}

// TestOpenBadPath 确认缺文件时返回错误而不是 panic——main 据此只记 Warn。
func TestOpenBadPath(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Fatal("空路径应当报错")
	}
	if _, err := Open("../testdata/不存在.xdb"); err == nil {
		t.Fatal("不存在的文件应当报错")
	}
}

// TestClosedResolverSafe 确认 Close 之后的 Resolver 仍可安全调用。
func TestClosedResolverSafe(t *testing.T) {
	r := &Resolver{}
	if err := r.Close(); err != nil {
		t.Fatalf("Close 零值失败: %v", err)
	}
	if got := r.Province("8.8.8.8"); got != Unknown {
		t.Errorf("Close 后 Province = %q, 期望 %q", got, Unknown)
	}
}

// TestShortProvince 单测短名压缩规则。
func TestShortProvince(t *testing.T) {
	cases := map[string]string{
		"广东省":     "广东",
		"北京市":     "北京",
		"内蒙古自治区":  "内蒙古",
		"宁夏回族自治区": "宁夏",
		"澳门特别行政区": "澳门",
		"":        "",
		"0":       "",
		"海南省":     "海南",
	}
	for in, want := range cases {
		if got := shortProvince(in); got != want {
			t.Errorf("shortProvince(%q) = %q, 期望 %q", in, got, want)
		}
	}
}
