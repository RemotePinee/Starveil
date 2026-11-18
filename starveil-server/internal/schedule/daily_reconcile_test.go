package schedule

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// 日对账断点的落库行为：读回、写回、done 之后不再跑。
//
// 这一组测的是调度器的分支，不是 SQL（SQL 形状在 repo/mysql 的测试里）：
// 没有数据库也必须能证明"重启之后不会从第一条重来"。

// fakeRunStore 是 reconcile_run 的内存版本。
type fakeRunStore struct {
	rows    map[string]runRow // day → (cursor, done)
	saved   []savedRun        // 按写入顺序记账
	loadErr error             // 模拟读断点时的库错误
	saveErr error             // 模拟写断点时的库错误
}

type runRow struct {
	cursor int64
	done   bool
}

type savedRun struct {
	day    string
	cursor int64
	done   bool
}

func (f *fakeRunStore) LoadReconcileRun(_ context.Context, day string) (int64, bool, error) {
	if f.loadErr != nil {
		return 0, false, f.loadErr
	}
	row := f.rows[day]
	return row.cursor, row.done, nil
}

func (f *fakeRunStore) SaveReconcileRun(_ context.Context, day string, cursor int64, done bool) error {
	f.saved = append(f.saved, savedRun{day: day, cursor: cursor, done: done})
	if f.saveErr != nil {
		return f.saveErr
	}
	if f.rows == nil {
		f.rows = map[string]runRow{}
	}
	f.rows[day] = runRow{cursor: cursor, done: done}
	return nil
}

// reconcileDayAt 固定"现在是 2026-11-16 09:00"，归属日于是恒为 2026-11-15。
func reconcileDayAt() func() time.Time {
	return func() time.Time { return time.Date(2026, 11, 16, 9, 0, 0, 0, time.Local) }
}

// TestDailyReconcileResumesFromPersistedCursor 重启后从库里的游标接着跑，并继续写回。
//
// N3 的回归点：断点原来只在进程内。跑到一半重启，下一次 tick 从当天第一条重来，
// 把最多 2000 单的平台查单接口重打一遍；撞上限流时的表现是"日对账失败"，
// 日志只有一句 Warn，看不出起因是重启。
func TestDailyReconcileResumesFromPersistedCursor(t *testing.T) {
	store := &fakeRunStore{rows: map[string]runRow{"2026-11-15": {cursor: 4200}}}
	r := &Runner{log: slog.New(slog.NewTextHandler(io.Discard, nil)), runStore: store}
	r.now = reconcileDayAt()
	var gotAfter []int64
	r.SetDailyReconcile(func(_ context.Context, _ time.Time, _ int, afterID int64) (DayResult, error) {
		gotAfter = append(gotAfter, afterID)
		return DayResult{Checked: 200, Cursor: 4400, Remaining: true}, nil
	})
	r.dailyReconcile(context.Background())
	if len(gotAfter) != 1 || gotAfter[0] != 4200 {
		t.Fatalf("应带着库里的游标续跑，实际 after_id 序列 %v", gotAfter)
	}
	if len(store.saved) != 1 {
		t.Fatalf("截断时必须写回游标，实际写入 %v", store.saved)
	}
	if got := store.saved[0]; got.day != "2026-11-15" || got.cursor != 4400 || got.done {
		t.Fatalf("写回的应是 (2026-11-15, 4400, 未完成)，实际 %+v", got)
	}
	if r.reconciledDay != "" {
		t.Fatalf("被截断时不能记成本进程已核完，实际 %q", r.reconciledDay)
	}
}

