// Package config 读取并校验服务端运行配置。
//
// 规则：**所有可调值来自环境变量**，代码里只放安全的默认值；生产环境缺关键项直接启动失败，
// 不允许"带着空 DSN 起服务、第一次请求才炸"。
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/dsn"
)

// Env 是运行环境标识。
type Env string

const (
	// EnvDev 本地开发：允许缺省 DSN。
	EnvDev Env = "dev"
	// EnvProd 生产：缺 DB_DSN 直接拒绝启动。
	EnvProd Env = "prod"
)

// 配置边界，集中在此，避免魔法数字散落。
const (
	minBodyBytes = 1 << 10  // 1 KiB
	maxBodyBytes = 64 << 20 // 64 MiB
)

// Config 是服务启动所需的全部参数。
type Config struct {
	Env  Env
	Addr string

	// DBDSN 为 MySQL DSN；dev 下允许为空（只跑健康检查与路由）。
	DBDSN string
	// RedisAddr 形如 host:port；空表示不启用缓存。
	RedisAddr string

	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	// RequestTimeout 是单个请求的 context 上限，防止慢客户端占住连接。
	RequestTimeout time.Duration

	// MaxBodyBytes 限制请求体大小，默认 1 MiB（上传接口另有独立上限）。
	MaxBodyBytes int64
	// LogLevel 取 debug / info / warn / error。
	LogLevel string

	// AdminPassword 是后台登录口令；为空表示不启用后台接口。
	// 生产环境必须设置，否则后台整块不可用（而不是"空密码可登录"）。
	AdminPassword string
	// AdminUsername 是首次引导创建的管理员账号名。
	AdminUsername string
	// AdminBase 是后台页面与接口的统一前缀，必须以 / 开头和结尾（默认 /admin/）。
	// 页面由 nginx 按同一前缀托管；Go 只负责 /admin/api/。
	AdminBase string

	// 易支付商户参数。密钥只从环境变量读，不落库、不进日志。
	EpayPID       string
	EpayKey       string
	EpayAPI       string
	EpayNotifyURL string
	EpayReturnURL string
	EpaySiteName  string

	// UploadMaxBytes 是上传接口的单文件上限（默认 12 MiB）。
	// 上传路径会绕过 MaxBodyBytes，见 transport.BodyLimit 的 bypass 参数：
	// http.MaxBytesReader 是嵌套语义，外层的 1 MiB 会先把上传截断。
	UploadMaxBytes int64
	// TrustedProxies 是可信反向代理的 CIDR 列表（逗号分隔，可填单 IP）。
	// 只有直连对端落在列表内时才采信 X-Real-IP / X-Forwarded-For；
	// 为空表示不信任任何转发头（默认，最安全）。
	TrustedProxies string

	// GeoIPDBPath 是 ip2region xdb 的路径。文件缺失不阻断启动：
	// 地区只服务后台统计，注册/登录会把 account.region 写成空串。
	// 数据文件不入库，用 scripts/fetch-geoip.sh 拉取。
	GeoIPDBPath string

	// Storage 控制上传文件持久化后端（默认本机 data/uploads，可选 S3/OSS 兼容对象存储）。
	Storage StorageConfig

	// APISignatureSecret 是客户端 `/api/v1.*` 的 HMAC-SHA256 强制签名密钥；
	// 生产必填（>= 16 位），运行时无条件强校验（同源 Web 浏览器请求与少量外部回调除外）。
	APISignatureSecret string

	// parseErrs 收集环境变量解析失败（例如 READ_TIMEOUT=30 漏了单位）。
	// 由 Load 填入、Validate 一并报出：解析失败不静默回落默认值，
	// 否则线上行为与 .env 里写的不是一回事。
	parseErrs []string
}

