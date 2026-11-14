package mysql

import (
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

func TestOrderClauseIsWhitelisted(t *testing.T) {
	cases := []struct {
		in   vod.Order
		want string
	}{
		{vod.OrderHits, "v.hits DESC, v.id DESC"},
		{vod.OrderScore, "v.score DESC, v.hits DESC, v.id DESC"},
		{vod.OrderNewest, "v.updated_at DESC, v.id DESC"},
		// 未知值必须退回默认，绝不把调用方字符串拼进 SQL
		{vod.Order("id; DROP TABLE vod"), "v.updated_at DESC, v.id DESC"},
		{vod.Order(""), "v.updated_at DESC, v.id DESC"},
	}
	for _, c := range cases {
		if got := orderClause(c.in); got != c.want {
			t.Fatalf("orderClause(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestOrderClauseAlwaysQualifiesColumns(t *testing.T) {
	// 列表查询 JOIN 了两次 category，列名必须带 v. 前缀，否则 MySQL 报 ambiguous。
	for _, o := range []vod.Order{vod.OrderNewest, vod.OrderHits, vod.OrderScore} {
		clause := orderClause(o)
		if !strings.Contains(clause, "v.") {
			t.Fatalf("%q 的排序片段缺少表别名: %q", o, clause)
		}
	}
}

func TestStripCommentsRemovesBothMarkers(t *testing.T) {
	body := "-- 说明一\n// 说明二\nSELECT 1\n"
	got := stripComments(body)
	if strings.Contains(got, "说明") {
		t.Fatalf("注释未剥离: %q", got)
	}
	if got != "SELECT 1" {
		t.Fatalf("剥离后应只剩语句，实际 %q", got)
	}
}
