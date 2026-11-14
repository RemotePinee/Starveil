package handlers

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// 任务中心 / 会员组 / 头像上传。

// RegisterTask 挂载任务与会员组接口。
//
//nolint:dupl // 路由注册表逐条列路径，重复的是"路径→处理器"声明本身，抽象反而更难读
func (h *Account) RegisterTask(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.user", "task", h.task)
	d.Handle(http.MethodPost, "v1.user", "task", h.task)
	d.Handle(http.MethodPost, "v1.user", "shareScore", h.shareScore)
	d.Handle(http.MethodPost, "v1.user", "watchClaim", h.watchClaim)
	// 客户端契约：v1.upload/user（multipart 字段 file）；旧名保留
	d.Handle(http.MethodPost, "v1.upload", "user", h.uploadAvatar)
	d.Handle(http.MethodPost, "v1.upload", "withdraw", h.uploadWithdraw)
	d.Handle(http.MethodPost, "v1.user", "upload", h.uploadAvatar)
	d.Handle(http.MethodGet, "v1.user", "groups", h.groups)
	d.Handle(http.MethodPost, "v1.user", "group", h.upgradeGroup)
}

func (h *Account) task(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	// POST = 领取奖励（客户端 v1.user/task 两种动词）
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		points, balance, cerr := h.svc.ClaimTask(r.Context(), id, atoi(r.PostFormValue("task_id")))
		if cerr != nil {
			transport.Fail(w, accountErrCode(cerr))
			return
		}
		transport.OK(w, map[string]any{"points": points, "balance": balance})
		return
	}
	list, points, err := h.svc.Tasks(r.Context(), id)
	if err != nil {
		failInternal(w, r, "任务状态查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "points": points})
}

func (h *Account) shareScore(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	points, applied, balance, err := h.svc.ShareScore(r.Context(), id)
	if err != nil {
		failInternal(w, r, "分享奖励失败", err)
		return
	}
	transport.OK(w, map[string]any{"points": points, "applied": applied, "balance": balance})
}

func (h *Account) watchClaim(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	seconds, applied, balance, err := h.svc.WatchClaim(r.Context(), id)
	if err != nil {
		failInternal(w, r, "观看奖励失败", err)
		return
	}
	transport.OK(w, map[string]any{"view_seconds": seconds, "applied": applied, "balance": balance})
}

func (h *Account) groups(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Groups(r.Context())
	if err != nil {
		failInternal(w, r, "会员组查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *Account) upgradeGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	cost, expires, err := h.svc.UpgradeGroup(r.Context(), id, atoi(r.PostFormValue("group_id")))
	if err != nil {
		code := accountErrCode(err)
		if errors.Is(err, service.ErrInsufficientPoints) {
			code = apierr.ParamInvalid
		}
		transport.Fail(w, code)
		return
	}
	transport.OK(w, map[string]any{
		"cost": cost, "expires_at": expires.Format("2006-01-02 15:04:05"),
	})
}

// uploadAvatar 接收头像文件并落盘。
//
// 约束：单文件 ≤2MB、只接受 jpeg/png/webp；文件名由服务端按账号 id 生成，
// 不使用客户端提供的文件名（避免路径穿越与覆盖他人文件）。
func (h *Account) uploadAvatar(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "文件过大或格式错误")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少文件")
		return
	}
	defer func() { _ = file.Close() }()

	url, err := saveAvatar(id, file, header.Header.Get("Content-Type"))
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	if err := h.svc.SetAvatar(r.Context(), id, url); err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OK(w, map[string]string{"avatar": url})
}

// uploadWithdraw 提现收款码上传：返回 `data.file`，提交提现时原样作为 qrcode 回传。
//
// 路径前缀固定 /upload/withdraw/（客户端与插件都按这个前缀校验）。
func (h *Account) uploadWithdraw(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "文件过大或格式错误")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少文件")
		return
	}
	defer func() { _ = file.Close() }()

	url, err := saveUpload(file, header.Header.Get("Content-Type"), "withdraw",
		strconv.FormatInt(id, 10)+"_"+strconv.FormatInt(time.Now().Unix(), 10))
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]string{"file": url})
}

// saveAvatar 校验类型并落盘，返回可访问路径。
// saveUpload 通用落盘：文件名由服务端拼，扩展名走白名单。
func saveUpload(src io.Reader, contentType, dir, name string) (string, error) {
	ext := extensionOf(contentType)
	if ext == "" {
		return "", errors.New("只支持 jpeg/png/webp")
	}
	full := filepath.Join("data", "uploads", dir)
	if err := os.MkdirAll(full, 0o750); err != nil {
		return "", errors.New("创建上传目录失败")
	}
	//nolint:gosec // 文件名由服务端拼出（账号 id + 时间戳 + 白名单扩展名）
	dst, err := os.Create(filepath.Join(full, name+ext))
	if err != nil {
		return "", errors.New("保存文件失败")
	}
	defer func() { _ = dst.Close() }()
	if _, err := io.Copy(dst, src); err != nil {
		return "", errors.New("写入文件失败")
	}
	return "/upload/" + dir + "/" + name + ext, nil
}

func saveAvatar(accountID int64, src io.Reader, contentType string) (string, error) {
	ext := extensionOf(contentType)
	if ext == "" {
		return "", errors.New("只支持 jpeg/png/webp")
	}
	dir := filepath.Join("data", "uploads", "avatar")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", errors.New("创建上传目录失败")
	}
	//nolint:gosec // 文件名由服务端按账号 id + 白名单扩展名拼出，不含客户端输入
	dst, err := os.Create(filepath.Join(dir, "u"+strconv.FormatInt(accountID, 10)+ext))
	if err != nil {
		return "", errors.New("保存文件失败")
	}
	defer func() { _ = dst.Close() }()
	if _, err := io.Copy(dst, src); err != nil {
		return "", errors.New("写入文件失败")
	}
	return "/uploads/avatar/u" + strconv.FormatInt(accountID, 10) + ext, nil
}

func extensionOf(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ""
	}
}
