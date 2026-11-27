package mysql

import (
	"context"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// 排除分类必须真的拼进 SQL。
//
// 防的是「加了 ExcludeCategoryIDs 字段、忘了在 where 里用」这种漏法：
// handler 层测试断言的是 Filter 内容，字段填对了它就绿，而线上预告片照样
// 出现在片库「全部」里。只有断言 SQL 片段能拦住。
func TestVodWhereExcludesCategories(t *testing.T) {
	where, args := vodWhere(context.Background(), nil, vod.Filter{ExcludeCategoryIDs: []int{7, 8}})
	if !strings.Contains(where, "v.category_id NOT IN (?,?)") {
		t.Fatalf("排除条件没拼进 SQL: %q", where)
	}
	if len(args) != 2 || args[0] != 7 || args[1] != 8 {
		t.Fatalf("排除参数不对: %+v", args)
	}
}

// 包含与排除同时出现时必须并存。
//
// 只留 NOT IN 等于「这个分类以外的所有片子」，一个本来只想看某个分类的请求
// 会拿到全站内容——比不做排除更糟。
func TestVodWhereKeepsIncludeAndExclude(t *testing.T) {
	where, args := vodWhere(context.Background(), nil, vod.Filter{TypeIDs: []int{3}, ExcludeCategoryIDs: []int{4}})
	if !strings.Contains(where, "v.category_id IN (?)") {
		t.Fatalf("缺少包含条件: %q", where)
	}
	if !strings.Contains(where, "v.category_id NOT IN (?)") {
		t.Fatalf("缺少排除条件: %q", where)
	}
	if len(args) != 2 || args[0] != 3 || args[1] != 4 {
		t.Fatalf("参数顺序不对: %+v", args)
	}
}
