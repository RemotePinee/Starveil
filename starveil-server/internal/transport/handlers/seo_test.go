package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/service"
)

// fakeVodReader 只实现 SEO 用到的 List/Detail。
type fakeVodReader struct {
	detail vod.Detail
	items  []vod.Item
	total  int
}

func (f *fakeVodReader) List(context.Context, vod.Filter) ([]vod.Item, int, error) {
	return f.items, f.total, nil
}

func (f *fakeVodReader) Detail(context.Context, int, int) (vod.Detail, error) {
	return f.detail, nil
}

func (f *fakeVodReader) Categories(context.Context) ([]vod.Category, error) { return nil, nil }
func (f *fakeVodReader) CategoryFacets(context.Context) (map[int]vod.CategoryExtend, error) {
	return nil, nil
}

func newSEOServer(t *testing.T) *SEO {
	t.Helper()
	detail := vod.Detail{
		Item: vod.Item{
			ID: 7, Name: "测试影片", Poster: "https://cdn.example.com/7.jpg",
			Year: "2026", Area: "大陆", Score: "9.1", Blurb: "一段简介",
			Category: "短剧",
		},
		Sources: []vod.Source{{
			Index: 0, From: "hema", Show: "主线",
			Episodes: []vod.Episode{{Number: 1, Title: "第1集"}, {Number: 2, Locked: true}},
		}},
	}
	vods := service.NewVodService(&fakeVodReader{
		detail: detail,
		items:  []vod.Item{{ID: 7, Name: "测试影片"}},
		total:  1,
	})
	home := service.NewHomeService(&fakeHome{settings: map[string]string{
		"site_name": "星幕",
		"site_url":  "https://example.com",
	}})
	return NewSEO(vods, home, "/admin/")
}

func TestSEOVodPageHasMetaAndEpisodes(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://example.com/vod/7", nil)
	req.Host = "example.com"
	newSEOServer(t).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<title>测试影片 - 星幕</title>",
		`rel="canonical" href="https://example.com/vod/7"`,
		`property="og:image" content="https://cdn.example.com/7.jpg"`,
		"一段简介",
		"/watch/7/0/1",
		"第1集",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q", want)
		}
	}
}

func TestSEORobotsAndSitemap(t *testing.T) {
	seo := newSEOServer(t)

	robots := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://example.com/robots.txt", nil)
	req.Host = "example.com"
	seo.ServeHTTP(robots, req)
	if !strings.Contains(robots.Body.String(), "Disallow: /admin/") ||
		!strings.Contains(robots.Body.String(), "https://example.com/sitemap.xml") {
		t.Fatalf("robots 内容不对: %s", robots.Body.String())
	}

	sitemap := httptest.NewRecorder()
	sitemapReq := httptest.NewRequest(http.MethodGet, "https://example.com/sitemap.xml", nil)
	sitemapReq.Host = "example.com"
	seo.ServeHTTP(sitemap, sitemapReq)
	if sitemap.Code != http.StatusOK || !strings.Contains(sitemap.Body.String(), "https://example.com/vod/7") {
		t.Fatalf("sitemap 内容不对: %s", sitemap.Body.String())
	}
}

func TestHeroImagePriority(t *testing.T) {
	cases := []struct {
		name   string
		detail vod.Detail
		want   string
	}{
		{
			name: "backdrop_first",
			detail: vod.Detail{
				Item:      vod.Item{Poster: "/vt.jpg", Backdrop: "/hz.jpg"},
				BannerPic: "/banner.jpg",
			},
			want: "https://example.com/hz.jpg",
		},
		{
			name: "banner_second",
			detail: vod.Detail{
				Item:      vod.Item{Poster: "/vt.jpg"},
				BannerPic: "https://cdn.example.com/banner.jpg",
			},
			want: "https://cdn.example.com/banner.jpg",
		},
		{
			name:   "poster_fallback",
			detail: vod.Detail{Item: vod.Item{Poster: "img/vt.jpg"}},
			want:   "https://example.com/img/vt.jpg",
		},
	}
	for _, tc := range cases {
		if got := heroImageOf("https://example.com", tc.detail); got != tc.want {
			t.Fatalf("%s: got=%q want=%q", tc.name, got, tc.want)
		}
	}
}
