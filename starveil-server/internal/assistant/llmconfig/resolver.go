package llmconfig

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

// 设置键。
const (
	KeyBaseURL   = "assistant.llm.base_url"
	KeyModel     = "assistant.llm.model"
	KeyAPIKey    = "assistant.llm.api_key" //nolint:gosec // 设置键名，不是凭据
	KeyOrigins   = "assistant.event.origins"
	defaultCache = 30 * time.Second
)

// ErrNotConfigured 表示设置组不完整且 env 也不完整。
var ErrNotConfigured = errors.New("assistant: 模型未配置")

// SettingsFunc 每次返回全量设置键值；由调用方注入 mysql 实现。
type SettingsFunc func(ctx context.Context) (map[string]string, error)

// Config 是解析后的模型配置。
type Config struct {
	BaseURL string
	Model   string
	APIKey  string
	Source  string // settings | env
}

// Resolver 30s 缓存设置解析结果；保存设置后 Invalidate 可立即生效。
type Resolver struct {
	settings   SettingsFunc
	secret     *Secret
	env        Env
	envOrigins string
	allowHosts []string
	lookup     lookupIPs
	ttl        time.Duration
	now        func() time.Time
	logger     *slog.Logger

	mu        sync.Mutex
	cfg       *Config
	client    *llm.OpenAI
	origins   []string
	originsAt time.Time
	loadedAt  time.Time
	cacheErr  error
}

// Env 是 env 回退的三件套。
type Env struct {
	BaseURL string
	Model   string
	APIKey  string
}

// NewResolver 构造解析器；secret 可为 nil（设置组不可用，只走 env）。
func NewResolver(settings SettingsFunc, secret *Secret, env Env, envOrigins string, allowHosts []string, lookup lookupIPs) *Resolver {
	return &Resolver{
		settings: settings, secret: secret, env: env, envOrigins: envOrigins,
		allowHosts: allowHosts, lookup: lookup, ttl: defaultCache, now: time.Now,
	}
}

// SetClock 仅供单测。
func (r *Resolver) SetClock(now func() time.Time) { r.now = now }

// SetLogger 注入日志；只记 host，不记完整地址/密钥。
func (r *Resolver) SetLogger(l *slog.Logger) { r.logger = l }

// Secret 返回主密钥（可能为 nil）。
func (r *Resolver) Secret() *Secret { return r.secret }

// Invalidate 清缓存；保存设置后调用，下一次请求立即重读。
func (r *Resolver) Invalidate() {
	r.mu.Lock()
	r.cfg, r.client, r.origins = nil, nil, nil
	r.cacheErr = nil
	r.loadedAt, r.originsAt = time.Time{}, time.Time{}
	r.mu.Unlock()
}

// Client 返回按当前配置构建的模型客户端；配置错误直接报错，由上层降级。
func (r *Resolver) Client(ctx context.Context) (llm.Client, Config, error) {
	cfg, err := r.Effective(ctx)
	if err != nil {
		return nil, Config{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.client != nil {
		return r.client, cfg, nil
	}
	client := llm.NewOpenAI(llm.Env{BaseURL: cfg.BaseURL, APIKey: cfg.APIKey, Model: cfg.Model})
	client.HTTP = &httpClient{Transport: safeTransport(r.allowHosts, r.lookup)}
	r.client = client
	return client, cfg, nil
}

// Effective 解析配置：设置组完整且可解密才用设置，否则整体回退 env。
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
	r.client = nil
	if err == nil {
		r.cfg = &cfg
	}
	r.mu.Unlock()
	return cfg, err
}

func (r *Resolver) load(ctx context.Context) (Config, error) {
	cfg, ok, err := r.settingsConfig(ctx)
	if err != nil {
		return Config{}, err
	}
	if ok {
		return cfg, nil
	}
	return r.envConfig()
}

// settingsConfig 只在三项齐全且可解密时返回 ok；否则交回 env 整体回退。
func (r *Resolver) settingsConfig(ctx context.Context) (Config, bool, error) {
	if r.settings == nil {
		return Config{}, false, nil
	}
	pairs, err := r.settings(ctx)
	if err != nil {
		return Config{}, false, err
	}
	base, model, enc := pairs[KeyBaseURL], pairs[KeyModel], pairs[KeyAPIKey]
	base, model = strings.TrimSpace(base), strings.TrimSpace(model)
	if base == "" || model == "" || enc == "" || r.secret == nil {
		return Config{}, false, nil
	}
	key, derr := r.secret.Decrypt(enc)
	if derr != nil {
		// 解密失败按未配置处理，回退 env；只记 host，不记密文/明文。
		if r.logger != nil {
			r.logger.Warn("助手模型密钥解密失败，回退 env", "host", urlHost(base))
		}
		return Config{}, false, nil
	}
	cfg := Config{BaseURL: strings.TrimRight(base, "/"), Model: model, APIKey: key, Source: "settings"}
	if err := r.validate(ctx, cfg); err != nil {
		return Config{}, false, err
	}
	return cfg, true, nil
}

func (r *Resolver) envConfig() (Config, error) {
	if strings.TrimSpace(r.env.BaseURL) == "" || strings.TrimSpace(r.env.Model) == "" || r.env.APIKey == "" {
		return Config{}, ErrNotConfigured
	}
	cfg := Config{
		BaseURL: strings.TrimRight(r.env.BaseURL, "/"), Model: r.env.Model,
		APIKey: r.env.APIKey, Source: "env",
	}
	if err := r.validate(context.Background(), cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (r *Resolver) validate(ctx context.Context, cfg Config) error {
	return ValidateBaseURL(ctx, cfg.BaseURL, r.allowHosts, r.lookup)
}

// Origins 返回埋点来源白名单：设置优先，env 回退；30s 缓存。
func (r *Resolver) Origins(ctx context.Context) []string {
	r.mu.Lock()
	if r.origins != nil && r.now().Sub(r.originsAt) < r.ttl {
		out := append([]string(nil), r.origins...)
		r.mu.Unlock()
		return out
	}
	r.mu.Unlock()

	raw := ""
	if r.settings != nil {
		if pairs, err := r.settings(ctx); err == nil {
			raw = pairs[KeyOrigins]
		}
	}
	if strings.TrimSpace(raw) == "" {
		raw = r.envOrigins
	}
	out := splitOrigins(raw)

	r.mu.Lock()
	r.origins, r.originsAt = out, r.now()
	r.mu.Unlock()
	return append([]string(nil), out...)
}

func urlHost(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Hostname()
	}
	return ""
}

func splitOrigins(raw string) []string {
	var out []string
	for _, s := range strings.Split(raw, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
