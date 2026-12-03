package mysql

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// 集数变了，后台「更新」列必须跟着变——这是用户能直接看到的一致性。
//
// 覆盖三条路径：
//  1. 集数增加（upsert 命中插入）；
//  2. 集数减少（删陈旧集）；
//  3. 内容完全没变（不能抬，否则 newest 列表被空转采集刷满）。
//
// 需要已应用 0098（vod_episode.source_vod_id）的库：
//
//	STARVEIL_TEST_DSN='root:@tcp(127.0.0.1:3306)/starveil?parseTime=true' go test ./internal/repo/mysql -run TestReplaceSourceBumps
//
// 平时（CI 无库）跳过。
func TestReplaceSourceBumpsUpdatedAtOnEpisodeChange(t *testing.T) {
	dsn := os.Getenv("STARVEIL_TEST_DSN")
	if dsn == "" {
		t.Skip("未设置 STARVEIL_TEST_DSN，跳过集数→更新时间对拍")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := Open(ctx, dsn, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err != nil {
		t.Fatalf("连接失败：%v", err)
	}
	const site = 987656
	defer func() {
		_, _ = db.db.ExecContext(context.Background(), "DELETE FROM vod WHERE source_site_id = ?", site)
		_, _ = db.db.ExecContext(context.Background(), "DELETE FROM vod_source WHERE source_site_id = ?", site)
	}()

	res, err := db.db.ExecContext(ctx, `INSERT INTO vod
 (name, category_id, status, source_site_id, source_vod_id) VALUES ('集数对拍',0,'draft',?,?)`,
		site, "1")
	if err != nil {
		t.Fatalf("建片失败：%v", err)
	}
	vodID, _ := res.LastInsertId()
	repo := NewCollectRepo(db)

	eps := func(nums ...int) []vod.Episode {
		out := make([]vod.Episode, 0, len(nums))
		for _, n := range nums {
			out = append(out, vod.Episode{Number: n, URL: fmt.Sprintf("https://example.com/%d.m3u8", n)})
		}
		return out
	}
	push := func(nums ...int) {
		t.Helper()
		if err := repo.ReplaceSource(ctx, int(vodID), site, 1,
			[]vod.Source{{From: "a", Episodes: eps(nums...)}}); err != nil {
			t.Fatalf("ReplaceSource(%v): %v", nums, err)
		}
	}
	updatedAt := func() time.Time {
		t.Helper()
		var ts time.Time
		if err := db.db.QueryRowContext(ctx, "SELECT updated_at FROM vod WHERE id = ?", vodID).Scan(&ts); err != nil {
			t.Fatalf("读 updated_at: %v", err)
		}
		return ts
	}

	rewindUpdatedAt := func() time.Time {
		t.Helper()
		if _, err := db.db.ExecContext(ctx,
			"UPDATE vod SET updated_at = DATE_SUB(updated_at, INTERVAL 10 SECOND) WHERE id = ?",
			vodID); err != nil {
			t.Fatalf("回拨 updated_at 失败: %v", err)
		}
		return updatedAt()
	}

	push(1, 2)
	first := rewindUpdatedAt()

	push(1, 2, 3) // 新增一集
	second := updatedAt()
	if !second.After(first) {
		t.Fatalf("集数增加后 updated_at 未抬：%v -> %v", first, second)
	}
	secondRewound := rewindUpdatedAt()

	push(1) // 下架两集
	third := updatedAt()
	if !third.After(secondRewound) {
		t.Fatalf("集数减少后 updated_at 未抬：%v -> %v", secondRewound, third)
	}
	thirdRewound := rewindUpdatedAt()

	push(1) // 内容完全一致
	fourth := updatedAt()
	if fourth.After(thirdRewound) {
		t.Fatalf("内容没变时不该抬 updated_at（会刷乱 newest）：%v -> %v", thirdRewound, fourth)
	}
}
