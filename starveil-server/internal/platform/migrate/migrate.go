// Package migrate 是最小可用的迁移器：只前向、带校验和、可重复执行。
//
// 为什么不用 goose：迁移只有"执行未应用的文件"这一件事，自带实现少一个依赖，
// 也避免工具把迁移状态写到别处。规则与 docs/server-plan.md 一致：
// - 文件名就是版本（0001_init.sql → 0001）；
// - 已应用文件的校验和变化直接报错，不允许改历史迁移；
// - 每个文件按 `;` 逐条执行（MySQL 驱动默认不开 multiStatements，避免注入面扩大）。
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

// table 记录已应用的版本与校验和。
const table = `CREATE TABLE IF NOT EXISTS schema_migrations (
  version    VARCHAR(64) NOT NULL,
  checksum   CHAR(64)    NOT NULL,
  applied_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

// Apply 执行 fs 中全部未应用的 .sql，返回本次应用的文件数。
func Apply(ctx context.Context, db *sql.DB, files fs.FS) (int, error) {
	if _, err := db.ExecContext(ctx, table); err != nil {
		return 0, fmt.Errorf("migrate: 建迁移表失败: %w", err)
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

// applyOne 处理单个版本：已应用则校验和比对，未应用则执行并登记。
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

	for _, stmt := range SplitStatements(string(body)) {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return false, fmt.Errorf("migrate: 执行 %s 失败: %w", version, err)
		}
	}
	if _, err := db.ExecContext(ctx,
		"INSERT INTO schema_migrations (version, checksum) VALUES (?, ?)", version, sum); err != nil {
		return false, fmt.Errorf("migrate: 记录 %s 失败: %w", version, err)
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

func appliedChecksums(ctx context.Context, db *sql.DB) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT version, checksum FROM schema_migrations")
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