// TestDailyReconcileStartsFromZeroWithoutRow 没有断点记录时从 0 开始，核完写 done。
//
// 没有记录是"第一次跑这一天"的正常状态，不能当成错误——报错会让刚部署的调度器
// 每分钟刷一条告警，而它其实什么都没坏。
func TestDailyReconcileStartsFromZeroWithoutRow(t *testing.T) {
	store := &fakeRunStore{}
	r := &Runner{log: slog.New(slog.NewTextHandler(io.Discard, nil)), runStore: store}
	r.now = reconcileDayAt()
	var gotAfter []int64
	r.SetDailyReconcile(func(_ context.Context, _ time.Time, _ int, afterID int64) (DayResult, error) {
		gotAfter = append(gotAfter, afterID)
		return DayResult{Checked: 30, Cursor: 4230}, nil
	})
	r.dailyReconcile(context.Background())
	if len(gotAfter) != 1 || gotAfter[0] != 0 {
		t.Fatalf("没有断点记录时应从 0 开始，实际 after_id 序列 %v", gotAfter)
	}
	if len(store.saved) != 1 || !store.saved[0].done || store.saved[0].cursor != 4230 {
		t.Fatalf("核完应写回 (4230, done=true)，实际 %+v", store.saved)
	}
	if r.reconciledDay != "2026-11-15" {
		t.Fatalf("核完应记本进程已完成，实际 %q", r.reconciledDay)
	}
}

// TestDailyReconcileSkipsDayAlreadyDone done 落库的意义：重启后不再重跑这一天。
//
// done 只记在内存时，重复部署一次就会把前一天全量再核一遍。这里同时锁住
// "handler 一次都不该被调用"，这与"跑了一遍但结果相同"是两件事。
func TestDailyReconcileSkipsDayAlreadyDone(t *testing.T) {
	store := &fakeRunStore{rows: map[string]runRow{"2026-11-15": {cursor: 4230, done: true}}}
	r := &Runner{log: slog.New(slog.NewTextHandler(io.Discard, nil)), runStore: store}
	r.now = reconcileDayAt()
	called := 0
	r.SetDailyReconcile(func(context.Context, time.Time, int, int64) (DayResult, error) {
		called++
		return DayResult{}, nil
	})
	r.dailyReconcile(context.Background())
	if called != 0 {
		t.Fatalf("库里已标记完成的一天不该重跑，实际调用了 %d 次", called)
	}
	if r.reconciledDay != "2026-11-15" {
		t.Fatalf("应把完成状态读回内存，实际 %q", r.reconciledDay)
	}
	if len(store.saved) != 0 {
		t.Fatalf("跳过的这一轮不该再写库，实际 %+v", store.saved)
	}
}

// TestDailyReconcileSkipsWhenLoadFails 读断点失败时宁可跳过，也不从第一条重打平台接口。
//
// "读不到就当作 0"看起来更"可用"，实际上正好把 N3 要修的限流行为请回来：
// 数据库抖一下，这一分钟就把几千单的平台查单重新打一遍。
func TestDailyReconcileSkipsWhenLoadFails(t *testing.T) {
	store := &fakeRunStore{loadErr: errors.New("表 reconcile_run 不存在")}
	r := &Runner{log: slog.New(slog.NewTextHandler(io.Discard, nil)), runStore: store}
	r.now = reconcileDayAt()
	called := 0
	r.SetDailyReconcile(func(ctx context.Context, _ time.Time, _ int, afterID int64) (DayResult, error) {
		called++
		return DayResult{}, nil
	})
	r.dailyReconcile(context.Background())
	if called != 0 {
		t.Fatalf("读断点失败时不能从 0 重跑，实际调用了 %d 次", called)
	}
}

// TestDailyReconcileSurvivesSaveFailure 写回失败只告警：这一轮的结果照样有效。
//
// 顺序是"查完 → 写回"，写不进去时内存里的游标仍然正确，下一分钟接着往下核；
// 让它中断等于因为一次 UPDATE 失败放弃一整天已经核完的结果。
func TestDailyReconcileSurvivesSaveFailure(t *testing.T) {
	var logs strings.Builder
	store := &fakeRunStore{saveErr: errors.New("connection reset by peer")}
	r := &Runner{log: slog.New(slog.NewTextHandler(&logs, nil)), runStore: store}
	r.now = reconcileDayAt()
	r.SetDailyReconcile(func(context.Context, time.Time, int, int64) (DayResult, error) {
		return DayResult{Checked: 30, Cursor: 4230}, nil
	})
	r.dailyReconcile(context.Background())
	if r.reconciledDay != "2026-11-15" {
		t.Fatalf("写回失败不该让已完成的一天作废，实际 %q", r.reconciledDay)
	}
	if !strings.Contains(logs.String(), "断点写回失败") {
		t.Fatalf("写回失败必须留下可搜的日志，实际 %q", logs.String())
	}
}
