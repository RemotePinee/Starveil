package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 后台详情类查询：用户详情（积分流水/订单/设备）、片库详情。

// PointsLedgerRow 是积分流水行。
type PointsLedgerRow struct {
	Delta   float64 `json:"delta"`
	Reason  string  `json:"reason"`
	Ref     string  `json:"ref"`
	Balance float64 `json:"balance"`
	At      string  `json:"created_at"`
}

// DeviceRow 是设备登录记录。
//
// 只出凭据指纹，不出明文 token：token 是设备登录的唯一凭据，
// 后台详情页不需要它，能读到就等于能冒充这台设备。
type DeviceRow struct {
	Fingerprint string `json:"fingerprint"`
	Name        string `json:"device_name"`
	LastSeen    string `json:"last_seen_at"`
}

// UserDetail 是用户详情聚合。
type UserDetail struct {
	ID        int64             `json:"id"`
	Username  string            `json:"username"`
	Nickname  string            `json:"nickname"`
	Phone     string            `json:"phone"`
	GroupID   int               `json:"group_id"`
	Points    float64           `json:"points"`
	Status    string            `json:"status"`
	ExpiresAt string            `json:"expires_at"`
	CreatedAt string            `json:"created_at"`
	Ledger    []PointsLedgerRow `json:"ledger"`
	Orders    []OrderRow        `json:"orders"`
	Devices   []DeviceRow       `json:"devices"`
}

