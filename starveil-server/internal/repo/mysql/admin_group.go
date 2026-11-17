package mysql

import (
	"context"
	"errors"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
)

// 后台会员组：身份 + 权限。套餐价目已迁到 member_plan（见 admin_plan.go）。

// GroupAdminRow 是后台会员组行。
//
// 四个 points_* 是**旧模型**的价格（单位「角」，客户端 ÷10 当元），只为老客户端
// 的价目表展示保留。积分兑换与现金支付都不再读它：
//   - 现金价 = member_plan.price_yuan
//   - 积分价 = member_plan.points_price（迁移 0053）
//
// 所以后台在这里改价不会影响任何真实成交，改价请改套餐。
type GroupAdminRow struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Sort        int    `json:"sort"`
	PointsDay   int    `json:"points_daily"`
	PointsWeek  int    `json:"points_week"`
	PointsMonth int    `json:"points_month"`
	PointsYear  int    `json:"points_year"`
	Popedom     string `json:"popedom"`
	/*
	 * IsDefault 标记「注册后自动归入这个组」。
	 *
	 * 全局只能有一个：保存时若置真，同一事务里先把其它组清零。
	 * 唯一性靠这条写路径保证，不加数据库唯一索引——MySQL 的唯一索引允许多个 0，
	 * 允许一个 1，看起来能用，但迁移时加索引会让已有脏数据（多个 1）直接失败。
	 */
	IsDefault bool `json:"is_default"`
	/*
	 * AdFree 是 popedom 里「免广告」那一项的布尔视图。
	 *
	 * 后台不该让运营手写 JSON：把权限暴露成开关，保存时再编码回
	 * {"ad_free":true}。以后加权限就在 account.AllPopedoms() 里加一项，
	 * 这里跟着加字段。
	 */
	AdFree bool `json:"ad_free"`
}

// AdminListGroups 返回会员组。
//
//nolint:dupl // 与其它列表的 scan 循环同形，抽象成泛型反而让列映射更难核对
func (r *AdminOpsRepo) AdminListGroups(ctx context.Context) ([]GroupAdminRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, name, status, sort, points_daily,
 points_week, points_month, points_year, COALESCE(CAST(popedom AS CHAR),''), is_default
FROM account_group ORDER BY sort, id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询会员组失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]GroupAdminRow, 0, 8)
	for rows.Next() {
		var g GroupAdminRow
		if err := rows.Scan(&g.ID, &g.Name, &g.Status, &g.Sort, &g.PointsDay,
			&g.PointsWeek, &g.PointsMonth, &g.PointsYear, &g.Popedom, &g.IsDefault); err != nil {
			return nil, fmt.Errorf("mysql: 扫描会员组失败: %w", err)
		}
		// 把 JSON 里的权限摊成布尔，前端直接绑开关
		g.AdFree = account.PopedomOf(g.Popedom, account.PopedomAdFree)
		out = append(out, g)
	}
	return out, rows.Err()
}

// AdminSaveGroup 新增或更新会员组。
//
// 「注册后默认归入」是全局唯一的：置真时先清掉其它组的标记，两步在同一事务里，
// 否则并发保存会留下两个默认组，注册时归入哪个就变成随机。
func (r *AdminOpsRepo) AdminSaveGroup(ctx context.Context, g GroupAdminRow) (int, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if g.IsDefault {
		// 先清别人，再写自己；新建时 g.ID 为 0，这条会清掉所有已有标记
		if _, err := tx.ExecContext(ctx,
			"UPDATE account_group SET is_default = 0 WHERE id <> ?", g.ID); err != nil {
			return 0, fmt.Errorf("mysql: 取消原注册默认组失败: %w", err)
		}
	} else if g.ID > 0 {
		/*
		 * 关掉默认标记前先确认还有别的组顶着。
		 *
		 * 只在这个组本来就是默认组时才判断——把某个非默认组保存成非默认，
		 * 不该被拦。没有这一步的话，后台能把唯一的默认组关掉，
		 * 之后新用户注册就落成 group_id = 0，客户端显示「未分组」。
		 */
		var selfDefault bool
		if err := tx.QueryRowContext(ctx,
			"SELECT is_default FROM account_group WHERE id = ?", g.ID).Scan(&selfDefault); err != nil {
			return 0, fmt.Errorf("mysql: 查询会员组失败: %w", err)
		}
		if selfDefault {
			var others int
			if err := tx.QueryRowContext(ctx,
				"SELECT COUNT(*) FROM account_group WHERE is_default = 1 AND id <> ?",
				g.ID).Scan(&others); err != nil {
				return 0, fmt.Errorf("mysql: 统计注册默认组失败: %w", err)
			}
			if others == 0 {
				return 0, ErrNeedDefaultGroup
			}
		}
	}

	// popedom 也要写：之前这条 SQL 完全没带它，后台勾了「免广告」保存就丢
	popedom := account.EncodePopedom(map[string]bool{account.PopedomAdFree: g.AdFree})
	id, err := upsertRow(ctx, tx, g.ID, upsertSpec{
		noun: "会员组",
		insertSQL: `INSERT INTO account_group
 (name, status, sort, points_daily, points_week, points_month, points_year, popedom, is_default)
 VALUES (?,?,?,?,?,?,?,?,?)`,
		insertArgs: []any{g.Name, g.Status, g.Sort, g.PointsDay, g.PointsWeek,
			g.PointsMonth, g.PointsYear, popedom, g.IsDefault},
		updateSQL: `UPDATE account_group SET name=?, status=?, sort=?,
 points_daily=?, points_week=?, points_month=?, points_year=?, popedom=?, is_default=? WHERE id=?`,
		updateArgs: []any{g.Name, g.Status, g.Sort, g.PointsDay, g.PointsWeek,
			g.PointsMonth, g.PointsYear, popedom, g.IsDefault, g.ID},
	})
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交会员组变更失败: %w", err)
	}
	return id, nil
}