func Load() (Config, error) {
	var parseErrs []string
	c := Config{
		Env:                Env(strings.ToLower(getenv("ENV", string(EnvDev)))),
		Addr:               getenv("ADDR", "127.0.0.1:8080"),
		DBDSN:              os.Getenv("DB_DSN"),
		RedisAddr:          os.Getenv("REDIS_ADDR"),
		ReadHeaderTimeout:  getdur("READ_HEADER_TIMEOUT", 5*time.Second, &parseErrs),
		ReadTimeout:        getdur("READ_TIMEOUT", 15*time.Second, &parseErrs),
		WriteTimeout:       getdur("WRITE_TIMEOUT", 20*time.Second, &parseErrs),
		IdleTimeout:        getdur("IDLE_TIMEOUT", 60*time.Second, &parseErrs),
		RequestTimeout:     getdur("REQUEST_TIMEOUT", 15*time.Second, &parseErrs),
		MaxBodyBytes:       getint("MAX_BODY_BYTES", 1<<20, &parseErrs),
		UploadMaxBytes:     getint("UPLOAD_MAX_BYTES", 12<<20, &parseErrs),
		TrustedProxies:     getenv("TRUSTED_PROXIES", ""),
		GeoIPDBPath:        getenv("GEOIP_XDB", "data/ip2region.xdb"),
		Storage:            loadStorageConfig(&parseErrs),
		APISignatureSecret: os.Getenv("API_SIGNATURE_SECRET"),
		LogLevel:           getenv("LOG_LEVEL", "info"),
		AdminPassword:      getenv("ADMIN_PASSWORD", ""),
		AdminUsername:      getenv("ADMIN_USERNAME", "admin"),
		AdminBase:          normalizeAdminBase(getenv("ADMIN_BASE", DefaultAdminBase)),
		EpayPID:            getenv("EPAY_PID", ""),
		EpayKey:            getenv("EPAY_KEY", ""),
		EpayAPI:            getenv("EPAY_API", ""),
		EpayNotifyURL:      getenv("EPAY_NOTIFY_URL", ""),
		EpayReturnURL:      getenv("EPAY_RETURN_URL", ""),
		EpaySiteName:       getenv("EPAY_SITENAME", "Starveil"),
	}
	c.parseErrs = parseErrs
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// Validate 校验配置值。每个检查各自成函数，错误一次全列出，避免改一个重启一次。
func (c Config) Validate() error {
	checks := []string{
		c.checkEnv(),
		c.checkAddr(),
		c.checkDSN(),
		c.checkTimeouts(),
		c.checkBody(),
		c.checkLogLevel(),
		c.checkAdminPassword(),
		c.checkStorage(),
		c.checkAPISignatureSecret(),
	}
	problems := make([]string, 0, len(checks)+len(c.parseErrs))
	// 解析错误排在最前：它们是"环境变量本身就写错了"，比边界校验更贴近根因。
	problems = append(problems, c.parseErrs...)
	for _, p := range checks {
		if p != "" {
			problems = append(problems, p)
		}
	}
	if len(problems) > 0 {
		return errors.New("config 校验失败: " + strings.Join(problems, "; "))
	}
	return nil
}

// IsDev 便于调用方按环境切换行为。
func (c Config) IsDev() bool { return c.Env == EnvDev }

func (c Config) checkEnv() string {
	if c.Env == EnvDev || c.Env == EnvProd {
		return ""
	}
	return fmt.Sprintf("ENV 非法: %q（只接受 dev/prod）", c.Env)
}

func (c Config) checkAddr() string {
	if strings.TrimSpace(c.Addr) == "" {
		return "ADDR 不能为空"
	}
	return ""
}

// checkDSN 校验 DB_DSN。
//
// 除了"prod 必须有"，还要求 prod 的 DSN 显式写全 parseTime=true 与 loc：
// 缺 parseTime 时所有扫 time.Time 的查询统一报 unsupported Scan（看着像代码 bug），
// 缺 loc 则时间按 UTC 解释、日对账的"昨天"窗口偏 8 小时。运行时虽然会补默认值，
// 但让运维以为"配好了"比直接失败更危险——生产的正确做法是 DSN 里就写对。
func (c Config) checkDSN() string {
	raw := strings.TrimSpace(c.DBDSN)
	if raw == "" {
		if c.Env == EnvProd {
			return "prod 需要 DB_DSN"
		}
		return ""
	}
	conn, err := dsn.Parse(raw)
	if err != nil {
		// 写错的 DSN 在任何环境都不放行：sql.Open 不校验，进程能起来，
		// 然后每个请求各自 500。
		return err.Error()
	}
	if len(conn.Missing) == 0 {
		return ""
	}
	// 非 prod 只 Warn，实际提示打在建连接池时（见 repo/mysql.Open）：
	// 本地开发漏参数不至于起不来。
	if c.Env != EnvProd {
		return ""
	}
	return fmt.Sprintf("prod 的 DB_DSN 缺少 %s，正确样例: %s",
		strings.Join(conn.Missing, "、"), dsn.Sample)
}

func (c Config) checkTimeouts() string {
	if c.ReadHeaderTimeout > 0 && c.ReadTimeout > 0 && c.WriteTimeout > 0 &&
		c.IdleTimeout > 0 && c.RequestTimeout > 0 {
		return ""
	}
	return "超时参数必须为正数"
}

func (c Config) checkBody() string {
	if c.MaxBodyBytes >= minBodyBytes && c.MaxBodyBytes <= maxBodyBytes {
		return ""
	}
	return fmt.Sprintf("MAX_BODY_BYTES 越界: %d", c.MaxBodyBytes)
}

func (c Config) checkLogLevel() string {
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
		return ""
	default:
		return fmt.Sprintf("LOG_LEVEL 非法: %q", c.LogLevel)
	}
}

