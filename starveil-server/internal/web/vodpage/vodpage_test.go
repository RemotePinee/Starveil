package vodpage

import (
	"bytes"
	"strings"
	"testing"
)

func TestRender_JSONLDAndSiteName(t *testing.T) {
	var buf bytes.Buffer
	err := Render(&buf, Page{
		SiteName:    "星辰影院",
		Canonical:   "https://example.com/vod/42",
		OgImage:     "https://example.com/poster.jpg",
		Title:       "测试剧集 · 星辰影院",
		Description: "简介</script><script>alert(1)</script>",
		Vod: Vod{
			ID:       42,
			Name:     "测试剧集",
			Year:     "2026",
			Category: "科幻",
		},
		Lines: []Line{
			{
				Name: "线路一",
				Episodes: []Episode{
					{Label: "第1集", Href: "/play/42/0/1"},
					{Label: "第2集", Href: "/play/42/0/2"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	html := buf.String()
	if !strings.Contains(html, "影视详情 · 星辰影院") {
		t.Fatalf("expected dynamic site name in kicker")
	}
	if strings.Contains(html, "影视详情 · Starveil") {
		t.Fatalf("unexpected hardcoded Starveil kicker")
	}
	if !strings.Contains(html, `<script type="application/ld+json">`) {
		t.Fatalf("expected JSON-LD script tag")
	}
	if !strings.Contains(html, `"@type":"TVSeries"`) {
		t.Fatalf("expected TVSeries schema for multi-episode vod")
	}
	if strings.Contains(html, `</script><script>alert(1)</script>`) {
		t.Fatalf("unescaped script closing sequence leaked into JSON-LD")
	}
}
