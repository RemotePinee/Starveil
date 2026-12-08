package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func executeSearch(
	ctx context.Context, client *http.Client, cfg Config, query string, limit int,
) ([]Result, error) {
	switch cfg.Provider {
	case ProviderBocha:
		return searchBocha(ctx, client, cfg, query, limit)
	case ProviderTavily:
		return searchTavily(ctx, client, cfg, query, limit)
	case ProviderSerper:
		return searchSerper(ctx, client, cfg, query, limit)
	case ProviderSearXNG:
		return searchSearXNG(ctx, client, cfg, query, limit)
	default:
		return nil, ErrProviderUnsupported
	}
}

func searchBocha(
	ctx context.Context, client *http.Client, cfg Config, query string, limit int,
) ([]Result, error) {
	payload := map[string]any{
		"query":   query,
		"count":   limit,
		"summary": true,
	}
	headers := map[string]string{"Authorization": "Bearer " + cfg.APIKey}
	var resp struct {
		Data struct {
			WebPages struct {
				Value []struct {
					Name    string `json:"name"`
					URL     string `json:"url"`
					Summary string `json:"summary"`
					Snippet string `json:"snippet"`
				} `json:"value"`
			} `json:"webPages"`
		} `json:"data"`
	}
	if err := postJSON(ctx, client, cfg.Endpoint, headers, payload, &resp); err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(resp.Data.WebPages.Value))
	for _, it := range resp.Data.WebPages.Value {
		snippet := it.Summary
		if strings.TrimSpace(snippet) == "" {
			snippet = it.Snippet
		}
		if r, ok := buildResult(it.Name, it.URL, snippet); ok {
			out = append(out, r)
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func searchTavily(
	ctx context.Context, client *http.Client, cfg Config, query string, limit int,
) ([]Result, error) {
	payload := map[string]any{
		"api_key":      cfg.APIKey,
		"query":        query,
		"max_results":  limit,
		"search_depth": "basic",
	}
	var resp struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := postJSON(ctx, client, cfg.Endpoint, nil, payload, &resp); err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(resp.Results))
	for _, it := range resp.Results {
		if r, ok := buildResult(it.Title, it.URL, it.Content); ok {
			out = append(out, r)
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func searchSerper(
	ctx context.Context, client *http.Client, cfg Config, query string, limit int,
) ([]Result, error) {
	payload := map[string]any{
		"q":   query,
		"num": limit,
		"gl":  "cn",
		"hl":  "zh-cn",
	}
	headers := map[string]string{"X-API-KEY": cfg.APIKey}
	var resp struct {
		Organic []struct {
			Title   string `json:"title"`
			Link    string `json:"link"`
			Snippet string `json:"snippet"`
		} `json:"organic"`
	}
	if err := postJSON(ctx, client, cfg.Endpoint, headers, payload, &resp); err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(resp.Organic))
	for _, it := range resp.Organic {
		if r, ok := buildResult(it.Title, it.Link, it.Snippet); ok {
			out = append(out, r)
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func searchSearXNG(
	ctx context.Context, client *http.Client, cfg Config, query string, limit int,
) ([]Result, error) {
	base := strings.TrimRight(cfg.Endpoint, "/")
	if !strings.HasSuffix(base, "/search") {
		base += "/search"
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, ErrRequestFailed
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("format", "json")
	q.Set("language", "zh-CN")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrRequestFailed
	}
	req.Header.Set("Accept", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	var resp struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := doJSON(client, req, &resp); err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(resp.Results))
	for _, it := range resp.Results {
		if r, ok := buildResult(it.Title, it.URL, it.Content); ok {
			out = append(out, r)
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func postJSON(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	headers map[string]string,
	payload any,
	out any,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return ErrRequestFailed
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return ErrRequestFailed
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return doJSON(client, req, out)
}

func doJSON(client *http.Client, req *http.Request, out any) error {
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRequestFailed, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: status=%d", ErrRequestFailed, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRequestFailed, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%w: %w", ErrRequestFailed, err)
	}
	return nil
}

func buildResult(title, link, snippet string) (Result, bool) {
	t := cleanText(title, 80)
	sn := cleanText(snippet, maxSnippetRunes)
	if t == "" && sn == "" {
		return Result{}, false
	}
	return Result{Title: t, URL: strings.TrimSpace(link), Snippet: sn}, true
}
