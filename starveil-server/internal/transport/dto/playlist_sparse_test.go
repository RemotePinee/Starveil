package dto

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestPlayListSparseSIDs 留住「非连续 sid」这条兼容路径。
//
// 主契约快照已改成稠密 0/1/2（新作品的实际形态），但存量/legacy_sparse 作品的
// sid 可能是 1,2 这种带洞的：客户端必须原样透传、不得重编号，
// 否则老客户端按数组下标、新客户端按 sid 会对不上号。
func TestPlayListSparseSIDs(t *testing.T) {
	item := VodItem{
		ID:   101,
		Name: "稀疏 sid 作品",
		PlayList: []PlaySource{
			{SID: 1, From: "heem", URLCount: 1, URLs: []PlayURL{{NID: 1, Name: "第1集", URL: "https://a/1.m3u8"}}},
			{SID: 2, From: "hk", URLCount: 0, URLs: []PlayURL{}},
		},
	}
	raw, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	body := string(raw)
	for _, want := range []string{`"sid":1`, `"sid":2`, `"from":"hk"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("稀疏 sid 被改写或丢失，缺少 %s：%s", want, body)
		}
	}
	if strings.Contains(body, `"urls":null`) {
		t.Fatalf("空线路必须序列化成 []，不能是 null：%s", body)
	}

	var back VodItem
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("反解失败：%v", err)
	}
	if len(back.PlayList) != 2 || back.PlayList[0].SID != 1 || back.PlayList[1].SID != 2 {
		t.Fatalf("反解后 sid 变了：%+v", back.PlayList)
	}
	if len(back.PlayList[1].URLs) != 0 {
		t.Fatalf("空线路反解出 %d 个地址", len(back.PlayList[1].URLs))
	}
}
