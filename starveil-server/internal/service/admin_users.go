package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 后台管理员账号：谁可以登录后台，以及"不能把自己或最后一个人锁在门外"。

// AdminUsersRepo 是管理员账号与后台会话的读写契约。
type AdminUsersRepo interface {
	ListAdminUsers(ctx context.Context) ([]mysql.AdminAccountRow, error)
	CreateAdminUser(ctx context.Context, username, passwordHash string) (int, error)
	SetAdminPassword(ctx context.Context, id int, passwordHash string) error
	SetAdminStatus(ctx context.Context, id int, status string) error
	CountAdminUsers(ctx context.Context) (int, error)
	DeleteAdminUser(ctx context.Context, id int) error
	SessionAdminID(ctx context.Context, tokenHash string) (int, error)
}

// AdminUserError 是管理员账号操作的失败原因。
//
// Msg 直接回给运营；Internal 表示口令哈希这类服务端故障，handler 要按 500
// 处理——把它伪装成"账号已存在"只会让运营一直重试。
type AdminUserError struct {
	Msg      string
	Internal bool
}

// Error 实现 error。
func (e *AdminUserError) Error() string { return e.Msg }

// AdminUsersService 承载管理员账号的校验、口令哈希与停用约束。
type AdminUsersService struct {
	repo            AdminUsersRepo
	onSessionRevoke func(adminID int)
}

// NewAdminUsersService 构造服务。
func NewAdminUsersService(repo AdminUsersRepo) *AdminUsersService {
	return &AdminUsersService{repo: repo}
}

// SetOnSessionRevoke 注册会话吊销回调（改密/停用/删除后立即驱逐内存缓存）。
func (s *AdminUsersService) SetOnSessionRevoke(fn func(adminID int)) {
	s.onSessionRevoke = fn
}

// Admins 返回管理员列表。
func (s *AdminUsersService) Admins(ctx context.Context) ([]mysql.AdminAccountRow, error) {
	out, err := s.repo.ListAdminUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 管理员列表失败: %w", err)
	}
	return out, nil
}

// Create 新建管理员：校验账号与口令、生成哈希、落库。
func (s *AdminUsersService) Create(ctx context.Context, username, password string) (int, error) {
	name := strings.TrimSpace(username)
	if len(name) < 3 || len(name) > 32 {
		return 0, &AdminUserError{Msg: "账号长度需在 3-32 位"}
	}
	if len(password) < 8 {
		return 0, &AdminUserError{Msg: "口令至少 8 位"}
	}
	hash, err := account.HashPassword(password)
	if err != nil {
		return 0, &AdminUserError{Msg: "生成口令哈希失败", Internal: true}
	}
	id, err := s.repo.CreateAdminUser(ctx, name, hash)
	if err != nil {
		// 唯一键冲突与写库失败对运营是同一件事：这个账号没建成
		return 0, &AdminUserError{Msg: "账号已存在或写入失败"}
	}
	return id, nil
}

// ResetPassword 重置口令；会话吊销由仓库在同一条语句里完成。
func (s *AdminUsersService) ResetPassword(ctx context.Context, id int, password string) error {
	if id <= 0 || len(password) < 8 {
		return &AdminUserError{Msg: "口令至少 8 位"}
	}
	hash, err := account.HashPassword(password)
	if err != nil {
		return &AdminUserError{Msg: "生成口令哈希失败", Internal: true}
	}
	if err := s.repo.SetAdminPassword(ctx, id, hash); err != nil {
		return &AdminUserError{Msg: "账号不存在或重置失败"}
	}
	if s.onSessionRevoke != nil {
		s.onSessionRevoke(id)
	}
	return nil
}

// SetStatus 启用/停用；停用会立即吊销该账号的会话。
//
// tokenHash 是当前请求的会话令牌哈希，用来拒绝"把自己停用"。
func (s *AdminUsersService) SetStatus(ctx context.Context, tokenHash string, id int, status string) error {
	if status != "active" && status != "disabled" {
		return fmt.Errorf("状态只能是 active 或 disabled")
	}
	if status != "active" {
		if reason := s.disableReason(ctx, tokenHash, id); reason != "" {
			return errors.New(reason)
		}
	}
	if err := s.repo.SetAdminStatus(ctx, id, status); err != nil {
		return fmt.Errorf("更新状态失败")
	}
	if status != "active" && s.onSessionRevoke != nil {
		s.onSessionRevoke(id)
	}
	return nil
}

// Delete 删除管理员。
func (s *AdminUsersService) Delete(ctx context.Context, tokenHash string, id int) error {
	if id <= 0 {
		return fmt.Errorf("非法账号 id")
	}
	if reason := s.disableReason(ctx, tokenHash, id); reason != "" {
		return errors.New(reason)
	}
	if err := s.repo.DeleteAdminUser(ctx, id); err != nil {
		return fmt.Errorf("账号不存在或删除失败")
	}
	if s.onSessionRevoke != nil {
		s.onSessionRevoke(id)
	}
	return nil
}

// disableReason 返回拒绝原因；空字符串表示可以停用或删除。
//
// 两条约束：不能动当前登录的账号（否则自己把自己踢下线），
// 也不能把最后一个启用中的管理员停掉（否则没人能再进后台）。
func (s *AdminUsersService) disableReason(ctx context.Context, tokenHash string, targetID int) string {
	self, err := s.repo.SessionAdminID(ctx, tokenHash)
	if err == nil && self == targetID {
		return "不能删除或停用当前登录的账号"
	}
	n, err := s.repo.CountAdminUsers(ctx)
	if err != nil {
		return "统计管理员失败"
	}
	if n <= 1 {
		return "至少保留一个启用状态的管理员"
	}
	return ""
}

// 编译期断言。
var _ AdminUsersRepo = (*mysql.AdminAuthStore)(nil)
