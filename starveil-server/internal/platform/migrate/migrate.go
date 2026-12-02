// Package migrate 是最小可用的迁移器：只前向、带校验和、可重跑安全。
//
// 为什么不用 goose：迁移只有"执行未应用的文件"这一件事，自带实现少一个依赖，
// 也避免工具把迁移状态写到别处。规则与 starveil-server/docs/deploy.md 一致：
//   - 文件名就是版本（0001_init.sql → 0001）；
//   - 已应用文件的校验和变化直接报错，不允许改历史迁移；
//   - 每个文件按 `;` 逐条执行（MySQL 驱动默认不开 multiStatements，避免注入面扩大）；
//   - 执行前先把版本登记成 running，成功后才改成 done。裸 ALTER 中途失败时库里已经
//     改了一半，若仍按"未应用"重跑会撞 duplicate column、若直接写 done 又会被当成
//     已应用永久跳过 —— 所以卡在 running 状态，下次启动拒绝开机并打印人工修复指引。
package migrate

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

// table 记录已应用的版本、校验和与执行状态。
const table = `CREATE TABLE IF NOT EXISTS schema_migrations (
  version    VARCHAR(64) NOT NULL,
  checksum   CHAR(64)    NOT NULL,
  status     VARCHAR(16) NOT NULL DEFAULT 'done' COMMENT 'running=执行中/done=已完成',
  applied_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

// Apply 执行 fs 中全部未应用的 .sql，返回本次应用的文件数。
func Apply(ctx context.Context, db *sql.DB, files fs.FS) (int, error) {
	if err := ensureTable(ctx, db); err != nil {
		return 0, err
	}
	if version, err := runningVersion(ctx, db); err != nil {
		return 0, err
	} else if version != "" {
		return 0, fmt.Errorf("migrate: 迁移 %s 处于 running（上次执行中途失败，库可能只改了一半）；"+
			"请人工核对后执行 UPDATE schema_migrations SET status='done' WHERE version='%s'，再重启", version, version)
	}
	applied, err := appliedChecksums(ctx, db)
	if err != nil {
		return 0, err
	}
	versions, err := sortedVersions(files)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, version := range versions {
		didApply, err := applyOne(ctx, db, files, version, applied[version])
		if err != nil {
			return count, err
		}
		if didApply {
			count++
		}
	}
	return count, nil
}

// ensureTable 建迁移表，并给旧库补 status 列（历史表没有这一列）。
func ensureTable(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, table); err != nil {
		return fmt.Errorf("migrate: 建迁移表失败: %w", err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns
 WHERE table_schema = DATABASE() AND table_name = 'schema_migrations' AND column_name = 'status'`).Scan(&n); err != nil {
		return fmt.Errorf("migrate: 检查迁移表结构失败: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err := db.ExecContext(ctx,
		"ALTER TABLE schema_migrations ADD COLUMN status VARCHAR(16) NOT NULL DEFAULT 'done' AFTER checksum"); err != nil {
		return fmt.Errorf("migrate: 给迁移表补 status 列失败: %w", err)
	}
	return nil
}

// applyOne 处理单个版本：已应用则校验和比对，未应用则登记 running → 执行 → 改 done。
func applyOne(ctx context.Context, db *sql.DB, files fs.FS, version, prevChecksum string) (bool, error) {
	body, err := fs.ReadFile(files, version)
	if err != nil {
		return false, fmt.Errorf("migrate: 读 %s 失败: %w", version, err)
	}
	sum := checksum(body)

	if prevChecksum != "" {
		if prevChecksum != sum {
			return false, fmt.Errorf("migrate: %s 已应用但内容被改过（校验和不一致），迁移只许新增", version)
		}
		return false, nil
	}

	if _, err := db.ExecContext(ctx,
		"INSERT INTO schema_migrations (version, checksum, status) VALUES (?, ?, 'running') "+
			"ON DUPLICATE KEY UPDATE checksum = VALUES(checksum), status = 'running'", version, sum); err != nil {
		return false, fmt.Errorf("migrate: 登记 %s 为 running 失败: %w", version, err)
	}
	for _, stmt := range SplitStatements(string(body)) {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return false, fmt.Errorf("migrate: 执行 %s 失败（已标记 running，需人工修复）: %w", version, err)
		}
	}
	if _, err := db.ExecContext(ctx,
		"UPDATE schema_migrations SET status = 'done' WHERE version = ?", version); err != nil {
		return false, fmt.Errorf("migrate: 记录 %s 完成失败: %w", version, err)
	}
	return true, nil
}

