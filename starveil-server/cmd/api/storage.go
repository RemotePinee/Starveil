package main

import (
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/platform/config"
	"github.com/RemotePinee/starveil-server/internal/platform/storage"
)

// openStorage 按 STORAGE_DRIVER 构造统一对象存储后端（默认本地目录，可选 S3/OSS）。
func openStorage(cfg config.Config) (storage.Store, error) {
	switch cfg.Storage.Driver {
	case "", config.StorageDriverLocal:
		return storage.NewLocalFS(cfg.Storage.LocalDir), nil
	case config.StorageDriverS3:
		return storage.NewS3(storage.S3Config{
			Endpoint:     cfg.Storage.S3Endpoint,
			Region:       cfg.Storage.S3Region,
			Bucket:       cfg.Storage.S3Bucket,
			AccessKey:    cfg.Storage.S3AccessKey,
			SecretKey:    cfg.Storage.S3SecretKey,
			Prefix:       cfg.Storage.S3Prefix,
			UsePathStyle: cfg.Storage.S3PathStyle,
		})
	default:
		return nil, fmt.Errorf("未知存储驱动: %q", cfg.Storage.Driver)
	}
}
