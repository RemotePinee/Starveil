package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 采集任务的运行期状态：进度、心跳、日志。
//
// 原来的 collect_job 只在任务**结束**时写一次结果，运行期间页面上显示的
// "入库 0" 与实际入库差着几千条，因为那份数字来自 Redis 里上一次的快照。
// 现在唯一真相是这两张表：
//   - worker 每翻一页回写 pages_done / imported / skipped，并刷新 heartbeat_at；
//   - 进程被 kill 后心跳停，启动时可以把残留的 running 收尾成 failed；
//   - 关键事件写 collect_log，页面按 job_id 拉，和状态出自同一次写入。
//
// 方法同时挂在两个仓储上：worker 用 CollectRepo，后台用 AdminOpsRepo，
// 但底层 SQL 只有这一份（写成接收 *DB 的函数，两边薄封装）。

// CollectLogRow 是一条任务日志。
type CollectLogRow struct {
	ID    int64  `json:"id"`
	At    string `json:"at"`
	Level string `json:"level"`
	Msg   string `json:"msg"`
}

// CollectJobSnapshot 是断点续采 / 重试恢复进度时的最小状态快照。
type CollectJobSnapshot struct {
	PagesDone int
	Pages     int
	NextPage  int
	Imported  int
	Updated   int
	Skipped   int
}

// CollectJobProgress 是每翻完一页回写的最新计数与游标。
type CollectJobProgress struct {
	PagesDone int
	NextPage  int
	Imported  int
	Updated   int
	Skipped   int
}

func updateJobPages(ctx context.Context, db *DB, id int64, totalPages int) error {
	if totalPages <= 0 {
		return nil
	}
	if _, err := db.db.ExecContext(ctx,
		`UPDATE collect_job SET pages=? WHERE id=? AND pages=0`, totalPages, id); err != nil {
		return fmt.Errorf("mysql: 回写总页数失败: %w", err)
	}
	return nil
}

func updateJobProgress(ctx context.Context, db *DB, id int64, p CollectJobProgress) error {
	_, err := db.db.ExecContext(ctx, `UPDATE collect_job
 SET pages_done=?, next_page=?, imported=?, updated=?, skipped=?, heartbeat_at=NOW(3)
 WHERE id=? AND status='running'`, p.PagesDone, max(p.NextPage, 1), p.Imported, p.Updated, p.Skipped, id)
	if err != nil {
		return fmt.Errorf("mysql: 回写采集进度失败: %w", err)
	}
	return nil
}

func startJob(ctx context.Context, db *DB, id int64) (CollectJobSnapshot, error) {
	if _, err := db.db.ExecContext(ctx,
		`UPDATE collect_job SET status='running', error='', finished_at=NULL, heartbeat_at=NOW(3) WHERE id=?`,
		id); err != nil {
		return CollectJobSnapshot{}, fmt.Errorf("mysql: 恢复采集任务运行态失败: %w", err)
	}
	var s CollectJobSnapshot
	if err := db.db.QueryRowContext(ctx,
		`SELECT pages_done, pages, next_page, imported, updated, skipped FROM collect_job WHERE id=?`, id).
		Scan(&s.PagesDone, &s.Pages, &s.NextPage, &s.Imported, &s.Updated, &s.Skipped); err != nil {
		return CollectJobSnapshot{}, fmt.Errorf("mysql: 读取任务断点失败: %w", err)
	}
	return s, nil
}

func markJobStatus(ctx context.Context, db *DB, id int64, status, errText string) error {
	if len(errText) > 500 {
		errText = errText[:500]
	}
	_, err := db.db.ExecContext(ctx, `UPDATE collect_job
 SET status=?, error=?, finished_at=NOW(3) WHERE id=?`, status, errText, id)
	if err != nil {
		return fmt.Errorf("mysql: 更新采集任务状态失败: %w", err)
	}
	return nil
}

func runningJob(ctx context.Context, db *DB) (*CollectJobRow, error) {
	rows, err := db.db.QueryContext(ctx,
		`SELECT `+collectJobSelectCols+` FROM collect_job WHERE status='running' ORDER BY id DESC LIMIT 1`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询运行中采集任务失败: %w", err)
	}
	list, err := scanRows(rows, scanCollectJob)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	return &list[0], nil
}

