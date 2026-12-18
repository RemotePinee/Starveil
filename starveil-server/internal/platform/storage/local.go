package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// DefaultLocalRoot 是单机部署默认的上传根目录（与历史 data/uploads 一致）。
const DefaultLocalRoot = "data/uploads"

// LocalFS 基于本机目录（或挂载的 NFS/EFS 共享卷）实现 Store。
type LocalFS struct {
	root string
}

// NewLocalFS 构造本机存储驱动；root 为空时退回 DefaultLocalRoot。
func NewLocalFS(root string) *LocalFS {
	r := strings.TrimSpace(root)
	if r == "" {
		r = DefaultLocalRoot
	}
	return &LocalFS{root: r}
}

// Root 返回当前落盘根目录。
func (l *LocalFS) Root() string { return l.root }

// Put 原子写入目标对象：先写同目录临时文件，成功后再 Rename 覆盖，避免半截文件落盘。
func (l *LocalFS) Put(ctx context.Context, key string, r io.Reader, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	full, err := l.resolvePath(key)
	if err != nil {
		return err
	}
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("storage: 创建目录失败: %w", err)
	}
	return writeAtomic(dir, full, r)
}

func writeAtomic(dir, dst string, r io.Reader) error {
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return fmt.Errorf("storage: 创建临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := io.Copy(tmp, r); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("storage: 写入文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("storage: 关闭文件失败: %w", err)
	}
	// 临时文件默认 0600，同机 nginx 静态托管或备份进程需要同组可读（0640）。
	_ = os.Chmod(tmpPath, 0o640) //nolint:gosec // 0640 允许属主读写、同组只读，不给其他人权限
	if err := os.Rename(tmpPath, dst); err != nil {
		return fmt.Errorf("storage: 提交文件失败: %w", err)
	}
	ok = true
	return nil
}

// Open 只打开真实存在的普通文件（拒绝目录与符号链接穿越），返回可供 ServeContent 的 *os.File。
func (l *LocalFS) Open(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, ObjectInfo{}, err
	}
	clean, err := CleanKey(key)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	full, err := l.resolvePath(clean)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	info, err := os.Stat(full) //nolint:gosec // full 已由 CleanKey + withinRoot 校验
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ObjectInfo{}, ErrNotFound
		}
		return nil, ObjectInfo{}, err
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return nil, ObjectInfo{}, ErrNotFound
	}
	f, err := os.Open(full) //nolint:gosec // full 已由 CleanKey + withinRoot 校验
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ObjectInfo{}, ErrNotFound
		}
		return nil, ObjectInfo{}, err
	}
	return f, ObjectInfo{
		Key:         clean,
		Size:        info.Size(),
		ModTime:     info.ModTime(),
		ContentType: mime.TypeByExtension(strings.ToLower(path.Ext(clean))),
	}, nil
}

// Delete 硬删除对象；不存在时统一返回 ErrNotFound。
func (l *LocalFS) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	full, err := l.resolvePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return fmt.Errorf("storage: 删除文件失败: %w", err)
	}
	return nil
}

// List 列举根目录（或指定前缀子目录）下的普通文件；目录不存在时视为空结果。
func (l *LocalFS) List(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cleanPrefix, err := CleanPrefix(prefix)
	if err != nil {
		return nil, err
	}
	base := l.root
	if cleanPrefix != "" {
		base = filepath.Join(l.root, filepath.FromSlash(cleanPrefix))
		if !withinRoot(l.root, base) {
			return nil, ErrInvalidKey
		}
	}
	out := make([]ObjectInfo, 0, 64)
	walkErr := filepath.WalkDir(base, func(p string, d os.DirEntry, wErr error) error {
		return l.visitEntry(ctx, p, d, wErr, &out)
	})
	if errors.Is(walkErr, os.ErrNotExist) {
		return []ObjectInfo{}, nil
	}
	return out, walkErr
}

func (l *LocalFS) visitEntry(ctx context.Context, p string, d os.DirEntry, wErr error, out *[]ObjectInfo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if wErr != nil {
		if errors.Is(wErr, os.ErrNotExist) {
			return nil
		}
		return wErr
	}
	if d.IsDir() {
		if p != l.root && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		return nil
	}
	if strings.HasPrefix(d.Name(), ".") {
		return nil
	}
	info, err := d.Info()
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	rel, err := filepath.Rel(l.root, p)
	if err != nil {
		return nil
	}
	key := filepath.ToSlash(rel)
	*out = append(*out, ObjectInfo{
		Key:         key,
		Size:        info.Size(),
		ModTime:     info.ModTime(),
		ContentType: mime.TypeByExtension(strings.ToLower(path.Ext(key))),
	})
	return nil
}

func (l *LocalFS) resolvePath(key string) (string, error) {
	clean, err := CleanKey(key)
	if err != nil {
		return "", err
	}
	full := filepath.Join(l.root, filepath.FromSlash(clean))
	if !withinRoot(l.root, full) {
		return "", ErrInvalidKey
	}
	return full, nil
}

func withinRoot(root, full string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	fullAbs, err := filepath.Abs(full)
	if err != nil {
		return false
	}
	return fullAbs == rootAbs || strings.HasPrefix(fullAbs, rootAbs+string(filepath.Separator))
}
