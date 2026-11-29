// Command backfill-vod-source 是 0088/0089 的存量回填：源绑定、线路、legacy_sparse。
//
//	go run ./cmd/backfill-vod-source -dry-run            # 只统计，不写
//	go run ./cmd/backfill-vod-source -phase=source       # 补 vod_source
//	go run ./cmd/backfill-vod-source -phase=lines        # 按 vod_episode 造 vod_line（断点续跑）
//	go run ./cmd/backfill-vod-source -phase=sparse       # 标 legacy_sparse
//
// 只前向、可重复：source/lines 用 INSERT IGNORE，sparse 只置 1 不清 0。
// 断点存在 backfill_state（0091），进程被杀后从 cursor 继续。
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const (
	phaseSource = "source"
	phaseLines  = "lines"
	phaseSparse = "sparse"
)

func main() {
	var (
		dryRun = flag.Bool("dry-run", false, "只统计不写库")
		phase  = flag.String("phase", "all", "source|lines|sparse|all")
		batch  = flag.Int("batch", 1000, "每批 vod 数")
		maxID  = flag.Int64("to", 0, "只处理 id <= to（0 表示不设上限）")
		reset  = flag.Bool("reset", false, "重置 lines 断点")
	)
	flag.Parse()
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		fail("需要 DB_DSN 环境变量")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		fail(err.Error())
	}
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()

	if *phase == "all" || *phase == phaseSource {
		runSource(ctx, db, *dryRun)
	}
	if *phase == "all" || *phase == phaseLines {
		runLines(ctx, db, *dryRun, *batch, *maxID, *reset)
	}
	if *phase == "all" || *phase == phaseSparse {
		runSparse(ctx, db, *dryRun)
	}
}

func fail(msg string) {
	_, _ = os.Stderr.WriteString("backfill failed: " + msg + "\n")
	os.Exit(1)
}

func check(err error, what string) {
	if err != nil {
		fail(what + ": " + err.Error())
	}
}

// runSource 把 vod 行上的源键搬进 vod_source（主源 priority=0）。
func runSource(ctx context.Context, db *sql.DB, dryRun bool) {
	where := `v.source_site_id > 0 AND v.source_vod_id IS NOT NULL AND v.deleted_at IS NULL`
	if dryRun {
		var n int
		check(db.QueryRowContext(ctx, `SELECT COUNT(*) FROM vod v
 LEFT JOIN vod_source s ON s.source_site_id = v.source_site_id AND s.source_vod_id = v.source_vod_id
 WHERE `+where+` AND s.id IS NULL`).Scan(&n), "统计缺失绑定")
		var fix int
		check(db.QueryRowContext(ctx, `SELECT COUNT(*) FROM vod_source s JOIN vod v ON v.id = s.vod_id
 WHERE v.source_site_id = s.source_site_id AND v.source_vod_id = s.source_vod_id AND s.priority <> 0`).
			Scan(&fix), "统计主源优先级")
		fmt.Printf("[source] dry-run：待补 %d 行，待纠正主源 priority %d 行\n", n, fix)
		return
	}
	res, err := db.ExecContext(ctx, `INSERT IGNORE INTO vod_source
 (vod_id, source_site_id, source_vod_id, priority, source_updated_at)
 SELECT v.id, v.source_site_id, v.source_vod_id, 0, v.source_updated_at
 FROM vod v WHERE `+where)
	check(err, "补源绑定")
	affected, _ := res.RowsAffected()
	// 早期自愈可能把主源写成 priority=100：INSERT IGNORE 不会改已有行，这里纠一次。
	fixRes, err := db.ExecContext(ctx, `UPDATE vod_source s JOIN vod v ON v.id = s.vod_id
 SET s.priority = 0
 WHERE v.source_site_id = s.source_site_id AND v.source_vod_id = s.source_vod_id AND s.priority <> 0`)
	check(err, "纠正主源优先级")
	fixed, _ := fixRes.RowsAffected()
	fmt.Printf("[source] 写入 %d 行，纠正主源 priority %d 行\n", affected, fixed)
}

