package vod

import (
	"encoding/json"
	"testing"
)

// TestSplitValues 守源站多值串的拆解：合拍片是常态，拆错就等于筛不到。
func TestSplitValues(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{name: "单值", raw: "内地", want: []string{"内地"}},
		{name: "空串", raw: "", want: nil},
		{name: "只有分隔符", raw: ",,，", want: nil},
		{name: "英文逗号", raw: "中国大陆,美国", want: []string{"中国大陆", "美国"}},
		{name: "中文逗号", raw: "中国大陆，美国", want: []string{"中国大陆", "美国"}},
		{name: "混合分隔符", raw: "瑞典,西班牙;法国|意大利", want: []string{"瑞典", "西班牙", "法国", "意大利"}},
		{name: "两侧空白", raw: " 中国大陆 , 美国 ", want: []string{"中国大陆", "美国"}},
		{name: "重复只留一次", raw: "美国,美国,中国大陆", want: []string{"美国", "中国大陆"}},
		{name: "空白项丢弃", raw: "美国, ,,  ,中国大陆", want: []string{"美国", "中国大陆"}},
		// 超长值不像真实地区，且会把筛选条撑坏
		{name: "超长值丢弃", raw: repeatRune('地', valueMaxLen+1) + ",美国", want: []string{"美国"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SplitValues(tc.raw)
			if !equalStrings(got, tc.want) {
				t.Fatalf("SplitValues(%q) = %v, 期望 %v", tc.raw, got, tc.want)
			}
		})
	}
}

// TestEncodeValueList 守存储格式：必须是 JSON 数组，筛选靠 JSON_CONTAINS 取元素。
func TestEncodeValueList(t *testing.T) {
	if got := EncodeValueList(nil); got != "" {
		t.Fatalf("无值应返回空串（落 NULL），实际 %q", got)
	}
	if got := EncodeValueList([]string{"中国大陆", "美国"}); got != `["中国大陆","美国"]` {
		t.Fatalf("编码结果 = %q", got)
	}
	// 写进去能原样解析回来：带引号与反斜杠的值不会被编码搞坏
	values := []string{`a"b`, `c\d`, "内地"}
	var back []string
	if err := json.Unmarshal([]byte(EncodeValueList(values)), &back); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !equalStrings(back, values) {
		t.Fatalf("往返后 = %v, 期望 %v", back, values)
	}
}

// TestValueListNilOnEmpty 守写入路径的 NULL 语义：空值必须是 nil 而不是 ""。
func TestValueListNilOnEmpty(t *testing.T) {
	if ValueList("  ,, ") != nil {
		t.Fatal("没有有效值时 ValueList 应返回 nil（落 NULL）")
	}
	if got, ok := ValueList("美国,中国大陆").(string); !ok || got != `["美国","中国大陆"]` {
		t.Fatalf("ValueList 返回 %#v", got)
	}
}
