package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeWishlistStore struct {
	rows []mysql.AssistantWishlistRow
}

func (f *fakeWishlistStore) ListWishlist(_ context.Context, status string, _ int) ([]mysql.AssistantWishlistRow, error) {
	if status == "" || status == "all" {
		return append([]mysql.AssistantWishlistRow(nil), f.rows...), nil
	}
	var out []mysql.AssistantWishlistRow
	for _, r := range f.rows {
		if r.Status == status {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeWishlistStore) SetWishlistStatus(_ context.Context, id int64, status string) error {
	for i := range f.rows {
		if f.rows[i].ID == id {
			f.rows[i].Status = status
			return nil
		}
	}
	return mysql.ErrNotFound
}

func (f *fakeWishlistStore) DeleteWishlist(_ context.Context, id int64) error {
	for i := range f.rows {
		if f.rows[i].ID == id {
			f.rows = append(f.rows[:i], f.rows[i+1:]...)
			return nil
		}
	}
	return mysql.ErrNotFound
}

func (f *fakeWishlistStore) ClearWishlist(_ context.Context, scope string) (int64, error) {
	if scope == "all" {
		n := int64(len(f.rows))
		f.rows = nil
		return n, nil
	}
	var kept []mysql.AssistantWishlistRow
	var deleted int64
	for _, r := range f.rows {
		if r.Status == "fulfilled" || r.Status == "ignored" {
			deleted++
			continue
		}
		kept = append(kept, r)
	}
	f.rows = kept
	return deleted, nil
}

func TestAdminWishlistDeleteAndClear(t *testing.T) {
	store := &fakeWishlistStore{
		rows: []mysql.AssistantWishlistRow{
			{ID: 1, VodName: "警察故事", Status: "pending"},
			{ID: 2, VodName: "新警察故事", Status: "fulfilled"},
			{ID: 3, VodName: "重案组", Status: "ignored"},
		},
	}
	h := &AdminHome{}
	h.SetWishlistStore(store)

	// 清理已处理（只删除 fulfilled / ignored）
	body, _ := json.Marshal(map[string]string{"scope": "done"})
	req := httptest.NewRequest(http.MethodPost, "/admin/api/assistant/wishlist/clear", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.ClearWishlist(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear done status=%d", rec.Code)
	}
	if len(store.rows) != 1 || store.rows[0].ID != 1 {
		t.Fatalf("expected only pending row left, got %+v", store.rows)
	}

	// 删除单条
	delBody, _ := json.Marshal(map[string]int64{"id": 1})
	req2 := httptest.NewRequest(http.MethodPost, "/admin/api/assistant/wishlist/delete", bytes.NewReader(delBody))
	rec2 := httptest.NewRecorder()
	h.DeleteWishlist(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("delete status=%d", rec2.Code)
	}
	if len(store.rows) != 0 {
		t.Fatalf("expected empty store, got %+v", store.rows)
	}

	// 无效 scope 拒绝
	badBody, _ := json.Marshal(map[string]string{"scope": "unknown"})
	req3 := httptest.NewRequest(http.MethodPost, "/admin/api/assistant/wishlist/clear", bytes.NewReader(badBody))
	rec3 := httptest.NewRecorder()
	h.ClearWishlist(rec3, req3)
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid scope, got %d", rec3.Code)
	}
}
