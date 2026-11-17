package mysql

import (
	"context"
	"fmt"
)

// 后台会员套餐：一组可以有多档价格（日/周/月/年，或自定义天数）。

// PlanAdminRow 是后台套餐行。
//
// 两条价并存：PriceYuan 是现金价（单位「元」，DECIMAL(10,2)），
// PointsPrice 是积分价（整数积分，迁移 0053）。
// PointsPrice = 0 表示这一档只卖现金、不开放积分兑换——不是「免费」，
// 后台不要为了「先别开放」而填一个很小的数，那会真的按那个积分扣。
//
// 旧模型的价格在 account_group 的 points_* 四列上（单位「角」），
// 迁移 0039 已经 ×10 迁成这里的元；那四列只为老客户端展示保留，不参与定价。
type PlanAdminRow struct {
	ID          int     `json:"id"`
	GroupID     int     `json:"group_id"`
	Title       string  `json:"title"`
	Period      string  `json:"period"`
	Days        int     `json:"days"`
	PriceYuan   float64 `json:"price_yuan"`
	PointsPrice int     `json:"points_price"`
	Status      string  `json:"status"`
	Sort        int     `json:"sort"`
}

// 后台套餐读写语句集中在这里，而不是散在函数里内联：列清单是「Go 结构体 ↔ 表」的
// 唯一对照点，加一列（比如 0053 的 points_price）漏改其中一处，保存时那一列会被
// 静默写成默认值——后台看着"存成功了"，积分兑换却拿到 0。
const (
	adminPlanListSQL = `SELECT id, group_id, title, period, days,
 price_yuan, points_price, status, sort FROM member_plan ORDER BY sort, id`
	adminPlanInsertSQL = `INSERT INTO member_plan
 (group_id, title, period, days, price_yuan, points_price, status, sort)
 VALUES (?,?,?,?,?,?,?,?)`
	adminPlanUpdateSQL = `UPDATE member_plan SET group_id=?, title=?, period=?, days=?,
 price_yuan=?, points_price=?, status=?, sort=? WHERE id=?`
)

// AdminListPlans 返回全部套餐。
//
// 不翻页：套餐数量是运营手工维护的，量级在个位数到几十。
func (r *AdminOpsRepo) AdminListPlans(ctx context.Context) ([]PlanAdminRow, error) {
	rows, err := r.db.db.QueryContext(ctx, adminPlanListSQL)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询会员套餐失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PlanAdminRow, 0, 8)
	for rows.Next() {
		var p PlanAdminRow
		if err := rows.Scan(&p.ID, &p.GroupID, &p.Title, &p.Period, &p.Days,
			&p.PriceYuan, &p.PointsPrice, &p.Status, &p.Sort); err != nil {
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
		noun:      "会员套餐",
		insertSQL: adminPlanInsertSQL,
		insertArgs: []any{p.GroupID, p.Title, p.Period, p.Days, p.PriceYuan, p.PointsPrice,
			p.Status, p.Sort},
		updateSQL: adminPlanUpdateSQL,
		updateArgs: []any{p.GroupID, p.Title, p.Period, p.Days, p.PriceYuan, p.PointsPrice,
			p.Status, p.Sort, p.ID},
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
