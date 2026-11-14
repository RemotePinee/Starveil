// Package account 是账号域的纯逻辑：口令哈希、会话 cookie 兼容、账号模型。
//
// 不 import database/sql 与 net/http：这些规则要能被单测直接覆盖，
// 也要能被将来的迁移脚本复用（例如把旧 md5 口令批量升级）。
package account

import "time"

// Status 是账号状态。
type Status string

const (
	// StatusActive 正常。
	StatusActive Status = "active"
	// StatusBanned 封禁：能登录但受限，业务层按需拦。
	StatusBanned Status = "banned"
	// StatusDeleted 软删。
	StatusDeleted Status = "deleted"
)

// Account 是对外暴露的账号视图（不含口令与盐）。
type Account struct {
	ID        int64
	GroupID   int
	Username  string
	Nickname  string
	Avatar    string
	Email     string
	Phone     string
	Status    Status
	Points    float64
	ExpiresAt time.Time
	IsVIP     bool
	CreatedAt time.Time
}

// Credentials 是登录所需的最小字段集合。
//
// PasswordHash 与 SessionSalt 只在登录/签发 cookie 时用，
// 不随任何 API 响应下发。
type Credentials struct {
	ID           int64
	Username     string
	PasswordHash string
	SessionSalt  string
	Status       Status
	GroupID      int
	ExpiresAt    time.Time
}

// IsVIP 判断会员是否在有效期内（组 id > 0 且未过期）。
//
// 与旧逻辑一致：只看 group_id 与到期时间，不看积分。
func IsVIP(groupID int, expiresAt time.Time, now time.Time) bool {
	if groupID <= 0 {
		return false
	}
	return expiresAt.After(now)
}
