package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 任务中心数据访问：对齐 mac_task / mac_task_log。

// TaskDef 是任务定义。
type TaskDef struct {
	ID     int    `json:"task_id"`
	Name   string `json:"task_name"`
	Type   int    `json:"task_type"`
	Action string `json:"task_action"`
	Icon   string `json:"task_icon"`
	Desc   string `json:"task_desc"`
	Points int    `json:"task_points"`
	Target int    `json:"task_target"`
	Sort   int    `json:"task_sort"`
}

// TaskProgress 是某账号当天的任务进度。
type TaskProgress struct {
	TaskID   int    `json:"task_id"`
	Progress int    `json:"progress"`
	Status   int    `json:"status"`
	Points   int    `json:"points"`
	Claimed  bool   `json:"claimed"`
	Date     string `json:"date"`
}

// ListTasks 返回启用中的任务。
//
//nolint:dupl // 与其它列表 scan 同形，见 admin_catalog.go 的说明
func (r *AccountRepo) ListTasks(ctx context.Context) ([]TaskDef, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT task_id, task_name, task_type, task_action,
 COALESCE(task_icon,''), task_desc, task_points, task_target, task_sort
FROM task WHERE task_status = 1 ORDER BY task_sort, task_id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询任务失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]TaskDef, 0, 8)
	for rows.Next() {
		var t TaskDef
		if err := rows.Scan(&t.ID, &t.Name, &t.Type, &t.Action, &t.Icon, &t.Desc,
			&t.Points, &t.Target, &t.Sort); err != nil {
			return nil, fmt.Errorf("mysql: 扫描任务失败: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TaskProgressToday 取账号当天全部任务进度。
func (r *AccountRepo) TaskProgressToday(ctx context.Context, accountID int64, day string) (map[int]TaskProgress, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT task_id, log_progress, log_status, log_points, log_claim_time
FROM task_log WHERE user_id = ? AND log_date = ?`, accountID, day)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询任务进度失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[int]TaskProgress, 8)
	for rows.Next() {
		var p TaskProgress
		var claimTime int64
		if err := rows.Scan(&p.TaskID, &p.Progress, &p.Status, &p.Points, &claimTime); err != nil {
			return nil, fmt.Errorf("mysql: 扫描任务进度失败: %w", err)
		}
		p.Claimed = claimTime > 0
		p.Date = day
		out[p.TaskID] = p
	}
	return out, rows.Err()
}

// SetTaskProgress 写入/更新当天进度（进度只增不减）。
func (r *AccountRepo) SetTaskProgress(ctx context.Context, accountID int64, taskID int, action string, progress int, day string) error {
	now := time.Now().Unix()
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO task_log
 (user_id, task_id, task_action, log_progress, log_status, log_date, log_time)
 VALUES (?,?,?,?,0,?,?)
 ON DUPLICATE KEY UPDATE log_progress = GREATEST(log_progress, VALUES(log_progress)), log_time = VALUES(log_time)`,
		accountID, taskID, action, progress, day, now); err != nil {
		return fmt.Errorf("mysql: 写任务进度失败: %w", err)
	}
	return nil
}

// ClaimTask 领取任务奖励：状态位与积分同事务，保证一天只发一次。
func (r *AccountRepo) ClaimTask(ctx context.Context, accountID int64, taskID, points int, day string) (bool, float64, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		status   int
		claimAt  int64
		progress int
		target   int
	)
	err = tx.QueryRowContext(ctx, `SELECT l.log_status, l.log_claim_time, l.log_progress, t.task_target
FROM task_log l JOIN task t ON t.task_id = l.task_id
WHERE l.user_id = ? AND l.task_id = ? AND l.log_date = ? FOR UPDATE`,
		accountID, taskID, day).Scan(&status, &claimAt, &progress, &target)
	if errors.Is(err, sql.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, fmt.Errorf("mysql: 读取任务进度失败: %w", err)
	}
	if claimAt > 0 {
		return false, 0, nil
	}
	if progress < target {
		return false, 0, nil
	}

	balance, err := claimTx(ctx, tx, accountID, taskID, points, day)
	if err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, fmt.Errorf("mysql: 提交任务奖励失败: %w", err)
	}
	return true, balance, nil
}

// claimTx 在事务内标记任务已领并加积分。
func claimTx(ctx context.Context, tx *sql.Tx, accountID int64, taskID, points int, day string) (float64, error) {
	if _, err := tx.ExecContext(ctx, "UPDATE task_log SET log_status = 1, log_points = ?, log_claim_time = ? "+
		"WHERE user_id = ? AND task_id = ? AND log_date = ?",
		points, time.Now().Unix(), accountID, taskID, day); err != nil {
		return 0, fmt.Errorf("mysql: 更新任务状态失败: %w", err)
	}
	// ref 必须带 task_id：同一天领两个不同任务的奖励，只按日期做 ref 会撞 uk_award(account_id, reason, ref)，
	// 第二个任务会被判成"已发过"。
	return addPointsTx(ctx, tx, pointsDelta{
		accountID: accountID, delta: float64(points), reason: "task",
		ref: fmt.Sprintf("%s:%d", day, taskID),
	})
}
