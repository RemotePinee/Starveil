package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 资料页上需要跨表聚合、account 单行里没有的两个展示值。

// AccountTotals 是资料页的聚合结果。
type AccountTotals struct {
	// Gold 是金币余额，读 account.gold（迁移 0030 新增）。
	Gold float64
	// ViewSeconds 是累计观看秒数，读 view_seconds_daily 的 SUM。
	ViewSeconds int
}

// Totals 读取金币余额与累计观看秒数。
//
// 数据来源两条都要说清楚，否则下一次有人看到 0 会以为是 bug：
//
//   - Gold ← account.gold（迁移 0030）。这个库里**没有金币业务**：提现是把积分
//     按 gold_per_yuan 换算成金额，从不写金币，也没有任何发放/消费路径，
//     所以当前恒 0 是预期值。建列是为将来的金币业务留位置——真要做时
//     必须同时建 gold_ledger，余额只当缓存，不要直接在这列上加减。
//   - ViewSeconds ← SUM(view_seconds_daily.seconds)。库里按天存累计秒数
//     （上报观看时长时累加，见 AddViewSeconds），资料页要的是从注册到现在
//     的总时长，所以在仓库里聚一次，页面不自己拼。
//
// 一条语句取两个值：两次往返之间账号数据可能变，「金币有值但时长归零」
// 这种自相矛盾的响应没有意义。
func (r *AccountRepo) Totals(ctx context.Context, accountID int64) (AccountTotals, error) {
	var t AccountTotals
	const q = `SELECT a.gold,
 COALESCE((SELECT SUM(d.seconds) FROM view_seconds_daily d WHERE d.account_id = a.id), 0)
FROM account a WHERE a.id = ? AND a.deleted_at IS NULL`
	err := r.db.db.QueryRowContext(ctx, q, accountID).Scan(&t.Gold, &t.ViewSeconds)
	if errors.Is(err, sql.ErrNoRows) {
		return AccountTotals{}, ErrAccountNotFound
	}
	if err != nil {
		return AccountTotals{}, fmt.Errorf("mysql: 读取账号聚合失败: %w", err)
	}
	return t, nil
}
