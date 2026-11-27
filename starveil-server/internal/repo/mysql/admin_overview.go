package mysql

import (
	"context"
	"fmt"
	"time"
)

// AdminOverviewRow 是总览页的统计数据。
type AdminOverviewRow struct {
	VodTotal      int     `json:"vod_total"`
	VodToday      int     `json:"vod_today"`
	EpisodeTotal  int     `json:"episode_total"`
	AccountTotal  int     `json:"account_total"`
	AccountToday  int     `json:"account_today"`
	OrderToday    int     `json:"order_today"`
	AmountToday   float64 `json:"amount_today"`
	PendingReview int     `json:"pending_review"`
}

// AdminOverview 汇总首页需要的几个计数（一次往返取完）。
func (r *AdminOpsRepo) AdminOverview(ctx context.Context) (AdminOverviewRow, error) {
	var out AdminOverviewRow

	// DATE(col) = CURDATE() 会让列上的索引失效（函数作用在列上），一律写成半开区间：
	// col >= CURDATE() AND col < CURDATE() + INTERVAL 1 DAY。
	const q = `SELECT
 (SELECT COUNT(*) FROM vod WHERE deleted_at IS NULL) AS vod_total,
 (SELECT COUNT(*) FROM vod WHERE deleted_at IS NULL
   AND created_at >= CURDATE() AND created_at < CURDATE() + INTERVAL 1 DAY) AS vod_today,
 -- 集数用 information_schema 的估算值，不做精确 COUNT：
 -- vod_episode 已经 1100 万行，COUNT(*) 要扫完整棵索引（1~4 秒，采集中更久），
 -- 而它只是概览上的一个展示数字。精确值在需要时用「内容 → 片库」筛。
 (SELECT COALESCE(TABLE_ROWS, 0) FROM information_schema.TABLES
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'vod_episode') AS episode_total,
 (SELECT COUNT(*) FROM account WHERE deleted_at IS NULL) AS account_total,
 (SELECT COUNT(*) FROM account WHERE deleted_at IS NULL
   AND created_at >= CURDATE() AND created_at < CURDATE() + INTERVAL 1 DAY) AS account_today,
 (SELECT COUNT(*) FROM ` + "`order`" + ` WHERE created_at >= CURDATE()
   AND created_at < CURDATE() + INTERVAL 1 DAY) AS order_today,
 (SELECT COALESCE(SUM(amount), 0) FROM ` + "`order`" + ` WHERE status = 'paid'
   AND created_at >= CURDATE() AND created_at < CURDATE() + INTERVAL 1 DAY) AS amount_today,
 (SELECT COUNT(*) FROM comment WHERE status = 'pending') AS pending_review`

	if err := r.db.db.QueryRowContext(ctx, q).Scan(
		&out.VodTotal, &out.VodToday, &out.EpisodeTotal, &out.AccountTotal,
		&out.AccountToday, &out.OrderToday, &out.AmountToday, &out.PendingReview); err != nil {
		return AdminOverviewRow{}, fmt.Errorf("mysql: 统计总览失败: %w", err)
	}
	return out, nil
}

// TrendPoint 是单日入库趋势。
type TrendPoint struct {
	Day      string `json:"day"`
	Vods     int    `json:"vods"`
	Episodes int    `json:"episodes"`
}

const (
	defaultTrendDays = 14
	maxTrendDays     = 60
)

func normalizeTrendDays(days int) int {
	if days <= 0 || days > maxTrendDays {
		return defaultTrendDays
	}
	return days
}

/*
 * 入库趋势只统计 vod，用一条 GROUP BY 拿全窗口。
 *
 * 之前是"每天一对子查询"（vod 一天一对、vod_episode 一天一对）。vod_episode 上
 * 每对区间 COUNT 要 6.5 秒——采集是批量写的，1100 万行的 created_at 几乎全落在
 * 当天，等于每格都全表扫一遍，14 天累计直接把接口拖到超时。
 * 而概览图只画 vod 的入库量（前端取的是 t.vods），episodes 这条曲线没人用。
 *
 * 现在：一次范围扫 + GROUP BY 日期，返回的缺失日期由 Go 补零。
 */
func buildAdminTrendQuery(days int) string {
	days = normalizeTrendDays(days)
	return fmt.Sprintf(`SELECT DATE(created_at) AS day, COUNT(*) AS vods
 FROM vod FORCE INDEX (idx_deleted_created)
 WHERE deleted_at IS NULL AND created_at >= DATE_SUB(CURDATE(), INTERVAL %d DAY)
 GROUP BY day ORDER BY day`, days-1)
}

func assembleTrendPoints(todayStr string, days int, vods, eps []int) ([]TrendPoint, error) {
	today, err := time.Parse("2006-01-02", todayStr)
	if err != nil {
		return nil, fmt.Errorf("mysql: 解析趋势基准日期 %q 失败: %w", todayStr, err)
	}
	out := make([]TrendPoint, days)
	for i := range days {
		offset := days - 1 - i
		out[i] = TrendPoint{
			Day:      today.AddDate(0, 0, -offset).Format("01-02"),
			Vods:     vods[i],
			Episodes: eps[i],
		}
	}
	return out, nil
}

