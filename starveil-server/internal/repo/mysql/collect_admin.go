package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 采集源与任务历史（对齐 mac_api + 自建 collect_job）。

// CollectSourceRow 是采集源。
type CollectSourceRow struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	APIURL  string `json:"api_url"`
	APIType int    `json:"api_type"`
	APIMid  int    `json:"api_mid"`
	Cjflag  string `json:"cjflag"`
	Sort    int    `json:"sort"`
	Status  string `json:"status"`
}

// ListCollectSources 返回全部采集源。
//
//nolint:dupl // 与其它列表 scan 同形，抽泛型会让列映射更难核对
func (r *AdminOpsRepo) ListCollectSources(ctx context.Context) ([]CollectSourceRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, name, api_url, api_type, api_mid, cjflag, sort, status
FROM collect_source ORDER BY sort, id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询采集源失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CollectSourceRow, 0, 8)
	for rows.Next() {
		var s CollectSourceRow
		if err := rows.Scan(&s.ID, &s.Name, &s.APIURL, &s.APIType, &s.APIMid, &s.Cjflag, &s.Sort, &s.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描采集源失败: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SaveCollectSource 新增或更新采集源。
func (r *AdminOpsRepo) SaveCollectSource(ctx context.Context, s CollectSourceRow) (int, error) {
	if s.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, `INSERT INTO collect_source
 (name, api_url, api_type, api_mid, cjflag, sort, status) VALUES (?,?,?,?,?,?,?)`,
			s.Name, s.APIURL, s.APIType, s.APIMid, s.Cjflag, s.Sort, s.Status)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增采集源失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE collect_source SET name=?, api_url=?,
 api_type=?, api_mid=?, cjflag=?, sort=?, status=? WHERE id=?`,
		s.Name, s.APIURL, s.APIType, s.APIMid, s.Cjflag, s.Sort, s.Status, s.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新采集源失败: %w", err)
	}
	return s.ID, nil
}

// DeleteCollectSource 删除采集源。
func (r *AdminOpsRepo) DeleteCollectSource(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM collect_source WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除采集源失败: %w", err)
	}
	return nil
}

// CollectSourceURL 按 id 取源地址（入队时用）。
func (r *AdminOpsRepo) CollectSourceURL(ctx context.Context, id int) (string, error) {
	var url string
	err := r.db.db.QueryRowContext(ctx,
		"SELECT api_url FROM collect_source WHERE id = ?", id).Scan(&url)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("mysql: 查询采集源失败: %w", err)
	}
	return url, nil
}

// CollectJobRow 是任务历史。
type CollectJobRow struct {
	ID         int64  `json:"id"`
	SourceID   int    `json:"source_id"`
	SourceURL  string `json:"source_url"`
	Pages      int    `json:"pages"`
	Imported   int    `json:"imported"`
	Attempts   int    `json:"attempts"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
}

// CreateCollectJob 建任务记录，返回 id。
func (r *AdminOpsRepo) CreateCollectJob(ctx context.Context, sourceID int, sourceURL string, pages int) (int64, error) {
	res, err := r.db.db.ExecContext(ctx, `INSERT INTO collect_job
 (source_id, source_url, pages, status, started_at) VALUES (?,?,?, 'running', NOW(3))`,
		sourceID, sourceURL, pages)
	if err != nil {
		return 0, fmt.Errorf("mysql: 建采集任务失败: %w", err)
	}
	return res.LastInsertId()
}

// FinishCollectJob 落任务结果。
func (r *AdminOpsRepo) FinishCollectJob(ctx context.Context, id int64, imported, attempts int, status, errText string) error {
	if len(errText) > 500 {
		errText = errText[:500]
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE collect_job SET imported=?, attempts=?,
 status=?, error=?, finished_at=NOW(3) WHERE id=?`, imported, attempts, status, errText, id); err != nil {
		return fmt.Errorf("mysql: 更新采集任务失败: %w", err)
	}
	return nil
}

// ListCollectJobs 返回最近任务。
func (r *AdminOpsRepo) ListCollectJobs(ctx context.Context, limit int) ([]CollectJobRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, source_id, source_url, pages, imported, attempts,
 status, error, COALESCE(DATE_FORMAT(started_at,'%Y-%m-%d %H:%i'),''),
 COALESCE(DATE_FORMAT(finished_at,'%Y-%m-%d %H:%i'),'')
FROM collect_job ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询采集任务失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CollectJobRow, 0, limit)
	for rows.Next() {
		var j CollectJobRow
		if err := rows.Scan(&j.ID, &j.SourceID, &j.SourceURL, &j.Pages, &j.Imported, &j.Attempts,
			&j.Status, &j.Error, &j.StartedAt, &j.FinishedAt); err != nil {
			return nil, fmt.Errorf("mysql: 扫描采集任务失败: %w", err)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
