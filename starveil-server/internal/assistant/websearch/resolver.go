package websearch

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/llmconfig"
)

// Resolver 按 30s TTL 缓存后台联网搜索配置；保存设置或密钥后调用 Invalidate 立即生效。
type Resolver struct {
	settings   llmconfig.SettingsFunc
	secret     *llmconfig.Secret
	allowHosts []string
	httpClient *http.Client
	ttl        time.Duration
	now        func() time.Time

	mu       sync.Mutex
	cfg      *Config
	cacheErr error
	loadedAt time.Time
}

// NewResolver 构造联网搜索解析器；httpClient 为空时自动使用 SSRF 安全客户端。
func NewResolver(
	settings llmconfig.SettingsFunc,
	secret *llmconfig.Secret,
	allowHosts []string,
	httpClient *http.Client,
) *Resolver {
	if httpClient == nil {
		httpClient = llmconfig.NewSafeHTTPClient(allowHosts, defaultTimeout)
	}
	return &Resolver{
		settings:   settings,
		secret:     secret,
		allowHosts: allowHosts,
		httpClient: httpClient,
		ttl:        defaultCacheTTL,
		now:        time.Now,
	}
}

// Invalidate 清空配置缓存，后台保存开关/引擎/密钥后立即生效。
func (r *Resolver) Invalidate() {
	r.mu.Lock()
	r.cfg = nil
	r.cacheErr = nil
	r.loadedAt = time.Time{}
	r.mu.Unlock()
}

// Available 返回当前联网搜索是否已开启且配置齐全；未配置时静默返回 false。
func (r *Resolver) Available(ctx context.Context) bool {
	if r == nil {
		return false
	}
	cfg, err := r.Effective(ctx)
	return err == nil && cfg.Enabled
}

// Search 执行一次联网搜索，自动受单次超时与响应体积上限约束。
func (r *Resolver) Search(ctx context.Context, query string, limit int) ([]Result, error) {
	if r == nil {
		return nil, ErrNotConfigured
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	cfg, err := r.Effective(ctx)
	if err != nil || !cfg.Enabled {
		return nil, ErrNotConfigured
	}
	sctx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()
	return executeSearch(sctx, r.httpClient, cfg, q, clampLimit(limit))
}

// Effective 解析并缓存生效配置；未开启或配置缺失时返回 ErrNotConfigured。
func (r *Resolver) Effective(ctx context.Context) (Config, error) {
	r.mu.Lock()
	if r.cfg != nil && r.now().Sub(r.loadedAt) < r.ttl {
		cfg := *r.cfg
		r.mu.Unlock()
		return cfg, nil
	}
	if r.cacheErr != nil && r.now().Sub(r.loadedAt) < r.ttl {
		err := r.cacheErr
		r.mu.Unlock()
		return Config{}, err
	}
	r.mu.Unlock()

	cfg, err := r.load(ctx)
	r.mu.Lock()
	r.cfg, r.cacheErr, r.loadedAt = nil, err, r.now()
	if err == nil {
		r.cfg = &cfg
	}
	r.mu.Unlock()
	return cfg, err
}

func (r *Resolver) load(ctx context.Context) (Config, error) {
	if r.settings == nil {
		return Config{}, ErrNotConfigured
	}
	pairs, err := r.settings(ctx)
	if err != nil {
		return Config{}, err
	}
	if strings.TrimSpace(pairs[KeyEnabled]) != "1" {
		return Config{}, ErrNotConfigured
	}
	provider := NormalizeProvider(pairs[KeyProvider])
	if provider == "" {
		return Config{}, ErrProviderUnsupported
	}
	endpoint := strings.TrimSpace(pairs[KeyBaseURL])
	if endpoint == "" {
		endpoint = defaultEndpoint(provider)
	}
	if endpoint == "" {
		return Config{}, ErrNotConfigured
	}
	if err := llmconfig.ValidateBaseURL(ctx, endpoint, r.allowHosts, nil); err != nil {
		return Config{}, err
	}
	apiKey, err := r.decryptKey(strings.TrimSpace(pairs[KeyAPIKey]))
	if err != nil {
		return Config{}, err
	}
	if provider != ProviderSearXNG && apiKey == "" {
		return Config{}, ErrNotConfigured
	}
	return Config{
		Enabled:  true,
		Provider: provider,
		Endpoint: endpoint,
		APIKey:   apiKey,
	}, nil
}

func (r *Resolver) decryptKey(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	if r.secret == nil {
		return "", ErrNotConfigured
	}
	plain, err := r.secret.Decrypt(enc)
	if err != nil {
		return "", ErrNotConfigured
	}
	return strings.TrimSpace(plain), nil
}
