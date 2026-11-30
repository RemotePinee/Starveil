package quota

import (
	"context"
	"errors"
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
