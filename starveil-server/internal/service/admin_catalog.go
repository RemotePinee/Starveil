package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 后台目录类：分类、会员组、弹幕、评论审核。

// AdminCatalogRepo 是目录类读写契约。
type AdminCatalogRepo interface {
	AdminListCategories(ctx context.Context) ([]mysql.CategoryRow, error)
	AdminSaveCategory(ctx context.Context, c mysql.CategoryRow) (int, error)
	AdminDeleteCategory(ctx context.Context, id int, force bool) error

	AdminListGroups(ctx context.Context) ([]mysql.GroupAdminRow, error)
	AdminSaveGroup(ctx context.Context, g mysql.GroupAdminRow) (int, error)
	AdminDeleteGroup(ctx context.Context, id int) error
	AdminSetGroupDefaults(ctx context.Context, registerID, guestID int) error

	AdminListPlayers(ctx context.Context, wd string, page, limit int) ([]mysql.PlayerAdminRow, int, error)
	AdminSavePlayer(ctx context.Context, p mysql.PlayerAdminRow) (int, error)
	AdminDeletePlayer(ctx context.Context, id int) error

	AdminListPlans(ctx context.Context) ([]mysql.PlanAdminRow, error)
	AdminSavePlan(ctx context.Context, p mysql.PlanAdminRow) (int, error)
	AdminDeletePlan(ctx context.Context, id int) error

	AdminListDanmaku(ctx context.Context, vodID, status, page, limit int) ([]mysql.DanmakuAdminRow, int, error)
	AdminSetDanmakuStatus(ctx context.Context, id int64, status int) (int, error)
	AdminSetDanmakuStatusBatch(ctx context.Context, ids []int64, status int) (int, error)
	AdminDeleteDanmaku(ctx context.Context, id int) error

	AdminListComments(ctx context.Context, status string, page, limit int) ([]mysql.CommentAdminRow, int, error)
	AdminSetCommentStatus(ctx context.Context, id int64, status string) (int, error)
	AdminSetCommentStatusBatch(ctx context.Context, ids []int64, status string) (int, error)
	AdminDeleteComment(ctx context.Context, id int64) error

	AdminListGbook(ctx context.Context, status string, page, limit int) ([]mysql.GbookAdminRow, int, error)
	AdminSetGbookStatus(ctx context.Context, id int64, status string) (int, error)
	AdminSetGbookStatusBatch(ctx context.Context, ids []int64, status string) (int, error)
	AdminDeleteGbook(ctx context.Context, id int64) error
}

// AdminCatalogService 承载目录类校验。
type AdminCatalogService struct {
	repo AdminCatalogRepo
}

// NewAdminCatalogService 构造服务。
func NewAdminCatalogService(repo AdminCatalogRepo) *AdminCatalogService {
	return &AdminCatalogService{repo: repo}
}

// Categories 返回分类列表。
func (s *AdminCatalogService) Categories(ctx context.Context) ([]mysql.CategoryRow, error) {
	out, err := s.repo.AdminListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 分类列表失败: %w", err)
	}
	return out, nil
}

// SaveCategory 保存分类。
//
// 四维筛选词在这里先校验：handler 把文案原样回给后台表单，运营能看到「地区最多 20 个」；
// 留到仓库层只会变成「保存失败，请重试」（规则见 admin_catalog_extend.go）。
func (s *AdminCatalogService) SaveCategory(ctx context.Context, c mysql.CategoryRow) (int, error) {
	if strings.TrimSpace(c.Name) == "" {
		return 0, fmt.Errorf("service: 分类名不能为空")
	}
	if err := validateCategoryExtend(c); err != nil {
		return 0, err
	}
	id, err := s.repo.AdminSaveCategory(ctx, c)
	if err != nil {
		return 0, fmt.Errorf("service: 保存分类失败: %w", err)
	}
	return id, nil
}

// DeleteCategory 删除分类；force 为真时连同分类下的影片与所有引用一起硬删。
func (s *AdminCatalogService) DeleteCategory(ctx context.Context, id int, force bool) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法分类 id")
	}
	if err := s.repo.AdminDeleteCategory(ctx, id, force); err != nil {
		return fmt.Errorf("service: 删除分类失败: %w", err)
	}
	return nil
}

