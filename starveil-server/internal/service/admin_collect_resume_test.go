package service

import (
	"context"
	"errors"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeCollectResumeRepo struct {
	AdminCollectRepo
	row      mysql.CollectJobRow
	claimErr error
	reverted []struct {
		id     int64
		status string
		reason string
	}
	cleared []int
}

func (f *fakeCollectResumeRepo) ClaimResumeJob(_ context.Context, _ int64) (mysql.CollectJobRow, error) {
	if f.claimErr != nil {
		return mysql.CollectJobRow{}, f.claimErr
	}
	return f.row, nil
}

func (f *fakeCollectResumeRepo) RevertQueuedJob(_ context.Context, id int64, status, errText string) error {
	f.reverted = append(f.reverted, struct {
		id     int64
		status string
		reason string
	}{id, status, errText})
	return nil
}

func (f *fakeCollectResumeRepo) ClearCheckpoint(_ context.Context, sourceID int) error {
	f.cleared = append(f.cleared, sourceID)
	return nil
}

func TestClaimResumeJobGuardsAndSuccess(t *testing.T) {
	ctx := context.Background()

	svc1 := NewAdminCollectService(&fakeCollectResumeRepo{claimErr: mysql.ErrResumeNotAllowed})
	if _, err := svc1.ClaimResumeJob(ctx, 10); err == nil {
		t.Fatal("非 failed/canceled 状态应拒绝")
	} else {
		var bad InvalidInput
		if !errors.As(err, &bad) {
			t.Fatalf("应返回 InvalidInput，实际 %T %v", err, err)
		}
	}

	// 已经超出原本页数上限时应自动收尾为 done 并清理断点
	repo2 := &fakeCollectResumeRepo{
		row: mysql.CollectJobRow{
			ID: 11, SourceID: 2, SourceURL: "https://example.com/api.php",
			PageFrom: 1, PageLimit: 50, NextPage: 51,
		},
	}
	svc2 := NewAdminCollectService(repo2)
	if _, err := svc2.ClaimResumeJob(ctx, 11); err == nil {
		t.Fatal("已跑完目标页数应拒绝续采")
	}
	if len(repo2.reverted) != 1 || repo2.reverted[0].status != "done" || len(repo2.cleared) != 1 || repo2.cleared[0] != 2 {
		t.Fatalf("超界回滚/清断点不正确: reverted=%+v cleared=%v", repo2.reverted, repo2.cleared)
	}

	repo3 := &fakeCollectResumeRepo{
		row: mysql.CollectJobRow{
			ID: 12, SourceID: 2, SourceURL: "https://example.com/api.php",
			PageFrom: 1, PageLimit: 0, NextPage: 7259,
		},
	}
	svc3 := NewAdminCollectService(repo3)
	got, err := svc3.ClaimResumeJob(ctx, 12)
	if err != nil || got.NextPage != 7259 {
		t.Fatalf("全量断点续采应成功，got=(%+v, %v)", got, err)
	}
}
