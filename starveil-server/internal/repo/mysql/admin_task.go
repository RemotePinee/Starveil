package mysql

import (
	"context"
	"fmt"
	"time"
)

// TaskAdminRow 是后台积分任务配置行（映射 task 表并汇总当日完成/领取人数）。
type TaskAdminRow struct {
	ID             int    `json:"id"`
	Name           string `json:"task_name"`
	Type           int    `json:"task_type"`
	Action         string `json:"task_action"`
	Icon           string `json:"task_icon"`
	Desc           string `json:"task_desc"`
	Points         int    `json:"task_points"`
	Target         int    `json:"task_target"`
	Sort           int    `json:"task_sort"`
	Status         int    `json:"task_status"`
	TodayCompleted int    `json:"today_completed"`
	TodayClaimed   int    `json:"today_claimed"`
}

const (
	adminTaskListSQL = `SELECT t.task_id, t.task_name, t.task_type, t.task_action,
 COALESCE(t.task_icon,''), t.task_desc, t.task_points, t.task_target, t.task_sort, t.task_status,
 COALESCE(SUM(CASE WHEN l.log_progress >= t.task_target THEN 1 ELSE 0 END), 0),
 COALESCE(SUM(CASE WHEN l.log_claim_time > 0 THEN 1 ELSE 0 END), 0)
FROM task t
LEFT JOIN task_log l ON l.task_id = t.task_id AND l.log_date = ?
GROUP BY t.task_id, t.task_name, t.task_type, t.task_action,
 t.task_icon, t.task_desc, t.task_points, t.task_target, t.task_sort, t.task_status
ORDER BY t.task_sort ASC, t.task_id ASC`

	adminTaskInsertSQL = `INSERT INTO task
 (task_name, task_type, task_action, task_icon, task_desc, task_points, task_target, task_sort, task_status)
 VALUES (?,?,?,?,?,?,?,?,?)`

	adminTaskUpdateSQL = `UPDATE task SET task_name=?, task_type=?, task_action=?, task_icon=?,
 task_desc=?, task_points=?, task_target=?, task_sort=?, task_status=? WHERE task_id=?`
)

// AdminListTasks 返回全部积分任务及其当日完成/领取统计。
func (r *AdminOpsRepo) AdminListTasks(ctx context.Context, day string) ([]TaskAdminRow, error) {
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}
	rows, err := r.db.db.QueryContext(ctx, adminTaskListSQL, day)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询积分任务失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]TaskAdminRow, 0, 8)
	for rows.Next() {
		var t TaskAdminRow
		if err := rows.Scan(&t.ID, &t.Name, &t.Type, &t.Action, &t.Icon, &t.Desc,
			&t.Points, &t.Target, &t.Sort, &t.Status, &t.TodayCompleted, &t.TodayClaimed); err != nil {
			return nil, fmt.Errorf("mysql: 扫描积分任务失败: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AdminSaveTask 新增或更新一条积分任务配置。
func (r *AdminOpsRepo) AdminSaveTask(ctx context.Context, t TaskAdminRow) (int, error) {
	return upsertRow(ctx, r.db.db, t.ID, upsertSpec{
		noun:      "积分任务",
		insertSQL: adminTaskInsertSQL,
		insertArgs: []any{t.Name, t.Type, t.Action, t.Icon, t.Desc,
			t.Points, t.Target, t.Sort, t.Status},
		updateSQL: adminTaskUpdateSQL,
		updateArgs: []any{t.Name, t.Type, t.Action, t.Icon, t.Desc,
			t.Points, t.Target, t.Sort, t.Status, t.ID},
	})
}

// AdminSetTaskStatus 启用或停用积分任务。
func (r *AdminOpsRepo) AdminSetTaskStatus(ctx context.Context, id, status int) (int, error) {
	return r.updateStatusBatch(ctx, statusBatch{
		Table: "task", IDCol: "task_id", SetCol: "task_status", Status: status,
	}, []int64{int64(id)})
}

// AdminDeleteTask 删除积分任务。
func (r *AdminOpsRepo) AdminDeleteTask(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM task WHERE task_id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除积分任务失败: %w", err)
	}
	return nil
}