// SplitStatements 把一个迁移文件切成可单条执行的语句。
//
// 规则：去掉 `--` 注释与空行，按 `;` 切，忽略空语句。
// 约束：迁移里不要写含分号的字符串字面量（本项目的 DDL 不会出现）。
func SplitStatements(body string) []string {
	var buf strings.Builder
	for _, line := range strings.Split(body, "\n") {
		if i := strings.Index(line, "--"); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	var out []string
	for _, part := range strings.Split(buf.String(), ";") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func checksum(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// runningVersion 返回卡在 running 状态的版本（没有则空串）。
func runningVersion(ctx context.Context, db *sql.DB) (string, error) {
	var version string
	err := db.QueryRowContext(ctx,
		"SELECT version FROM schema_migrations WHERE status = 'running' ORDER BY version LIMIT 1").Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("migrate: 读迁移状态失败: %w", err)
	}
	return version, nil
}

func appliedChecksums(ctx context.Context, db *sql.DB) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT version, checksum FROM schema_migrations WHERE status = 'done'")
	if err != nil {
		return nil, fmt.Errorf("migrate: 读迁移状态失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]string)
	for rows.Next() {
		var version, sum string
		if err := rows.Scan(&version, &sum); err != nil {
			return nil, fmt.Errorf("migrate: 扫描迁移状态失败: %w", err)
		}
		out[version] = sum
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migrate: 遍历迁移状态失败: %w", err)
	}
	return out, nil
}

func sortedVersions(files fs.FS) ([]string, error) {
	entries, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, fmt.Errorf("migrate: 列出迁移文件失败: %w", err)
	}
	if len(entries) == 0 {
		return nil, errors.New("migrate: 没有任何迁移文件")
	}
	sort.Strings(entries)
	return entries, nil
}

// Check 校验库里的 schema 已经跟到 fs 中的最新版本，供启动期与 /readyz 复用。
//
// 四条判据，任一不满足即返回错误：
//   - schema_migrations 可读（一次都没迁移过时这张表不存在）；
//   - 没有卡在 running 的版本（上次迁移执行到一半失败，库可能只改了一半）；
//   - fs 里每个 .sql 都有 done 记录，也就是没有未应用的迁移；
//   - 已应用文件的校验和没变，也就是历史迁移没被改过。
//
// 只读：不建表、不执行任何 DDL，因此可以放进启动流程与 /readyz 反复调用。
// Apply 负责把事情修好，Check 只如实回答"现在能不能安全接流量"。
func Check(ctx context.Context, db *sql.DB, files fs.FS) error {
	version, err := runningVersion(ctx, db)
	if err != nil {
		return fmt.Errorf("migrate: 读不到迁移状态（是否还没跑过 cmd/migrate）: %w", err)
	}
	if version != "" {
		return fmt.Errorf("migrate: 迁移 %s 处于 running（上次执行中途失败），需人工核对后再启动", version)
	}
	applied, err := appliedChecksums(ctx, db)
	if err != nil {
		return err
	}
	versions, err := sortedVersions(files)
	if err != nil {
		return err
	}
	pending := make([]string, 0, len(versions))
	for _, v := range versions {
		sum, ok := applied[v]
		if !ok {
			pending = append(pending, v)
			continue
		}
		body, readErr := fs.ReadFile(files, v)
		if readErr != nil {
			return fmt.Errorf("migrate: 读 %s 失败: %w", v, readErr)
		}
		if checksum(body) != sum {
			return fmt.Errorf("migrate: %s 已应用但内容被改过（校验和不一致），拒绝以未知 schema 启动", v)
		}
	}
	if len(pending) > 0 {
		return fmt.Errorf("migrate: 有 %d 个未应用的迁移（%s），先跑 cmd/migrate 再启动服务",
			len(pending), strings.Join(pending, ", "))
	}
	return nil
}
