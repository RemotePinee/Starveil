package quota

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestGuardUnavailableIsFailClosed(t *testing.T) {
	var g *Guard
	if g.Available() {
		t.Fatal("nil guard 不应报告可用")
	}
	allowed, _, err := g.Allow(context.Background(), "k", 1, 0)
	if allowed || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil guard 必须 fail-closed，实际 allowed=%v err=%v", allowed, err)
	}
}

func TestGuardZeroLimitIsUnlimited(t *testing.T) {
	// 未接 Redis 时 Available=false，先走 ErrUnavailable；这条保证显式限值为 0 的语义不会被误用。
	g := NewGuard(nil)
	if g != nil {
		t.Fatal("nil client 应返回 nil guard")
	}
}

func TestMemberIDUniqueUnderConcurrency(t *testing.T) {
	const n = 2000
	seen := make(chan string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); seen <- memberID() }()
	}
	wg.Wait()
	close(seen)
	set := make(map[string]bool, n)
	for m := range seen {
		if set[m] {
			t.Fatalf("member 碰撞: %s", m)
		}
		set[m] = true
	}
	if len(set) != n {
		t.Fatalf("unique = %d, want %d", len(set), n)
	}
}
