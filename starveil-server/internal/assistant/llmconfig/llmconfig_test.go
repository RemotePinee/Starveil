package llmconfig

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

const testKeyHex = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

func testSecret(t *testing.T) *Secret {
	t.Helper()
	s, err := secretFrom(testKeyHex)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func publicLookup(context.Context, string) ([]net.IP, error) {
	return []net.IP{net.ParseIP("93.184.216.34")}, nil
}

func privateLookup(context.Context, string) ([]net.IP, error) {
	return []net.IP{net.ParseIP("10.0.0.5")}, nil
}

func TestSecretRoundTripAndMask(t *testing.T) {
	s := testSecret(t)
	enc, err := s.Encrypt("sk-live-1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(enc, "sk-live") {
		t.Fatal("密文不应包含明文")
	}
	plain, err := s.Decrypt(enc)
	if err != nil || plain != "sk-live-1234567890" {
		t.Fatalf("plain=%q err=%v", plain, err)
	}
	if _, err := s.Decrypt(enc[:len(enc)-2] + "AA"); err == nil {
		t.Fatal("篡改密文必须解密失败")
	}
	if got := Mask("sk-live-1234567890"); got != "sk-****7890" {
		t.Fatalf("mask = %q", got)
	}
	if Mask("short") != "****" {
		t.Fatal("短 key 必须全遮")
	}
	if _, err := secretFrom("bad"); !errors.Is(err, ErrNoSecretKey) {
		t.Fatalf("err = %v", err)
	}
}

func TestResolverSettingsPriorityAndCache(t *testing.T) {
	s := testSecret(t)
	enc, _ := s.Encrypt("sk-settings")
	settings := map[string]string{
		KeyBaseURL: "https://api.example.com/v1",
		KeyModel:   "m-settings",
		KeyAPIKey:  enc,
	}
	r := NewResolver(func(context.Context) (map[string]string, error) { return settings, nil }, s,
		Env{BaseURL: "https://env.example.com", Model: "m-env", APIKey: "sk-env"}, "https://web.example.com", nil, publicLookup)
	now := time.Unix(1700000000, 0)
	r.SetClock(func() time.Time { return now })

	cfg, err := r.Effective(context.Background())
	if err != nil || cfg.Source != "settings" || cfg.Model != "m-settings" || cfg.APIKey != "sk-settings" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
	settings[KeyModel] = "m-new"
	now = now.Add(10 * time.Second)
	if cfg, _ := r.Effective(context.Background()); cfg.Model != "m-settings" {
		t.Fatalf("30s 内应命中缓存: %+v", cfg)
	}
	r.Invalidate()
	if cfg, _ := r.Effective(context.Background()); cfg.Model != "m-new" {
		t.Fatalf("Invalidate 后应重读: %+v", cfg)
	}
}

func TestResolverFallsBackToEnvWhenGroupIncompleteOrBad(t *testing.T) {
	s := testSecret(t)
	cases := []map[string]string{
		{KeyBaseURL: "https://api.example.com", KeyModel: "m"},                   // 缺 key
		{KeyBaseURL: "https://api.example.com", KeyModel: "m", KeyAPIKey: "bad"}, // 解密失败
		{KeyBaseURL: "http://api.example.com", KeyModel: "m", KeyAPIKey: "bad"},  // 非法 + 解密失败
	}
	for _, settings := range cases {
		r := NewResolver(func(context.Context) (map[string]string, error) { return settings, nil }, s,
			Env{BaseURL: "https://env.example.com", Model: "m-env", APIKey: "sk-env"}, "", nil, publicLookup)
		cfg, err := r.Effective(context.Background())
		if err != nil || cfg.Source != "env" || cfg.APIKey != "sk-env" {
			t.Fatalf("settings=%v cfg=%+v err=%v", settings, cfg, err)
		}
	}
}

func TestResolverNoConfig(t *testing.T) {
	r := NewResolver(func(context.Context) (map[string]string, error) { return map[string]string{}, nil }, nil,
		Env{}, "", nil, publicLookup)
	if _, err := r.Effective(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateBaseURLRejects(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		raw    string
		lookup lookupIPs
	}{
		{"http://api.example.com", publicLookup},
		{"https://127.0.0.1", publicLookup},
		{"https://10.0.0.1", publicLookup},
		{"https://169.254.169.254", publicLookup},
		{"https://[::1]", publicLookup},
		{"https://api.example.com", privateLookup},
		{"https://api.example.com", func(context.Context, string) ([]net.IP, error) { return nil, errors.New("nx") }},
	}
	for _, c := range cases {
		if err := ValidateBaseURL(ctx, c.raw, nil, c.lookup); !errors.Is(err, ErrSSRF) && err == nil {
			t.Fatalf("%s 应被拒", c.raw)
		}
		if err := ValidateBaseURL(ctx, c.raw, nil, c.lookup); err == nil {
			t.Fatalf("%s 应被拒", c.raw)
		}
	}
	if err := ValidateBaseURL(ctx, "https://api.example.com/v1", nil, publicLookup); err != nil {
		t.Fatalf("公网 https 应通过: %v", err)
	}
	if err := ValidateBaseURL(ctx, "https://api.example.com", []string{"other.com"}, publicLookup); err == nil {
		t.Fatal("allowlist 外应拒绝")
	}
}

func TestOriginsSettingPriority(t *testing.T) {
	settings := map[string]string{KeyOrigins: "https://a.example.com, https://b.example.com"}
	r := NewResolver(func(context.Context) (map[string]string, error) { return settings, nil }, nil,
		Env{}, "https://env.example.com", nil, publicLookup)
	got := r.Origins(context.Background())
	if len(got) != 2 || got[0] != "https://a.example.com" {
		t.Fatalf("origins = %v", got)
	}
	delete(settings, KeyOrigins)
	r.Invalidate()
	if got := r.Origins(context.Background()); len(got) != 1 || got[0] != "https://env.example.com" {
		t.Fatalf("env fallback = %v", got)
	}
}

func TestSafeTransportAllowsSlowModelHeaders(t *testing.T) {
	tr := safeTransport(nil, publicLookup)
	if tr.ResponseHeaderTimeout < 10*time.Second {
		t.Fatalf("ResponseHeaderTimeout = %v, 非流式模型回复常 >2s，至少应 >= 10s", tr.ResponseHeaderTimeout)
	}
}
