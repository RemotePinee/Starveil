package service

import (
	"context"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeAdminTaskRepo struct {
	saved []mysql.TaskAdminRow
}

func (f *fakeAdminTaskRepo) AdminListTasks(_ context.Context, _ string) ([]mysql.TaskAdminRow, error) {
	return f.saved, nil
}

func (f *fakeAdminTaskRepo) AdminSaveTask(_ context.Context, t mysql.TaskAdminRow) (int, error) {
	if t.ID == 0 {
		t.ID = len(f.saved) + 1
	}
	f.saved = append(f.saved, t)
	return t.ID, nil
}

func (f *fakeAdminTaskRepo) AdminSetTaskStatus(_ context.Context, _, _ int) (int, error) {
	return 1, nil
}

func (f *fakeAdminTaskRepo) AdminDeleteTask(_ context.Context, _ int) error {
	return nil
}

func TestAdminTaskServiceSaveValidation(t *testing.T) {
	repo := &fakeAdminTaskRepo{}
	svc := NewAdminTaskService(repo)

	if _, err := svc.SaveTask(context.Background(), mysql.TaskAdminRow{
		Name: "", Action: "sign", Points: 5, Target: 1, Status: 1,
	}); err == nil {
		t.Fatal("empty name must fail")
	}

	if _, err := svc.SaveTask(context.Background(), mysql.TaskAdminRow{
		Name: "未知任务", Action: "unknown", Points: 5, Target: 1, Status: 1,
	}); err == nil {
		t.Fatal("unsupported action must fail")
	}

	if _, err := svc.SaveTask(context.Background(), mysql.TaskAdminRow{
		Name: "签到", Action: "sign", Points: 5, Target: 0, Status: 1,
	}); err == nil {
		t.Fatal("target < 1 must fail")
	}

	id, err := svc.SaveTask(context.Background(), mysql.TaskAdminRow{
		Name: " 观看30分钟 ", Action: " WATCH ", Points: 10, Target: 1800, Sort: -2, Status: 1,
	})
	if err != nil {
		t.Fatalf("valid watch task failed: %v", err)
	}
	if id != 1 || repo.saved[0].Action != "watch" || repo.saved[0].Name != "观看30分钟" || repo.saved[0].Sort != 0 {
		t.Fatalf("unexpected saved task: %+v", repo.saved[0])
	}
}

func TestAdminTaskServiceStatusAndDelete(t *testing.T) {
	svc := NewAdminTaskService(&fakeAdminTaskRepo{})
	if _, err := svc.SetStatus(context.Background(), 1, 2); err == nil {
		t.Fatal("status 2 must fail")
	}
	if _, err := svc.SetStatus(context.Background(), 0, 1); err == nil {
		t.Fatal("id 0 must fail")
	}
	if err := svc.DeleteTask(context.Background(), 0); err == nil {
		t.Fatal("delete id 0 must fail")
	}
}
