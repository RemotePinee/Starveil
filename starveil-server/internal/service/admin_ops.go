package service

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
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
	repo       AdminOpsRepo
	apkInspect *apkInspectRunner
}

// NewAdminOpsService 构造服务。
func NewAdminOpsService(repo AdminOpsRepo) *AdminOpsService {
	return &AdminOpsService{
		repo:       repo,
		apkInspect: newAPKInspectRunner(),
	}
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

// validMessageKind 判断消息类型是否合法（1 推送 / 2 公告）。
func validMessageKind(k int) bool {
	return k == 1 || k == 2
}

// validMessageTemplate 判断弹窗模板：text 纯文字 / notice 公告 / update 更新 / card 整卡。
func validMessageTemplate(t string) bool {
	switch t {
	case "text", "notice", "update", "card":
		return true
	default:
		return false
	}
}

// validMessageIcon 判断卡片图标 key；空串表示不带图标。
func validMessageIcon(icon string) bool {
	switch icon {
	case "", "fire", "gift", "crown", "timer", "tool", "lantern", "star", "film", "notice", "gem":
		return true
	default:
		return false
	}
}

// validActionType 判断点击行为。
func validActionType(a string) bool {
	switch a {
	case "none", "vod", "type", "url":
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
	if err := normalizeMessage(&m); err != nil {
		return 0, err
	}
	id, err := s.repo.SaveMessage(ctx, m)
	if err != nil {
		return 0, fmt.Errorf("service: 保存消息失败: %w", err)
	}
	return id, nil
}

// normalizeMessage 补齐缺省值、校验枚举与跳转值，并检查 text 模板的正文。
func normalizeMessage(m *mysql.MessageRow) error {
	if err := applyMessageDefaults(m); err != nil {
		return err
	}
	// text 模板没有卡片垫底，正文就是唯一内容，空正文等于发出一条空白弹窗
	if m.Template == "text" && strings.TrimSpace(m.Content) == "" {
		return fmt.Errorf("service: text 模板必须填写正文")
	}
	return nil
}

// applyMessageDefaults 把空字段填成缺省值，再按类型校验枚举与跳转值。
func applyMessageDefaults(m *mysql.MessageRow) error {
	if err := validateTitle(m.Title); err != nil {
		return err
	}
	if m.Kind == 0 {
		// 缺省按公告：公告不要求用户做动作，误发的代价最小
		m.Kind = 2
	}
	if !validMessageKind(m.Kind) {
		return fmt.Errorf("service: 非法消息类型 %d", m.Kind)
	}
	if m.Template == "" {
		m.Template = "text"
	}
	if !validMessageTemplate(m.Template) {
		return fmt.Errorf("service: 非法弹窗模板 %q", m.Template)
	}
	if !validMessageIcon(m.Icon) {
		return fmt.Errorf("service: 非法图标 %q", m.Icon)
	}
	if m.ActionType == "" {
		m.ActionType = "none"
	}
	if !validActionType(m.ActionType) {
		return fmt.Errorf("service: 非法跳转类型 %q", m.ActionType)
	}
	return normalizeMessageAction(m)
}

// normalizeMessageAction 收口 action_value：none 清空，vod/type 必须是正数 id，url 必须是 http(s)。
func normalizeMessageAction(m *mysql.MessageRow) error {
	m.ActionValue = strings.TrimSpace(m.ActionValue)
	switch m.ActionType {
	case "none":
		m.ActionValue = ""
	case "vod", "type":
		id, err := strconv.Atoi(m.ActionValue)
		if err != nil || id <= 0 {
			return fmt.Errorf("service: %s 跳转值必须是正数 id", m.ActionType)
		}
	case "url":
		if !isHTTPURL(m.ActionValue) {
			return fmt.Errorf("service: url 跳转值必须以 http:// 或 https:// 开头")
		}
	}
	return nil
}

// DeleteMessage 删除消息。
func (s *AdminOpsService) DeleteMessage(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的消息 id")
	}
	return s.repo.DeleteMessage(ctx, id)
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

// SaveVersion 校验并保存版本（兼容 Android 与 iOS 多分发模式）。
func (s *AdminOpsService) SaveVersion(ctx context.Context, v mysql.VersionRow) (int, error) {
	if v.Code <= 0 {
		return 0, fmt.Errorf("service: 版本号 code 必须是正整数")
	}
	v.Name = strings.TrimSpace(v.Name)
	if v.Name == "" {
		return 0, fmt.Errorf("service: 版本名不能为空")
	}
	v.URL = strings.TrimSpace(v.URL)
	v.SHA256 = strings.ToLower(strings.TrimSpace(v.SHA256))
	v.Platform = normalizeVersionPlatform(v.Platform)

	var err error
	v.InstallMode, err = validateVersionInstallFields(v.Platform, v.InstallMode, v.URL, v.SHA256)
	if err != nil {
		return 0, err
	}
	id, err := s.repo.SaveVersion(ctx, v)
	if err != nil {
		return 0, fmt.Errorf("service: 保存版本失败: %w", err)
	}
	return id, nil
}

func normalizeVersionPlatform(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "ios") {
		return "ios"
	}
	return "android"
}

func validateVersionInstallFields(platform, rawMode, rawURL, sha256 string) (string, error) {
	if platform != "ios" {
		if !isHTTPSURL(rawURL) {
			return "", fmt.Errorf("service: 下载地址必须是 https 链接")
		}
		if !isSHA256Hex(sha256) {
			return "", fmt.Errorf("service: sha256 必须是 64 位十六进制串")
		}
		return "", nil
	}
	mode := normalizeIOSInstallMode(rawMode)
	if mode == "" {
		return "", fmt.Errorf("service: iOS 分发模式仅支持 ipa_source / cert_site / ota")
	}
	if mode == "ota" {
		if !isHTTPSURL(rawURL) && !isITMSServicesURL(rawURL) {
			return "", fmt.Errorf("service: OTA 模式下载地址必须是 https 签名 IPA 链接或 itms-services:// 链接")
		}
	} else if !isHTTPSURL(rawURL) {
		return "", fmt.Errorf("service: 下载地址必须是 https 链接")
	}
	if sha256 != "" && !isSHA256Hex(sha256) {
		return "", fmt.Errorf("service: sha256 必须是 64 位十六进制串（或留空）")
	}
	return mode, nil
}

func normalizeIOSInstallMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "ipa_source":
		return "ipa_source"
	case "cert_site":
		return "cert_site"
	case "ota":
		return "ota"
	default:
		return ""
	}
}

func isITMSServicesURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "itms-services") {
		return false
	}
	q := u.Query()
	return q.Get("action") == "download-manifest" && isHTTPSURL(q.Get("url"))
}

// DeleteVersion 删除版本。
func (s *AdminOpsService) DeleteVersion(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法的版本 id")
	}
	return s.repo.DeleteVersion(ctx, id)
}

// StartVersionInspect 启动在线安装包下载校验任务（流式算 SHA-256 并提取 versionCode/versionName）。
func (s *AdminOpsService) StartVersionInspect(rawURL string) (APKInspectStatus, error) {
	if s.apkInspect == nil {
		s.apkInspect = newAPKInspectRunner()
	}
	return s.apkInspect.start(rawURL)
}

// VersionInspectStatus 查询在线校验任务状态与结果。
func (s *AdminOpsService) VersionInspectStatus(id string) (APKInspectStatus, bool) {
	if s.apkInspect == nil {
		return APKInspectStatus{}, false
	}
	return s.apkInspect.get(id)
}

// isHTTPSURL 判断是否为带主机的 https 链接。
func isHTTPSURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && u.Scheme == "https" && u.Host != ""
}

// isHTTPURL 判断是否为带主机的 http(s) 链接。
// 消息跳转允许 http：运营落地页常有未上证书的，与安装包下载强制 https 不同。
func isHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// isSHA256Hex 判断是否为 64 位十六进制串（sha256 的十六进制表示定长 64）。
func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// 编译期断言。
var _ AdminOpsRepo = (*mysql.AdminOpsRepo)(nil)
