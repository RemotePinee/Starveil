package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 后台管理类查询：片库分页、订单、提现审核、用户。

// InvalidInput 是参数校验失败，Msg 可以直接展示给运营。
//
// 后台写接口的错误只有两类：这一类（哪一条数据、哪个状态非法）和 repo 的 %w 包装链
// （"dial tcp 127.0.0.1:3306: connect: connection refused"）。handler 用 errors.As
// 分流：前者回原文，后者统一 failInternal + 固定文案，别把内网拓扑发给浏览器。
type InvalidInput struct{ Msg string }

// Error 实现 error（值接收者，errors.As 才能取出它）。
func (e InvalidInput) Error() string { return e.Msg }

// invalidInput 构造一条可直接展示的参数错误。
//
// 用类型而不是哨兵变量：这些文案本身就要告诉运营"哪一条不对"，
// 收敛成一句固定的话反而没法排查。
func invalidInput(format string, args ...any) error {
	return InvalidInput{Msg: fmt.Sprintf(format, args...)}
}

// ExportRowLimit 是 CSV 导出的单次上限。
//
// 列表页的上限是 100，导出不能复用它：运营点导出是为了拿全量去对账，
// 被静默砍到 20 行就会拿着半份数据算出错误的账。超出这个上限时
// handler 在文件末尾写明"仅导出前 N 条"。
const ExportRowLimit = 10000

// AdminOpsRepo 追加管理方法（与运营域同一个仓库实现）。
type AdminManageRepo interface {
	AdminListVods(ctx context.Context, f mysql.AdminVodFilter) ([]mysql.AdminVodRow, int, error)
	AdminListOrders(ctx context.Context, status string, page, limit int) ([]mysql.AdminOrderRow, int, error)
	AdminSetOrderStatus(ctx context.Context, orderNo, status string, now time.Time) (bool, error)
	AdminOrderTrend(ctx context.Context, days int) ([]mysql.OrderTrendPoint, error)
	ReviewWithdraw(ctx context.Context, id int64, action, remark string) error
	AdminListUsers(ctx context.Context, keyword string, page, limit int) ([]mysql.AdminUserRow, int, error)
	AdminUpdateUser(ctx context.Context, id int64, groupID int, status string, now time.Time) error
	// AdminGroupIsPublished 判断会员组是否存在且已上架：后台把用户改成某个组之前
	// 唯一能拦住"到期时间有了、权限位一条不生效"的检查点。
	AdminGroupIsPublished(ctx context.Context, groupID int) (bool, error)
	AdminListWithdraws(ctx context.Context, status string, page, limit int) ([]mysql.AdminWithdrawRow, int, error)
	AdminOverview(ctx context.Context) (mysql.AdminOverviewRow, error)
	AdminTrend(ctx context.Context, days int) ([]mysql.TrendPoint, error)
	AdminRegions(ctx context.Context) ([]mysql.RegionCount, error)
	AdminUserDetail(ctx context.Context, id int64) (mysql.UserDetail, error)
	AdminVodDetail(ctx context.Context, id int) (mysql.VodDetail, error)
	AdminUpdateVod(ctx context.Context, id, categoryID int, status, poster, backdrop string) error
	// AdminDeleteVods 硬删除影片：清掉所有 vod_id 引用后删 vod 行，返回实际删除的条数。
	AdminDeleteVods(ctx context.Context, ids []int) (int, error)
}

const (
	overviewCacheTTL     = 20 * time.Second
	overviewQueryTimeout = 25 * time.Second
)

// AdminManageService 承载后台管理查询与审核。
type AdminManageService struct {
	repo AdminManageRepo
	// now 是注入的时钟：后台改单的时间要能被单测固定，别在逻辑里直接 time.Now。
	now           func() time.Time
	overviewCache *ttlCache[struct{}, mysql.AdminOverviewRow]
	trendCache    *ttlCache[int, []mysql.TrendPoint]
	caches        adminManageCaches
	// onVodChange 在片库写操作（改状态/删除）后触发，用来清前台与后台关联缓存。
	onVodChange func()
}

