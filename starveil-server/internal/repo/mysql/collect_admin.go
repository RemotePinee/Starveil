package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 采集源与任务历史（对齐 mac_api + 自建 collect_job）。

// CollectSourceRow 是采集源，字段对齐苹果CMS 的 mac_collect。
type CollectSourceRow struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	// APIURL 是**完整采集地址**（含 api.php/provide/vod/ 与 ?key=），
	// 不是"根地址"：代码只往它后面追加参数，不拼路径。
	APIURL string `json:"api_url"`
	// APIType 对齐 collect_type：0 自动 / 1 XML / 2 JSON。
	APIType int `json:"api_type"`
	// APIMid 资源类型：1 视频 / 2 文章 / 8 演员 / 9 角色 / 11 网站，当前只实现 1。
	APIMid int `json:"api_mid"`
	// Cjflag 是绑定键前缀，由 md5(api_url) 自动算出，运营不可编辑。
	Cjflag string `json:"cjflag"`
	// CollectParam 原样拼在请求末尾，如 &ct=1。
	CollectParam string `json:"collect_param"`
	// FilterType 数据操作：1 新增+更新 / 2 仅新增 / 3 仅更新。
	FilterType int `json:"filter_type"`
	// FilterFrom 只保留这些播放器代码（逗号分隔）；空表示不过滤。
	FilterFrom string `json:"filter_from"`
	// SyncPic 同步图片：1 跟随全局 / 2 开启 / 3 关闭。
	SyncPic int    `json:"sync_pic"`
	Sort    int    `json:"sort"`
	Status  string `json:"status"`
}

// ListCollectSources 返回全部采集源。
func (r *AdminOpsRepo) ListCollectSources(ctx context.Context) ([]CollectSourceRow, error) {
	const q = `SELECT id, name, api_url, api_type, api_mid, cjflag,
 collect_param, filter_type, filter_from, sync_pic, sort, status
FROM collect_source ORDER BY sort, id`
	return queryRows(ctx, r.db.db, q, "采集源", scanCollectSource)
}

// scanCollectSource 把一行 collect_source 映射成 CollectSourceRow。
func scanCollectSource(rows *sql.Rows) (CollectSourceRow, error) {
	var s CollectSourceRow
	if err := rows.Scan(&s.ID, &s.Name, &s.APIURL, &s.APIType, &s.APIMid,
		&s.Cjflag, &s.CollectParam, &s.FilterType, &s.FilterFrom, &s.SyncPic,
		&s.Sort, &s.Status); err != nil {
		return CollectSourceRow{}, fmt.Errorf("mysql: 扫描采集源失败: %w", err)
	}
	return s, nil
}

