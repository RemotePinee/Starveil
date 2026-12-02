package service

import (
	"context"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeSignTaskRepo struct {
	AccountRepo
	signed       bool
	balance      float64
	signPoints   int
	sharePoints  int
	tasks        []mysql.TaskDef
	awardCalls   int
	lastAwardAmt float64
	syncedIDs    []int
}

func (f *fakeSignTaskRepo) SignedToday(_ context.Context, _ int64, _ time.Time) (bool, error) {
	return f.signed, nil
}

func (f *fakeSignTaskRepo) Profile(_ context.Context, _ int64, _ time.Time) (account.Account, error) {
	return account.Account{Points: f.balance}, nil
}

func (f *fakeSignTaskRepo) SettingInt(_ context.Context, key string, def int) (int, error) {
	switch key {
	case "sign_points":
		return f.signPoints, nil
	case "share_points":
		return f.sharePoints, nil
	default:
		return def, nil
	}
}

func (f *fakeSignTaskRepo) ListTasks(_ context.Context) ([]mysql.TaskDef, error) {
	return f.tasks, nil
}

func (f *fakeSignTaskRepo) AwardOnce(
	_ context.Context, _ int64, points float64, _, _ string,
) (float64, bool, error) {
	f.awardCalls++
	f.lastAwardAmt = points
	f.balance += points
	return f.balance, true, nil
}

func (f *fakeSignTaskRepo) SetTaskProgress(
	_ context.Context, _ int64, taskID int, _ string, _ int, _ string,
) error {
	f.syncedIDs = append(f.syncedIDs, taskID)
	return nil
}

func TestSignStateReturnsConfiguredSignPoints(t *testing.T) {
	repo := &fakeSignTaskRepo{signed: true, balance: 120, signPoints: 15}
	svc := NewAccountService(repo, nil, nil)

	signed, balance, signPts, err := svc.SignState(context.Background(), 1)
	if err != nil {
		t.Fatalf("SignState failed: %v", err)
	}
	if !signed || balance != 120 || signPts != 15 {
		t.Fatalf("got (%v, %v, %d), want (true, 120, 15)", signed, balance, signPts)
	}
}

func TestShareScoreSyncsMultipleTasksEvenWhenDirectPointsZero(t *testing.T) {
	repo := &fakeSignTaskRepo{
		sharePoints: 0,
		tasks: []mysql.TaskDef{
			{ID: 3, Action: "share", Points: 3, Target: 1},
			{ID: 7, Action: "share", Points: 5, Target: 1},
		},
	}
	svc := NewAccountService(repo, nil, nil)

	awarded, applied, _, err := svc.ShareScore(context.Background(), 1)
	if err != nil {
		t.Fatalf("ShareScore failed: %v", err)
	}
	if !applied || awarded != 0 || repo.awardCalls != 1 {
		t.Fatalf("unexpected share result: awarded=%v applied=%v calls=%d", awarded, applied, repo.awardCalls)
	}
	if len(repo.syncedIDs) != 2 || repo.syncedIDs[0] != 3 || repo.syncedIDs[1] != 7 {
		t.Fatalf("expected both share tasks synced, got %v", repo.syncedIDs)
	}
}
