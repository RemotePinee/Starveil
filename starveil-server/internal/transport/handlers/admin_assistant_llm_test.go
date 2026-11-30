package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/assistant/llmconfig"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
)

const adminTestKeyHex = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

type fakeSettingsRepo struct {
	service.AdminHomeRepo
	pairs []mysql.SettingPair
	saved map[string]string
}

func (f *fakeSettingsRepo) ListSettings(context.Context) ([]mysql.SettingPair, error) {
	return f.pairs, nil
}

func (f *fakeSettingsRepo) SaveSettings(_ context.Context, pairs map[string]string) error {
	f.saved = make(map[string]string, len(pairs))
	for k, v := range pairs {
		f.saved[k] = v
	}
	for i := range f.pairs {
		if v, ok := pairs[f.pairs[i].Key]; ok {
			f.pairs[i].Value = v
		}
	}
	return nil
}

func newAdminTestHome(t *testing.T, repo *fakeSettingsRepo, secret *llmconfig.Secret, audit func(context.Context, admin.AuditEntry) error) *AdminHome {
	t.Helper()
	h := NewAdminHome(service.NewAdminHomeService(repo))
	resolver := llmconfig.NewResolver(nil, secret, llmconfig.Env{}, "", nil, nil)
	h.SetAssistantLLM(resolver)
	h.SetAudit(audit)
	return h
}

func doJSON(t *testing.T, h func(http.ResponseWriter, *http.Request), method, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "/admin/api/x", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h(rec, req)
	return rec
}

func TestListSettingsFiltersAPIKey(t *testing.T) {
	t.Setenv("ASSISTANT_SECRET_KEY", adminTestKeyHex)
	secret, _ := llmconfig.SecretFromEnv()
	enc, _ := secret.Encrypt("sk-live-1234567890")
	repo := &fakeSettingsRepo{pairs: []mysql.SettingPair{
		{Key: llmconfig.KeyBaseURL, Value: "https://api.example.com"},
		{Key: llmconfig.KeyAPIKey, Value: enc},
	}}
	h := newAdminTestHome(t, repo, secret, nil)
	rec := doJSON(t, h.ListSettings, http.MethodGet, "")
	body := rec.Body.String()
	if strings.Contains(body, llmconfig.KeyAPIKey) || strings.Contains(body, enc) || strings.Contains(body, "sk-live-1234567890") {
		t.Fatalf("通用设置不得返回 api_key 行: %s", body)
	}
}

func TestGenericSaveRejectsAPIKey(t *testing.T) {
	repo := &fakeSettingsRepo{pairs: []mysql.SettingPair{{Key: llmconfig.KeyAPIKey}}}
	h := newAdminTestHome(t, repo, nil, nil)
	rec := doJSON(t, h.SaveSettings, http.MethodPut, `{"items":{"assistant.llm.api_key":"sk-x"}}`)
	if rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), "llm-key") {
		t.Fatalf("通用 PUT 必须拒绝 api_key: %d %s", rec.Code, rec.Body.String())
	}
}

func TestLLMKeyWriteOnlyAndMasked(t *testing.T) {
	t.Setenv("ASSISTANT_SECRET_KEY", adminTestKeyHex)
	secret, _ := llmconfig.SecretFromEnv()
	repo := &fakeSettingsRepo{pairs: []mysql.SettingPair{{Key: llmconfig.KeyAPIKey}}}
	var audited []string
	h := newAdminTestHome(t, repo, secret, func(_ context.Context, e admin.AuditEntry) error {
		audited = append(audited, e.Action+"|"+e.Target)
		return nil
	})
	rec := doJSON(t, h.SaveLLMKey, http.MethodPut, `{"api_key":"sk-live-1234567890"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	enc := repo.saved[llmconfig.KeyAPIKey]
	if enc == "" || enc == "sk-live-1234567890" || strings.Contains(rec.Body.String(), "sk-live-1234567890") {
		t.Fatalf("密钥必须加密且不回显: %q", enc)
	}
	if plain, err := secret.Decrypt(enc); err != nil || plain != "sk-live-1234567890" {
		t.Fatalf("解密失败: %q %v", plain, err)
	}
	if len(audited) != 1 || !strings.Contains(audited[0], llmconfig.KeyAPIKey) || strings.Contains(audited[0], "sk-live") {
		t.Fatalf("audit = %v", audited)
	}

	got := doJSON(t, h.GetLLMKey, http.MethodGet, "")
	var resp struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Data["configured"] != true || resp.Data["masked"] != "sk-****7890" {
		t.Fatalf("masked response = %v body=%s", resp.Data, got.Body.String())
	}
	if strings.Contains(got.Body.String(), "sk-live-1234567890") || strings.Contains(got.Body.String(), enc) {
		t.Fatal("GET 不得回明文或密文")
	}
}

func TestLLMKeyClearAndMissingSecret(t *testing.T) {
	repo := &fakeSettingsRepo{pairs: []mysql.SettingPair{{Key: llmconfig.KeyAPIKey}}}
	h := newAdminTestHome(t, repo, nil, nil)
	rec := doJSON(t, h.SaveLLMKey, http.MethodPut, `{"api_key":"sk-x"}`)
	if rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), "ASSISTANT_SECRET_KEY") {
		t.Fatalf("缺主密钥应明确报错: %d %s", rec.Code, rec.Body.String())
	}

	t.Setenv("ASSISTANT_SECRET_KEY", adminTestKeyHex)
	secret, _ := llmconfig.SecretFromEnv()
	enc, _ := secret.Encrypt("sk-old")
	repo2 := &fakeSettingsRepo{pairs: []mysql.SettingPair{{Key: llmconfig.KeyAPIKey, Value: enc}}}
	h2 := newAdminTestHome(t, repo2, secret, nil)
	rec2 := doJSON(t, h2.SaveLLMKey, http.MethodPut, `{"clear":true}`)
	if rec2.Code != http.StatusOK || repo2.saved[llmconfig.KeyAPIKey] != "" {
		t.Fatalf("clear 应写空串: %d %v", rec2.Code, repo2.saved)
	}
}

func TestSaveSettingsAuditsNonSecretKeys(t *testing.T) {
	repo := &fakeSettingsRepo{pairs: []mysql.SettingPair{{Key: llmconfig.KeyBaseURL}, {Key: llmconfig.KeyModel}}}
	var audited []string
	h := newAdminTestHome(t, repo, nil, func(_ context.Context, e admin.AuditEntry) error {
		audited = append(audited, e.Target)
		return nil
	})
	rec := doJSON(t, h.SaveSettings, http.MethodPut, `{"items":{"assistant.llm.base_url":"https://api.example.com","assistant.llm.model":"m1"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(audited) != 2 {
		t.Fatalf("audit = %v", audited)
	}
}
