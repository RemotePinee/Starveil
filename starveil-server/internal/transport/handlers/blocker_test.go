package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// TestBlockerCode 锁住硬阻断到业务码的映射：靠类型与 code，不靠文案。
func TestBlockerCode(t *testing.T) {
	cases := []struct {
		err  error
		want apierr.Code
	}{
		{&mysql.MergeBlockerError{Codes: []string{"legacy_sparse"}}, apierr.LegacySparse},
		{&mysql.MergeBlockerError{Codes: []string{"sid_limit_exceeded"}}, apierr.SidLimitExceeded},
		{&mysql.MergeBlockerError{Codes: []string{"no_lines"}}, apierr.Conflict},
		{&mysql.MergeBlockerError{Codes: []string{"same_source"}}, apierr.Conflict},
		{&mysql.MergeBlockerError{Codes: []string{"legacy_sparse", "sid_limit_exceeded"}}, apierr.LegacySparse},
	}
	for _, c := range cases {
		if got := blockerCode(c.err); got != c.want {
			t.Fatalf("err=%v got=%d want=%d", c.err, got, c.want)
		}
	}
}

// TestOperatorFromSession 确认 operator 只从 ctx（服务端会话）取，body 值不参与。
func TestOperatorFromSession(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/admin/api/collect/merge", nil)
	if got := operatorFrom(req); got != "" {
		t.Fatalf("无会话时 operator 应为空，得到 %q", got)
	}
	ctx := context.WithValue(req.Context(), operatorKey{}, "session-admin")
	if got := operatorFrom(req.WithContext(ctx)); got != "session-admin" {
		t.Fatalf("ctx operator=%q", got)
	}
}
