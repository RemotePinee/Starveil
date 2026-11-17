package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 套餐定价：下单时唯一允许取价的地方。
//
// 单独成文件而不是塞进 commerce.go：订单 CRUD 已经够长，定价的注释（为什么按分、
// 为什么只用 published）放在订单代码中间会被后来的人当成"顺手加的校验"删掉。

// PlanPrice 是建单要用的套餐快照。
//
// PriceCents 在仓库层就换算成「分」：服务层与订单表都按整数分计价，
// 不让 DECIMAL(元) 的浮点值漏到定价逻辑里。
//
// PointsPrice 是积分兑换价，单位就是积分（整数），0 表示这个套餐不开放积分兑换。
// 它和 PriceCents 放在同一个快照里：同一档套餐的两种付法必须一次读出来，
// 分成两次查询的话，运营在两个请求之间改价就会出现「按旧现金价建单、按新积分价兑换」。
type PlanPrice struct {
	ID          int
	GroupID     int
	Period      string
	Days        int
	PriceCents  int64
	PointsPrice int
}

// planByIDSQL 只认「上架套餐 + 上架组」：draft（后台还没配完）与 offline（停售）都不能卖。
//
// 组的状态也必须一起判：套餐只是价格与天数，真正的权益是「归入哪个会员组」。
// 组下架后它的套餐如果还能下单，用户付完钱只会得到一条指向停用组的会员记录，
// 权限位一条都不会生效——「到期时间有了、会员组是空的」正是这么来的。
//
// 用 EXISTS 而不是 JOIN：组状态与套餐状态必须在同一时刻判定（两次查询之间运营
// 点一下下架，就会出现「按上架套餐建单、按已下架组发权益」），而子查询也不会把
// account_group.id 带进外层，id / status 这些同名列不用逐处加表名前缀。
//
// 价格在库里是 DECIMAL(10,2) 的「元」（迁移 0041 把 price_cents 换成了 price_yuan）。
// 这里用 DECIMAL 运算换成分再转整数，不在 Go 里乘 100：29.90 的 float64 是
// 29.899999…，四舍五入后与展示价差一分，对账时永远差这一分。
//
// points_price（迁移 0053）只是同一行的第二列价：现金定价仍只认 price_yuan，
// 积分价存在与否都不改变金额的换算口径，不能因为多了这一列就放松上式。
const planByIDSQL = `SELECT id, group_id, period, days,
 CAST(ROUND(price_yuan * 100) AS SIGNED), points_price FROM member_plan
 WHERE id = ? AND status = 'published'
   AND EXISTS (SELECT 1 FROM account_group g
               WHERE g.id = member_plan.group_id AND g.status = 'published')`

// PlanByID 按 id 取已上架套餐（且它归入的组也上架）；其余情况一律 ErrNotFound。
//
// 不存在、套餐已下架、组已下架都归到 ErrNotFound：调用方对这三种情况的处理完全一样
// （让用户刷新价目表），区分开只会多两个没人用的错误分支。
func (r *AccountRepo) PlanByID(ctx context.Context, id int) (PlanPrice, error) {
	var p PlanPrice
	err := r.db.db.QueryRowContext(ctx, planByIDSQL, id).Scan(
		&p.ID, &p.GroupID, &p.Period, &p.Days, &p.PriceCents, &p.PointsPrice)
	if errors.Is(err, sql.ErrNoRows) {
		return PlanPrice{}, ErrNotFound
	}
	if err != nil {
		return PlanPrice{}, fmt.Errorf("mysql: 查询会员套餐失败: %w", err)
	}
	return p, nil
}
