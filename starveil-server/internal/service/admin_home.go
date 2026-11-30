package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// AdminHomeRepo 是后台首页编排的仓库契约。
type AdminHomeRepo interface {
	ListBanners(ctx context.Context) ([]mysql.BannerRow, error)
	UpsertBanner(ctx context.Context, b mysql.BannerRow) (int, error)
	DeleteBanner(ctx context.Context, id int) error

	ListBlocks(ctx context.Context) ([]mysql.BlockRow, error)
	UpsertBlock(ctx context.Context, b mysql.BlockRow) (int, error)
	DeleteBlock(ctx context.Context, id int) error

	ListLinks(ctx context.Context) ([]mysql.LinkRow, error)
	UpsertLink(ctx context.Context, l mysql.LinkRow) (int, error)
	DeleteLink(ctx context.Context, id int) error

	SaveSettings(ctx context.Context, pairs map[string]string) error
	ListSettings(ctx context.Context) ([]mysql.SettingPair, error)
}

// validTargetType 是快捷入口允许的目标类型，与客户端跳转分支一一对应。
func validTargetType(t string) bool {
	switch t {
	case "url", "vod", "topic", "live", "second":
		return true
	default:
		return false
	}
}

// AdminHomeService 承载后台编排的校验与编排。
//
// 校验集中在服务层而不是 handler：同一套规则将来也会被批量导入、
// 定时任务复用，放在 HTTP 层就复制三份。
type AdminHomeService struct {
	repo AdminHomeRepo
}

// NewAdminHomeService 构造服务。
func NewAdminHomeService(repo AdminHomeRepo) *AdminHomeService {
	return &AdminHomeService{repo: repo}
}

// Banners 返回全部轮播。
func (s *AdminHomeService) Banners(ctx context.Context) ([]mysql.BannerRow, error) {
	out, err := s.repo.ListBanners(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 轮播列表失败: %w", err)
	}
	return out, nil
}

// SaveBanner 校验并保存轮播。
func (s *AdminHomeService) SaveBanner(ctx context.Context, b mysql.BannerRow) (int, error) {
	if err := validateTitle(b.Title); err != nil {
		return 0, err
	}
	if err := validateStatus(b.Status); err != nil {
		return 0, err
	}
	if b.VodID < 0 || b.CategoryID < 0 {
		return 0, fmt.Errorf("service: vod_id / category_id 不能为负")
	}
	// banner.subtitle 是 VARCHAR(200)：提前给可读错误，别等 MySQL 回 1406。
	if len([]rune(b.Subtitle)) > 200 {
		return 0, fmt.Errorf("service: 副标题最多 200 个字")
	}
	if len(b.Pic) > 255 || len(b.URL) > 255 {
		return 0, fmt.Errorf("service: 图片或跳转地址过长")
	}
	id, err := s.repo.UpsertBanner(ctx, b)
	if err != nil {
		return 0, fmt.Errorf("service: 保存轮播失败: %w", err)
	}
	return id, nil
}

// DeleteBanner 删除轮播。
func (s *AdminHomeService) DeleteBanner(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的轮播 id")
	}
	return s.repo.DeleteBanner(ctx, id)
}

// Blocks 返回全部专区。
func (s *AdminHomeService) Blocks(ctx context.Context) ([]mysql.BlockRow, error) {
	out, err := s.repo.ListBlocks(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 专区列表失败: %w", err)
	}
	return out, nil
}

// SaveBlock 校验并保存专区；VodIDs 非 nil 时同步顺序。
func (s *AdminHomeService) SaveBlock(ctx context.Context, b mysql.BlockRow) (int, error) {
	if err := validateTitle(b.Title); err != nil {
		return 0, err
	}
	if err := validateStatus(b.Status); err != nil {
		return 0, err
	}
	if !b.Slot.Valid() {
		return 0, fmt.Errorf("service: 非法卡片位 %q", b.Slot)
	}
	if b.CategoryID < 0 {
		return 0, fmt.Errorf("service: category_id 不能为负")
	}
	if b.Layout == "" {
		b.Layout = "row"
	}
	b.VodIDs = dedupePositive(b.VodIDs)
	id, err := s.repo.UpsertBlock(ctx, b)
	if err != nil {
		return 0, fmt.Errorf("service: 保存专区失败: %w", err)
	}
	return id, nil
}

// DeleteBlock 删除专区。
func (s *AdminHomeService) DeleteBlock(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的专区 id")
	}
	return s.repo.DeleteBlock(ctx, id)
}

// Links 返回全部入口。
func (s *AdminHomeService) Links(ctx context.Context) ([]mysql.LinkRow, error) {
	out, err := s.repo.ListLinks(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 入口列表失败: %w", err)
	}
	return out, nil
}

