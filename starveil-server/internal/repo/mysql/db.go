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
	"log/slog"
	"sync/atomic"
	"time"

	drivermysql "github.com/go-sql-driver/mysql" // 注册驱动 + 识别唯一键冲突

	"github.com/RemotePinee/starveil-server/internal/platform/dsn"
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
	db                 *sql.DB
	facetTagsReady     atomic.Bool
	facetTagsCheckedAt atomic.Int64
	facetTableChecked  atomic.Int32 // 0=未探测 1=存在 2=不存在
}

// Open 建立连接池并做一次健康检查。
//
// DSN 先过 dsn.Parse：强制 parseTime=true，loc 缺省时补 Asia/Shanghai。
// 漏 parseTime 时所有把 DATETIME 扫进 time.Time 的查询（订单、提现、退款、
// 对账差异）会统一报 unsupported Scan，看起来像代码 bug；漏 loc 则时间按 UTC
// 解释，日对账的"昨天"窗口整体偏 8 小时。解析失败在这里直接返回，
// 不让进程带着坏 DSN 起来、再让每个请求各自 500。
func Open(ctx context.Context, raw string, logger *slog.Logger) (*DB, error) {
	conn, err := dsn.Parse(raw)
	if err != nil {
		return nil, err
	}
	// 打一次生效的连接参数：不加这行，出事时只能靠猜 DSN 被解释成了什么。
	// 只打 host/db/charset/loc/parseTime，口令永远不进日志。
	logger.Info("mysql 连接参数",
		slog.String("addr", conn.Host), slog.String("db", conn.DB),
		slog.String("charset", conn.Charset), slog.String("loc", conn.Loc),
		slog.Bool("parseTime", conn.ParseTime))
	if len(conn.Missing) > 0 {
		// 非 prod 靠这一条提示（prod 已在 config.Validate 拒绝启动）。
		logger.Warn("DB_DSN 缺少硬性参数，已按默认补上",
			slog.Any("missing", conn.Missing), slog.String("sample", dsn.Sample))
	}
	db, err := sql.Open("mysql", conn.DSN)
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
