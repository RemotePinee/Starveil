// 图库删除：从磁盘硬删一张已上传图片。
//
// 单独一个文件：上传/压缩/列目录已经占了主文件的篇幅，
// 删除是另一件事（路径校验 + 不可逆操作），拆开更容易对着检查。
package handlers

import (
	"errors"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/storage"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// DeleteUpload 从磁盘上直接删掉一张已上传图片（硬删除，没有回收站）。
//
// 图库是"选过的素材"，软删除只会让选择器越来越脏；运营删图就是要它消失。
// 只接受 `/uploads/YYYYMM/name.ext` 这一种形状：路径里出现 `..`、多层目录、
// 非图片扩展名一律拒绝，否则一个拼错就能删到 data/ 之外。
func (r *AdminRouter) DeleteUpload(w http.ResponseWriter, req *http.Request) {
	raw := req.URL.Query().Get("path")
	rel, err := uploadRelPath(raw)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	key := strings.TrimPrefix(filepath.ToSlash(rel), "uploads/")
	if err := r.uploadStore().Delete(req.Context(), key); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			transport.FailMsg(w, apierr.ParamInvalid, "图片不存在，可能已被删除")
			return
		}
		failInternal(w, req, "删除图片失败", err)
		return
	}
	transport.OK(w, map[string]string{"url": raw})
}

// uploadRelPath 把 `/uploads/YYYYMM/name.ext` 归一化成 `uploads/YYYYMM/name.ext`。
func uploadRelPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if !strings.HasPrefix(p, "/uploads/") {
		return "", errors.New("图片路径不合法")
	}
	clean := path.Clean(p)
	parts := strings.Split(strings.TrimPrefix(clean, "/uploads/"), "/")
	if len(parts) != 2 || !isMonthDir(parts[0]) || !isSafeUploadName(parts[1]) {
		return "", errors.New("图片路径不合法")
	}
	return filepath.Join("uploads", parts[0], parts[1]), nil
}

// isMonthDir 判断目录名是不是上传时写的 YYYYMM。
func isMonthDir(v string) bool {
	if len(v) != len("200601") {
		return false
	}
	for _, c := range v {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// isSafeUploadName 挡掉隐藏文件、路径分隔符与不在白名单里的扩展名。
func isSafeUploadName(v string) bool {
	if v == "" || strings.HasPrefix(v, ".") || strings.ContainsAny(v, "/\\") {
		return false
	}
	return isAllowedImageExt(strings.ToLower(filepath.Ext(v)))
}
