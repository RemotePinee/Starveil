package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// fakeAdSessionRepo 只实现 AdSession 需要的方法，其余方法走嵌入接口的 nil。
// 用结构体而不是 mock 框架：这里只断言"slot/门槛怎么落库"，不需要行为编排。
type fakeAdSessionRepo struct {
	ClientContentRepo
	slot        string
	requiredSec int
	position    int
	completeErr error
}

func (f *fakeAdSessionRepo) CreateAdSession(
	_ context.Context, _ int64, _, _ int, slot string, requiredSec int, _ time.Duration,
) (string, time.Time, error) {
	f.slot = slot
	f.requiredSec = requiredSec
	return "token", time.Now(), nil
}

func (f *fakeAdSessionRepo) RecordAdProgress(_ context.Context, _ string, _ int64, position int) error {
	f.position = position
	return nil
}

func (f *fakeAdSessionRepo) CompleteAdSession(context.Context, string, int64) error {
	return f.completeErr
}

// TestAdSessionDefaultsMissingSlot 钉住旧客户端的兼容路径：
// 只发 vod_id / episode_number 时，服务端必须落到 sdk_excitation，
// 而不是 400——否则激励视频解锁整条链路不可用。
func TestAdSessionDefaultsMissingSlot(t *testing.T) {
	repo := &fakeAdSessionRepo{}
	svc := NewClientContentService(repo, nil)

	if _, _, err := svc.AdSession(context.Background(), 7, 101, 3, "", 5); err != nil {
		t.Fatalf("空 slot 应该走默认位而不是报错: %v", err)
	}
	if repo.slot != defaultAdSlot {
		t.Fatalf("slot = %q，期望 %q", repo.slot, defaultAdSlot)
	}
	if repo.requiredSec != 5 {
		t.Fatalf("required_sec = %d，期望 5", repo.requiredSec)
	}
}

// TestAdProgressRecordsPosition 确保 progress 不再是空实现，位置会落到会话。
func TestAdProgressRecordsPosition(t *testing.T) {
	repo := &fakeAdSessionRepo{}
	svc := NewClientContentService(repo, nil)

	if err := svc.AdProgress(context.Background(), "token", 7, 12); err != nil {
		t.Fatalf("合法进度不应失败: %v", err)
	}
	if repo.position != 12 {
		t.Fatalf("position = %d，期望 12", repo.position)
	}
}

// TestAdCompleteMapsIncomplete 把“会话有效但没看完”翻译成独立业务错误，
// handler 才能回“广告未看完”而不是笼统的参数错误。
func TestAdCompleteMapsIncomplete(t *testing.T) {
	svc := NewClientContentService(&fakeAdSessionRepo{completeErr: mysql.ErrAdIncomplete}, nil)

	err := svc.AdComplete(context.Background(), "token", 7)
	if !errors.Is(err, ErrAdIncomplete) {
		t.Fatalf("期望 ErrAdIncomplete，实际 %v", err)
	}
}

// TestAdSessionExplicitSlotWins 显式传的位标识必须原样写入，供审计与多渠道排查。
func TestAdSessionExplicitSlotWins(t *testing.T) {
	repo := &fakeAdSessionRepo{}
	svc := NewClientContentService(repo, nil)

	if _, _, err := svc.AdSession(context.Background(), 7, 101, 3, "tradplus_reward", 5); err != nil {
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

	if _, _, err := svc.AdSession(context.Background(), 7, 101, 3, strings.Repeat("a", 65), 5); err == nil {
		t.Fatal("超长 slot 应该被拒绝")
	}
}

// 断言 fake 确实满足接口，避免接口扩方法时这里静默失效。
var _ ClientContentRepo = (*fakeAdSessionRepo)(nil)
