package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCleanKeyRejectsTraversalAndHidden(t *testing.T) {
	bad := []string{"", "/", "a/", "../secret", "a/../b", `a\b.jpg`, ".env", "202612/.hidden.png", "a/\x00b"}
	for _, k := range bad {
		if _, err := CleanKey(k); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("应拒绝非法键 %q，实际 err=%v", k, err)
		}
	}
	got, err := CleanKey("/202612/demo.webp")
	if err != nil || got != "202612/demo.webp" {
		t.Fatalf("合法键归一化错误: got=%q err=%v", got, err)
	}
}

func TestLocalFSCRUDAndNotFound(t *testing.T) {
	ctx := context.Background()
	store := NewLocalFS(t.TempDir())

	if err := store.Put(ctx, "202612/hero.jpg", strings.NewReader("img-v1"), "image/jpeg"); err != nil {
		t.Fatalf("Put 失败: %v", err)
	}
	// 覆写同路径（头像场景 u100.jpg）
	if err := store.Put(ctx, "202612/hero.jpg", strings.NewReader("img-v2-longer"), "image/jpeg"); err != nil {
		t.Fatalf("覆写 Put 失败: %v", err)
	}
	rc, info, err := store.Open(ctx, "202612/hero.jpg")
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	body, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(body) != "img-v2-longer" || info.Size != int64(len("img-v2-longer")) || info.Key != "202612/hero.jpg" {
		t.Fatalf("Open 内容不符: body=%q info=%+v", string(body), info)
	}

	items, err := store.List(ctx, "")
	if err != nil || len(items) != 1 || items[0].Key != "202612/hero.jpg" {
		t.Fatalf("List 结果异常: items=%+v err=%v", items, err)
	}

	if err := store.Delete(ctx, "202612/hero.jpg"); err != nil {
		t.Fatalf("Delete 失败: %v", err)
	}
	if _, _, err := store.Open(ctx, "202612/hero.jpg"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("删除后 Open 应返回 ErrNotFound，实际 %v", err)
	}
	if err := store.Delete(ctx, "202612/hero.jpg"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("重复 Delete 应返回 ErrNotFound，实际 %v", err)
	}
}

func TestS3AdapterPutOpenDeleteListAndSigV4(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	objects := map[string][]byte{}
	var seenAuth []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=ak-test/20261217/cn-shanghai/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=") {
			t.Errorf("SigV4 Authorization 头格式异常: %q", auth)
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mu.Lock()
		seenAuth = append(seenAuth, auth)
		mu.Unlock()

		key := strings.TrimPrefix(r.URL.Path, "/starveil-bucket/")
		if r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2" {
			prefix := r.URL.Query().Get("prefix")
			var buf bytes.Buffer
			buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><IsTruncated>false</IsTruncated>`)
			mu.Lock()
			for k, v := range objects {
				if strings.HasPrefix(k, prefix) {
					buf.WriteString(`<Contents><Key>` + k + `</Key><Size>` + strconv.Itoa(len(v)) + `</Size><LastModified>2026-12-17T10:00:00Z</LastModified></Contents>`)
				}
			}
			mu.Unlock()
			buf.WriteString(`</ListBucketResult>`)
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write(buf.Bytes())
			return
		}
		switch r.Method {
		case http.MethodPut:
			data, _ := io.ReadAll(r.Body)
			mu.Lock()
			objects[key] = data
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			mu.Lock()
			data, ok := objects[key]
			mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/webp")
			_, _ = w.Write(data)
		case http.MethodDelete:
			mu.Lock()
			_, ok := objects[key]
			delete(objects, key)
			mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	store, err := NewS3(S3Config{
		Endpoint:     srv.URL,
		Region:       "cn-shanghai",
		Bucket:       "starveil-bucket",
		AccessKey:    "ak-test",
		SecretKey:    "sk-test-secret",
		Prefix:       "uploads",
		UsePathStyle: true,
		Now:          func() time.Time { return time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("NewS3 失败: %v", err)
	}

	if err := store.Put(ctx, "202612/demo.webp", strings.NewReader("abcde"), "image/webp"); err != nil {
		t.Fatalf("S3 Put 失败: %v", err)
	}
	rc, info, err := store.Open(ctx, "202612/demo.webp")
	if err != nil {
		t.Fatalf("S3 Open 失败: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(got) != "abcde" || info.ContentType != "image/webp" {
		t.Fatalf("S3 Open 返回不符: got=%q info=%+v", string(got), info)
	}
	list, err := store.List(ctx, "")
	if err != nil || len(list) != 1 || list[0].Key != "202612/demo.webp" {
		t.Fatalf("S3 List 返回不符: list=%+v err=%v", list, err)
	}
	if err := store.Delete(ctx, "202612/demo.webp"); err != nil {
		t.Fatalf("S3 Delete 失败: %v", err)
	}
	if _, _, err := store.Open(ctx, "202612/demo.webp"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("S3 删除后应返回 ErrNotFound，实际 %v", err)
	}
	if len(seenAuth) < 5 {
		t.Fatalf("每个请求都必须带 SigV4 签名，实际仅收到 %d 次", len(seenAuth))
	}
}