// SaveLink 校验并保存入口。
func (s *AdminHomeService) SaveLink(ctx context.Context, l mysql.LinkRow) (int, error) {
	if err := normalizeLink(&l); err != nil {
		return 0, err
	}
	id, err := s.repo.UpsertLink(ctx, l)
	if err != nil {
		return 0, fmt.Errorf("service: 保存入口失败: %w", err)
	}
	return id, nil
}

// normalizeLink 补齐目标类型缺省值，并校验标题、状态与目标字段。
func normalizeLink(l *mysql.LinkRow) error {
	if err := validateTitle(l.Title); err != nil {
		return err
	}
	if err := validateStatus(l.Status); err != nil {
		return err
	}
	if l.CategoryID < 0 {
		return fmt.Errorf("service: category_id 不能为负")
	}
	if l.TargetType == "" {
		l.TargetType = "url"
	}
	if !validTargetType(l.TargetType) {
		return fmt.Errorf("service: 非法目标类型 %q", l.TargetType)
	}
	if l.TargetType == "url" && strings.TrimSpace(l.URL) == "" {
		return fmt.Errorf("service: 目标类型为 url 时必须填地址")
	}
	if linkNeedsID(l.TargetType) && l.TargetID <= 0 {
		return fmt.Errorf("service: 目标类型 %q 必须填目标 id", l.TargetType)
	}
	return nil
}

// linkNeedsID 判断该目标类型是否必须携带目标 id：url 走地址，second 允许不指定。
func linkNeedsID(targetType string) bool {
	return targetType != "url" && targetType != "second"
}

// DeleteLink 删除入口。
func (s *AdminHomeService) DeleteLink(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的入口 id")
	}
	return s.repo.DeleteLink(ctx, id)
}

// Settings 返回全部配置键值，供后台渲染表单。
//
// 密钥类配置只回键不回值：后台表单用“留空表示不修改”，
// 否则管理页源码、浏览器内存与任何后台 XSS 都能直接拿到 session_secret、
// CDN 签名密钥与广告回调密钥。保存逻辑本来就会跳过未编辑的 secret。
func (s *AdminHomeService) Settings(ctx context.Context) ([]mysql.SettingPair, error) {
	out, err := s.repo.ListSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 配置列表失败: %w", err)
	}
	return redactSettings(out), nil
}

// redactSettings 是纯函数，便于单测钉住“哪些键绝不能回显”。
func redactSettings(rows []mysql.SettingPair) []mysql.SettingPair {
	for i := range rows {
		if isSecretSetting(rows[i].Key) {
			rows[i].Value = ""
		}
	}
	return rows
}

// isSecretSetting 只认真正的密钥键；ad_sdk_appid 这类公开标识不在此列。
func isSecretSetting(key string) bool {
	switch key {
	case "cdn_sign_key", "device_recovery_salt", "session_secret", "ad_ssv_secret",
		// 补图用的 TMDB key：面板另有 backdrop/status 回掩码，这里不该再回原值。
		"backdrop_api_key",
		// 抠图服务的 access key 不以 _secret/_sign_key 结尾，必须显式列出。
		"trailer_matting_access_key":
		return true
	}
	return strings.HasSuffix(key, "_secret") || strings.HasSuffix(key, "_sign_key") || strings.HasSuffix(key, "_salt")
}

// SaveSettings 批量保存配置；只接受库里已存在的键，避免后台写入拼错的键。
//
// 键集合从库里现读而不是写死：新增配置项只需要 INSERT 一行，不用发版。
func (s *AdminHomeService) SaveSettings(ctx context.Context, pairs map[string]string) error {
	if len(pairs) == 0 {
		return fmt.Errorf("service: 没有要保存的配置")
	}
	known, err := s.repo.ListSettings(ctx)
	if err != nil {
		return fmt.Errorf("service: 读取配置键失败: %w", err)
	}
	allowed := make(map[string]struct{}, len(known))
	for _, p := range known {
		allowed[p.Key] = struct{}{}
	}
	for k := range pairs {
		if _, ok := allowed[k]; !ok {
			return fmt.Errorf("service: 未知配置项 %q", k)
		}
	}
	if err := s.repo.SaveSettings(ctx, pairs); err != nil {
		return fmt.Errorf("service: 保存配置失败: %w", err)
	}
	return nil
}

func validateTitle(title string) error {
	t := strings.TrimSpace(title)
	if t == "" {
		return fmt.Errorf("service: 标题不能为空")
	}
	if len([]rune(t)) > 100 {
		return fmt.Errorf("service: 标题过长")
	}
	return nil
}

// validateStatus 校验状态枚举；文案直接给运营看，按 InvalidInput 标记。
func validateStatus(status string) error {
	if !mysql.ValidStatus(status) {
		return invalidInput("service: 非法状态 %q", status)
	}
	return nil
}

func dedupePositive(ids []int) []int {
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// 编译期断言：仓库实现满足服务所需契约。
var _ AdminHomeRepo = (*mysql.AdminHomeRepo)(nil)
