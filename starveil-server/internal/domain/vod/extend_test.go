package vod

import "testing"

// TestParseCategoryExtend 守三条：旧 macCMS 的逗号串能拆、新后台的数组能认、
// 脏数据一律退回"没配"而不是让分类接口失败。
func TestParseCategoryExtend(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want CategoryExtend
	}{
		{name: "空串", raw: "", want: CategoryExtend{}},
		{name: "null", raw: "null", want: CategoryExtend{}},
		{name: "非法 JSON", raw: "{area:内地", want: CategoryExtend{}},
		// 旧库 type_extend 的原样：值全是逗号串
		{
			name: "逗号串",
			raw:  `{"area":"内地,韩国","year":"2025,2026","class":"甜宠","lang":"国语"}`,
			want: CategoryExtend{
				Area:  []string{"内地", "韩国"},
				Year:  []string{"2025", "2026"},
				Class: []string{"甜宠"},
				Lang:  []string{"国语"},
			},
		},
		// 新后台写入的形态：值是数组
		{
			name: "数组",
			raw:  `{"area":["内地","韩国"],"lang":["粤语"]}`,
			want: CategoryExtend{Area: []string{"内地", "韩国"}, Lang: []string{"粤语"}},
		},
		// 年份在苹果CMS 里常是数字而不是字符串
		{name: "数字年份", raw: `{"year":2026}`, want: CategoryExtend{Year: []string{"2026"}}},
		// 中文逗号、分号、竖线都出现在过历史数据里
		{
			name: "混合分隔符",
			raw:  `{"area":"内地，韩国;香港|台湾"}`,
			want: CategoryExtend{Area: []string{"内地", "韩国", "香港", "台湾"}},
		},
		// 空白项与重复项丢弃，顺序按首次出现
		{
			name: "去重去空",
			raw:  `{"area":" 内地 , ,内地,韩国 "}`,
			want: CategoryExtend{Area: []string{"内地", "韩国"}},
		},
		// 不认识的键（star / director）不参与，也不报错
		{name: "多余维度", raw: `{"star":"周星驰","area":"内地"}`, want: CategoryExtend{Area: []string{"内地"}}},
		// 空数组等于没配
		{name: "空数组", raw: `{"area":[]}`, want: CategoryExtend{}},
		// 形态不认识的值当没配，不猜
		{name: "对象值", raw: `{"area":{"a":1}}`, want: CategoryExtend{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseCategoryExtend(tc.raw)
			if !equalExtend(got, tc.want) {
				t.Fatalf("ParseCategoryExtend(%q) = %+v, 期望 %+v", tc.raw, got, tc.want)
			}
		})
	}
}

// TestParseCategoryExtendLimits 守截断：一维超过 20 个候选会让筛选条滚到没边，
// 单值超过列宽会被 MySQL 静默截断成乱码。
func TestParseCategoryExtendLimits(t *testing.T) {
	values := ""
	for i := 0; i < 30; i++ {
		if i > 0 {
			values += ","
		}
		values += string(rune('a' + i%26))
	}
	got := ParseCategoryExtend(`{"area":"` + values + `"}`)
	if len(got.Area) != extendMaxValues {
		t.Fatalf("候选值应收敛到 %d 个，实际 %d", extendMaxValues, len(got.Area))
	}
	if long := ParseCategoryExtend(`{"area":"` + repeatRune('地', extendMaxValueLen+1) + `"}`); long.Area != nil {
		t.Fatalf("超长单项应被丢弃，实际 %v", long.Area)
	}
}

// TestEncodeCategoryExtendRoundTrip 守往返：后台存进去的四维，解析回来必须一模一样。
func TestEncodeCategoryExtendRoundTrip(t *testing.T) {
	in := CategoryExtend{
		Area: []string{"内地", "韩国"},
		Year: []string{"2025", "2026"},
		Lang: []string{"国语"},
	}
	got := ParseCategoryExtend(EncodeCategoryExtend(in))
	if !equalExtend(got, in) {
		t.Fatalf("往返后 = %+v，期望 %+v", got, in)
	}
	if raw := EncodeCategoryExtend(CategoryExtend{}); raw != "" {
		t.Fatalf("四维全空的编码结果应为空串（后台据此存 NULL），实际 %q", raw)
	}
}

// TestCategoryExtendMerge 守"配置优先、没配的维度保留真实分布"。
func TestCategoryExtendMerge(t *testing.T) {
	facet := CategoryExtend{Area: []string{"内地"}, Year: []string{"2024"}, Lang: []string{"国语"}}
	cfg := CategoryExtend{Area: []string{"韩国", "日本"}}
	got := facet.Merge(cfg)
	if !equalStrings(got.Area, []string{"韩国", "日本"}) {
		t.Fatalf("配置过的维度应覆盖真实分布，实际 %v", got.Area)
	}
	if !equalStrings(got.Year, []string{"2024"}) || !equalStrings(got.Lang, []string{"国语"}) {
		t.Fatalf("没配的维度应保留真实分布，实际 %+v", got)
	}
	if !(CategoryExtend{}).Empty() || (CategoryExtend{Class: []string{"甜宠"}}).Empty() {
		t.Fatal("Empty 判定错误")
	}
}

func equalExtend(a, b CategoryExtend) bool {
	return equalStrings(a.Area, b.Area) && equalStrings(a.Year, b.Year) &&
		equalStrings(a.Class, b.Class) && equalStrings(a.Lang, b.Lang)
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func repeatRune(r rune, n int) string {
	out := make([]rune, n)
	for i := range out {
		out[i] = r
	}
	return string(out)
}
