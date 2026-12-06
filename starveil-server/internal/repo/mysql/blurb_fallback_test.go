package mysql

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

func TestCollectMissingBlurbIDsSkipsFilledAndInvalid(t *testing.T) {
	items := []vod.Item{
		{ID: 1, Blurb: "已有简介"},
		{ID: 2, Blurb: "   "},
		{ID: 0, Blurb: ""},
		{ID: 4, Blurb: ""},
	}
	idxs, args := collectMissingBlurbIDs(items)
	if len(idxs) != 2 || idxs[0] != 1 || idxs[1] != 3 {
		t.Fatalf("缺失下标不对: got=%v", idxs)
	}
	if len(args) != 2 || args[0] != 2 || args[1] != 4 {
		t.Fatalf("查询参数不对: got=%v", args)
	}
}

func TestPreviewBlurbFromHTMLStripsAndClips(t *testing.T) {
	longBody := "<p>" + strings.Repeat("姜", 100) + "</p>"
	got := previewBlurbFromHTML(longBody)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("超长简介应以省略号结尾: got=%q", got)
	}
	// blurbPreviewRunes 个正文字符 + 1 个省略号
	if runes := utf8.RuneCountInString(got); runes != blurbPreviewRunes+1 {
		t.Fatalf("截断长度不对: got=%d want=%d", runes, blurbPreviewRunes+1)
	}
}

func TestTrimTruncatedOpenTagHandlesPrefixCut(t *testing.T) {
	// 达到前缀截断上限且尾部有半截标签时，必须丢掉未闭合标签
	raw := strings.Repeat("a", blurbRawPrefixChars-5) + "<span"
	got := trimTruncatedOpenTag(raw)
	if strings.Contains(got, "<span") {
		t.Fatalf("未闭合标签未被裁掉: got tail=%q", got[len(got)-10:])
	}
	// 短文本里的普通小于号不应被误删
	short := "a < b"
	if gotShort := trimTruncatedOpenTag(short); gotShort != short {
		t.Fatalf("短文本小于号被误删: got=%q", gotShort)
	}
}