// AdminUserDetail 一次取齐用户详情。
func (r *AdminOpsRepo) AdminUserDetail(ctx context.Context, id int64) (UserDetail, error) {
	var (
		d       UserDetail
		expires sql.NullTime
		created interface{ Format(string) string }
	)
	err := r.db.db.QueryRowContext(ctx, `SELECT id, username, nickname, phone, group_id, points,
 status, expires_at, created_at FROM account WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&d.ID, &d.Username, &d.Nickname, &d.Phone, &d.GroupID, &d.Points, &d.Status, &expires, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return UserDetail{}, ErrNotFound
	}
	if err != nil {
		return UserDetail{}, fmt.Errorf("mysql: 查询用户详情失败: %w", err)
	}
	if expires.Valid {
		d.ExpiresAt = expires.Time.Format("2006-01-02 15:04")
	}
	d.CreatedAt = created.Format("2006-01-02 15:04")

	if d.Ledger, err = r.pointsLedger(ctx, id); err != nil {
		return UserDetail{}, err
	}
	if d.Orders, err = r.userOrders(ctx, id); err != nil {
		return UserDetail{}, err
	}
	if d.Devices, err = r.userDevices(ctx, id); err != nil {
		return UserDetail{}, err
	}
	return d, nil
}

func (r *AdminOpsRepo) pointsLedger(ctx context.Context, id int64) ([]PointsLedgerRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT delta, reason, ref, balance, created_at
FROM points_ledger WHERE account_id = ? ORDER BY id DESC LIMIT 20`, id)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询积分流水失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PointsLedgerRow, 0, 20)
	for rows.Next() {
		var p PointsLedgerRow
		var (
			ref sql.NullString
			at  interface{ Format(string) string }
		)
		// ref 现在可空（普通流水写 NULL），必须用 NullString 接，否则扫描直接报错。
		if err := rows.Scan(&p.Delta, &p.Reason, &ref, &p.Balance, &at); err != nil {
			return nil, fmt.Errorf("mysql: 扫描积分流水失败: %w", err)
		}
		p.Ref = ref.String
		p.At = at.Format("2006-01-02 15:04")
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *AdminOpsRepo) userOrders(ctx context.Context, id int64) ([]OrderRow, error) {
	rows, err := r.db.db.QueryContext(ctx, "SELECT id, order_no, account_id, amount, payment, status, "+
		"plan, plan_id, days, group_id, created_at FROM `order` WHERE account_id = ? "+
		"ORDER BY id DESC LIMIT 10", id)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询用户订单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]OrderRow, 0, 10)
	for rows.Next() {
		var o OrderRow
		var at interface{ Format(string) string }
		if err := rows.Scan(&o.ID, &o.OrderNo, &o.AccountID, &o.Amount, &o.Payment, &o.Status,
			&o.Plan, &o.PlanID, &o.Days, &o.GroupID, &at); err != nil {
			return nil, fmt.Errorf("mysql: 扫描用户订单失败: %w", err)
		}
		o.CreatedAt = at.Format("2006-01-02 15:04")
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *AdminOpsRepo) userDevices(ctx context.Context, id int64) ([]DeviceRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT LEFT(SHA2(device_token, 256), 8), device_name,
 COALESCE(DATE_FORMAT(last_seen_at,'%Y-%m-%d %H:%i'),'') FROM device WHERE account_id = ? LIMIT 10`, id)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询设备失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]DeviceRow, 0, 10)
	for rows.Next() {
		var d DeviceRow
		if err := rows.Scan(&d.Fingerprint, &d.Name, &d.LastSeen); err != nil {
			return nil, fmt.Errorf("mysql: 扫描设备失败: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// VodDetail 是片库详情。
type VodDetail struct {
	ID         int     `json:"id"`
	Name       string  `json:"name"`
	CategoryID int     `json:"category_id"`
	Status     string  `json:"status"`
	Poster     string  `json:"poster"`
	Backdrop   string  `json:"backdrop"`
	Remarks    string  `json:"remarks"`
	Year       string  `json:"year"`
	Area       string  `json:"area"`
	Score      float64 `json:"score"`
	Hits       int     `json:"hits"`
	Episodes   int     `json:"episodes"`
	// Sources 是 active 源绑定里的采集源个数（后台展示"几个源在供给"）。
	Sources int    `json:"sources_count"`
	Content string `json:"content"`
}

// AdminVodDetail 取单片详情。
func (r *AdminOpsRepo) AdminVodDetail(ctx context.Context, id int) (VodDetail, error) {
	var v VodDetail
	err := r.db.db.QueryRowContext(ctx, `SELECT v.id, v.name, v.category_id, v.status, v.poster, v.backdrop,
 v.remarks, v.year, v.area, v.score, v.hits, COALESCE(v.content, ''),
 (SELECT COUNT(*) FROM vod_episode e WHERE e.vod_id = v.id),
 (SELECT COUNT(DISTINCT s.source_site_id) FROM vod_source s WHERE s.vod_id = v.id AND s.status = 'active')
FROM vod v WHERE v.id = ? AND v.deleted_at IS NULL`, id).
		Scan(&v.ID, &v.Name, &v.CategoryID, &v.Status, &v.Poster, &v.Backdrop, &v.Remarks, &v.Year,
			&v.Area, &v.Score, &v.Hits, &v.Content, &v.Episodes, &v.Sources)
	if errors.Is(err, sql.ErrNoRows) {
		return VodDetail{}, ErrNotFound
	}
	if err != nil {
		return VodDetail{}, fmt.Errorf("mysql: 查询片库详情失败: %w", err)
	}
	return v, nil
}

// AdminUpdateVod 改影片分类/状态（片库详情抽屉用）。
/*
 * AdminUpdateVod 只更新显式传了的字段。
 *
 * 全部字段都走「空值不覆盖」：首页装修那边只换一张封面时传 poster 就够，
 * category_id / status 留空不会把影片移出分类或下架。之前是全量 UPDATE，
 * 任何一次只改一个字段的调用都会把另外两个冲掉。
 */
func (r *AdminOpsRepo) AdminUpdateVod(ctx context.Context, id, categoryID int, status, poster, backdrop string) error {
	if _, err := r.db.db.ExecContext(ctx,
		`UPDATE vod SET
		   category_id = IF(? > 0, ?, category_id),
		   status      = COALESCE(NULLIF(?, ''), status),
		   poster      = COALESCE(NULLIF(?, ''), poster),
		   backdrop    = COALESCE(NULLIF(?, ''), backdrop)
		 WHERE id = ?`, categoryID, categoryID, status, poster, backdrop, id); err != nil {
		return fmt.Errorf("mysql: 更新影片失败: %w", err)
	}
	return nil
}
