package mysql

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"
)

func TestNormalizedName(t *testing.T) {
	cases := map[string]string{
		"  Hello World  ": "helloworld",
		"星幕　短剧":           "星幕短剧",
		"ＡＢＣ 123":         "ａｂｃ123",
		"a\tb":            "a\tb",
		"\nX ":            "\nx",
		"":                "",
	}
	for in, want := range cases {
		if got := normalizedName(in); got != want {
			t.Fatalf("normalizedName(%q)=%q 期望 %q", in, got, want)
		}
	}
}

func TestCastOverlap(t *testing.T) {
	cases := []struct {
		name                       string
		aActor, aDir, bActor, bDir string
		hits                       int
	}{
		{"演员有交集", "张三,李四", "", "李四，王五", "", 1},
		{"导演有交集", "", "张导", "", "张导/李导", 1},
		{"双方都有演员但零交集", "张三", "", "李四", "", 0},
		{"一侧演员缺失，导演有交集", "", "张导", "李四", "张导", 1},
		{"两侧字段都缺失", "", "", "", "", 0},
		{"跨字段不算交集", "张三", "", "", "张三", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := castOverlap(c.aActor, c.aDir, c.bActor, c.bDir); got != c.hits {
				t.Fatalf("hits=%d 期望 %d", got, c.hits)
			}
		})
	}
}

// TestCandidateScore 锁住弱候选的分数口径：60 起步，交集每命中 +10，封顶 100。
func TestCandidateScore(t *testing.T) {
	for hits, want := range map[int]int{0: 60, 1: 70, 4: 100, 9: 100} {
		if got := candidateScore(hits); got != want {
			t.Fatalf("hits=%d score=%d 期望 %d", hits, got, want)
		}
	}
}

// TestNameNormParity 对拍 Go 归一化与 0089 的生成列。
//
// 需要已应用 0089 的库：STARVEIL_TEST_DSN='root:@tcp(...)/starveil?...' go test ./internal/repo/mysql -run TestNameNormParity
// 平时（CI 无库）跳过。生成列与 normalizedName 任何一边改了，这里必须红。
func TestNameNormParity(t *testing.T) {
	dsn := os.Getenv("STARVEIL_TEST_DSN")
	if dsn == "" {
		t.Skip("未设置 STARVEIL_TEST_DSN，跳过 Go↔MySQL 归一化对拍")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := Open(ctx, dsn, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err != nil {
		t.Fatalf("连接失败：%v", err)
	}
	names := []string{"  Hello World  ", "星幕　短剧", "ＡＢＣ 123", "  ", "星幕 短剧 第一季", "a\tb", "\nX "}
	const site = 987654
	defer func() {
		_, _ = db.db.ExecContext(context.Background(),
			"DELETE FROM vod WHERE source_site_id = ?", site)
	}()
	for i, name := range names {
		_, err := db.db.ExecContext(ctx, `INSERT INTO vod
 (name, category_id, status, source_site_id, source_vod_id) VALUES (?,0,'draft',?,?)`,
			name, site, i+1)
		if err != nil {
			t.Fatalf("插入样本失败：%v", err)
		}
		var got string
		if err := db.db.QueryRowContext(ctx,
			"SELECT name_norm FROM vod WHERE source_site_id = ? AND source_vod_id = ?",
			site, i+1).Scan(&got); err != nil {
			t.Fatalf("读取 name_norm 失败：%v", err)
		}
		if want := normalizedName(name); got != want {
			t.Fatalf("对拍失败：name=%q MySQL=%q Go=%q", name, got, want)
		}
	}
}
