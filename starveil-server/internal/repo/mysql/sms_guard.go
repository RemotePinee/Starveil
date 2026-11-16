package mysql

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 验证码防爆破策略：5 次失败即作废，并把号码拉黑 15 分钟。
//
// 阈值与后台登录（admin.MaxFailures / FailWindow）对齐：短信码只有 6 位、
// 有效期 5 分钟，5 次尝试成功概率不到 0.0005%，而正常人一次就输对。
const (
	// SmsMaxAttempts 是单个验证码允许的失败次数。
	SmsMaxAttempts = 5
	// SmsBlockFor 是被爆破号码的拉黑时长。
	SmsBlockFor = 15 * time.Minute
)

// ErrSmsBlocked 表示手机号因验证码爆破被临时拉黑。
var ErrSmsBlocked = errors.New("mysql: 手机号已被临时拉黑")

// SmsBlocked 报告号码是否在拉黑期内。
func (r *AccountRepo) SmsBlocked(ctx context.Context, phone string) (bool, error) {
	var until time.Time
	err := r.db.db.QueryRowContext(ctx,
		"SELECT blocked_until FROM sms_block WHERE phone = ?", phone).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mysql: 查询短信拉黑状态失败: %w", err)
	}
	return time.Now().Before(until), nil
}

// VerifySmsCodeGuarded 校验验证码：失败要计数，超限作废该码并拉黑号码。
//
// 与 VerifySmsCode 唯一的不同是"失败也有后果"：原实现查不到匹配就返回 false，
// 攻击者可以在有效期内无限试探，撞中一次 FindPass 就完成账号接管。
// 这里失败 +1、到阈值作废该码，再拉黑号码，把"作废 → 重发 → 再爆破"也挡住。
func (r *AccountRepo) VerifySmsCodeGuarded(
	ctx context.Context, phone, purpose, code string,
) (bool, error) {
	blocked, err := r.SmsBlocked(ctx, phone)
	if err != nil {
		return false, err
	}
	if blocked {
		return false, ErrSmsBlocked
	}
	var (
		id       int64
		stored   string
		attempts int
	)
	err = r.db.db.QueryRowContext(ctx, `SELECT id, code_hash, attempts FROM sms_code
 WHERE phone = ? AND purpose = ? AND used_at IS NULL AND invalidated_at IS NULL AND expires_at > NOW(3)
 ORDER BY id DESC LIMIT 1`, phone, purpose).Scan(&id, &stored, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		// 没有可用码就没有可记的失败对象：码已过期或已作废，
		// 此时重试无法穷举任何东西，计数只会误伤正常用户。
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mysql: 校验验证码失败: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(hashCode(code)), []byte(stored)) == 1 {
		return true, r.markSmsUsed(ctx, id)
	}
	return false, r.recordSmsFailure(ctx, id, phone, attempts)
}

// markSmsUsed 标记验证码已用，保证一码一次。
func (r *AccountRepo) markSmsUsed(ctx context.Context, id int64) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE sms_code SET used_at = NOW(3) WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 标记验证码已用失败: %w", err)
	}
	return nil
}

// recordSmsFailure 记一次失败；达到阈值时同一条语句把码作废，再拉黑号码。
func (r *AccountRepo) recordSmsFailure(
	ctx context.Context, codeID int64, phone string, attempts int,
) error {
	next := attempts + 1
	if _, err := r.db.db.ExecContext(ctx, `UPDATE sms_code
 SET attempts = ?, invalidated_at = CASE WHEN ? >= ? THEN NOW(3) ELSE invalidated_at END
 WHERE id = ?`, next, next, SmsMaxAttempts, codeID); err != nil {
		return fmt.Errorf("mysql: 记录验证码失败次数失败: %w", err)
	}
	if next < SmsMaxAttempts {
		return nil
	}
	return r.BlockSmsPhone(ctx, phone)
}

// BlockSmsPhone 拉黑号码。
//
// 拉黑而不是"只作废当前码"：验证码爆破成功一次就是账号接管，
// 代价必须明显高于正常用户手误输错，否则攻击者重发一次就能接着试。
func (r *AccountRepo) BlockSmsPhone(ctx context.Context, phone string) error {
	until := time.Now().Add(SmsBlockFor)
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO sms_block (phone, blocked_until, reason)
 VALUES (?, ?, 'sms_bruteforce')
 ON DUPLICATE KEY UPDATE blocked_until = GREATEST(blocked_until, VALUES(blocked_until)),
   reason = VALUES(reason)`, phone, until); err != nil {
		return fmt.Errorf("mysql: 拉黑手机号失败: %w", err)
	}
	return nil
}

// DistinctSmsIPs 统计窗口内向同一号码请求过验证码的不同 IP 数。
//
// 用来发现"换号轰炸"的镜像手法：只盯发送次数的话，攻击者给同一批号码
// 换着 IP 轮询就能把单号日限额用满；不同 IP 集中打一个号码也该告警。
func (r *AccountRepo) DistinctSmsIPs(ctx context.Context, phone string, since time.Time) (int, error) {
	var n int
	if err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT ip) FROM sms_code
 WHERE phone = ? AND created_at >= ? AND ip <> ''`, phone, since).Scan(&n); err != nil {
		return 0, fmt.Errorf("mysql: 统计短信来源 IP 失败: %w", err)
	}
	return n, nil
}
