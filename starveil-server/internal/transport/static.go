package transport

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/platform/storage"
)

// UploadRoot 是上传落盘的默认根目录（单机本地存储），与 storage.DefaultLocalRoot 保持一致。
const UploadRoot = storage.DefaultLocalRoot

// OwnerFunc 从请求里还原账号 id；未登录返回 (0,false)，且不写响应。
type OwnerFunc func(r *http.Request) (int64, bool)

// Uploads 只服务已存储的上传文件，并给敏感目录加归属校验。
//
// 为什么不用 http.FileServer：它会为目录生成 HTML 索引，
// `/uploads/` 与 `/upload/` 两个前缀直接列出全部头像与提现收款码——
// 收款码上有姓名与二维码，等于把用户的资金入口整站公开。
// 这里目录请求一律 404，只放行真实存在的普通对象，且统一走 storage.Store 兼容本地与 S3/OSS。
type Uploads struct {
	// Store 是统一上传存储后端；为 nil 时按 Root 回退到本地目录存储。
	Store storage.Store
	// Root 是兼容旧构造方式的本地目录路径。
	Root string
	// Owner 解析登录态；为 nil 时敏感目录一律 404（而不是裸奔）。
	Owner OwnerFunc
}

// sensitivePrefix 是需要登录 + 归属校验的相对路径前缀（目前只有提现收款码）。
//
// 常量而不是切片变量：这张表决定"谁能看别人的收款码"，能被运行时改写就是提权入口。
const sensitivePrefix = "withdraw/"

// ServeHTTP 服务一个上传文件。
func (u Uploads) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, "/")
	if !safeRel(rel) || (isSensitive(rel) && !u.owns(r, rel)) {
		// 敏感文件校验失败也回 404：403 会告诉探测者"这个路径确实有东西"。
		http.NotFound(w, r)
		return
	}
	store := u.store()
	rc, info, err := store.Open(r.Context(), rel)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) || errors.Is(err, storage.ErrInvalidKey) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer func() { _ = rc.Close() }()

	if rs, ok := rc.(io.ReadSeeker); ok {
		http.ServeContent(w, r, path.Base(rel), info.ModTime, rs)
		return
	}
	serveStream(w, r, rel, info, rc)
}

func (u Uploads) store() storage.Store {
	if u.Store != nil {
		return u.Store
	}
	return storage.NewLocalFS(u.Root)
}

func serveStream(w http.ResponseWriter, r *http.Request, rel string, info storage.ObjectInfo, rc io.Reader) {
	ct := info.ContentType
	if ct == "" {
		ct = mime.TypeByExtension(strings.ToLower(path.Ext(rel)))
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if info.Size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
	}
	if !info.ModTime.IsZero() {
		w.Header().Set("Last-Modified", info.ModTime.UTC().Format(http.TimeFormat))
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = io.Copy(w, rc)
}

// safeRel 只接受"具体文件"：目录、隐藏文件、回溯段、反斜杠全部拒绝。
func safeRel(rel string) bool {
	if rel == "" || strings.HasSuffix(rel, "/") || strings.Contains(rel, `\`) {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") {
			return false
		}
	}
	return true
}

// isSensitive 判断是否落在需要归属校验的目录。
func isSensitive(rel string) bool {
	return strings.HasPrefix(rel, sensitivePrefix)
}

// owns 校验提现收款码归属。
//
// 文件名由服务端拼成 `<账号id>_<时间戳>.<ext>`（见 handlers.saveUpload），
// 所以下划线前那段就是属主；对不上就不该让任何登录用户互相看到收款码。
func (u Uploads) owns(r *http.Request, rel string) bool {
	if u.Owner == nil {
		return false
	}
	id, ok := u.Owner(r)
	if !ok || id <= 0 {
		return false
	}
	head, _, found := strings.Cut(path.Base(rel), "_")
	if !found {
		return false
	}
	ownerID, err := strconv.ParseInt(head, 10, 64)
	return err == nil && ownerID == id
}
