package websearch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/assistant/llmconfig"
)

func testSecret(t *testing.T) *llmconfig.Secret {
	t.Helper()
	t.Setenv("ASSISTANT_SECRET_KEY", strings.Repeat("01", 32))
	sec, err := llmconfig.SecretFromEnv()
	if err != nil {
		t.Fatalf("secret from env: %v", err)
	}
	return sec
}

func TestDisabledOrMissingConfigDegradesCleanly(t *testing.T) {
	sec := testSecret(t)
	r := NewResolver(func(context.Context) (map[string]string, error) {
		return map[string]string{KeyEnabled: "0", KeyProvider: ProviderBocha}, nil
	}, sec, nil, nil)
	if r.Available(context.Background()) {
		t.Fatal("disabled resolver should not be available")
	}
	if _, err := r.Search(context.Background(), "豆瓣高分电影", 5); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}

	rMissingKey := NewResolver(func(context.Context) (map[string]string, error) {
		return map[string]string{KeyEnabled: "1", KeyProvider: ProviderTavily}, nil
	}, sec, nil, nil)
	if rMissingKey.Available(context.Background()) {
		t.Fatal("tavily without api key should not be available")
	}
}

func TestSSRFRejectsPrivateAndHTTPBaseURL(t *testing.T) {
	sec := testSecret(t)
	r := NewResolver(func(context.Context) (map[string]string, error) {
		return map[string]string{
			KeyEnabled:  "1",
			KeyProvider: ProviderSearXNG,
			KeyBaseURL:  "http://127.0.0.1:8080",
		}, nil
	}, sec, nil, nil)
	if _, err := r.Effective(context.Background()); !errors.Is(err, llmconfig.ErrSSRF) {
		t.Fatalf("want ErrSSRF, got %v", err)
	}
}

func TestProvidersParseResponses(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		handler  http.HandlerFunc
		want     string
	}{
		{
			name:     "bocha",
			provider: ProviderBocha,
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer test-key" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": map[string]any{
						"webPages": map[string]any{
							"value": []map[string]any{
								{"name": "海街日记 豆瓣8.8", "url": "https://movie.douban.com/1", "summary": "日本治愈系家庭电影"},
							},
						},
					},
				})
			},
			want: "海街日记 豆瓣8.8",
		},
		{
			name:     "tavily",
			provider: ProviderTavily,
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"results": []map[string]any{
						{"title": "放牛班的春天 豆瓣9.3", "url": "https://movie.douban.com/2", "content": "法国高分治愈经典"},
					},
				})
			},
			want: "放牛班的春天 豆瓣9.3",
		},
		{
			name:     "serper",
			provider: ProviderSerper,
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-API-KEY") != "test-key" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"organic": []map[string]any{
						{"title": "绿皮书 豆瓣8.9", "link": "https://movie.douban.com/3", "snippet": "温暖治愈公路片"},
					},
				})
			},
			want: "绿皮书 豆瓣8.9",
		},
		{
			name:     "searxng",
			provider: ProviderSearXNG,
			handler: func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasSuffix(r.URL.Path, "/search") || r.URL.Query().Get("format") != "json" {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"results": []map[string]any{
						{"title": "小森林 夏秋篇 豆瓣9.0", "url": "https://movie.douban.com/4", "content": "日式乡村美食治愈电影"},
					},
				})
			},
			want: "小森林 夏秋篇 豆瓣9.0",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			cfg := Config{Enabled: true, Provider: tc.provider, Endpoint: srv.URL, APIKey: "test-key"}
			got, err := executeSearch(context.Background(), srv.Client(), cfg, "豆瓣8.5以上治愈电影", 5)
			if err != nil {
				t.Fatalf("executeSearch(%s): %v", tc.provider, err)
			}
			if len(got) != 1 || got[0].Title != tc.want {
				t.Fatalf("unexpected results: %+v", got)
			}
		})
	}
}
