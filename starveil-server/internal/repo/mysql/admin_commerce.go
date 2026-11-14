package mysql

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
)

// 后台交易类：卡密生成/导出、支付渠道维护。

// CardRow 是后台卡密行。
type CardRow struct {
	ID      int64   `json:"id"`
	CardNo  string  `json:"card_no"`
	CardPwd string  `json:"card_pwd"`
	Type    string  `json:"card_type"`
	Value   int     `json:"card_value"`
	Money   float64 `json:"card_money"`
	Points  int     `json:"card_points"`
	Status  string  `json:"status"`
	Sale    int     `json:"sale_status"`
	UsedBy  int64   `json:"used_by"`
	AddTime string  `json:"created_at"`
}

// AdminListCards 分页查卡密。
//
//nolint:dupl // 与其它列表 scan 同形，见 admin_catalog.go 说明
func (r *AdminOpsRepo) AdminListCards(ctx context.Context, status string, limit int) ([]CardRow, error) {
	args := make([]any, 0, 2)
	where := "1=1"
	if status != "" {
		where += " AND status = ?"
		args = append(args, status)
	}
	args = append(args, limit)
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, card_no, card_pwd, card_type, card_value,
 card_money, card_points, status, sale_status, used_by, created_at
FROM card WHERE `+where+" ORDER BY id DESC LIMIT ?", args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询卡密失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CardRow, 0, limit)
	for rows.Next() {
		var c CardRow
		var at interface{ Format(string) string }
		if err := rows.Scan(&c.ID, &c.CardNo, &c.CardPwd, &c.Type, &c.Value, &c.Money,
			&c.Points, &c.Status, &c.Sale, &c.UsedBy, &at); err != nil {
			return nil, fmt.Errorf("mysql: 扫描卡密失败: %w", err)
		}
		c.AddTime = at.Format("2006-01-02 15:04")
		out = append(out, c)
	}
	return out, rows.Err()
}

// AdminGenerateCards 批量生成卡密，返回生成条数。
func (r *AdminOpsRepo) AdminGenerateCards(ctx context.Context, count int, kind string, money float64, points, days int) (int, error) {
	if count <= 0 || count > 500 {
		count = 10
	}
	made := 0
	for i := 0; i < count; i++ {
		cardNo, err := randomDigits(12)
		if err != nil {
			return made, err
		}
		pwd, err := randomDigits(8)
		if err != nil {
			return made, err
		}
		value := points
		if kind == "vip" {
			value = days
		}
		if _, err := r.db.db.ExecContext(ctx, `INSERT IGNORE INTO card
 (card_no, card_pwd, card_type, card_value, card_money, card_points, status, sale_status)
 VALUES (?,?,?,?,?,?, 'unused', 1)`, cardNo, pwd, kind, value, money, points); err != nil {
			return made, fmt.Errorf("mysql: 生成卡密失败: %w", err)
		}
		made++
	}
	return made, nil
}

// AdminSetCardStatus 停用/启用卡密。
func (r *AdminOpsRepo) AdminSetCardStatus(ctx context.Context, id int64, sale int) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE card SET sale_status = ? WHERE id = ?", sale, id); err != nil {
		return fmt.Errorf("mysql: 更新卡密状态失败: %w", err)
	}
	return nil
}

// AdminDeleteCard 删除未使用的卡密。
func (r *AdminOpsRepo) AdminDeleteCard(ctx context.Context, id int64) error {
	res, err := r.db.db.ExecContext(ctx,
		"DELETE FROM card WHERE id = ? AND status = 'unused'", id)
	if err != nil {
		return fmt.Errorf("mysql: 删除卡密失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("mysql: 只能删除未使用的卡密")
	}
	return nil
}

// PayChannelRow 是后台支付渠道行（密钥脱敏）。
type PayChannelRow struct {
	ID       int    `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Sort     int    `json:"sort"`
	Status   string `json:"status"`
}

// AdminListPayChannels 返回支付渠道。
//
//nolint:dupl // 与其它列表 scan 同形，抽泛型会让列映射更难核对
func (r *AdminOpsRepo) AdminListPayChannels(ctx context.Context) ([]PayChannelRow, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT id, code, name, provider, sort, status FROM pay_channel ORDER BY sort, id")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询支付渠道失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PayChannelRow, 0, 8)
	for rows.Next() {
		var p PayChannelRow
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Provider, &p.Sort, &p.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描支付渠道失败: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AdminSavePayChannel 新增或更新支付渠道。
func (r *AdminOpsRepo) AdminSavePayChannel(ctx context.Context, p PayChannelRow) (int, error) {
	code := strings.TrimSpace(p.Code)
	if code == "" {
		return 0, fmt.Errorf("mysql: 渠道标识不能为空")
	}
	if p.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, `INSERT INTO pay_channel (code, name, provider, sort, status)
 VALUES (?,?,?,?,?)`, code, p.Name, p.Provider, p.Sort, p.Status)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增支付渠道失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE pay_channel SET code=?, name=?, provider=?, sort=?, status=? WHERE id=?",
		code, p.Name, p.Provider, p.Sort, p.Status, p.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新支付渠道失败: %w", err)
	}
	return p.ID, nil
}

// AdminDeletePayChannel 删除支付渠道。
func (r *AdminOpsRepo) AdminDeletePayChannel(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM pay_channel WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除支付渠道失败: %w", err)
	}
	return nil
}

func randomDigits(n int) (string, error) {
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", fmt.Errorf("mysql: 生成随机数失败: %w", err)
		}
		out[i] = byte('0' + v.Int64()) //nolint:gosec // v 取值 0-9，不会溢出
	}
	return string(out), nil
}