// Groups 返回会员组。
func (s *AdminCatalogService) Groups(ctx context.Context) ([]mysql.GroupAdminRow, error) {
	out, err := s.repo.AdminListGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 会员组列表失败: %w", err)
	}
	return out, nil
}

// SaveGroup 保存会员组。
func (s *AdminCatalogService) SaveGroup(ctx context.Context, g mysql.GroupAdminRow) (int, error) {
	if strings.TrimSpace(g.Name) == "" {
		return 0, fmt.Errorf("会员组名不能为空")
	}
	if err := validateStatus(g.Status); err != nil {
		return 0, err
	}
	id, err := s.repo.AdminSaveGroup(ctx, g)
	if err != nil {
		/*
		 * 业务规则错误原样上抛，不包 `service:` 前缀。
		 *
		 * 后台的 errorText 把 `service:` / `mysql:` 开头的串当成技术噪声，
		 * 换成「保存失败，请重试」——运营看不到原因，只会反复点保存。
		 */
		if errors.Is(err, mysql.ErrNeedDefaultGroup) || errors.Is(err, mysql.ErrGroupIsDefault) ||
			errors.Is(err, mysql.ErrNeedGuestGroup) || errors.Is(err, mysql.ErrGroupIsGuestDefault) {
			return 0, err
		}
		return 0, fmt.Errorf("service: 保存会员组失败: %w", err)
	}
	return id, nil
}

// SetGroupDefaults 设置「注册归入」与「设备登录归入」两个全局组。
func (s *AdminCatalogService) SetGroupDefaults(ctx context.Context, registerID, guestID int) error {
	if err := s.repo.AdminSetGroupDefaults(ctx, registerID, guestID); err != nil {
		return err
	}
	return nil
}

// DeleteGroup 删除会员组。
func (s *AdminCatalogService) DeleteGroup(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("会员组 id 非法")
	}
	if err := s.repo.AdminDeleteGroup(ctx, id); err != nil {
		// 删除规则（默认组 / 组内还有账号 / 组下还挂着套餐）要原样给运营看。
		// ErrGroupHasPlans 尤其不能折成通用提示：它带着「去价目表把那几个套餐下架或改组」
		// 这句操作指令，折掉之后运营只知道删不掉、不知道该去哪儿改。
		if errors.Is(err, mysql.ErrGroupIsDefault) ||
			errors.Is(err, mysql.ErrNeedDefaultGroup) ||
			errors.Is(err, mysql.ErrGroupIsGuestDefault) ||
			errors.Is(err, mysql.ErrNeedGuestGroup) ||
			errors.Is(err, mysql.ErrGroupNotEmpty) ||
			errors.Is(err, mysql.ErrGroupHasPlans) {
			return err
		}
		return fmt.Errorf("service: 删除会员组失败: %w", err)
	}
	return nil
}

// Players 分页返回播放器配置。
func (s *AdminCatalogService) Players(ctx context.Context, wd string, page, limit int) ([]mysql.PlayerAdminRow, int, error) {
	out, total, err := s.repo.AdminListPlayers(ctx, wd, page, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 查询播放器失败: %w", err)
	}
	return out, total, nil
}

// SavePlayer 保存播放器配置。
//
// code 是 vod_play_from 的标签，必须是非空且唯一的——它是采集与播放之间
// 唯一的连接键，空值或重复会让线路匹配到错误的解析方式。
func (s *AdminCatalogService) SavePlayer(ctx context.Context, p mysql.PlayerAdminRow) (int, error) {
	p.Code = strings.TrimSpace(p.Code)
	p.ParseURL = strings.TrimSpace(p.ParseURL)
	p.ParseJSONURL = strings.TrimSpace(p.ParseJSONURL)
	if p.Code == "" {
		return 0, fmt.Errorf("播放器标识不能为空：它要和采集源的 vod_play_from 标签一致")
	}
	if p.NeedParse == 1 && p.ParseURL == "" && p.ParseJSONURL == "" {
		return 0, fmt.Errorf("选了「需要解析」就要填解析地址（网页型或 JSON 型至少一个），否则这条线路播不出来")
	}
	// 不需要解析的线路也允许顺手填地址，但填了就得是 WebView 能安全打开的那类。
	for _, raw := range []string{p.ParseURL, p.ParseJSONURL} {
		if raw == "" {
			continue
		}
		if err := validateParseURL(raw); err != nil {
			return 0, err
		}
	}
	if err := validateStatus(p.Status); err != nil {
		return 0, err
	}
	id, err := s.repo.AdminSavePlayer(ctx, p)
	if err != nil {
		return 0, fmt.Errorf("service: 保存播放器失败: %w", err)
	}
	return id, nil
}

