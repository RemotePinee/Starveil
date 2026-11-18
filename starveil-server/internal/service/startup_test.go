package service

import "testing"

// TestJSONObjectsKeepsObjectArrays 钉住 bottom_tabs 这类"对象数组"配置的解析。
//
// 之前这里用的是 jsonList（只认 []string）：后台写的是 [{id,label,...}]，
// 解析失败后静默返回空数组，于是底部 dock 的配置永远到不了客户端。
// 两条断言一起写，是因为真正的坑在于"两种解析器长得一样、错用不报错"。
func TestJSONObjectsKeepsObjectArrays(t *testing.T) {
	raw := `[{"id":"home","label":"首页","visible":true,"order":0}]`

	got := jsonObjects(raw)
	if len(got) != 1 || got[0]["id"] != "home" {
		t.Fatalf("jsonObjects 没解析出对象数组: %+v", got)
	}
	// 同一份输入喂给 jsonList 会静默变空——这就是要防的错用
	if flat := jsonList(raw); len(flat) != 0 {
		t.Fatalf("jsonList 不该接受对象数组，实际 %v", flat)
	}
}

// TestJSONObjectsFallsBackOnGarbage 非法 JSON 出空数组，不 panic、不返回 nil。
func TestJSONObjectsFallsBackOnGarbage(t *testing.T) {
	for _, raw := range []string{"", "not-json", `{"a":1}`} {
		if got := jsonObjects(raw); got == nil || len(got) != 0 {
			t.Fatalf("jsonObjects(%q) = %v，期望空切片", raw, got)
		}
	}
}
