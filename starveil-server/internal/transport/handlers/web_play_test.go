package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
)

// Web 播放页：判定由 vod.Source.PlayKind 给出，页面只按 kind 渲染。
// 这组测试钉住三件事：直链进 <video>、解析线路 iframe 到解析站、锁着的集给提示而不是空播放器。

func playDetail() vod.Detail {
	return vod.Detail{
		Item: vod.Item{ID: 7, Name: "测试影片"},
		Sources: []vod.Source{
			{
				Index: 0, From: "m3u8", Show: "直链",
				HasPlayer: true, NeedParse: 0,
				Episodes: []vod.Episode{
					{SourceIndex: 0, Number: 101, Title: "第1集", URL: "https://cdn.example.com/1.m3u8"},
				},
			},
			{
				Index: 1, From: "youku", Show: "优酷",
				HasPlayer: true, NeedParse: 1, ParseURL: "https://jx.example.com/?url=",
				Episodes: []vod.Episode{
					{SourceIndex: 1, Number: 201, Title: "第1集", URL: "https://v.example.com/a.m3u8?sign=1&t=2"},
				},
			},
		},
	}
}

func playMux(detail vod.Detail) http.Handler {
	h := NewVod(nil, service.NewVodService(&fakeReader{detail: detail}), nil)
	mux := http.NewServeMux()
	mux.Handle("GET /play/{vod}/{sid}/{nid}", http.HandlerFunc(h.PlayPage))
	return mux
}

func getPlay(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestPlayPageDirectLineUsesVideo(t *testing.T) {
	rec := getPlay(t, playMux(playDetail()), "/play/7/0/101")

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-kind="direct"`) {
		t.Fatalf("直链线路应标记 direct: %s", body)
	}
	if !strings.Contains(body, `<video`) || !strings.Contains(body, "https://cdn.example.com/1.m3u8") {
		t.Fatalf("直链线路应渲染 <video> 并带地址: %s", body)
	}
	// 页面必须自带播放组件（Chrome 不支持原生 HLS），且脚本是同源文件
	if !strings.Contains(body, "/play-static/assets/hls.light.min.js") {
		t.Fatalf("缺少 hls.js 引用: %s", body)
	}
}

func TestPlayPageParseLineEmbedsParseSite(t *testing.T) {
	rec := getPlay(t, playMux(playDetail()), "/play/7/1/201")

	body := rec.Body.String()
	if !strings.Contains(body, `data-kind="parse"`) {
		t.Fatalf("解析线路应标记 parse: %s", body)
	}
	// 解析站地址 = parse_url + 编码后的原始地址；模板转义后 & 变成 &amp;
	if !strings.Contains(body, `src="https://jx.example.com/?url=https%3A%2F%2Fv.example.com%2Fa.m3u8%3Fsign%3D1%26t%3D2"`) {
		t.Fatalf("iframe 未指向解析站拼接地址: %s", body)
	}
	if !strings.Contains(body, "<iframe") {
		t.Fatalf("解析线路应渲染 iframe: %s", body)
	}
	if !strings.Contains(body, "新窗口打开") {
		t.Fatalf("应给出新窗口出口: %s", body)
	}
}

func TestPlayPageRejectsScriptURLs(t *testing.T) {
	detail := playDetail()
	detail.Sources[1].ParseURL = "javascript:alert(1)"
	body := getPlay(t, playMux(detail), "/play/7/1/201").Body.String()
	if strings.Contains(body, "javascript:alert(1)") || strings.Contains(body, "<iframe") {
		t.Fatalf("解析地址里的 javascript: 不能进入 iframe: %s", body)
	}

	detail.Sources[0].Episodes[0].URL = "javascript:alert(1)"
	body = getPlay(t, playMux(detail), "/play/7/0/101").Body.String()
	if strings.Contains(body, `data-kind="direct"`) && strings.Contains(body, "javascript:alert(1)") {
		t.Fatalf("javascript: 不能进入 video: %s", body)
	}
}

func TestPlayPageJSONParseLineIsNotEmbedded(t *testing.T) {
	detail := playDetail()
	detail.Sources[1].ParseURL = "https://api.example.com/json.php?url="

	body := getPlay(t, playMux(detail), "/play/7/1/201").Body.String()

	if !strings.Contains(body, `data-kind="json"`) {
		t.Fatalf("JSON 解析线路应标记 json: %s", body)
	}
	if strings.Contains(body, "<iframe") {
		t.Fatalf("JSON 解析接口不该被 iframe: %s", body)
	}
	if !strings.Contains(body, "JSON 解析接口") {
		t.Fatalf("应说明网页端不支持该线路: %s", body)
	}
}

func TestPlayPageLockedEpisodeShowsNotice(t *testing.T) {
	detail := playDetail()
	detail.Sources[1].Episodes[0].URL = ""
	detail.Sources[1].Episodes[0].Locked = true

	rec := getPlay(t, playMux(detail), "/play/7/1/201")

	body := rec.Body.String()
	if !strings.Contains(body, "需要会员") {
		t.Fatalf("锁着的集应提示去 App 解锁: %s", body)
	}
	if strings.Contains(body, "<iframe") {
		t.Fatalf("锁着的集不该渲染播放器: %s", body)
	}
}

func TestPlayPageUnknownVodReturns404(t *testing.T) {
	h := NewVod(nil, service.NewVodService(&fakeReader{err: mysql.ErrNotFound}), nil)
	mux := http.NewServeMux()
	mux.Handle("GET /play/{vod}/{sid}/{nid}", http.HandlerFunc(h.PlayPage))

	rec := getPlay(t, mux, "/play/999/1/1")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<!DOCTYPE html>") {
		t.Fatalf("错误页应是 HTML，不是裸 JSON: %s", rec.Body.String())
	}
}
