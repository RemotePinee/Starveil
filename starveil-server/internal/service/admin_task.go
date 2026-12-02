package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// AdminTaskRepo 是后台积分任务管理的存储契约。
type AdminTaskRepo interface {
	AdminListTasks(ctx context.Context, day string) ([]mysql.TaskAdminRow, error)
	AdminSaveTask(ctx context.Context, t mysql.TaskAdminRow) (int, error)
	AdminSetTaskStatus(ctx context.Context, id, status int) (int, error)
	AdminDeleteTask(ctx context.Context, id int) error
}

// AdminTaskService 校验与调度积分任务配置。
type AdminTaskService struct {
	repo AdminTaskRepo
	now  func() time.Time
}

// NewAdminTaskService 构造积分任务服务。
func NewAdminTaskService(repo AdminTaskRepo) *AdminTaskService {
	return &AdminTaskService{repo: repo, now: time.Now}
}

const (
	maxTaskNameRunes = 40
	maxTaskDescRunes = 120
	maxTaskPoints    = 100000
	maxTaskTarget    = 86400
)

// ListTasks 返回全部积分任务配置及今日完成统计。
func (s *AdminTaskService) ListTasks(ctx context.Context) ([]mysql.TaskAdminRow, error) {
	return s.repo.AdminListTasks(ctx, s.now().Format("2006-01-02"))
}

// SaveTask 校验并保存积分任务。
func (s *AdminTaskService) SaveTask(ctx context.Context, t mysql.TaskAdminRow) (int, error) {
	cleaned, err := validateTaskAdminRow(t)
	if err != nil {
		return 0, err
	}
	return s.repo.AdminSaveTask(ctx, cleaned)
}

// SetStatus 切换任务启停状态（1 启用 / 0 停用）。
func (s *AdminTaskService) SetStatus(ctx context.Context, id, status int) (int, error) {
	if id <= 0 {
		return 0, fmt.Errorf("任务 ID 无效")
	}
	if status != 0 && status != 1 {
		return 0, fmt.Errorf("任务状态只能为 0（停用）或 1（启用）")
	}
	return s.repo.AdminSetTaskStatus(ctx, id, status)
}

// DeleteTask 删除一条积分任务。
func (s *AdminTaskService) DeleteTask(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("任务 ID 无效")
	}
	return s.repo.AdminDeleteTask(ctx, id)
}

func validateTaskAdminRow(t mysql.TaskAdminRow) (mysql.TaskAdminRow, error) {
	t.Name = strings.TrimSpace(t.Name)
	t.Action = strings.ToLower(strings.TrimSpace(t.Action))
	t.Desc = strings.TrimSpace(t.Desc)
	t.Icon = strings.TrimSpace(t.Icon)

	if t.Name == "" || len([]rune(t.Name)) > maxTaskNameRunes {
		return t, fmt.Errorf("任务名称必填，且不超过 %d 个字", maxTaskNameRunes)
	}
	if len([]rune(t.Desc)) > maxTaskDescRunes {
		return t, fmt.Errorf("任务说明不能超过 %d 个字", maxTaskDescRunes)
	}
	switch t.Action {
	case "sign", "watch", "share":
	default:
		return t, fmt.Errorf("触发动作只支持 sign（签到）、watch（观看时长）或 share（分享）")
	}
	if t.Type <= 0 {
		t.Type = 1
	}
	if t.Points < 0 || t.Points > maxTaskPoints {
		return t, fmt.Errorf("奖励积分须在 0..%d 之间", maxTaskPoints)
	}
	if t.Target < 1 || t.Target > maxTaskTarget {
		return t, fmt.Errorf("目标值须在 1..%d 之间", maxTaskTarget)
	}
	if t.Action != "watch" && t.Target > 100 {
		return t, fmt.Errorf("签到/分享任务的目标次数不能超过 100")
	}
	if t.Sort < 0 {
		t.Sort = 0
	}
	if t.Status != 0 {
		t.Status = 1
	}
	return t, nil
}
