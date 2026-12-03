package migrate

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/RemotePinee/starveil-server/migrations"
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

func TestEmbeddedMigrationsAreValid(t *testing.T) {
	versions, err := sortedVersions(migrations.FS)
	if err != nil {
		t.Fatalf("读取内嵌迁移失败: %v", err)
	}
	if len(versions) == 0 {
		t.Fatal("内嵌迁移不应为空")
	}
	namePattern := regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)
	seenPrefix := make(map[string]string, len(versions))

	for _, version := range versions {
		m := namePattern.FindStringSubmatch(version)
		if m == nil {
			t.Fatalf("迁移文件名不符合 NNNN_name.sql 规范: %s", version)
		}
		if prev, dup := seenPrefix[m[1]]; dup {
			t.Fatalf("迁移序号 %s 重复: %s 与 %s", m[1], prev, version)
		}
		seenPrefix[m[1]] = version

		body, readErr := fs.ReadFile(migrations.FS, version)
		if readErr != nil {
			t.Fatalf("读取 %s 失败: %v", version, readErr)
		}
		if len(checksum(body)) != 64 {
			t.Fatalf("%s 校验和异常", version)
		}
		stmts := SplitStatements(string(body))
		if len(stmts) == 0 {
			t.Fatalf("迁移文件 %s 不包含可执行 SQL 语句", version)
		}
	}
}