// NewAdminManageService 构造服务。
func NewAdminManageService(repo AdminManageRepo) *AdminManageService {
	s := &AdminManageService{repo: repo, now: time.Now}
	clock := func() time.Time { return s.now() }
	s.overviewCache = newTTLCache[struct{}, mysql.AdminOverviewRow](
		overviewCacheTTL, overviewQueryTimeout, clock,
	)
	s.trendCache = newTTLCache[int, []mysql.TrendPoint](
		overviewCacheTTL, overviewQueryTimeout, clock,
	)
	s.caches = newAdminManageCaches(clock)
	return s
}

// SetOnVodChange 注册片库变更回调（前台列表/榜单与后台统计缓存失效）。
func (s *AdminManageService) SetOnVodChange(fn func()) {
	s.onVodChange = fn
}

// Vods 分页查片库。
func (s *AdminManageService) Vods(ctx context.Context, f mysql.AdminVodFilter) ([]mysql.AdminVodRow, int, error) {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 20
	}
	return s.listVodsFast(ctx, f)
}

// Orders 分页查订单。
func (s *AdminManageService) Orders(ctx context.Context, status string, page, limit int) ([]mysql.AdminOrderRow, int, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.AdminListOrders(ctx, status, page, limit)
}

// OrdersForExport 导出用订单查询：走导出自己的上限，超出时 truncated=true。
func (s *AdminManageService) OrdersForExport(
	ctx context.Context, status string,
) ([]mysql.AdminOrderRow, bool, error) {
	list, total, err := s.repo.AdminListOrders(ctx, status, 1, ExportRowLimit)
	if err != nil {
		return nil, false, fmt.Errorf("service: 导出订单失败: %w", err)
	}
	return list, total > ExportRowLimit, nil
}

// SetOrderStatus 后台改订单状态：paid（标记已支付，同时发权益）/ closed（关闭）。
//
// paid 走与支付回调同一条结算事务（标记 + 发权益 + 写 granted_at + admin:manual 审计），
// 只有 pending 的订单会被迁移；已经处理过的返回 applied=false，由 handler 提示。
func (s *AdminManageService) SetOrderStatus(ctx context.Context, orderNo, status string) (bool, error) {
	if orderNo == "" {
		return false, invalidInput("service: 订单号不能为空")
	}
	switch status {
	case "paid", "closed":
	default:
		return false, invalidInput("service: 非法订单状态 %q", status)
	}
	return s.repo.AdminSetOrderStatus(ctx, orderNo, status, s.now())
}

// ReviewWithdraw 审核提现。
func (s *AdminManageService) ReviewWithdraw(ctx context.Context, id int64, action, remark string) error {
	switch action {
	case "approve", "reject", "pay":
	default:
		return invalidInput("service: 非法审核动作 %q", action)
	}
	if id <= 0 {
		return invalidInput("service: 非法提现 id")
	}
	if err := s.repo.ReviewWithdraw(ctx, id, action, remark); err != nil {
		return fmt.Errorf("service: 审核提现失败: %w", err)
	}
	return nil
}

// Withdraws 分页查提现申请。
func (s *AdminManageService) Withdraws(
	ctx context.Context, status string, page, limit int,
) ([]mysql.AdminWithdrawRow, int, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.AdminListWithdraws(ctx, status, page, limit)
}

// WithdrawsForExport 导出用提现查询：走导出自己的上限，超出时 truncated=true。
func (s *AdminManageService) WithdrawsForExport(
	ctx context.Context, status string,
) ([]mysql.AdminWithdrawRow, bool, error) {
	list, total, err := s.repo.AdminListWithdraws(ctx, status, 1, ExportRowLimit)
	if err != nil {
		return nil, false, fmt.Errorf("service: 导出提现失败: %w", err)
	}
	return list, total > ExportRowLimit, nil
}

