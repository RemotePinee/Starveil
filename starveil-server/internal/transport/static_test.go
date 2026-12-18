package transport

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/storage"
)

type streamOnlyStore struct {
	items map[string]string
}

func (s streamOnlyStore) Put(context.Context, string, io.Reader, string) error {
	return nil
}

func (s streamOnlyStore) Open(_ context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error) {
	cleaned, err := storage.CleanKey(key)
	if err != nil {
		return nil, storage.ObjectInfo{}, err
	}
	v, ok := s.items[cleaned]
	if !ok {
		return nil, storage.ObjectInfo{}, storage.ErrNotFound
	}
	return io.NopCloser(strings.NewReader(v)), storage.ObjectInfo{
		Key:         cleaned,
		Size:        int64(len(v)),
		ContentType: "image/webp",
		ModTime:     time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC),
	}, nil
}

func (s streamOnlyStore) Delete(context.Context, string) error { return nil }

func (s streamOnlyStore) List(context.Context, string) ([]storage.ObjectInfo, error) {
	return nil, nil
}

func TestUploadsServesStreamStoreAndEnforcesWithdrawOwner(t *testing.T) {
	store := streamOnlyStore{
		items: map[string]string{
			"202612/banner.webp":     "banner-bytes",
			"withdraw/42_170000.png": "secret-qr",
		},
	}

	h := Uploads{
		Store: store,
		Owner: func(r *http.Request) (int64, bool) {
			if r.Header.Get("X-Test-UID") == "42" {
				return 42, true
			}
			if r.Header.Get("X-Test-UID") == "99" {
				return 99, true
			}
			return 0, false
		},
	}

	// 1. 普通公开文件流式 GET
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/202612/banner.webp", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "banner-bytes" || rec.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("流式 GET 异常: code=%d ct=%q body=%q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}

	// 2. 流式 HEAD 只回响应头不回 body
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/202612/banner.webp", nil))
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != "12" {
		t.Fatalf("流式 HEAD 异常: code=%d len=%d cl=%q", rec.Code, rec.Body.Len(), rec.Header().Get("Content-Length"))
	}

	// 3. 不存在的对象返回 404
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/202612/missing.webp", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("不存在对象应返回 404，实际 %d", rec.Code)
	}

	// 4. 提现收款码：匿名与他人一律 404，属主 200
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/withdraw/42_170000.png", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("匿名访问收款码应返回 404，实际 %d", rec.Code)
	}

	reqOther := httptest.NewRequest(http.MethodGet, "/withdraw/42_170000.png", nil)
	reqOther.Header.Set("X-Test-UID", "99")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, reqOther)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("他人访问收款码应返回 404，实际 %d", rec.Code)
	}

	reqOwner := httptest.NewRequest(http.MethodGet, "/withdraw/42_170000.png", nil)
	reqOwner.Header.Set("X-Test-UID", "42")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, reqOwner)
	if rec.Code != http.StatusOK || rec.Body.String() != "secret-qr" {
		t.Fatalf("属主访问收款码应返回 200，实际 code=%d body=%q", rec.Code, rec.Body.String())
	}
}
