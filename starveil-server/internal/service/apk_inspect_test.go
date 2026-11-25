package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/apk"
)

func TestAPKInspectRunnerSuccessAndDedup(t *testing.T) {
	gate := make(chan struct{})
	var calls int
	var mu sync.Mutex

	runner := newAPKInspectRunner()
	runner.validate = func(string) error { return nil }
	runner.fetch = func(_ context.Context, rawURL string, onProgress func(int64, int64)) (apk.Result, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		onProgress(512*1024, 1024*1024)
		<-gate
		return apk.Result{
			Code:             12,
			Name:             "1.2.0",
			Package:          "com.starveil.app",
			SHA256:           strings.Repeat("a", 64),
			SizeBytes:        1024 * 1024,
			HasContentLength: true,
		}, nil
	}

	first, err := runner.start("  https://dl.example.com/app.apk  ")
	if err != nil {
		t.Fatalf("启动校验失败: %v", err)
	}
	second, err := runner.start("https://dl.example.com/app.apk")
	if err != nil {
		t.Fatalf("重复提交校验不应报错: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("同链接在运行中应复用任务: %s vs %s", first.ID, second.ID)
	}

	close(gate)

	var final APKInspectStatus
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap, ok := runner.get(first.ID)
		if ok && snap.Status != "running" {
			final = snap
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if final.Status != "done" || final.Code != 12 || final.Name != "1.2.0" || final.Package != "com.starveil.app" {
		t.Fatalf("终态不对: %+v", final)
	}
	mu.Lock()
	gotCalls := calls
	mu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("同链接只应拉取一次，实际 %d", gotCalls)
	}
}

func TestAPKInspectRunnerError(t *testing.T) {
	runner := newAPKInspectRunner()
	runner.validate = func(string) error { return nil }
	runner.fetch = func(context.Context, string, func(int64, int64)) (apk.Result, error) {
		return apk.Result{}, errors.New("链接返回的是网页")
	}

	snap, err := runner.start("https://dl.example.com/bad")
	if err != nil {
		t.Fatalf("start 不应失败: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, ok := runner.get(snap.ID)
		if ok && cur.Status == "error" {
			if !strings.Contains(cur.Error, "网页") {
				t.Fatalf("错误信息缺失: %+v", cur)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("等待错误终态超时")
}
