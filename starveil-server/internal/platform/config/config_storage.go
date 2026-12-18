package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

const (
	// StorageDriverLocal 默认本机目录存储（单机零破坏，亦兼容挂载 NFS/EFS）。
	StorageDriverLocal = "local"
	// StorageDriverS3 S3/OSS/COS/R2/MinIO 兼容对象存储。
	StorageDriverS3 = "s3"

	minAPISignatureSecretLen = 16
)

// StorageConfig 描述上传文件的存储后端配置。
type StorageConfig struct {
	Driver      string
	LocalDir    string
	S3Endpoint  string
	S3Region    string
	S3Bucket    string
	S3AccessKey string
	S3SecretKey string
	S3Prefix    string
	S3PathStyle bool
}

func loadStorageConfig(problems *[]string) StorageConfig {
	return StorageConfig{
		Driver:      strings.ToLower(getenv("STORAGE_DRIVER", StorageDriverLocal)),
		LocalDir:    getenv("UPLOAD_DIR", "data/uploads"),
		S3Endpoint:  getenv("S3_ENDPOINT", ""),
		S3Region:    getenv("S3_REGION", "us-east-1"),
		S3Bucket:    getenv("S3_BUCKET", ""),
		S3AccessKey: getenv("S3_ACCESS_KEY", ""),
		S3SecretKey: getenv("S3_SECRET_KEY", ""),
		S3Prefix:    getenv("S3_PREFIX", ""),
		S3PathStyle: getbool("S3_PATH_STYLE", true, problems),
	}
}

func getbool(key string, fallback bool, problems *[]string) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	switch strings.ToLower(raw) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		*problems = append(*problems, fmt.Sprintf("%s 不是合法布尔值: %q（用 true/false 或 1/0）", key, raw))
		return fallback
	}
}

func (c Config) checkStorage() string {
	driver := c.Storage.Driver
	if driver == "" || driver == StorageDriverLocal {
		return ""
	}
	if driver != StorageDriverS3 {
		return fmt.Sprintf("STORAGE_DRIVER 非法: %q（只接受 local / s3）", driver)
	}
	var missing []string
	if strings.TrimSpace(c.Storage.S3Endpoint) == "" {
		missing = append(missing, "S3_ENDPOINT")
	}
	if strings.TrimSpace(c.Storage.S3Bucket) == "" {
		missing = append(missing, "S3_BUCKET")
	}
	if strings.TrimSpace(c.Storage.S3AccessKey) == "" {
		missing = append(missing, "S3_ACCESS_KEY")
	}
	if strings.TrimSpace(c.Storage.S3SecretKey) == "" {
		missing = append(missing, "S3_SECRET_KEY")
	}
	if len(missing) > 0 {
		return "STORAGE_DRIVER=s3 缺少必填项: " + strings.Join(missing, "、")
	}
	u, err := url.Parse(strings.TrimSpace(c.Storage.S3Endpoint))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Sprintf("S3_ENDPOINT 非法: %q", c.Storage.S3Endpoint)
	}
	return ""
}

// checkAPISignatureSecret 要求生产环境必须配置足够强度的客户端接口签名密钥；
// dev 环境允许先空着起健康检查，但运行时仍会 fail-closed 拦截未签名客户端请求。
func (c Config) checkAPISignatureSecret() string {
	secret := strings.TrimSpace(c.APISignatureSecret)
	if secret == "" {
		if c.Env == EnvProd {
			return "prod 需要 API_SIGNATURE_SECRET（至少 16 位）"
		}
		return ""
	}
	if len(secret) < minAPISignatureSecretLen {
		return fmt.Sprintf("API_SIGNATURE_SECRET 至少 %d 位", minAPISignatureSecretLen)
	}
	return ""
}
