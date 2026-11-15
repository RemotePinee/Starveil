package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 定时任务数据访问。

// CronRow 是后台配置的一条定时任务。
type CronRow struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Action     string `json:"action"`
	Expr       string `json:"cron_expr"`
	Params     string `json:"params"`
	Enabled    bool   `json:"enabled"`
	LastRunAt  string `json:"last_run_at"`
	LastResult string `json:"last_result"`
	RunCount   int    `json:"run_count"`
}

// ListCron 返回全部定时任务。
func (r *AdminOpsRepo) ListCron(ctx context.Context) ([]CronRow, error) {
	return r.queryCron(ctx, `SELECT id, name, action, cron_expr, params, enabled,
 COALESCE(DATE_FORMAT(last_run_at,'%Y-%m-%d %H:%i'),''), last_result, run_count
FROM cron_task ORDER BY id`)
}

// queryCron 执行一条 cron_task 查询并扫描。
func (r *AdminOpsRepo) queryCron(ctx context.Context, sqlText string) ([]CronRow, error) {
	rows, err := r.db.db.QueryContext(ctx, sqlText)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询定时任务失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CronRow, 0, 8)
	for rows.Next() {
		var c CronRow
		if err := rows.Scan(&c.ID, &c.Name, &c.Action, &c.Expr, &c.Params, &c.Enabled,
			&c.LastRunAt, &c.LastResult, &c.RunCount); err != nil {
			return nil, fmt.Errorf("mysql: 扫描定时任务失败: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaveCron 新增或更新定时任务。
func (r *AdminOpsRepo) SaveCron(ctx context.Context, c CronRow) (int, error) {
	if c.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, `INSERT INTO cron_task
 (name, action, cron_expr, params, enabled) VALUES (?,?,?,?,?)`,
			c.Name, c.Action, c.Expr, c.Params, c.Enabled)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增定时任务失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE cron_task SET name=?, action=?, cron_expr=?,
 params=?, enabled=? WHERE id=?`, c.Name, c.Action, c.Expr, c.Params, c.Enabled, c.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新定时任务失败: %w", err)
	}
	return c.ID, nil
}

// DeleteCron 删除定时任务。
func (r *AdminOpsRepo) DeleteCron(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM cron_task WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除定时任务失败: %w", err)
	}
	return nil
}

// GetCron 按 id 取任务（手动执行用）。
func (r *AdminOpsRepo) GetCron(ctx context.Context, id int) (CronRow, error) {
	var c CronRow
	err := r.db.db.QueryRowContext(ctx, `SELECT id, name, action, cron_expr, params, enabled,
 COALESCE(DATE_FORMAT(last_run_at,'%Y-%m-%d %H:%i'),''), last_result, run_count
FROM cron_task WHERE id = ?`, id).
		Scan(&c.ID, &c.Name, &c.Action, &c.Expr, &c.Params, &c.Enabled, &c.LastRunAt, &c.LastResult, &c.RunCount)
	if errors.Is(err, sql.ErrNoRows) {
		return CronRow{}, ErrNotFound
	}
	if err != nil {
		return CronRow{}, fmt.Errorf("mysql: 查询定时任务失败: %w", err)
	}
	return c, nil
}

// EnabledCron 返回启用的任务（调度器每分钟取一次）。
func (r *AdminOpsRepo) EnabledCron(ctx context.Context) ([]CronRow, error) {
	return r.queryCron(ctx, `SELECT id, name, action, cron_expr, params, enabled,
 COALESCE(DATE_FORMAT(last_run_at,'%Y-%m-%d %H:%i'),''), last_result, run_count
FROM cron_task WHERE enabled = 1 ORDER BY id`)
}

// MarkCronRun 记录执行结果。
func (r *AdminOpsRepo) MarkCronRun(ctx context.Context, id int, result string, at time.Time) error {
	if len(result) > 255 {
		result = result[:255]
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE cron_task SET last_run_at = ?, last_result = ?,
 run_count = run_count + 1 WHERE id = ?`, at, result, id); err != nil {
		return fmt.Errorf("mysql: 记录定时任务失败: %w", err)
	}
	return nil
}