// runLines 按 vod_episode 的 (sid, from) 造 vod_line；同源同 from 重复时只保留第一条的标签，
// 其余 from_code 置空（from_key 用 @sid 保证唯一），避免 INSERT IGNORE 悄悄丢线路。
func runLines(ctx context.Context, db *sql.DB, dryRun bool, batch int, maxID int64, reset bool) {
	if batch <= 0 || batch > 5000 {
		batch = 1000
	}
	cursor := int64(0)
	if !dryRun {
		if reset {
			_, _ = db.ExecContext(ctx, "DELETE FROM backfill_state WHERE name = 'vod_line'")
		}
		cursor = loadLineCursor(ctx, db)
	}
	var rows, vods, dupFrom int
	for {
		ids, err := vodIDs(ctx, db, cursor, maxID, batch)
		check(err, "读取 vod 区间")
		if len(ids) == 0 {
			break
		}
		n, dup, err := backfillLinesBatch(ctx, db, ids, dryRun)
		check(err, "回填线路批次")
		rows += n
		dupFrom += dup
		vods += len(ids)
		cursor = ids[len(ids)-1]
		if !dryRun {
			saveLineCursor(ctx, db, cursor)
			fmt.Printf("[lines] vod<=%d：本次 %d 条线路，累计 %d 个作品 / %d 条线路\n", cursor, n, vods, rows)
		}
	}
	mode := "写入"
	if dryRun {
		mode = "dry-run 预计"
	}
	fmt.Printf("[lines] %s %d 条线路，覆盖 %d 个作品；同源重复标签 %d 处（后续置空标签）\n",
		mode, rows, vods, dupFrom)
}

