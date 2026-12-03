package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeOverviewRepo struct {
	AdminManageRepo
	overviewCalls atomic.Int32
	trendCalls    atomic.Int32
	overviewErr   error
	trendErr      error
	entered       chan struct{}
	gate          chan struct{}
}

func (f *fakeOverviewRepo) AdminOverview(_ context.Context) (mysql.AdminOverviewRow, error) {
	n := f.overviewCalls.Add(1)
	if f.entered != nil {
		select {
		case f.entered <- struct{}{}:
		default:
		}
	}
	if f.gate != nil {
		<-f.gate
	}
	if f.overviewErr != nil {
		return mysql.AdminOverviewRow{}, f.overviewErr
	}
	return mysql.AdminOverviewRow{VodTotal: int(n), EpisodeTotal: 100}, nil
}

func (f *fakeOverviewRepo) AdminTrend(_ context.Context, days int) ([]mysql.TrendPoint, error) {
	n := f.trendCalls.Add(1)
	return []mysql.TrendPoint{{Day: "11-26", Vods: days, Episodes: int(n)}}, f.trendErr
}

func TestOverviewAndTrendTTLCacheAndCoalescing(t *testing.T) {
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	repo := &fakeOverviewRepo{entered: make(chan struct{}, 1), gate: make(chan struct{})}
	svc := NewAdminManageService(repo)
	svc.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	// 并发请求应合并成一次查库
	var wg sync.WaitGroup
	results := make([]int, 4)
	for i := range 4 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			row, err := svc.Overview(context.Background())
			if err != nil {
				t.Errorf("并发 Overview 不应报错: %v", err)
				return
			}
			results[idx] = row.VodTotal
		}(i)
	}
	// 等 leader 进入 gate（用信号而非轮询 sleep）
	select {
	case <-repo.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("等待 Overview leader 进入查库超时")
	}
	close(repo.gate)
	wg.Wait()
	repo.gate = nil

	if repo.overviewCalls.Load() != 1 {
		t.Fatalf("并发 Overview 应合并成 1 次查询，实际 %d", repo.overviewCalls.Load())
	}
	for i, v := range results {
		if v != 1 {
			t.Fatalf("并发返回 %d 不一致: %d", i, v)
		}
	}

	// TTL 内再查应走缓存
	mu.Lock()
	now = now.Add(10 * time.Second)
	mu.Unlock()
	if _, err := svc.Overview(context.Background()); err != nil {
		t.Fatalf("缓存命中应成功: %v", err)
	}
	if repo.overviewCalls.Load() != 1 {
		t.Fatalf("TTL 内不应穿透查库，实际 %d", repo.overviewCalls.Load())
	}

	/*
	 * 过期后走 stale-while-revalidate：这次调用立刻拿到旧值，同时后台回源。
	 * 语义变更是刻意的——概览的 COUNT 在采集期间会到秒级，不能再让请求
	 * 站在过期点上去等它。这里断言"不阻塞"，再等后台刷新完成断言拿到新值。
	 */
	mu.Lock()
	now = now.Add(25 * time.Second)
	mu.Unlock()
	staleRow, err := svc.Overview(context.Background())
	if err != nil || staleRow.VodTotal != 1 {
		t.Fatalf("过期后应先返回旧值（不阻塞），got (%+v, %v)", staleRow, err)
	}
	var row mysql.AdminOverviewRow
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		row, err = svc.Overview(context.Background())
		if err != nil {
			t.Fatalf("后台刷新期间读取失败: %v", err)
		}
		if row.VodTotal == 2 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if row.VodTotal != 2 {
		t.Fatalf("后台刷新后应返回新值，got (%+v, %v)", row, err)
	}

	// Trend(0) 与 Trend(14) 归一化后共享缓存
	if _, err := svc.Trend(context.Background(), 0); err != nil {
		t.Fatalf("Trend(0) 失败: %v", err)
	}
	if _, err := svc.Trend(context.Background(), 14); err != nil {
		t.Fatalf("Trend(14) 失败: %v", err)
	}
	if repo.trendCalls.Load() != 1 {
		t.Fatalf("Trend(0) 与 Trend(14) 应共享缓存，实际查库 %d 次", repo.trendCalls.Load())
	}
}

func TestOverviewErrorsAreNotCached(t *testing.T) {
	repo := &fakeOverviewRepo{overviewErr: errors.New("boom")}
	svc := NewAdminManageService(repo)
	if _, err := svc.Overview(context.Background()); err == nil {
		t.Fatal("首次失败必须返回错误")
	}
	repo.overviewErr = nil
	row, err := svc.Overview(context.Background())
	if err != nil || row.VodTotal != 2 {
		t.Fatalf("错误不应被缓存，恢复后应查库成功，got (%+v, %v)", row, err)
	}
}