// RunningJobs 列出所有运行中的任务（并发采集时会有多条）。
//
// 后台的日志标签要按任务切开看：并发 4 就有 4 条在跑，
// 只给一条的话另外三条的日志永远看不到，出了死锁也没法判断是谁的。
func runningJobs(ctx context.Context, db *DB, limit int) ([]CollectJobRow, error) {
	if limit <= 0 || limit > 32 {
		limit = 16
	}
	rows, err := db.db.QueryContext(ctx,
		`SELECT `+collectJobSelectCols+` FROM collect_job WHERE status='running' ORDER BY id DESC LIMIT ?`,
		limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询运行中采集任务失败: %w", err)
	}
	return scanRows(rows, scanCollectJob)
}

// RunningJobs 见 runningJobs。
func (r *AdminOpsRepo) RunningJobs(ctx context.Context, limit int) ([]CollectJobRow, error) {
	return runningJobs(ctx, r.db, limit)
}

// ErrResumeNotAllowed 表示任务当前状态不允许续采（非 failed/canceled）。
var ErrResumeNotAllowed = errors.New("mysql: 仅失败或已取消的任务支持断点续采")

// claimResumeJob 用条件更新原子抢占断点续采资格，防止并发连点导致同一任务多次入队。
func claimResumeJob(ctx context.Context, db *DB, id int64) (CollectJobRow, error) {
	res, err := db.db.ExecContext(ctx,
		`UPDATE collect_job SET status='queued', error='', attempts=0, finished_at=NULL
 WHERE id=? AND status IN ('failed','canceled')`, id)
	if err != nil {
		return CollectJobRow{}, fmt.Errorf("mysql: 锁定断点续采任务失败: %w", err)
	}
	n, _ := res.RowsAffected()
	rows, qerr := db.db.QueryContext(ctx, `SELECT `+collectJobSelectCols+` FROM collect_job WHERE id=? LIMIT 1`, id)
	if qerr != nil {
		return CollectJobRow{}, fmt.Errorf("mysql: 查询续采任务失败: %w", qerr)
	}
	list, qerr := scanRows(rows, scanCollectJob)
	if qerr != nil {
		return CollectJobRow{}, qerr
	}
	if len(list) == 0 {
		return CollectJobRow{}, ErrNotFound
	}
	if n == 0 {
		return list[0], ErrResumeNotAllowed
	}
	return list[0], nil
}

func revertQueuedJob(ctx context.Context, db *DB, id int64, status, errText string) error {
	if len(errText) > 500 {
		errText = errText[:500]
	}
	if _, err := db.db.ExecContext(ctx,
		`UPDATE collect_job SET status=?, error=?, finished_at=NOW(3) WHERE id=? AND status='queued'`,
		status, errText, id); err != nil {
		return fmt.Errorf("mysql: 回滚待采任务状态失败: %w", err)
	}
	return nil
}

func cancelQueuedJobs(ctx context.Context, db *DB) error {
	if _, err := db.db.ExecContext(ctx,
		`UPDATE collect_job SET status='canceled', error='待采队列已清空', finished_at=NOW(3) WHERE status='queued'`); err != nil {
		return fmt.Errorf("mysql: 清理待采任务记录失败: %w", err)
	}
	return nil
}

func interruptStaleJobs(ctx context.Context, db *DB, staleAfter time.Duration) (int64, error) {
	var (
		res sql.Result
		err error
	)
	if staleAfter <= 0 {
		res, err = db.db.ExecContext(ctx, `UPDATE collect_job
 SET status='failed', error=IF(error='', '服务重启中断，可重新发起采集', error),
     finished_at=NOW(3)
 WHERE status='running'`)
	} else {
		seconds := int(staleAfter.Seconds())
		res, err = db.db.ExecContext(ctx, `UPDATE collect_job
 SET status='failed', error=IF(error='', '任务已中断（进程重启或长时间无进度）', error),
     finished_at=NOW(3)
 WHERE status='running'
   AND (heartbeat_at IS NULL OR heartbeat_at < DATE_SUB(NOW(3), INTERVAL ? SECOND))
   AND (started_at IS NULL OR started_at < DATE_SUB(NOW(3), INTERVAL ? SECOND))`, seconds, seconds)
	}
	if err != nil {
		return 0, fmt.Errorf("mysql: 收尾中断的采集任务失败: %w", err)
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		// 进程崩溃/重启收尾的中断任务也要同步落成该采集源的新断点（覆盖旧断点）
		_, _ = db.db.ExecContext(ctx, `INSERT INTO collect_checkpoint (source_id, job_id)
 SELECT j.source_id, j.id FROM collect_job j
 INNER JOIN collect_source s ON s.id = j.source_id
 WHERE j.status='failed' AND j.ids_json=''
   AND j.id = (SELECT MAX(j2.id) FROM collect_job j2 WHERE j2.source_id = j.source_id)
 ON DUPLICATE KEY UPDATE job_id = VALUES(job_id)`)
	}
	return n, nil
}

