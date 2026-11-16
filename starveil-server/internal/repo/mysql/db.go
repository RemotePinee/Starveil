// Package mysql 是 MySQL 访问层：连接池 + 查询实现。
//
// 约定：
// - SQL 只出现在 queries/*.sql，代码里只拼接**白名单**片段（排序方向）；
// - 所有导出方法第一个参数是 context，超时由调用方控制；
// - 不在这里做业务判断（分页夹取、排序合法性在 domain 层）。
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	drivermysql "github.com/go-sql-driver/mysql" // 注册驱动 + 识别唯一键冲突
)

// 连接池参数：按单机 + 采集 worker 共存估算，生产可按压测调。
const (
	maxOpenConns    = 32
	maxIdleConns    = 16
	connMaxLifetime = 30 * time.Minute
	connMaxIdleTime = 5 * time.Minute
)

// DB 包一层 *sql.DB，便于以后挂 metrics / 慢查询日志。
type DB struct {
	db *sql.DB
}

// Open 建立连接池并做一次健康检查。
func Open(ctx context.Context, dsn string) (*DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("mysql: 打开连接失败: %w", err)
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxIdleConns)
	db.SetConnMaxLifetime(connMaxLifetime)
	db.SetConnMaxIdleTime(connMaxIdleTime)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("mysql: 连接不可用: %w", err)
	}
	return &DB{db: db}, nil
}

// Close 释放连接池。
func (d *DB) Close() error {
	if d == nil || d.db == nil {
		return nil
	}
	return d.db.Close()
}

// Ping 供 /readyz 使用。
func (d *DB) Ping(ctx context.Context) error {
	if d == nil || d.db == nil {
		return fmt.Errorf("mysql: 未初始化")
	}
	return d.db.PingContext(ctx)
}

// isDuplicateKey 判断 MySQL 唯一键冲突（错误码 1062）。
//
// 幂等判定要交给数据库：并发下 SELECT 判重读不到别的事务刚写入的行，
// 只有唯一键能保证"只有一个请求成功"。
func isDuplicateKey(err error) bool {
	var me *drivermysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}
