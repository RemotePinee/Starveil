package mysql

import (
	"context"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
)

// 会话盐轮换。
//
// 客户端的登录态是 `user_check = md5(session_salt-用户名-id-)` 的 cookie，
// 服务端没有会话表可删，所以"吊销"只能靠换盐：盐一变，所有用旧盐算出的
// user_check 立刻校验失败，等价于把该账号的全部设备踢下线。
// 这也是改密 / 登出唯一能做到的服务端吊销手段。

// RotateSessionSalt 轮换会话盐（登出、封禁等需要踢下线的场景）。
func (r *AccountRepo) RotateSessionSalt(ctx context.Context, accountID int64) error {
	salt, err := account.SessionSalt()
	if err != nil {
		return fmt.Errorf("mysql: 生成会话盐失败: %w", err)
	}
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE account SET session_salt = ? WHERE id = ? AND deleted_at IS NULL",
		salt, accountID); err != nil {
		return fmt.Errorf("mysql: 轮换会话盐失败: %w", err)
	}
	return nil
}

// ResetPasswordRotatingSalt 用验证码重置口令，并同一条语句轮换会话盐。
//
// 为什么必须一条 UPDATE：分成"改口令"和"换盐"两步时，中间失败会留下
// "口令已变、旧 cookie 仍有效"的状态——被盗 cookie 的攻击者还挂在线上。
// 一条语句保证改密与踢下线同时生效。
func (r *AccountRepo) ResetPasswordRotatingSalt(
	ctx context.Context, phone, hash string,
) (int64, error) {
	salt, err := account.SessionSalt()
	if err != nil {
		return 0, fmt.Errorf("mysql: 生成会话盐失败: %w", err)
	}
	res, err := r.db.db.ExecContext(ctx, `UPDATE account
 SET password_hash = ?, session_salt = ? WHERE phone = ? AND deleted_at IS NULL`,
		hash, salt, phone)
	if err != nil {
		return 0, fmt.Errorf("mysql: 重置口令失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取改密结果失败: %w", err)
	}
	if n == 0 {
		return 0, ErrNotFound
	}
	return n, nil
}
