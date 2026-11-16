package transport

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// UploadRoot 是上传落盘的根目录，与 handlers 里的写入路径保持一致。
const UploadRoot = "data/uploads"

// OwnerFunc 从请求里还原账号 id；未登录返回 (0,false)，且不写响应。
type OwnerFunc func(r *http.Request) (int64, bool)

// Uploads 只服务落盘文件，并给敏感目录加归属校验。
//
// 为什么不用 http.FileServer：它会为目录生成 HTML 索引，
// `/uploads/` 与 `/upload/` 两个前缀直接列出全部头像与提现收款码——
// 收款码上有姓名与二维码，等于把用户的资金入口整站公开。
// 这里目录请求一律 404，只放行真实存在的普通文件。
type Uploads struct {
	// Root 是落盘根目录。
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
	full := filepath.Join(u.Root, filepath.FromSlash(rel))
	if !withinRoot(u.Root, full) {
		http.NotFound(w, r)
		return
	}
	// full 是 Join 在已过 safeRel（无 ..、无绝对路径、无反斜杠、无隐藏段）
	// 的相对路径上拼出来的，withinRoot 又比对过一次前缀，不会跳出上传根目录。
	info, err := os.Stat(full) //nolint:gosec // 见 safeRel + withinRoot：校验通过后才 Stat
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, full) //nolint:gosec // 同上：full 由已校验的相对路径拼成，未含客户端可控段
}

// safeRel 只接受"具体文件"：目录、隐藏文件、回溯段、反斜杠全部拒绝。
//
// 反斜杠必须单独拒：它在 Linux 上只是普通文件名字符，在 Windows 上却是路径分隔符。
// `a\..\..\boot.ini` 在 Linux 的 filepath.Join 里原地不动，在 Windows 上会跳出
// 上传根目录——同一份代码两个平台语义不同，直接禁掉最省事。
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

// withinRoot 在 Abs + Clean 之后比对一次前缀：safeRel 已挡掉回溯段与反斜杠，
// 这一层是纵深防御——哪天 safeRel 被改松，这里仍然拦得住跳出根目录的路径。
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