/*
 * 这两条是**业务规则**，不是仓储故障，所以文案里不能带 `mysql:` 前缀。
 *
 * 后台的 errorText 会把 `mysql:` / `service:` 开头的串当成技术噪声，
 * 换成通用的「保存失败，请重试」——运营看不到真正的原因，
 * 只会反复点保存。规则类错误必须能原样显示给运营。
 */

// ErrGroupIsDefault 表示该组是「注册后默认归入」的组，不能删。
var ErrGroupIsDefault = errors.New("这是注册后默认归入的组，不能删除。换一个组当默认组之后再删")

// ErrNeedDefaultGroup 表示这次操作会让系统失去「注册默认组」。
//
// 文案要点：全局只有一个默认组，**打开新的会自动关掉旧的**，
// 所以不存在"先关掉再打开"的顺序——这里只要告诉运营去哪换。
var ErrNeedDefaultGroup = errors.New("这是当前唯一的注册默认组，不能关闭。要换默认组，去另一个组打开「注册后默认归入」，它会自动接管")

// ErrGroupNotEmpty 表示组里还有账号，删了这些账号会指向不存在的组。
var ErrGroupNotEmpty = errors.New("这个组里还有账号，先把他们移到别的组再删除")

// ErrGroupHasPlans 表示组下还挂着套餐（member_plan.group_id 指向它），不能删。
//
// 和上面两条一样是业务规则，文案必须是运营能直接照着做的一句话：
// 只说「有引用」他还得自己去找是哪几个套餐，所以点明去「价目表」把它们下架或改组。
var ErrGroupHasPlans = errors.New("这个组下还有套餐，删了它们会指向不存在的组：用户买完只有到期时间、没有会员权限。先去「价目表」把这些套餐下架，或改成别的组，再回来删")

// groupPlanRefsSQL 数组下仍然「算数」的套餐。
//
// 只数 published / draft：offline 已经是停售状态，删组不会让任何可售链路出问题；
// 把历史停售套餐也算进来，等于逼运营为了删一个组去逐条下架陈年套餐，
// 最后他只会放弃整理，把废组一直留着。
const groupPlanRefsSQL = `SELECT COUNT(*) FROM member_plan
 WHERE group_id = ? AND status IN ('published','draft')`

// planRefsError 把「组下还有几个套餐」翻译成能不能删（0 个才放行）。
//
// 单独拆成一个纯函数：删组要连库，但"该不该拒"这半句不该跟着库一起没法测。
func planRefsError(plans int) error {
	if plans <= 0 {
		return nil
	}
	// 用 %w 包住 sentinel：service 层靠 errors.Is 认出它是规则错误并原样上抛，
	// 文案里不能出现 mysql: 前缀，否则后台会换成「保存失败，请重试」。
	return fmt.Errorf("%w（当前 %d 个）", ErrGroupHasPlans, plans)
}

// AdminDeleteGroup 删除会员组。
//
// 三条拒绝规则：
//   - 组里还有账号：删了这些账号的 group_id 会指向不存在的组；
//   - 组下还有套餐（published / draft）：已上架的套餐仍指着它，删掉之后下单照样成功，
//     但 grantMembershipSQL 会写进一个不存在的 group_id——用户「到期时间有了、
//     会员组是空的」，权限位一条都不生效；
//   - 是「注册后默认归入」的组：删掉之后新用户没有归属，且后台无从判断该归到哪。
//     要换默认组，先去那个组把「注册后默认归入」选上——保存时会自动把
//     旧的清掉，然后再回来删这个。
func (r *AdminOpsRepo) AdminDeleteGroup(ctx context.Context, id int) error {
	var isDefault bool
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT is_default FROM account_group WHERE id = ?", id).Scan(&isDefault); err != nil {
		return fmt.Errorf("mysql: 查询会员组失败: %w", err)
	}
	if isDefault {
		return ErrGroupIsDefault
	}

	var n int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM account WHERE group_id = ? AND deleted_at IS NULL", id).Scan(&n); err != nil {
		return fmt.Errorf("mysql: 统计组内账号失败: %w", err)
	}
	if n > 0 {
		// 业务规则文案，不带 mysql: 前缀，否则后台会替换成「保存失败，请重试」。
		// 用 %w 包住 sentinel：service 层要能 errors.Is 认出它是规则错误并原样上抛。
		return fmt.Errorf("%w（当前 %d 个）", ErrGroupNotEmpty, n)
	}

	var plans int
	if err := r.db.db.QueryRowContext(ctx, groupPlanRefsSQL, id).Scan(&plans); err != nil {
		return fmt.Errorf("mysql: 统计组内套餐失败: %w", err)
	}
	if err := planRefsError(plans); err != nil {
		return err
	}
	if _, err := r.db.db.ExecContext(ctx,
		"DELETE FROM account_group WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除会员组失败: %w", err)
	}
	return nil
}
