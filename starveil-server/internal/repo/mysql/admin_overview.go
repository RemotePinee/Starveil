package mysql

import (
	"context"
	"fmt"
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

	const q = `SELECT
 (SELECT COUNT(*) FROM vod WHERE deleted_at IS NULL) AS vod_total,
 (SELECT COUNT(*) FROM vod WHERE deleted_at IS NULL AND DATE(updated_at) = CURDATE()) AS vod_today,
 (SELECT COUNT(*) FROM vod_episode) AS episode_total,
 (SELECT COUNT(*) FROM account WHERE deleted_at IS NULL) AS account_total,
 (SELECT COUNT(*) FROM account WHERE deleted_at IS NULL AND DATE(created_at) = CURDATE()) AS account_today,
 (SELECT COUNT(*) FROM ` + "`order`" + ` WHERE DATE(created_at) = CURDATE()) AS order_today,
 (SELECT COALESCE(SUM(amount), 0) FROM ` + "`order`" + ` WHERE status = 'paid' AND DATE(created_at) = CURDATE()) AS amount_today,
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

// AdminTrend 返回最近 N 天每日入库量（概览柱状图用）。
func (r *AdminOpsRepo) AdminTrend(ctx context.Context, days int) ([]TrendPoint, error) {
	if days <= 0 || days > 60 {
		days = 14
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT DATE_FORMAT(d.day,'%m-%d') AS label,
 COALESCE((SELECT COUNT(*) FROM vod v WHERE DATE(v.created_at) = d.day AND v.deleted_at IS NULL), 0),
 COALESCE((SELECT COUNT(*) FROM vod_episode e WHERE DATE(e.created_at) = d.day), 0)
FROM (
  SELECT DATE_SUB(CURDATE(), INTERVAL seq DAY) AS day
  FROM (SELECT 0 seq UNION ALL SELECT 1 UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4
        UNION ALL SELECT 5 UNION ALL SELECT 6 UNION ALL SELECT 7 UNION ALL SELECT 8 UNION ALL SELECT 9
        UNION ALL SELECT 10 UNION ALL SELECT 11 UNION ALL SELECT 12 UNION ALL SELECT 13) t
) d ORDER BY d.day`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询入库趋势失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]TrendPoint, 0, days)
	for rows.Next() {
		var p TrendPoint
		if err := rows.Scan(&p.Day, &p.Vods, &p.Episodes); err != nil {
			return nil, fmt.Errorf("mysql: 扫描入库趋势失败: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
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
LEFT JOIN `+"`order`"+` o ON DATE(o.paid_at) = d.day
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
