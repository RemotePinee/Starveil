package mysql

import (
	"context"
	"database/sql"
	"fmt"
)

// 本文件收口各 repo 里同形的「查询 → 逐行扫描」与「无 id 就 INSERT、有 id 就 UPDATE」
// 两段样板。列清单、SQL 与错误文案仍留在各自方法里：共用的只是没有业务信息的那几行，
// 换个表就该写一遍的代码不叫抽象，只叫重复。

// rowScanner 把当前行映射成 T；列清单与扫描失败的文案由调用方给出。
type rowScanner[T any] func(*sql.Rows) (T, error)

// scanRows 把 rows 逐行转换成 T，统一处理 Close/Err，消掉各 repo 里同形的扫描循环。
func scanRows[T any](rows *sql.Rows, fn rowScanner[T]) ([]T, error) {
	defer func() { _ = rows.Close() }()

	out := make([]T, 0)
	for rows.Next() {
		v, err := fn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// queryRows 执行查询并把结果逐行映射成 T；查询失败的错误文案按 noun 拼。
func queryRows[T any](ctx context.Context, db *sql.DB, query, noun string, fn rowScanner[T]) ([]T, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询%s失败: %w", noun, err)
	}
	return scanRows(rows, fn)
}

// upsertSpec 描述一次「id 为 0 走 INSERT、否则走 UPDATE」的写入。
// SQL 与参数由各 repo 给出，这里只统一两段同形的错误处理与自增 id 回传。
type upsertSpec struct {
	noun       string // 错误文案里的对象名，如「采集源」
	insertSQL  string
	insertArgs []any
	updateSQL  string
	updateArgs []any
}

// execer 是 upsertRow 需要的执行能力。
//
// 用接口而不是 *sql.DB：会员组保存要在同一个事务里先清掉别的「注册默认组」
// 再写自己，两步必须原子——非事务版本在并发保存时会留下两个默认组。
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// upsertRow 执行 upsert 并返回对象 id：新建取自增 id，更新回传传入的 id。
func upsertRow(ctx context.Context, db execer, id int, s upsertSpec) (int, error) {
	if id == 0 {
		res, err := db.ExecContext(ctx, s.insertSQL, s.insertArgs...)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增%s失败: %w", s.noun, err)
		}
		// 驱动不支持 LastInsertId 时留 0：与旧实现一致，由调用方决定是否在意
		newID, _ := res.LastInsertId()
		return int(newID), nil
	}
	if _, err := db.ExecContext(ctx, s.updateSQL, s.updateArgs...); err != nil {
		return 0, fmt.Errorf("mysql: 更新%s失败: %w", s.noun, err)
	}
	return id, nil
}
