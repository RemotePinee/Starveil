// Package dsn 解析并规范化 MySQL 连接串。
//
// 为什么值得单独一个包：DSN 漏两个参数就会让线上出"看起来像代码 bug"的故障。
// 漏 parseTime=true，所有把 DATETIME 扫进 time.Time 的查询（订单列表、提现、
// 退款、对账差异）统一报 unsupported Scan, storing driver.Value type []uint8
// into type *time.Time；漏 loc，时间按 UTC 解释，日对账的"昨天"窗口整体偏 8 小时。
// 启动校验（config）与建连接池（repo/mysql）必须用同一套判定与同一种默认值，
// 否则会出现"校验放行、连接另补一套"的分叉，出问题的姿势还各不相同。
package dsn

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	// 内嵌时区库：精简镜像（alpine 未装 tzdata）与部分 Windows 环境里
	// time.LoadLocation("Asia/Shanghai") 会失败，驱动解析 loc 时直接连不上库。
	_ "time/tzdata"

	drivermysql "github.com/go-sql-driver/mysql"
)

// DefaultLoc 是 loc 缺省时补上的时区，与 docs/deploy.md 里的 DSN 示例一致。
const DefaultLoc = "Asia/Shanghai"

// Sample 是完整写法。启动校验报错时直接贴出来，省得运维再去翻文档。
const Sample = "user:pass@tcp(127.0.0.1:3306)/starveil" +
	"?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4"

// Conn 是解析结果：可直接交给驱动的 DSN，加上可披露的连接参数。
type Conn struct {
	// DSN 是规范化后的连接串：parseTime 一定为 true，loc 一定写明了时区。
	DSN string
	// Host / DB / Charset / Loc / ParseTime 只用于启动日志，**不含口令**。
	Host      string
	DB        string
	Charset   string
	Loc       string
	ParseTime bool
	// Missing 记录原 DSN 缺失、由 Parse 补上的硬性参数（如 "parseTime=true"）。
	// 生产环境据此拒绝启动：默认值能救一次故障，但让运维以为已经配好了更危险。
	Missing []string
}

// Parse 解析 DSN 并补上两个硬性参数。
//
// 解析失败立刻返回可读错误，不要等到第一次查询才炸：sql.Open 不做任何校验，
// DSN 写错时进程照样起得来，然后每个请求各自 500。
func Parse(raw string) (Conn, error) {
	trimmed := strings.TrimSpace(raw)
	cfg, err := drivermysql.ParseDSN(trimmed)
	if err != nil {
		return Conn{}, fmt.Errorf("mysql: DB_DSN 格式不合法: %w", err)
	}

	var missing []string
	// parseTime 驱动默认是 false，不会自己打开；写错成 parseTime=false 同样要纠正。
	if !cfg.ParseTime {
		cfg.ParseTime = true
		missing = append(missing, "parseTime=true")
	}
	if !hasParam(trimmed, "loc") {
		// 显式写 loc=UTC 是运维的明确选择，不改写；只有真没写才补默认时区。
		loc, err := time.LoadLocation(DefaultLoc)
		if err != nil {
			// 内嵌了 time/tzdata，这里正常不会失败。真失败说明运行时被裁剪过，
			// 与其悄悄退回 UTC 让日对账再偏 8 小时，不如现在就把原因报出来。
			return Conn{}, fmt.Errorf("mysql: 加载时区 %s 失败: %w", DefaultLoc, err)
		}
		cfg.Loc = loc
		missing = append(missing, "loc="+DefaultLoc)
	}

	return Conn{
		DSN:       cfg.FormatDSN(),
		Host:      cfg.Addr,
		DB:        cfg.DBName,
		Charset:   charset(cfg),
		Loc:       cfg.Loc.String(),
		ParseTime: cfg.ParseTime,
		Missing:   missing,
	}, nil
}

// hasParam 判断原始 DSN 的查询串里是否显式写了某个参数。
//
// 为什么不看解析后的结构：驱动把缺省的 loc 填成 UTC，与显式写的 loc=UTC
// 在结构上无法区分，而后者是运维的选择，不该被当成漏配覆盖掉。
// 用 LastIndex 与驱动自己的切分方式保持一致：口令里出现 ? 时也不会切错。
func hasParam(raw, key string) bool {
	pos := strings.LastIndex(raw, "?")
	if pos < 0 {
		return false
	}
	values, err := url.ParseQuery(raw[pos+1:])
	if err != nil {
		// 查询串解析不了时交给驱动报错，这里只回答"有没有显式写"。
		return false
	}
	return values.Has(key)
}

// charset 取 DSN 里写的字符集。未指定时由服务端默认值决定，日志里如实标注，
// 免得运维以为某个字符集生效了。
func charset(cfg *drivermysql.Config) string {
	if v, ok := cfg.Params["charset"]; ok {
		return v
	}
	return "(服务端默认)"
}
