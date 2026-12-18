// Package storage 提供统一的对象存储抽象：默认落本机磁盘（零破坏单机部署），
// 同时提供零第三方依赖的 S3/OSS 兼容驱动（AWS SigV4），方便跨主机多实例扩容。
package storage

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"
)

// ErrNotFound 表示目标对象不存在（LocalFS 与 S3/OSS 统一口径）。
var ErrNotFound = errors.New("storage: 对象不存在")

// ErrInvalidKey 表示对象键名包含非法路径片段（如 ..、反斜杠、隐藏段）。
var ErrInvalidKey = errors.New("storage: 对象路径不合法")

// ObjectInfo 是存储对象的元数据快照。
type ObjectInfo struct {
	Key         string
	Size        int64
	ModTime     time.Time
	ContentType string
}

// Store 抽象上传文件的持久化后端（本地目录或对象存储）。
type Store interface {
	Put(ctx context.Context, key string, r io.Reader, contentType string) error
	Open(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error)
	Delete(ctx context.Context, key string) error
	List(ctx context.Context, prefix string) ([]ObjectInfo, error)
}

// CleanKey 校验并归一化对象键（相对路径、正斜杠、拒绝回溯/隐藏/反斜杠/控制字符）。
func CleanKey(raw string) (string, error) {
	key := strings.TrimPrefix(strings.TrimSpace(raw), "/")
	if key == "" || strings.HasSuffix(key, "/") || strings.Contains(key, `\`) {
		return "", ErrInvalidKey
	}
	for _, seg := range strings.Split(key, "/") {
		if !validSegment(seg) {
			return "", ErrInvalidKey
		}
	}
	return key, nil
}

// CleanPrefix 校验可选的前缀（空串表示根；非空时按段校验并去掉首尾斜杠）。
func CleanPrefix(raw string) (string, error) {
	p := strings.Trim(strings.TrimSpace(raw), "/")
	if p == "" {
		return "", nil
	}
	if strings.Contains(p, `\`) {
		return "", ErrInvalidKey
	}
	for _, seg := range strings.Split(p, "/") {
		if !validSegment(seg) {
			return "", ErrInvalidKey
		}
	}
	return p, nil
}

func validSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") {
		return false
	}
	for _, r := range seg {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