func addJobLog(ctx context.Context, db *DB, jobID int64, level, msg string) error {
	if len(msg) > 500 {
		msg = msg[:500]
	}
	if _, err := db.db.ExecContext(ctx, `INSERT INTO collect_log (job_id, level, msg) VALUES (?,?,?)`,
		jobID, level, msg); err != nil {
		return fmt.Errorf("mysql: 写采集日志失败: %w", err)
	}
	return nil
}

func jobLogs(ctx context.Context, db *DB, jobID int64, limit int) ([]CollectLogRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := db.db.QueryContext(ctx, `SELECT id, COALESCE(DATE_FORMAT(at,'%H:%i:%s'),''), level, msg
 FROM collect_log WHERE job_id=? ORDER BY id DESC LIMIT ?`, jobID, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询采集日志失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CollectLogRow, 0, limit)
	for rows.Next() {
		var l CollectLogRow
		if err := rows.Scan(&l.ID, &l.At, &l.Level, &l.Msg); err != nil {
			return nil, fmt.Errorf("mysql: 扫描采集日志失败: %w", err)
		}
		out = append(out, l)
	}
	// 查的是最近 N 条（DESC），展示要正序
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// ---- worker 侧（CollectRepo）----

// StartJob 在续采/重试任务出队时置回 running 并读出历史累计计数。
func (r *CollectRepo) StartJob(ctx context.Context, id int64) (CollectJobSnapshot, error) {
	return startJob(ctx, r.db, id)
}

// UpdateJobProgress 回写一页处理后的进度、游标页与心跳。
func (r *CollectRepo) UpdateJobProgress(ctx context.Context, id int64, p CollectJobProgress) error {
	return updateJobProgress(ctx, r.db, id, p)
}

// UpdateJobPages 补写「采全部」首次拿到的总页数（只在原 pages=0 时生效）。
func (r *CollectRepo) UpdateJobPages(ctx context.Context, id int64, totalPages int) error {
	return updateJobPages(ctx, r.db, id, totalPages)
}

// MarkJobStatus 把任务推进到终态。
func (r *CollectRepo) MarkJobStatus(ctx context.Context, id int64, status, errText string) error {
	return markJobStatus(ctx, r.db, id, status, errText)
}

// LogJob 追加一条任务日志。
func (r *CollectRepo) LogJob(ctx context.Context, jobID int64, level, msg string) error {
	return addJobLog(ctx, r.db, jobID, level, msg)
}

// ---- 后台侧（AdminOpsRepo）----

// ClaimResumeJob 原子抢占一条失败或已取消任务的断点续采资格。
func (r *AdminOpsRepo) ClaimResumeJob(ctx context.Context, id int64) (CollectJobRow, error) {
	return claimResumeJob(ctx, r.db, id)
}

// RevertQueuedJob 在入队失败时回滚 queued 状态。
func (r *AdminOpsRepo) RevertQueuedJob(ctx context.Context, id int64, status, errText string) error {
	return revertQueuedJob(ctx, r.db, id, status, errText)
}

// CancelQueuedJobs 在手动清空待采队列时同步把库里 queued 任务收尾为 canceled。
func (r *AdminOpsRepo) CancelQueuedJobs(ctx context.Context) error {
	return cancelQueuedJobs(ctx, r.db)
}

// LogJob 追加一条任务日志。
func (r *AdminOpsRepo) LogJob(ctx context.Context, jobID int64, level, msg string) error {
	return addJobLog(ctx, r.db, jobID, level, msg)
}

// MarkJobStatus 把任务推进到终态（取消时由后台直接调用）。
func (r *AdminOpsRepo) MarkJobStatus(ctx context.Context, id int64, status, errText string) error {
	return markJobStatus(ctx, r.db, id, status, errText)
}

// RunningJob 返回当前 running 的任务。
func (r *AdminOpsRepo) RunningJob(ctx context.Context) (*CollectJobRow, error) {
	return runningJob(ctx, r.db)
}

// InterruptStaleJobs 收尾没有心跳的 running 任务。
func (r *AdminOpsRepo) InterruptStaleJobs(ctx context.Context, staleAfter time.Duration) (int64, error) {
	return interruptStaleJobs(ctx, r.db, staleAfter)
}

// CollectCheckpointRow 是前端展示与触发断点续采的视图行（与 collect_source / collect_job 联查）。
type CollectCheckpointRow struct {
	SourceID    int    `json:"source_id"`
	SourceName  string `json:"source_name"`
	SourceURL   string `json:"source_url"`
	JobID       int64  `json:"job_id"`
	Pages       int    `json:"pages"`
	PagesDone   int    `json:"pages_done"`
	NextPage    int    `json:"next_page"`
	PageFrom    int    `json:"page_from"`
	PageLimit   int    `json:"page_limit"`
	Imported    int    `json:"imported"`
	Updated     int    `json:"updated"`
	Skipped     int    `json:"skipped"`
	RecentHours int    `json:"recent_hours"`
	Keyword     string `json:"keyword"`
	Status      string `json:"status"`
	Error       string `json:"error"`
	UpdatedAt   string `json:"updated_at"`
}

func saveSourceCheckpoint(ctx context.Context, db *DB, sourceID int, jobID int64) error {
	if sourceID <= 0 || jobID <= 0 {
		return nil
	}
	if _, err := db.db.ExecContext(ctx, `INSERT INTO collect_checkpoint (source_id, job_id)
 SELECT s.id, ? FROM collect_source s WHERE s.id = ?
 ON DUPLICATE KEY UPDATE job_id = VALUES(job_id)`, jobID, sourceID); err != nil {
		return fmt.Errorf("mysql: 保存采集断点失败: %w", err)
	}
	return nil
}

func clearSourceCheckpoint(ctx context.Context, db *DB, sourceID int, onlyJobID int64) error {
	if sourceID <= 0 {
		return nil
	}
	var err error
	if onlyJobID > 0 {
		_, err = db.db.ExecContext(ctx,
			`DELETE FROM collect_checkpoint WHERE source_id = ? AND job_id = ?`, sourceID, onlyJobID)
	} else {
		_, err = db.db.ExecContext(ctx,
			`DELETE FROM collect_checkpoint WHERE source_id = ?`, sourceID)
	}
	if err != nil {
		return fmt.Errorf("mysql: 清理采集断点失败: %w", err)
	}
	return nil
}

func listCheckpoints(ctx context.Context, db *DB) ([]CollectCheckpointRow, error) {
	rows, err := db.db.QueryContext(ctx, `SELECT c.source_id, s.name, j.source_url, c.job_id,
 j.pages, j.pages_done, j.next_page, j.page_from, j.page_limit, j.imported, j.updated, j.skipped,
 j.recent_hours, j.keyword, j.status, j.error,
 COALESCE(DATE_FORMAT(c.updated_at,'%Y-%m-%d %H:%i'),'')
FROM collect_checkpoint c
INNER JOIN collect_source s ON s.id = c.source_id
INNER JOIN collect_job j ON j.id = c.job_id
WHERE j.status IN ('failed', 'canceled')
ORDER BY c.updated_at DESC, c.source_id ASC`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询断点列表失败: %w", err)
	}
	return scanRows(rows, func(r *sql.Rows) (CollectCheckpointRow, error) {
		var c CollectCheckpointRow
		if err := r.Scan(&c.SourceID, &c.SourceName, &c.SourceURL, &c.JobID,
			&c.Pages, &c.PagesDone, &c.NextPage, &c.PageFrom, &c.PageLimit, &c.Imported, &c.Updated, &c.Skipped,
			&c.RecentHours, &c.Keyword, &c.Status, &c.Error, &c.UpdatedAt); err != nil {
			return CollectCheckpointRow{}, fmt.Errorf("mysql: 扫描断点列表失败: %w", err)
		}
		return c, nil
	})
}

// JobLogs 返回任务日志。
func (r *AdminOpsRepo) JobLogs(ctx context.Context, jobID int64, limit int) ([]CollectLogRow, error) {
	return jobLogs(ctx, r.db, jobID, limit)
}

// SaveCheckpoint 记录或覆盖采集源的最新断点。
func (r *CollectRepo) SaveCheckpoint(ctx context.Context, sourceID int, jobID int64) error {
	return saveSourceCheckpoint(ctx, r.db, sourceID, jobID)
}

// ClearCheckpoint 删除指定任务对应的断点（任务完成时用）。
func (r *CollectRepo) ClearCheckpoint(ctx context.Context, sourceID int, jobID int64) error {
	return clearSourceCheckpoint(ctx, r.db, sourceID, jobID)
}

// ClearCheckpoint 清理采集源断点（手动重采覆盖或删除源时调用）。
func (r *AdminOpsRepo) ClearCheckpoint(ctx context.Context, sourceID int) error {
	return clearSourceCheckpoint(ctx, r.db, sourceID, 0)
}

// ListCheckpoints 列出全部可续采的活跃断点（已自动排除已删除源与已完成任务）。
func (r *AdminOpsRepo) ListCheckpoints(ctx context.Context) ([]CollectCheckpointRow, error) {
	return listCheckpoints(ctx, r.db)
}