// Users 分页查用户。
func (s *AdminManageService) Users(ctx context.Context, keyword string, page, limit int) ([]mysql.AdminUserRow, int, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.AdminListUsers(ctx, keyword, page, limit)
}

// UpdateUser 改用户组与状态。
//
// groupID > 0 时必须先确认这个组存在且 status='published'。删组/下线组之后，
// account.group_id 里留着的是一个仍然"合法"的数字，UPDATE 照样成功、后台照样弹
// 「已更新」；可 IsVIP 与权限位读的是组的状态，于是出现最典型的一种对不上：
// 到期时间写进去了，权限一条都不生效，用户投诉时后台看起来一切正常。
// 删组那边已经有对称防护（admin_group.go 会检查 account/member_plan 引用），
// 这里补的是反方向那条路径：把用户改到一个坏组。
//
// groupID == 0 放行：语义是"降级成普通用户"，本来就没有组要校验。
func (s *AdminManageService) UpdateUser(ctx context.Context, id int64, groupID int, status string) error {
	switch status {
	case "active", "banned", "deleted":
	default:
		return invalidInput("service: 非法用户状态 %q", status)
	}
	if id <= 0 {
		return invalidInput("service: 非法用户 id")
	}
	if groupID < 0 {
		return invalidInput("service: 非法会员组 id")
	}
	if groupID > 0 {
		ok, err := s.repo.AdminGroupIsPublished(ctx, groupID)
		if err != nil {
			return fmt.Errorf("service: 校验会员组失败: %w", err)
		}
		if !ok {
			return invalidInput("该会员组已下架或不存在，请先在会员组里上架")
		}
	}
	if err := s.repo.AdminUpdateUser(ctx, id, groupID, status, s.now()); err != nil {
		return fmt.Errorf("service: 更新用户失败: %w", err)
	}
	return nil
}

// Overview 返回总览统计（20 秒 TTL + 并发合并：千万级 vod_episode 计数不再被轮询打爆）。
func (s *AdminManageService) Overview(ctx context.Context) (mysql.AdminOverviewRow, error) {
	// getStale：请求路径只读内存，重算在后台跑（概览的 COUNT 在采集期间会到秒级）
	row, err := s.overviewCache.getStale(ctx, struct{}{}, func(c context.Context) (mysql.AdminOverviewRow, error) {
		r, err := s.repo.AdminOverview(c)
		if err != nil {
			return mysql.AdminOverviewRow{}, fmt.Errorf("service: 总览统计失败: %w", err)
		}
		return r, nil
	})
	if err != nil {
		return mysql.AdminOverviewRow{}, err
	}
	return row, nil
}

// UserDetail 用户详情（含积分流水/订单/设备）。
func (s *AdminManageService) UserDetail(ctx context.Context, id int64) (mysql.UserDetail, error) {
	if id <= 0 {
		return mysql.UserDetail{}, invalidInput("service: 非法用户 id")
	}
	d, err := s.repo.AdminUserDetail(ctx, id)
	if err != nil {
		return mysql.UserDetail{}, fmt.Errorf("service: 用户详情失败: %w", err)
	}
	return d, nil
}

// VodDetail 片库详情。
func (s *AdminManageService) VodDetail(ctx context.Context, id int) (mysql.VodDetail, error) {
	if id <= 0 {
		return mysql.VodDetail{}, invalidInput("service: 非法影片 id")
	}
	v, err := s.repo.AdminVodDetail(ctx, id)
	if err != nil {
		return mysql.VodDetail{}, fmt.Errorf("service: 片库详情失败: %w", err)
	}
	return v, nil
}

// UpdateVod 改分类、状态与两张海报图；空值表示这次不改。
func (s *AdminManageService) UpdateVod(ctx context.Context, id, categoryID int, status, poster, backdrop string) error {
	if id <= 0 {
		return invalidInput("service: 非法影片 id")
	}
	// status 留空 = 不改状态。首页装修只换一张封面时不该被迫填状态。
	if status != "" {
		if err := validateStatus(status); err != nil {
			return err
		}
	}
	if err := s.repo.AdminUpdateVod(ctx, id, categoryID, status, poster, backdrop); err != nil {
		return fmt.Errorf("service: 更新影片失败: %w", err)
	}
	// 上/下架与换分类都会改变前台列表的命中结果，写完立刻让缓存失效。
	s.invalidateVodViews()
	return nil
}

