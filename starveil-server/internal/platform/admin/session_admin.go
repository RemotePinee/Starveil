package admin

import (
	"context"
	"errors"
)

// AdminByIDStore 是按 id 取账号的附加能力（whoami / 真实操作人）。
// 与 TOTPStore 一样单独声明：内存测试实现不必为了一个只读接口补方法。
type AdminByIDStore interface {
	AdminByID(ctx context.Context, id int) (AdminUser, error)
}

// SessionAdmin 返回会话所属管理员（含用户名），供 whoami 与写操作取真实操作人。
func (a *Auth) SessionAdmin(ctx context.Context, raw string) (AdminUser, error) {
	id, err := a.SessionAdminID(ctx, raw)
	if err != nil {
		return AdminUser{}, err
	}
	if id == 0 {
		return AdminUser{}, ErrUnauthorized
	}
	store, ok := a.store.(AdminByIDStore)
	if !ok {
		return AdminUser{}, errors.New("admin: 存储不支持按 id 取管理员")
	}
	return store.AdminByID(ctx, id)
}
