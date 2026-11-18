package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 改用户组前的前置校验：后台只允许把用户改到"存在且已上架"的会员组。
//
// 为什么单独一个文件：本包的 admin_manage.go 已经贴着 450 行的单文件硬上限
// （tools/gate 的 filesize 闸门），这段校验也放不进去；放进按业务域命名的
// reconcile_diff.go 又会让"会员组"和"对账"两件事混在一个文件里。

// adminGroupPublishedSQL 只认 status='published'。
//
// 用白名单而不是 status <> 'offline'：account_group 的 status 是字符串，
// 将来加 archived/disabled 之类的取值时，白名单天然把它们当"不可用"，
// 不会因为漏改一处判断就把用户改到一个运营看不见的组里。
const adminGroupPublishedSQL = `SELECT id FROM account_group WHERE id = ? AND status = 'published'`

// AdminGroupIsPublished 判断会员组是否存在且已上架；不存在与已下架同答"不可用"。
//
// 调用方（service.UpdateUser）只需要"能不能改成这个组"，不需要知道是删了还是下线了，
// 所以这里不把两种情况拆成两个返回值：拆了会让上层多一条没有处置差异的分支。
//
// 查不到行返回 (false, nil) 而不是 error：这是正常的业务结论，报成 error 会被
// handler 归到 failInternal 的「服务异常」，运营看到的是 9500 而不是那句能指导操作的提示。
func (r *AdminOpsRepo) AdminGroupIsPublished(ctx context.Context, groupID int) (bool, error) {
	if groupID <= 0 {
		// 0 是"降级成普通用户"，没有组要校验；负数在 service 层已被拒。
		return false, nil
	}
	var id int
	err := r.db.db.QueryRowContext(ctx, adminGroupPublishedSQL, groupID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mysql: 查询会员组状态失败: %w", err)
	}
	return true, nil
}