// SaveCollectSource 新增或更新采集源。
func (r *AdminOpsRepo) SaveCollectSource(ctx context.Context, s CollectSourceRow) (int, error) {
	return upsertRow(ctx, r.db.db, s.ID, upsertSpec{
		noun: "采集源",
		insertSQL: `INSERT INTO collect_source
 (name, api_url, api_type, api_mid, cjflag, collect_param, filter_type, filter_from, sync_pic, sort, status)
 VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		insertArgs: []any{s.Name, s.APIURL, s.APIType, s.APIMid, s.Cjflag,
			s.CollectParam, s.FilterType, s.FilterFrom, s.SyncPic, s.Sort, s.Status},
		updateSQL: `UPDATE collect_source SET name=?, api_url=?,
 api_type=?, api_mid=?, cjflag=?, collect_param=?, filter_type=?, filter_from=?, sync_pic=?, sort=?, status=?
 WHERE id=?`,
		updateArgs: []any{s.Name, s.APIURL, s.APIType, s.APIMid, s.Cjflag,
			s.CollectParam, s.FilterType, s.FilterFrom, s.SyncPic, s.Sort, s.Status, s.ID},
	})
}

// DeleteCollectSource 删除采集源，同时清理该源遗留的断点续采槽位。
func (r *AdminOpsRepo) DeleteCollectSource(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM collect_source WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除采集源失败: %w", err)
	}
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM collect_checkpoint WHERE source_id = ?", id); err != nil {
		return fmt.Errorf("mysql: 清理采集源断点失败: %w", err)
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

// CollectSourceBrief 入队时把地址、接口类型、附加参数一次取回。
//
// 只取 url 的话，Job 里的 APIType 永远是 0（自动），每次采集都要先试 XML
// 再回退 JSON——白白多一次请求，慢源上能多等十几秒。
func (r *AdminOpsRepo) CollectSourceBrief(ctx context.Context, id int) (CollectSourceBrief, error) {
	var out CollectSourceBrief
	err := r.db.db.QueryRowContext(ctx,
		"SELECT api_url, api_type, collect_param FROM collect_source WHERE id = ?", id).
		Scan(&out.URL, &out.APIType, &out.Param)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, fmt.Errorf("mysql: 查询采集源失败: %w", err)
	}
	return out, nil
}

// CollectSourceBrief 是入队需要的最小字段集。
type CollectSourceBrief struct {
	URL     string
	APIType int
	Param   string
}

// CollectJobSpec 是新建采集任务时要落库的完整参数快照（断点续采靠它恢复条件）。
type CollectJobSpec struct {
	SourceID     int
	SourceURL    string
	PageFrom     int
	PageLimit    int
	Pages        int
	RecentHours  int
	Keyword      string
	SourceTypeID int
	APIType      int
	CollectParam string
	IDsJSON      string
}

// CollectJobRow 是任务历史。
type CollectJobRow struct {
	ID         int64  `json:"id"`
	SourceID   int    `json:"source_id"`
	SourceURL  string `json:"source_url"`
	Pages      int    `json:"pages"`
	Imported   int    `json:"imported"`
	Updated    int    `json:"updated"`
	Skipped    int    `json:"skipped"`
	Attempts   int    `json:"attempts"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	// PagesDone / NextPage / HeartbeatAt 是运行期状态：每翻一页回写一次，
	// 页面与断点续采都以此为准。
	PagesDone    int    `json:"pages_done"`
	NextPage     int    `json:"next_page"`
	PageFrom     int    `json:"page_from"`
	PageLimit    int    `json:"page_limit"`
	RecentHours  int    `json:"recent_hours"`
	Keyword      string `json:"keyword"`
	SourceTypeID int    `json:"source_type_id"`
	APIType      int    `json:"api_type"`
	CollectParam string `json:"collect_param"`
	IDsJSON      string `json:"ids_json,omitempty"`
	HeartbeatAt  string `json:"heartbeat_at"`
}

// CreateCollectJob 建任务记录，返回 id。
func (r *AdminOpsRepo) CreateCollectJob(ctx context.Context, in CollectJobSpec) (int64, error) {
	from := max(in.PageFrom, 1)
	res, err := r.db.db.ExecContext(ctx, `INSERT INTO collect_job
 (source_id, source_url, pages, page_from, page_limit, next_page, recent_hours,
  keyword, source_type_id, api_type, collect_param, ids_json, status, started_at)
 VALUES (?,?,?,?,?,?,?,?,?,?,?,?, 'running', NOW(3))`,
		in.SourceID, in.SourceURL, in.Pages, from, in.PageLimit, from, in.RecentHours,
		in.Keyword, in.SourceTypeID, in.APIType, in.CollectParam, in.IDsJSON)
	if err != nil {
		return 0, fmt.Errorf("mysql: 建采集任务失败: %w", err)
	}
	return res.LastInsertId()
}

// CollectJobOutcome 是任务结束/中断时落库的计数与终态。
type CollectJobOutcome struct {
	Imported int
	Updated  int
	Skipped  int
	Attempts int
	Status   string
	ErrText  string
}

// FinishCollectJob 落任务结果。
func (r *AdminOpsRepo) FinishCollectJob(ctx context.Context, id int64, in CollectJobOutcome) error {
	errText := in.ErrText
	if len(errText) > 500 {
		errText = errText[:500]
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE collect_job SET imported=?, updated=?, skipped=?, attempts=?,
 status=?, error=?, finished_at=NOW(3) WHERE id=?`,
		in.Imported, in.Updated, in.Skipped, in.Attempts, in.Status, errText, id); err != nil {
		return fmt.Errorf("mysql: 更新采集任务失败: %w", err)
	}
	return nil
}

// CollectJobsTotal 返回采集任务总条数，供分页用。
func (r *AdminOpsRepo) CollectJobsTotal(ctx context.Context) (int, error) {
	var n int
	if err := r.db.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM collect_job").Scan(&n); err != nil {
		return 0, fmt.Errorf("mysql: 统计采集任务失败: %w", err)
	}
	return n, nil
}

const collectJobSelectCols = `id, source_id, source_url, pages, imported, updated, skipped, attempts,
 status, error, COALESCE(DATE_FORMAT(started_at,'%Y-%m-%d %H:%i'),''),
 COALESCE(DATE_FORMAT(finished_at,'%Y-%m-%d %H:%i'),''),
 pages_done, next_page, page_from, page_limit, recent_hours,
 keyword, source_type_id, api_type, collect_param, ids_json,
 COALESCE(DATE_FORMAT(heartbeat_at,'%Y-%m-%d %H:%i:%s'),'')`

// ListCollectJobs 返回最近任务。
func (r *AdminOpsRepo) ListCollectJobs(ctx context.Context, limit, offset int) ([]CollectJobRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	rows, err := r.db.db.QueryContext(ctx,
		`SELECT `+collectJobSelectCols+` FROM collect_job ORDER BY id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询采集任务失败: %w", err)
	}
	return scanRows(rows, scanCollectJob)
}

// scanCollectJob 把一行 collect_job 映射成 CollectJobRow。
func scanCollectJob(rows *sql.Rows) (CollectJobRow, error) {
	var j CollectJobRow
	if err := rows.Scan(&j.ID, &j.SourceID, &j.SourceURL, &j.Pages, &j.Imported, &j.Updated, &j.Skipped, &j.Attempts,
		&j.Status, &j.Error, &j.StartedAt, &j.FinishedAt, &j.PagesDone, &j.NextPage,
		&j.PageFrom, &j.PageLimit, &j.RecentHours, &j.Keyword, &j.SourceTypeID,
		&j.APIType, &j.CollectParam, &j.IDsJSON, &j.HeartbeatAt); err != nil {
		return CollectJobRow{}, fmt.Errorf("mysql: 扫描采集任务失败: %w", err)
	}
	return j, nil
}
