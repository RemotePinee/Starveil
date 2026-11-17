package dsn

import (
	"strings"
	"testing"
	"time"

	drivermysql "github.com/go-sql-driver/mysql"
)

// 缺 parseTime 时 Parse 必须补上；断言方式是把规范化后的 DSN 再交给驱动解析一次，
// 而不是查字符串——字符串里出现 parseTime=true 不代表驱动真的按它解释。
func TestParseInjectsParseTime(t *testing.T) {
	conn, err := Parse("user:pass@tcp(127.0.0.1:3306)/starveil?loc=Asia%2FShanghai&charset=utf8mb4")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	cfg, err := drivermysql.ParseDSN(conn.DSN)
	if err != nil {
		t.Fatalf("规范化后的 DSN 驱动解析不了: %v", err)
	}
	if !cfg.ParseTime {
		t.Fatal("规范化后 parseTime 仍为 false：DATETIME 扫进 time.Time 会全线失败")
	}
	if !contains(conn.Missing, "parseTime=true") {
		t.Fatalf("Missing 应点名 parseTime=true，实际: %v", conn.Missing)
	}
}

// 缺 loc 时补 Asia/Shanghai：补不上，日对账的"昨天"窗口会整体偏 8 小时。
func TestParseDefaultsLoc(t *testing.T) {
	conn, err := Parse("user:pass@tcp(127.0.0.1:3306)/starveil?parseTime=true&charset=utf8mb4")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	cfg, err := drivermysql.ParseDSN(conn.DSN)
	if err != nil {
		t.Fatalf("规范化后的 DSN 驱动解析不了: %v", err)
	}
	if cfg.Loc.String() != DefaultLoc {
		t.Fatalf("loc 应为 %s，实际 %s", DefaultLoc, cfg.Loc.String())
	}
	if conn.Loc != DefaultLoc {
		t.Fatalf("日志用的 Loc 字段应为 %s，实际 %s", DefaultLoc, conn.Loc)
	}
	if !contains(conn.Missing, "loc="+DefaultLoc) {
		t.Fatalf("Missing 应点名 loc，实际: %v", conn.Missing)
	}
}

// 显式写 loc=UTC 是运维的明确选择，不能被"补默认值"覆盖成 Asia/Shanghai。
func TestParseKeepsExplicitLoc(t *testing.T) {
	conn, err := Parse("user:pass@tcp(127.0.0.1:3306)/starveil?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	cfg, err := drivermysql.ParseDSN(conn.DSN)
	if err != nil {
		t.Fatalf("规范化后的 DSN 驱动解析不了: %v", err)
	}
	if cfg.Loc != time.UTC {
		t.Fatalf("显式 loc=UTC 应保持 UTC，实际 %s", cfg.Loc)
	}
	if len(conn.Missing) != 0 {
		t.Fatalf("参数齐全时 Missing 应为空，实际: %v", conn.Missing)
	}
}

// 非法 DSN 必须返回错误而不是 panic，且错误可读（点名 DB_DSN，运维才知道改哪个变量）。
func TestParseRejectsMalformed(t *testing.T) {
	for _, raw := range []string{
		"user:pass@tcp(127.0.0.1:3306/starveil", // 括号不闭合
		"user:pass@tcp(127.0.0.1:3306)/starveil?loc=Not/AZone",
	} {
		_, err := Parse(raw)
		if err == nil {
			t.Fatalf("%q: 期望报错，实际通过", raw)
		}
		if !strings.Contains(err.Error(), "DB_DSN") {
			t.Fatalf("%q: 错误应点名 DB_DSN，实际: %v", raw, err)
		}
	}
}

// 日志字段不能带口令：出现事故时日志常被整段贴到外部渠道。
func TestParseSummaryHidesPassword(t *testing.T) {
	conn, err := Parse("user:s3cr3t@tcp(10.0.0.7:3306)/starveil?parseTime=true&loc=Asia%2FShanghai")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	summary := conn.Host + conn.DB + conn.Charset + conn.Loc
	if strings.Contains(summary, "s3cr3t") || strings.Contains(summary, "user") {
		t.Fatalf("摘要泄露了账号或口令: %s", summary)
	}
	if conn.Host != "10.0.0.7:3306" || conn.DB != "starveil" {
		t.Fatalf("摘要字段不符: host=%s db=%s", conn.Host, conn.DB)
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