// DeletePlayer 删除播放器配置。
func (s *AdminCatalogService) DeletePlayer(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("播放器 id 非法")
	}
	if err := s.repo.AdminDeletePlayer(ctx, id); err != nil {
		return fmt.Errorf("service: 删除播放器失败: %w", err)
	}
	return nil
}

// Plans 返回全部会员套餐。
func (s *AdminCatalogService) Plans(ctx context.Context) ([]mysql.PlanAdminRow, error) {
	out, err := s.repo.AdminListPlans(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 查询会员套餐失败: %w", err)
	}
	return out, nil
}

// SavePlan 保存会员套餐。
//
// 校验都在文案里说清楚，因为这些错误会原样显示在后台：
// 套餐必须挂在某个会员组上，否则买完不知道把用户归到哪。
func (s *AdminCatalogService) SavePlan(ctx context.Context, p mysql.PlanAdminRow) (int, error) {
	if p.GroupID <= 0 {
		return 0, fmt.Errorf("要选一个「购买后归入会员组」，否则用户付费后没有归属")
	}
	if p.PriceYuan <= 0 {
		// 0 在客户端意味着「不展示这一档」，让它建不出来比建出来不显示更清楚
		return 0, fmt.Errorf("售价必须大于 0（单位是元，支持两位小数）")
	}
	if p.PointsPrice < 0 {
		// 积分价是整数（JSON 解到 int，小数在解码阶段就已被拒）：
		// 0 的语义是「这一档只卖现金」，负数没有业务含义，
		// 落库只会让兑换接口当脏数据拒绝，或者更糟——倒贴积分。
		return 0, fmt.Errorf("积分价不能为负数（0 = 不开放积分兑换）")
	}
	if err := validatePlanPeriod(p.Period); err != nil {
		return 0, err
	}
	if p.Days <= 0 {
		// 天数决定会员到期时间，0 天等于买了立刻过期
		return 0, fmt.Errorf("有效天数必须大于 0")
	}
	if err := validateStatus(p.Status); err != nil {
		return 0, err
	}
	id, err := s.repo.AdminSavePlan(ctx, p)
	if err != nil {
		return 0, fmt.Errorf("service: 保存会员套餐失败: %w", err)
	}
	return id, nil
}

// DeletePlan 删除会员套餐。
func (s *AdminCatalogService) DeletePlan(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("会员套餐 id 非法")
	}
	if err := s.repo.AdminDeletePlan(ctx, id); err != nil {
		return fmt.Errorf("service: 删除会员套餐失败: %w", err)
	}
	return nil
}

// validatePlanPeriod 校验周期取值，与 member_plan.period 的枚举一致。
func validatePlanPeriod(period string) error {
	switch period {
	case "day", "week", "month", "year":
		return nil
	case "":
		return fmt.Errorf("要选一个周期（日/周/月/年）")
	default:
		return fmt.Errorf("周期只能是日/周/月/年，收到的是 %q", period)
	}
}

// Danmaku 分页返回弹幕审核列表。
func (s *AdminCatalogService) Danmaku(
	ctx context.Context, vodID, status, page, limit int,
) ([]mysql.DanmakuAdminRow, int, error) {
	page, limit = reviewPage(page, limit)
	out, total, err := s.repo.AdminListDanmaku(ctx, vodID, status, page, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 弹幕列表失败: %w", err)
	}
	return out, total, nil
}

// reviewPage 归一化审核队列的分页参数。
//
// limit 上限 100：审核队列是「一条条看、一条条点通过」的场景，一页再多也只是
// 白拉流量；page 从 1 开始，越界（0/负数）按第一页。
func reviewPage(page, limit int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return page, limit
}

// reviewBatchLimit 是一次批量审核最多几条。
//
// 上限的理由不是性能而是误操作：整页全选（50 条）是正常操作，
// 传五千个 id 通常意味着调用方把筛选结果当成了 id 列表。
const reviewBatchLimit = 500

// validReviewStatus 是评论与留言共用的状态白名单（ENUM 只有这三个值）。
func validReviewStatus(status string) bool {
	switch status {
	case "published", "pending", "rejected":
		return true
	default:
		return false
	}
}