func vodIDs(ctx context.Context, db *sql.DB, after, maxID int64, limit int) ([]int64, error) {
	query := `SELECT id FROM vod WHERE id > ? AND source_site_id > 0 AND source_vod_id IS NOT NULL
 AND deleted_at IS NULL`
	args := []any{after}
	if maxID > 0 {
		query += " AND id <= ?"
		args = append(args, maxID)
	}
	query += " ORDER BY id LIMIT ?"
	args = append(args, limit)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// backfillLinesBatch 处理一批 vod，返回 (线路数, 重复标签数)。
func backfillLinesBatch(ctx context.Context, db *sql.DB, ids []int64, dryRun bool) (int, int, error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	//nolint:gosec // 占位符数量来自 ids，值全部走参数
	rows, err := db.QueryContext(ctx, `SELECT e.vod_id, e.source_index, MIN(e.source_name)
 FROM vod_episode e WHERE e.vod_id IN (`+placeholders+`)
 GROUP BY e.vod_id, e.source_index ORDER BY e.vod_id, e.source_index`, args...)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = rows.Close() }()

	lines, dup, err := scanBackfillLines(rows)
	if err != nil {
		return 0, 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	if dryRun {
		return len(lines), dup, nil
	}
	// 站点取自 vod 行：与线路来源一致（回填阶段一个 vod 只有一个源）。
	sites, err := vodSites(ctx, db, ids)
	if err != nil {
		return 0, 0, err
	}
	const chunk = 500
	for start := 0; start < len(lines); start += chunk {
		end := min(start+chunk, len(lines))
		if err := insertLinesChunk(ctx, db, lines[start:end], sites); err != nil {
			return 0, 0, err
		}
	}
	return len(lines), dup, nil
}

func vodSites(ctx context.Context, db *sql.DB, ids []int64) (map[int64]int, error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	//nolint:gosec // 同上
	rows, err := db.QueryContext(ctx, "SELECT id, source_site_id FROM vod WHERE id IN ("+placeholders+")", args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make(map[int64]int, len(ids))
	for rows.Next() {
		var id int64
		var site int
		if err := rows.Scan(&id, &site); err != nil {
			return nil, err
		}
		out[id] = site
	}
	return out, rows.Err()
}

type lineRow struct {
	vodID int64
	sid   int
	from  string
}

func insertLinesChunk(ctx context.Context, db *sql.DB, chunk []lineRow, sites map[int64]int) error {
	var b strings.Builder
	b.WriteString("INSERT IGNORE INTO vod_line (vod_id, sid, source_site_id, from_code) VALUES ")
	args := make([]any, 0, len(chunk)*4)
	for i, ln := range chunk {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("(?,?,?,?)")
		args = append(args, ln.vodID, ln.sid, sites[ln.vodID], ln.from)
	}
	_, err := db.ExecContext(ctx, b.String(), args...)
	return err
}

// runSparse 标记存量稀疏 sid：MIN<>0 或 MAX<>count(distinct)-1。只置 1，不清 0。
func runSparse(ctx context.Context, db *sql.DB, dryRun bool) {
	sub := `SELECT vod_id FROM vod_episode GROUP BY vod_id
 HAVING MIN(source_index) <> 0 OR MAX(source_index) <> COUNT(DISTINCT source_index) - 1`
	if dryRun {
		var n int
		check(db.QueryRowContext(ctx, "SELECT COUNT(*) FROM ("+sub+") t").Scan(&n), "统计稀疏作品")
		fmt.Printf("[sparse] dry-run：命中 %d 个作品\n", n)
		return
	}
	res, err := db.ExecContext(ctx, `UPDATE vod v JOIN (`+sub+`) t ON t.vod_id = v.id
 SET v.legacy_sparse = 1 WHERE v.legacy_sparse = 0`)
	check(err, "标记 legacy_sparse")
	affected, _ := res.RowsAffected()
	fmt.Printf("[sparse] 新标记 %d 个作品\n", affected)
}

// loadLineCursor 读断点；没有则从 0 开始。
func loadLineCursor(ctx context.Context, db *sql.DB) int64 {
	var stored sql.NullInt64
	_ = db.QueryRowContext(ctx, "SELECT `cursor` FROM backfill_state WHERE name = 'vod_line'").Scan(&stored)
	if stored.Valid {
		return stored.Int64
	}
	return 0
}

// saveLineCursor 写断点（失败直接退出，避免"以为续跑了"）。
func saveLineCursor(ctx context.Context, db *sql.DB, cursor int64) {
	_, err := db.ExecContext(ctx, "INSERT INTO backfill_state (name, `cursor`) VALUES ('vod_line', ?) ON DUPLICATE KEY UPDATE `cursor` = VALUES(`cursor`)", cursor)
	check(err, "写断点")
}

// scanBackfillLines 扫一批线路并按「同源同 from 只保留第一条标签」修正。
func scanBackfillLines(rows *sql.Rows) ([]lineRow, int, error) {
	var lines []lineRow
	used := make(map[int64]map[string]bool)
	dup := 0
	for rows.Next() {
		var ln lineRow
		if err := rows.Scan(&ln.vodID, &ln.sid, &ln.from); err != nil {
			return nil, 0, err
		}
		if blankFromAfterDuplicate(&ln, used) {
			dup++
		}
		lines = append(lines, ln)
	}
	return lines, dup, rows.Err()
}

// blankFromAfterDuplicate 对同源重复标签把后续行标签置空（from_key 用 @sid 保持唯一）。
func blankFromAfterDuplicate(ln *lineRow, used map[int64]map[string]bool) bool {
	if ln.from == "" {
		return false
	}
	if used[ln.vodID] == nil {
		used[ln.vodID] = make(map[string]bool)
	}
	key := strings.ToLower(ln.from)
	if used[ln.vodID][key] {
		ln.from = ""
		return true
	}
	used[ln.vodID][key] = true
	return false
}
