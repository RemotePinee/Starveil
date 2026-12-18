package config

import (
	"strings"
	"testing"
	"time"
)

func TestValidateProdRequiresDSN(t *testing.T) {
	base := Config{
		Env:                EnvProd,
		Addr:               ":8080",
		ReadHeaderTimeout:  time.Second,
		ReadTimeout:        time.Second,
		WriteTimeout:       time.Second,
		IdleTimeout:        time.Second,
		RequestTimeout:     time.Second,
		MaxBodyBytes:       1 << 20,
		LogLevel:           "info",
		AdminPassword:      "admin-pass-123",
		APISignatureSecret: "test-api-signature-secret-1234",
	}

	err := base.Validate()
	if err == nil || !strings.Contains(err.Error(), "DB_DSN") {
		t.Fatalf("prod 缺 DSN 必须报错，实际 err=%v", err)
	}

	withDSN := base
	withDSN.DBDSN = validDSN
	if err := withDSN.Validate(); err != nil {
		t.Fatalf("合法配置不应报错: %v", err)
	}

	noSig := withDSN
	noSig.APISignatureSecret = ""
	if err := noSig.Validate(); err == nil || !strings.Contains(err.Error(), "API_SIGNATURE_SECRET") {
		t.Fatalf("prod 缺 API_SIGNATURE_SECRET 必须报错，实际 err=%v", err)
	}
	shortSig := withDSN
	shortSig.APISignatureSecret = "short-key"
	if err := shortSig.Validate(); err == nil || !strings.Contains(err.Error(), "API_SIGNATURE_SECRET") {
		t.Fatalf("过短 API_SIGNATURE_SECRET 必须报错，实际 err=%v", err)
	}
}

func TestValidateStorageConfig(t *testing.T) {
	base := Config{
		Env: EnvDev, Addr: ":8080", ReadHeaderTimeout: time.Second,
		ReadTimeout: time.Second, WriteTimeout: time.Second, IdleTimeout: time.Second,
		RequestTimeout: time.Second, MaxBodyBytes: 1 << 20, LogLevel: "info",
		Storage: StorageConfig{Driver: StorageDriverS3},
	}
	if err := base.Validate(); err == nil || !strings.Contains(err.Error(), "S3_ENDPOINT") {
		t.Fatalf("s3 缺必填配置必须报错，实际 err=%v", err)
	}
	base.Storage.S3Endpoint = "https://s3.example.com"
	base.Storage.S3Bucket = "starveil"
	base.Storage.S3AccessKey = "ak"
	base.Storage.S3SecretKey = "sk"
	if err := base.Validate(); err != nil {
		t.Fatalf("完整 s3 配置不应报错: %v", err)
	}
	base.Storage.Driver = "oss-unknown"
	if err := base.Validate(); err == nil || !strings.Contains(err.Error(), "STORAGE_DRIVER") {
		t.Fatalf("未知驱动必须报错，实际 err=%v", err)
	}
}

// validDSN 是 prod 的完整写法：parseTime 与 loc 都显式写全。
const validDSN = "user:pass@tcp(127.0.0.1:3306)/starveil" +
	"?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4"

// prod 的 DSN 缺 parseTime / loc 必须拒绝启动；同样一份 DSN 在 dev 只 Warn，
// 不能因为本地漏参数起不来。写错的 DSN 则任何环境都不放行。
func TestValidateDSNParams(t *testing.T) {
	base := Config{
		Env:                EnvProd,
		Addr:               ":8080",
		ReadHeaderTimeout:  time.Second,
		ReadTimeout:        time.Second,
		WriteTimeout:       time.Second,
		IdleTimeout:        time.Second,
		RequestTimeout:     time.Second,
		MaxBodyBytes:       1 << 20,
		LogLevel:           "info",
		AdminPassword:      "admin-pass-123",
		APISignatureSecret: "test-api-signature-secret-1234",
	}

	missing := base
	missing.DBDSN = "user:pass@tcp(127.0.0.1:3306)/starveil"
	err := missing.Validate()
	if err == nil {
		t.Fatal("prod 的 DSN 缺 parseTime 与 loc 必须报错")
	}
	for _, want := range []string{"parseTime", "loc", "tcp("} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("错误里应出现 %q（便于运维照着改），实际: %v", want, err)
		}
	}

	dev := missing
	dev.Env = EnvDev
	if err := dev.Validate(); err != nil {
		t.Fatalf("dev 缺参数只该 Warn，不该拒绝启动: %v", err)
	}

	broken := base
	broken.DBDSN = "user:pass@tcp(127.0.0.1:3306/starveil" // 括号不闭合
	if err := broken.Validate(); err == nil ||
		!strings.Contains(err.Error(), "DB_DSN") {
		t.Fatalf("非法 DSN 必须报错并点名 DB_DSN，实际: %v", err)
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	cases := map[string]Config{
		"env": {
			Env: "staging", Addr: ":8080", ReadHeaderTimeout: time.Second,
			ReadTimeout: time.Second, WriteTimeout: time.Second, IdleTimeout: time.Second,
			RequestTimeout: time.Second, MaxBodyBytes: 1 << 20, LogLevel: "info",
		},
		"body too small": {
			Env: EnvDev, Addr: ":8080", ReadHeaderTimeout: time.Second,
			ReadTimeout: time.Second, WriteTimeout: time.Second, IdleTimeout: time.Second,
			RequestTimeout: time.Second, MaxBodyBytes: 16, LogLevel: "info",
		},
		"log level": {
			Env: EnvDev, Addr: ":8080", ReadHeaderTimeout: time.Second,
			ReadTimeout: time.Second, WriteTimeout: time.Second, IdleTimeout: time.Second,
			RequestTimeout: time.Second, MaxBodyBytes: 1 << 20, LogLevel: "verbose",
		},
	}
	for name, c := range cases {
		if err := c.Validate(); err == nil {
			t.Fatalf("%s: 期望报错，实际通过", name)
		}
	}
}

func TestLoadDevDefaults(t *testing.T) {
	t.Setenv("ENV", "")
	t.Setenv("ADDR", "")
	t.Setenv("DB_DSN", "")
	// 清掉可能影响断言的自定义值。
	for _, k := range []string{"READ_TIMEOUT", "MAX_BODY_BYTES", "LOG_LEVEL"} {
		t.Setenv(k, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("dev 默认配置应可启动: %v", err)
	}
	if cfg.Env != EnvDev || cfg.Addr != "127.0.0.1:8080" {
		t.Fatalf("默认值不符: env=%s addr=%s", cfg.Env, cfg.Addr)
	}
}

// 解析失败必须让启动失败，而不是静默用默认值把配置错误吞掉。
func TestLoadRejectsUnparsableValues(t *testing.T) {
	t.Setenv("ENV", "dev")
	t.Setenv("READ_TIMEOUT", "30") // 漏单位
	t.Setenv("MAX_BODY_BYTES", "1m")

	_, err := Load()
	if err == nil {
		t.Fatal("非法的 READ_TIMEOUT / MAX_BODY_BYTES 必须拒绝启动")
	}
	for _, key := range []string{"READ_TIMEOUT", "MAX_BODY_BYTES"} {
		if !strings.Contains(err.Error(), key) {
			t.Fatalf("错误里应点名 %s，实际: %v", key, err)
		}
	}
}
