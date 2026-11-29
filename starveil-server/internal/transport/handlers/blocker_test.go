package handlers

import (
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
