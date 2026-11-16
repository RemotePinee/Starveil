package service

import (
	"context"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/platform/cron"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 定时任务后台：任务列表与保存/删除。
//
// 调度器（internal/schedule）自己持有仓库，与本服务无关：它跑在 worker 侧，
// 不经过 HTTP 入口。

// AdminCronRepo 是定时任务后台读写契约。
type AdminCronRepo interface {
	ListCron(ctx context.Context) ([]mysql.CronRow, error)
	SaveCron(ctx context.Context, c mysql.CronRow) (int, error)
	DeleteCron(ctx context.Context, id int) error
}

// AdminCronService 承载定时任务的校验。
type AdminCronService struct {
	repo AdminCronRepo
}

// NewAdminCronService 构造服务。
func NewAdminCronService(repo AdminCronRepo) *AdminCronService {
	return &AdminCronService{repo: repo}
}

// Tasks 返回全部定时任务。
func (s *AdminCronService) Tasks(ctx context.Context) ([]mysql.CronRow, error) {
	out, err := s.repo.ListCron(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 定时任务列表失败: %w", err)
	}
	return out, nil
}

// Save 校验并保存：表达式必须在保存时就解析一次，避免写进去一个永远不触发的任务。
//
// 校验与写库错误都原样上抛，handler 把文案直接用作文案返回。
func (s *AdminCronService) Save(ctx context.Context, c mysql.CronRow) (int, error) {
	if c.Name == "" || c.Action == "" {
		return 0, fmt.Errorf("名称与动作不能为空")
	}
	if _, err := cron.Parse(c.Expr); err != nil {
		return 0, err
	}
	return s.repo.SaveCron(ctx, c)
}

// Delete 删除定时任务。
func (s *AdminCronService) Delete(ctx context.Context, id int) error {
	return s.repo.DeleteCron(ctx, id)
}

// 编译期断言。
var _ AdminCronRepo = (*mysql.AdminOpsRepo)(nil)