// checkAdminPassword 只要求 prod 必须配：dev 想先跑客户端接口时可以不设，
// 此时后台整块不挂载，而不是"空密码也能登录"。
func (c Config) checkAdminPassword() string {
	if c.AdminPassword == "" {
		if c.Env == EnvProd {
			return "prod 需要 ADMIN_PASSWORD（否则后台不可用）"
		}
		return ""
	}
	if len(c.AdminPassword) < 8 {
		return "ADMIN_PASSWORD 至少 8 位"
	}
	return ""
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// getdur 解析时长。解析失败不静默回落到 fallback，而是记进 problems 由 Validate 报出：
// `READ_TIMEOUT=30` 漏了单位时，静默使用默认值会让线上超时行为和 .env 里写的完全不符。
func getdur(key string, fallback time.Duration, problems *[]string) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		*problems = append(*problems, fmt.Sprintf("%s 不是合法时长: %q（要带单位，如 30s / 1m）", key, raw))
		return fallback
	}
	return d
}

// getint 解析整数，失败同样进 problems，不静默改用 fallback。
func getint(key string, fallback int64, problems *[]string) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		*problems = append(*problems, fmt.Sprintf("%s 不是合法整数: %q", key, raw))
		return fallback
	}
	return n
}

// DefaultAdminBase 是后台默认前缀。改成别的值时，nginx 的 location 与 admin 的
// Vite base 必须同步，三者来自同一个 ADMIN_BASE。
const DefaultAdminBase = "/admin/"

// normalizeAdminBase 只做格式归一：补前后斜杠、去掉多余空白。
// 非法字符留给 checkAdminBase 报错，避免把错配置静默改成"看起来能用"的值。
func normalizeAdminBase(raw string) string {
	base := strings.TrimSpace(raw)
	if base == "" {
		return DefaultAdminBase
	}
	base = "/" + strings.Trim(base, "/")
	if base == "/" {
		return base
	}
	return base + "/"
}

// checkAdminBase 校验后台前缀：根路径会与 C 端冲突，不允许；
// 只接受小写字母、数字、点、下划线、中划线与单层斜杠。
func (c Config) checkAdminBase() string {
	base := c.AdminBase
	if base == "/" {
		return "ADMIN_BASE 不能是根路径 /（会与 C 端冲突）"
	}
	if len(base) < 3 || base[0] != '/' || base[len(base)-1] != '/' {
		return "ADMIN_BASE 必须以 / 开头和结尾，例如 /admin/"
	}
	if strings.Contains(base, "//") || strings.Contains(base, "..") ||
		strings.ContainsAny(base, " \t\\?#") {
		return "ADMIN_BASE 含非法路径片段"
	}
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '/', r == '.', r == '_', r == '-':
			continue
		default:
			return "ADMIN_BASE 只允许小写字母、数字、点、下划线、中划线与斜杠"
		}
	}
	return ""
}
