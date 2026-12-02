package handlers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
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
	d.Handle(http.MethodPost, "v1.user", "redeemPlan", h.redeemPlan)
}

func (h *Account) task(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	// POST = 领取奖励（客户端 v1.user/task 两种动词）
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		taskID := h.taskIDFromRequest(r, id)
		if taskID <= 0 {
			transport.Fail(w, apierr.ParamInvalid)
			return
		}
		points, _, cerr := h.svc.ClaimTask(r.Context(), id, taskID)
		if cerr != nil {
			transport.Fail(w, accountErrCode(cerr))
			return
		}
		// 客户端 ApiEnvelopeDto<ScoreDto>：score 是本次领取到的积分
		transport.OK(w, dto.ScoreResp{Score: strconv.Itoa(points)})
		return
	}

	list, _, err := h.svc.Tasks(r.Context(), id)
	if err != nil {
		failInternal(w, r, "任务状态查询失败", err)
		return
	}
	// 客户端 PointsTaskListDto 只有 list；积分余额由 v1.user/sign 下发
	transport.OK(w, dto.PointsTaskListResp{List: toTaskDTOs(list)})
}

// taskIDFromRequest 解析客户端回传的任务标识，三种写法都认：`task_id=3`、
// `key=3`（新客户端把 key 当 task_id 的字符串回传，见 toTaskDTOs）、`key=watch`。
//
// 最后一种来自旧插件：它按 task_action 串（sign/watch/share）标识任务，
// 直接 atoi 会得到 0，表现是"点了领取没反应"（服务层按不存在的 id 回参数错误）。
func (h *Account) taskIDFromRequest(r *http.Request, accountID int64) int {
	if id := atoi(r.PostFormValue("task_id")); id > 0 {
		return id
	}
	key := strings.TrimSpace(r.PostFormValue("key"))
	if key == "" {
		return 0
	}
	if id := atoi(key); id > 0 {
		return id
	}
	return h.taskIDByAction(r.Context(), accountID, key)
}

// taskIDByAction 按 task_action 串找任务 id，找不到回 0。
//
// 优先匹配任务的 task_action（后台改了任务名称也不会失效）；
// 没有 action 字段时再退回默认种子名映射。
func (h *Account) taskIDByAction(ctx context.Context, accountID int64, action string) int {
	items, _, err := h.svc.Tasks(ctx, accountID)
	if err != nil {
		return 0
	}
	for _, item := range items {
		if item.Action == action {
			return item.TaskID
		}
	}
	name := taskNameOfAction(action)
	if name == "" {
		return 0
	}
	for _, item := range items {
		if item.Name == name {
			return item.TaskID
		}
	}
	return 0
}

// taskNameOfAction 是 task_action → 种子任务名的映射（见 migrations/0011 的 task 插入）。
func taskNameOfAction(action string) string {
	switch action {
	case "sign":
		return "每日签到"
	case "watch":
		return "观看时长"
	case "share":
		return "分享一次"
	default:
		return ""
	}
}

func (h *Account) shareScore(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	points, _, _, err := h.svc.ShareScore(r.Context(), id)
	if err != nil {
		failInternal(w, r, "分享奖励失败", err)
		return
	}
	// 每天首次才有效；非首次 points=0，客户端据此不弹"获得积分"
	transport.OK(w, dto.ScoreResp{Score: strconv.Itoa(int(points))})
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
	transport.OK(w, toMemberGroupCatalog(list))
}

// redeemPlan 是 v1.user/redeemPlan：用积分兑换会员套餐（POST，参数 plan_id）。
//
// 为什么改名：v1.user/group 是"升级会员组"时代的名字，真实语义早就变成
// "按 member_plan.points_price 扣积分 + 按 plan.days 发会员"。名与义错位的结果是
// 每个读代码的人都要先反推它到底扣不扣钱，后台与客服也容易按旧名理解成"改组"。
// 旧客户端的 v1.user/group 别名已随客户端切版删掉：两条路径并存时，
// "哪条才是正式的"又变成要反推的问题，而别名本身不再有调用方。
//
// 参数从旧模型的 group_id 换成 plan_id：积分价挂在 member_plan 上（迁移 0053），
// 同一个会员组可以有好几档套餐，只传组 id 无从知道用户换的是哪一档、多少天、
// 该扣多少积分。响应仍是 GroupUpgradeDto（只有 msg），客户端结构不用改。
func (h *Account) redeemPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if _, err := h.svc.RedeemPlan(r.Context(), id, atoi(r.PostFormValue("plan_id"))); err != nil {
		redeemErrOrFail(w, r, err)
		return
	}
	// 花了多少积分 / 到期时间由 v1.user/detail 反映，GroupUpgradeDto 只有 msg
	transport.OK(w, dto.GroupUpgradeResp{Msg: "兑换成功"})
}

// redeemErrOrFail 给兑换的三类失败分配状态码：429 冷却、400 业务错误、9500 其余。
//
// 频控必须先判：accountErrCode 不认识 ContentThrottleError，会把它落到 9500
// 「服务异常」。用户连点两下看到"服务异常"，会当成兑换坏了反复重试。
func redeemErrOrFail(w http.ResponseWriter, r *http.Request, err error) {
	var te *service.ContentThrottleError
	if errors.As(err, &te) {
		transport.FailMsg(w, apierr.TooManyRequests, te.UserMessage())
		return
	}
	code := accountErrCode(err)
	if code == apierr.Internal {
		failInternal(w, r, "积分兑换失败", err)
		return
	}
	transport.Fail(w, code)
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
	transport.OK(w, dto.UploadFileResp{File: url})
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
	transport.OK(w, dto.UploadFileResp{File: url})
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