// reviewIDs 清洗批量审核的 id：丢掉 0 / 负数、去重、限条数。
//
// 去重是必要的：重复 id 会让返回的 applied 与调用方以为的条数对不上，
// 而"没改动的行"本来就不该算进改动行数。
func reviewIDs(ids []int64) ([]int64, error) {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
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
	if len(out) == 0 {
		return nil, fmt.Errorf("service: 缺少要审核的 id")
	}
	if len(out) > reviewBatchLimit {
		return nil, fmt.Errorf("service: 一次最多审核 %d 条", reviewBatchLimit)
	}
	return out, nil
}

// SetDanmakuStatus 审核单条弹幕，返回实际改动行数。
func (s *AdminCatalogService) SetDanmakuStatus(ctx context.Context, id int64, status int) (int, error) {
	return s.SetDanmakuStatusBatch(ctx, []int64{id}, status)
}

// SetDanmakuStatusBatch 批量审核弹幕（1 通过 / 0 屏蔽），返回实际改动行数。
func (s *AdminCatalogService) SetDanmakuStatusBatch(ctx context.Context, ids []int64, status int) (int, error) {
	if status != mysql.DanmakuStatusPending && status != mysql.DanmakuStatusPublished {
		return 0, fmt.Errorf("service: 非法弹幕状态 %d", status)
	}
	clean, err := reviewIDs(ids)
	if err != nil {
		return 0, err
	}
	return s.repo.AdminSetDanmakuStatusBatch(ctx, clean, status)
}

// DeleteDanmaku 删除弹幕。
func (s *AdminCatalogService) DeleteDanmaku(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法弹幕 id")
	}
	return s.repo.AdminDeleteDanmaku(ctx, id)
}

// Comments 分页返回评论审核列表。
func (s *AdminCatalogService) Comments(
	ctx context.Context, status string, page, limit int,
) ([]mysql.CommentAdminRow, int, error) {
	page, limit = reviewPage(page, limit)
	out, total, err := s.repo.AdminListComments(ctx, status, page, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 评论列表失败: %w", err)
	}
	return out, total, nil
}

// SetCommentStatus 审核单条评论，返回实际改动行数。
func (s *AdminCatalogService) SetCommentStatus(ctx context.Context, id int64, status string) (int, error) {
	return s.SetCommentStatusBatch(ctx, []int64{id}, status)
}

// SetCommentStatusBatch 批量审核评论，返回实际改动行数。
func (s *AdminCatalogService) SetCommentStatusBatch(ctx context.Context, ids []int64, status string) (int, error) {
	if !validReviewStatus(status) {
		return 0, fmt.Errorf("service: 非法评论状态 %q", status)
	}
	clean, err := reviewIDs(ids)
	if err != nil {
		return 0, err
	}
	return s.repo.AdminSetCommentStatusBatch(ctx, clean, status)
}

// DeleteComment 删除评论。
func (s *AdminCatalogService) DeleteComment(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法评论 id")
	}
	return s.repo.AdminDeleteComment(ctx, id)
}

// Gbook 分页返回留言审核列表。
func (s *AdminCatalogService) Gbook(
	ctx context.Context, status string, page, limit int,
) ([]mysql.GbookAdminRow, int, error) {
	page, limit = reviewPage(page, limit)
	out, total, err := s.repo.AdminListGbook(ctx, status, page, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 留言列表失败: %w", err)
	}
	return out, total, nil
}

// SetGbookStatus 审核单条留言，返回实际改动行数。
func (s *AdminCatalogService) SetGbookStatus(ctx context.Context, id int64, status string) (int, error) {
	return s.SetGbookStatusBatch(ctx, []int64{id}, status)
}

// SetGbookStatusBatch 批量审核留言，返回实际改动行数。
func (s *AdminCatalogService) SetGbookStatusBatch(ctx context.Context, ids []int64, status string) (int, error) {
	if !validReviewStatus(status) {
		return 0, fmt.Errorf("service: 非法留言状态 %q", status)
	}
	clean, err := reviewIDs(ids)
	if err != nil {
		return 0, err
	}
	return s.repo.AdminSetGbookStatusBatch(ctx, clean, status)
}

// DeleteGbook 删除留言。
func (s *AdminCatalogService) DeleteGbook(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法留言 id")
	}
	return s.repo.AdminDeleteGbook(ctx, id)
}