// maxVodDeleteBatch 是单次硬删除的上限。
//
// 后台一页最多 100 行，再多就说明调用方在绕过界面直接打接口；
// 一次事务里清 14 张表的引用，条数不收口会把行锁与 binlog 放大到不可控。
const maxVodDeleteBatch = 100

// DeleteVods 硬删除影片（不可恢复），返回实际删掉的条数。
//
// 校验放在这里而不是 handler：ids 可能来自批量选择，混进 0/负数时
// 应该按"去掉坏 id、照删好 id"处理；全是坏 id 才算参数错误。
func (s *AdminManageService) DeleteVods(ctx context.Context, ids []int) (int, error) {
	clean := make([]int, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 {
		return 0, invalidInput("service: 没有要删除的影片 id")
	}
	if len(clean) > maxVodDeleteBatch {
		return 0, invalidInput("service: 一次最多删除 %d 部影片", maxVodDeleteBatch)
	}
	n, err := s.repo.AdminDeleteVods(ctx, clean)
	if err != nil {
		return 0, fmt.Errorf("service: 删除影片失败: %w", err)
	}
	if n > 0 {
		// 删掉的片必须立刻从前台列表/榜单消失，否则缓存窗口内点进去就是 404。
		s.invalidateVodViews()
	}
	return n, nil
}

// invalidateVodViews 让前台与后台片库/分类统计缓存立即失效。
func (s *AdminManageService) invalidateVodViews() {
	s.InvalidateContentCaches()
	if s.onVodChange != nil {
		s.onVodChange()
	}
}

// Trend 返回最近 N 天入库趋势（与 Overview 同享 20 秒 TTL + 并发合并）。
func (s *AdminManageService) Trend(ctx context.Context, days int) ([]mysql.TrendPoint, error) {
	if days <= 0 || days > 60 {
		days = 14
	}
	out, err := s.trendCache.getStale(ctx, days, func(c context.Context) ([]mysql.TrendPoint, error) {
		pts, err := s.repo.AdminTrend(c, days)
		if err != nil {
			return nil, fmt.Errorf("service: 入库趋势失败: %w", err)
		}
		return pts, nil
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(out), nil
}

// OrdersTrend 返回最近 N 天已支付订单趋势（20 秒 SWR 缓存，概览面积图用）。
func (s *AdminManageService) OrdersTrend(ctx context.Context, days int) ([]mysql.OrderTrendPoint, error) {
	if days <= 0 || days > 60 {
		days = 7
	}
	out, err := s.caches.ordersTrend.getStale(ctx, days, func(c context.Context) ([]mysql.OrderTrendPoint, error) {
		pts, err := s.repo.AdminOrderTrend(c, days)
		if err != nil {
			return nil, fmt.Errorf("service: 订单趋势失败: %w", err)
		}
		return pts, nil
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(out), nil
}

// Regions 返回按省级地区分组的账号数与合计（20 秒 SWR 缓存，后台地区分布用）。
func (s *AdminManageService) Regions(ctx context.Context) ([]mysql.RegionCount, int, error) {
	snap, err := s.caches.regions.getStale(ctx, struct{}{}, func(c context.Context) (adminRegionsSnapshot, error) {
		list, err := s.repo.AdminRegions(c)
		if err != nil {
			return adminRegionsSnapshot{}, fmt.Errorf("service: 地区分布失败: %w", err)
		}
		total := 0
		for _, item := range list {
			total += item.Count
		}
		return adminRegionsSnapshot{list: list, total: total}, nil
	})
	if err != nil {
		return nil, 0, err
	}
	return slices.Clone(snap.list), snap.total, nil
}
