package service

import (
	"context"
	"strings"
	"testing"
	"time"
)

// fakeAdSessionRepo 只实现 AdSession 需要的两个方法，其余方法走嵌入接口的 nil。
// 用结构体而不是 mock 框架：这里只断言"slot 怎么落库"，不需要行为编排。
type fakeAdSessionRepo struct {
	ClientContentRepo
	slot string
}

func (f *fakeAdSessionRepo) CreateAdSession(
	_ context.Context, _ int64, _, _ int, slot string, _ time.Duration,
) (string, time.Time, error) {
	f.slot = slot
	return "token", time.Now(), nil
}

// TestAdSessionDefaultsMissingSlot 钉住旧客户端的兼容路径：
// 只发 vod_id / episode_number 时，服务端必须落到 sdk_excitation，
// 而不是 400——否则激励视频解锁整条链路不可用。
func TestAdSessionDefaultsMissingSlot(t *testing.T) {
	repo := &fakeAdSessionRepo{}
	svc := NewClientContentService(repo, nil)

	if _, _, err := svc.AdSession(context.Background(), 7, 101, 3, ""); err != nil {
		t.Fatalf("空 slot 应该走默认位而不是报错: %v", err)
	}
	if repo.slot != defaultAdSlot {
		t.Fatalf("slot = %q，期望 %q", repo.slot, defaultAdSlot)
	}
}

// TestAdSessionExplicitSlotWins 显式传的位标识必须原样写入，供审计与多渠道排查。
func TestAdSessionExplicitSlotWins(t *testing.T) {
	repo := &fakeAdSessionRepo{}
	svc := NewClientContentService(repo, nil)

	if _, _, err := svc.AdSession(context.Background(), 7, 101, 3, "tradplus_reward"); err != nil {
		t.Fatalf("显式 slot 不应该失败: %v", err)
	}
	if repo.slot != "tradplus_reward" {
		t.Fatalf("slot = %q，期望 tradplus_reward", repo.slot)
	}
}

// TestAdSessionRejectsOversizedSlot 超过列宽上限的 slot 直接拒绝，
// 避免 MySQL 在严格模式下把"参数问题"变成 500。
func TestAdSessionRejectsOversizedSlot(t *testing.T) {
	svc := NewClientContentService(&fakeAdSessionRepo{}, nil)

	if _, _, err := svc.AdSession(context.Background(), 7, 101, 3, strings.Repeat("a", 65)); err == nil {
		t.Fatal("超长 slot 应该被拒绝")
	}
}

// 断言 fake 确实满足接口，避免接口扩方法时这里静默失效。
var _ ClientContentRepo = (*fakeAdSessionRepo)(nil)
