package mysql

import (
	"context"
	"fmt"
)

// 后台会员套餐：一组可以有多档价格（日/周/月/年，或自定义天数）。

// PlanAdminRow 是后台套餐行。
//
// 价格单位是「分」：price_cents = 3000 表示 30.00 元。
// 旧模型存在 account_group.points_* 上，单位是「角」，迁移 0039 已经 ×10 换算过来。
type PlanAdminRow struct {
	ID        int     `json:"id"`
	GroupID   int     `json:"group_id"`
	Title     string  `json:"title"`
	Period    string  `json:"period"`
	Days      int     `json:"days"`
	PriceYuan float64 `json:"price_yuan"`
	Status    string  `json:"status"`
	Sort      int     `json:"sort"`
}

// AdminListPlans 返回全部套餐。
//
// 不翻页：套餐数量是运营手工维护的，量级在个位数到几十。
func (r *AdminOpsRepo) AdminListPlans(ctx context.Context) ([]PlanAdminRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, group_id, title, period, days,
 price_yuan, status, sort FROM member_plan ORDER BY sort, id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询会员套餐失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PlanAdminRow, 0, 8)
	for rows.Next() {
		var p PlanAdminRow
		if err := rows.Scan(&p.ID, &p.GroupID, &p.Title, &p.Period, &p.Days,
			&p.PriceYuan, &p.Status, &p.Sort); err != nil {
			return nil, fmt.Errorf("mysql: 扫描会员套餐失败: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AdminSavePlan 新增或更新套餐。
//
//nolint:dupl // 与 AdminSaveGroup 同形，但字段与约束完全不同，抽公共层反而更难核对
func (r *AdminOpsRepo) AdminSavePlan(ctx context.Context, p PlanAdminRow) (int, error) {
	return upsertRow(ctx, r.db.db, p.ID, upsertSpec{
		noun: "会员套餐",
		insertSQL: `INSERT INTO member_plan
 (group_id, title, period, days, price_yuan, status, sort)
 VALUES (?,?,?,?,?,?,?)`,
		insertArgs: []any{p.GroupID, p.Title, p.Period, p.Days, p.PriceYuan, p.Status, p.Sort},
		updateSQL: `UPDATE member_plan SET group_id=?, title=?, period=?, days=?,
 price_yuan=?, status=?, sort=? WHERE id=?`,
		updateArgs: []any{p.GroupID, p.Title, p.Period, p.Days, p.PriceYuan, p.Status, p.Sort, p.ID},
	})
}

// AdminDeletePlan 删除套餐。
//
// 不检查「这个组还剩几档」：套餐删光等于该组暂时不卖，是合法状态；
// 会员组本身是否可删由 AdminDeleteGroup 管，两件事互不影响。
func (r *AdminOpsRepo) AdminDeletePlan(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM member_plan WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除会员套餐失败: %w", err)
	}
	return nil
}
