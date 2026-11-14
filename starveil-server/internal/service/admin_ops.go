package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// AdminOpsRepo 是运营域后台读写契约。
type AdminOpsRepo interface {
	ListTopics(ctx context.Context) ([]mysql.TopicRow, error)
	SaveTopic(ctx context.Context, t mysql.TopicRow) (int, error)
	DeleteTopic(ctx context.Context, id int) error

	ListLiveGroups(ctx context.Context) ([]mysql.LiveGroupRow, error)
	SaveLiveGroup(ctx context.Context, g mysql.LiveGroupRow) (int, error)
	DeleteLiveGroup(ctx context.Context, id int) error

	ListLives(ctx context.Context) ([]mysql.LiveRow, error)
	SaveLive(ctx context.Context, l mysql.LiveRow) (int, error)
	DeleteLive(ctx context.Context, id int) error

	ListMessages(ctx context.Context) ([]mysql.MessageRow, error)
	SaveMessage(ctx context.Context, m mysql.MessageRow) (int, error)
	DeleteMessage(ctx context.Context, id int) error

	ListVersions(ctx context.Context) ([]mysql.VersionRow, error)
	SaveVersion(ctx context.Context, v mysql.VersionRow) (int, error)
	DeleteVersion(ctx context.Context, id int) error
}

// AdminOpsService 承载运营域后台的校验。
type AdminOpsService struct {
	repo AdminOpsRepo
}

// NewAdminOpsService 构造服务。
func NewAdminOpsService(repo AdminOpsRepo) *AdminOpsService {
	return &AdminOpsService{repo: repo}
}

// ---- 专题 ----

// Topics 返回全部专题。
func (s *AdminOpsService) Topics(ctx context.Context) ([]mysql.TopicRow, error) {
	out, err := s.repo.ListTopics(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 专题列表失败: %w", err)
	}
	return out, nil
}

// SaveTopic 校验并保存专题。
func (s *AdminOpsService) SaveTopic(ctx context.Context, t mysql.TopicRow) (int, error) {
	if err := validateTitle(t.Title); err != nil {
		return 0, err
	}
	if err := validateStatus(t.Status); err != nil {
		return 0, err
	}
	t.VodIDs = dedupePositive(t.VodIDs)
	id, err := s.repo.SaveTopic(ctx, t)
	if err != nil {
		return 0, fmt.Errorf("service: 保存专题失败: %w", err)
	}
	return id, nil
}

// DeleteTopic 删除专题。
func (s *AdminOpsService) DeleteTopic(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的专题 id")
	}
	return s.repo.DeleteTopic(ctx, id)
}

// ---- 直播 ----

// LiveGroups 返回全部分组。
func (s *AdminOpsService) LiveGroups(ctx context.Context) ([]mysql.LiveGroupRow, error) {
	out, err := s.repo.ListLiveGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 直播分组列表失败: %w", err)
	}
	return out, nil
}

// SaveLiveGroup 校验并保存分组。
func (s *AdminOpsService) SaveLiveGroup(ctx context.Context, g mysql.LiveGroupRow) (int, error) {
	if strings.TrimSpace(g.Name) == "" {
		return 0, fmt.Errorf("service: 分组名不能为空")
	}
	if err := validateStatus(g.Status); err != nil {
		return 0, err
	}
	id, err := s.repo.SaveLiveGroup(ctx, g)
	if err != nil {
		return 0, fmt.Errorf("service: 保存直播分组失败: %w", err)
	}
	return id, nil
}

// DeleteLiveGroup 删除分组（组内仍有直播会被拒绝）。
func (s *AdminOpsService) DeleteLiveGroup(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的分组 id")
	}
	return s.repo.DeleteLiveGroup(ctx, id)
}

// Lives 返回全部直播源。
func (s *AdminOpsService) Lives(ctx context.Context) ([]mysql.LiveRow, error) {
	out, err := s.repo.ListLives(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 直播列表失败: %w", err)
	}
	return out, nil
}

// SaveLive 校验并保存直播源。
func (s *AdminOpsService) SaveLive(ctx context.Context, l mysql.LiveRow) (int, error) {
	if strings.TrimSpace(l.Name) == "" {
		return 0, fmt.Errorf("service: 直播名称不能为空")
	}
	if strings.TrimSpace(l.URL) == "" {
		return 0, fmt.Errorf("service: 播放地址不能为空")
	}
	if err := validateStatus(l.Status); err != nil {
		return 0, err
	}
	id, err := s.repo.SaveLive(ctx, l)
	if err != nil {
		return 0, fmt.Errorf("service: 保存直播失败: %w", err)
	}
	return id, nil
}

// DeleteLive 删除直播源。
func (s *AdminOpsService) DeleteLive(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的直播 id")
	}
	return s.repo.DeleteLive(ctx, id)
}

// ---- 消息 ----

// validMessageKind 判断消息类型是否合法。
func validMessageKind(k string) bool {
	switch k {
	case "notice", "push", "system":
		return true
	default:
		return false
	}
}

// Messages 返回全部消息。
func (s *AdminOpsService) Messages(ctx context.Context) ([]mysql.MessageRow, error) {
	out, err := s.repo.ListMessages(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 消息列表失败: %w", err)
	}
	return out, nil
}

// SaveMessage 校验并保存消息。
func (s *AdminOpsService) SaveMessage(ctx context.Context, m mysql.MessageRow) (int, error) {
	if err := validateTitle(m.Title); err != nil {
		return 0, err
	}
	if m.Kind == "" {
		m.Kind = "notice"
	}
	if !validMessageKind(m.Kind) {
		return 0, fmt.Errorf("service: 非法消息类型 %q", m.Kind)
	}
	id, err := s.repo.SaveMessage(ctx, m)
	if err != nil {
		return 0, fmt.Errorf("service: 保存消息失败: %w", err)
	}
	return id, nil
}

// DeleteMessage 删除消息。
func (s *AdminOpsService) DeleteMessage(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的消息 id")
	}
	return s.repo.DeleteMessage(ctx, id)
}

// validPlatform 判断平台是否合法。
func validPlatform(p string) bool {
	switch p {
	case "android", "ios":
		return true
	default:
		return false
	}
}

// ---- 版本 ----

// Versions 返回全部版本。
func (s *AdminOpsService) Versions(ctx context.Context) ([]mysql.VersionRow, error) {
	out, err := s.repo.ListVersions(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 版本列表失败: %w", err)
	}
	return out, nil
}

// SaveVersion 校验并保存版本。
func (s *AdminOpsService) SaveVersion(ctx context.Context, v mysql.VersionRow) (int, error) {
	if !validPlatform(v.Platform) {
		return 0, fmt.Errorf("service: 非法平台 %q", v.Platform)
	}
	if strings.TrimSpace(v.Version) == "" || v.Build <= 0 {
		return 0, fmt.Errorf("service: 版本号与 build 必须填写")
	}
	if v.Gray < 0 || v.Gray > 100 {
		return 0, fmt.Errorf("service: 灰度比例需在 0-100")
	}
	if err := validateStatus(v.Status); err != nil {
		return 0, err
	}
	id, err := s.repo.SaveVersion(ctx, v)
	if err != nil {
		return 0, fmt.Errorf("service: 保存版本失败: %w", err)
	}
	return id, nil
}

// DeleteVersion 删除版本。
func (s *AdminOpsService) DeleteVersion(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的版本 id")
	}
	return s.repo.DeleteVersion(ctx, id)
}

// 编译期断言。
var _ AdminOpsRepo = (*mysql.AdminOpsRepo)(nil)
