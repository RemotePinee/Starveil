package migrate

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestSplitStatementsDropsCommentsAndBlanks(t *testing.T) {
	body := `
-- 建表
CREATE TABLE a (id INT);   -- 行尾注释

CREATE TABLE b (id INT)
;

`
	got := SplitStatements(body)
	if len(got) != 2 {
		t.Fatalf("期望 2 条语句，实际 %d: %#v", len(got), got)
	}
	if !strings.HasPrefix(got[0], "CREATE TABLE a") {
		t.Fatalf("首条语句被注释污染: %q", got[0])
	}
	if strings.Contains(got[1], "--") {
		t.Fatalf("注释未剥离: %q", got[1])
	}
}

func TestSortedVersionsRejectsEmpty(t *testing.T) {
	if _, err := sortedVersions(fstest.MapFS{}); err == nil {
		t.Fatal("没有迁移文件必须报错，否则线上会静默跑空库")
	}
}

func TestChecksumIsStable(t *testing.T) {
	a := checksum([]byte("SELECT 1;"))
	b := checksum([]byte("SELECT 1;"))
	c := checksum([]byte("SELECT 2;"))
	if a != b || a == c {
		t.Fatalf("校验和计算不稳定: %s %s %s", a, b, c)
	}
	if len(a) != 64 {
		t.Fatalf("应是 sha256 十六进制串，实际长度 %d", len(a))
	}
}
