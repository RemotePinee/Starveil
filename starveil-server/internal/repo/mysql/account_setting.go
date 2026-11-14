package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// SettingInt 读取一个整数配置项，缺失或非法时返回默认值。
//
// 账号域只需要少量配置（签到积分、观看奖励步长），单独加这个小方法，
// 避免让账号服务依赖整个首页配置服务。
func (r *AccountRepo) SettingInt(ctx context.Context, key string, def int) (int, error) {
	var raw string
	err := r.db.db.QueryRowContext(ctx,
		"SELECT value FROM setting WHERE key_name = ?", key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	if err != nil {
		return def, fmt.Errorf("mysql: 读取配置 %s 失败: %w", key, err)
	}
	v, convErr := strconv.Atoi(strings.TrimSpace(raw))
	if convErr != nil {
		return def, nil
	}
	return v, nil
}