// AdminTrend 返回最近 N 天每日入库量（概览柱状图用）。
//
// 只查 vod：episodes 在概览里没有使用方，而它在 1100 万行上是这条接口唯一的瓶颈。
func (r *AdminOpsRepo) AdminTrend(ctx context.Context, days int) ([]TrendPoint, error) {
	days = normalizeTrendDays(days)
	rows, err := r.db.db.QueryContext(ctx, buildAdminTrendQuery(days))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询入库趋势失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	counts := make(map[string]int, days)
	for rows.Next() {
		var day time.Time
		var n int
		if err := rows.Scan(&day, &n); err != nil {
			return nil, fmt.Errorf("mysql: 查询入库趋势失败: %w", err)
		}
		counts[day.Format("2006-01-02")] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 查询入库趋势失败: %w", err)
	}

	// 基准日期取库里今天，避免应用与数据库时区不一致导致错一格
	var todayStr string
	if err := r.db.db.QueryRowContext(ctx, "SELECT DATE_FORMAT(CURDATE(), '%Y-%m-%d')").Scan(&todayStr); err != nil {
		return nil, fmt.Errorf("mysql: 查询入库趋势失败: %w", err)
	}
	today, err := time.Parse("2006-01-02", todayStr)
	if err != nil {
		return nil, fmt.Errorf("mysql: 解析趋势基准日期 %q 失败: %w", todayStr, err)
	}
	vods := make([]int, days)
	eps := make([]int, days) // 集数曲线已下线：前端只用 vods
	for i := range days {
		day := today.AddDate(0, 0, -(days - 1 - i)).Format("2006-01-02")
		vods[i] = counts[day]
	}
	return assembleTrendPoints(todayStr, days, vods, eps)
}

// OrderTrendPoint 是单日已支付订单趋势。
type OrderTrendPoint struct {
	Day    string  `json:"day"`
	Orders int     `json:"orders"`
	Amount float64 `json:"amount"`
}

// AdminOrderTrend 返回最近 N 天每日已支付订单数（概览面积图用）。
//
// 只统计 status='paid' 且 paid_at 落在当天的订单——pending/closed 不计入，
// 否则"今日订单"曲线会和收入对不上。
func (r *AdminOpsRepo) AdminOrderTrend(ctx context.Context, days int) ([]OrderTrendPoint, error) {
	if days <= 0 || days > 60 {
		days = 7
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT DATE_FORMAT(d.day,'%m-%d') AS label,
 COALESCE(SUM(CASE WHEN o.status = 'paid' THEN 1 ELSE 0 END), 0),
 COALESCE(SUM(CASE WHEN o.status = 'paid' THEN o.amount ELSE 0 END), 0)
FROM (
  SELECT DATE_SUB(CURDATE(), INTERVAL seq DAY) AS day
  FROM (SELECT 0 seq UNION ALL SELECT 1 UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4
        UNION ALL SELECT 5 UNION ALL SELECT 6 UNION ALL SELECT 7 UNION ALL SELECT 8 UNION ALL SELECT 9
        UNION ALL SELECT 10 UNION ALL SELECT 11 UNION ALL SELECT 12 UNION ALL SELECT 13) t
) d
LEFT JOIN `+"`order`"+` o ON o.paid_at >= d.day AND o.paid_at < d.day + INTERVAL 1 DAY
GROUP BY d.day ORDER BY d.day`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询订单趋势失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]OrderTrendPoint, 0, days)
	for rows.Next() {
		var p OrderTrendPoint
		if err := rows.Scan(&p.Day, &p.Orders, &p.Amount); err != nil {
			return nil, fmt.Errorf("mysql: 扫描订单趋势失败: %w", err)
		}
		out = append(out, p)
	}
	if len(out) > days {
		out = out[len(out)-days:]
	}
	return out, rows.Err()
}

// RegionRowLimit 是地区分布的行数上限。省级行政区共 34 个（含港澳台），
// 再加境外/内网/未知也就三十几条；再多只能是脏数据，不必让页面去翻。
const RegionRowLimit = 34

// RegionCount 是单个地区的账号数。
type RegionCount struct {
	Region string `json:"region"`
	Count  int    `json:"count"`
}

// AdminRegions 按 account.region 分组统计账号数（后台地区分布用）。
//
// region 不为空才计入，排除「没解析过」的行（0037 之前注册的账号全是空串），
// 否则空串会在图上占一条谁也读不懂的条目。GROUP BY 的列上不套函数，
// idx_region 才能直接用上。
func (r *AdminOpsRepo) AdminRegions(ctx context.Context) ([]RegionCount, error) {
	const q = `SELECT region, COUNT(*) AS c FROM account
 WHERE deleted_at IS NULL AND region <> ''
 GROUP BY region ORDER BY c DESC, region ASC LIMIT ?`
	rows, err := r.db.db.QueryContext(ctx, q, RegionRowLimit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询地区分布失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]RegionCount, 0, RegionRowLimit)
	for rows.Next() {
		var item RegionCount
		if err := rows.Scan(&item.Region, &item.Count); err != nil {
			return nil, fmt.Errorf("mysql: 扫描地区分布失败: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
