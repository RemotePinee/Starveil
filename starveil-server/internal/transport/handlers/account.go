package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/storage"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// Account 是账号域的 HTTP 处理器（登录 / 注册 / 资料 / 改名）。
type Account struct {
	svc *service.AccountService
	/*
	 * payCfg 是收银台要用的易支付商户参数，由 :app 装配时注入。
	 *
	 * 这条链路曾经自己读一遍环境变量（与 config 各读一份同一组键），改一个键名要改两处、
	 * 漏一处就静默走默认值。收敛到这一处之后，`EPAY_NOTIFY_URL` 这种"少配就收不到钱"
	 * 的键只有一个来源。
	 */
	payCfg service.PaymentConfig
	// qr 是扫码登录的票据存储；与账号服务同生命周期（进程内单实例）。
	qr *service.QRLoginService
	// uploads 是用户头像与提现收款码的统一对象存储（默认本机目录，可切换 S3/OSS）。
	uploads storage.Store
}

// NewAccount 构造处理器。
func NewAccount(svc *service.AccountService) *Account {
	return &Account{svc: svc, qr: service.NewQRLoginService(svc)}
}

// SetPayConfig 注入收银台参数；没有支付服务时传零值，收银台会回"支付通道未配置"。
func (h *Account) SetPayConfig(cfg service.PaymentConfig) { h.payCfg = cfg }

// SetUploadStore 注入用户上传存储后端（头像与提现收款码）。
func (h *Account) SetUploadStore(s storage.Store) { h.uploads = s }

func (h *Account) uploadStore() storage.Store {
	if h.uploads != nil {
		return h.uploads
	}
	return storage.NewLocalFS(transport.UploadRoot)
}

// Register 挂载账号相关接口。
//
// 路径与客户端 ApiPaths 对齐：v1.auth/login、v1.auth/register、
// v1.user/detail、v1.user/index。
func (h *Account) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodPost, "v1.auth", "login", h.login)
	d.Handle(http.MethodPost, "v1.auth", "register", h.register)
	h.RegisterQR(d)
	d.Handle(http.MethodGet, "v1.user", "detail", h.detail)
	d.Handle(http.MethodPost, "v1.user", "index", h.updateIndex)
	h.RegisterActivity(d)
	h.RegisterCommerce(d)
	h.RegisterTask(d)
	h.RegisterPayInfo(d)
	h.RegisterAuthExtra(d)
}

func (h *Account) login(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	sess, err := h.svc.Login(r.Context(), r.PostFormValue("user_name"), r.PostFormValue("user_pwd"), clientIP(r))
	if err != nil {
		failMapped(w, r, accountErrCode(err), "登录失败", err)
		return
	}
	setSessionCookies(w, r, sess)
	transport.OK(w, toUserInfoDTO(sess.Profile, ""))
}

func (h *Account) register(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	sess, err := h.svc.Register(r.Context(), r.PostFormValue("user_name"), r.PostFormValue("user_pwd"), r.PostFormValue("code"), clientIP(r))
	if err != nil {
		failMapped(w, r, accountErrCode(err), "注册失败", err)
		return
	}
	setSessionCookies(w, r, sess)
	transport.OK(w, toUserInfoDTO(sess.Profile, ""))
}

func (h *Account) detail(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	profile, err := h.svc.Detail(r.Context(), id)
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	// 会员组块与组名来自同一次 account_group 查询：分开查会多一次往返，
	// 还可能出现「组名换了、价格还是旧的」这种半新半旧的响应。
	group := h.groupInfo(r.Context(), profile.GroupID)
	out := toUserInfoDTO(profile, groupNameOf(group))
	if group != nil {
		out.Group = group
	}
	h.fillTotals(r, id, &out)
	transport.OK(w, out)
}

// fillTotals 补资料页上两个不在 account 单行里的字段。
//
//   - user_gold ← account.gold（迁移 0030）。库里没有金币业务（提现是把积分按
//     gold_per_yuan 换算成金额，从不写金币），所以当前恒 0 是预期值；
//     建列只为将来不用改契约就能出真数。
//   - view_seconds ← SUM(view_seconds_daily.seconds)，即累计观看秒数。
//
// 聚合失败时保留 0：资料页其余字段不该因为一次统计失败整页报错。
func (h *Account) fillTotals(r *http.Request, id int64, out *dto.UserInfoResp) {
	totals, err := h.svc.Totals(r.Context(), id)
	if err != nil {
		return
	}
	// 客户端 user_gold 是 String：出 "0" 而不是空串，页面显示 0 元而不是空白。
	out.Gold = strconv.FormatFloat(totals.Gold, 'f', -1, 64)
	out.ViewSeconds = int64(totals.ViewSeconds)
}

// groupInfo 组装资料页的 group 块：组名 + 四个时长档价格。
//
// 四个价格读 account_group 的 points_* 列；缺配置时为 0（客户端不画该档位）。
// 读不到出 nil（客户端按「未开通」画），不让资料页因为一次附加查询失败而整页失败。
func (h *Account) groupInfo(ctx context.Context, groupID int) *dto.UserGroupResp {
	if groupID <= 0 {
		return nil
	}
	groups, err := h.svc.Groups(ctx)
	if err != nil {
		return nil
	}
	for _, g := range groups {
		if g.ID == groupID {
			return &dto.UserGroupResp{
				GroupID: g.ID, GroupName: g.Name, GroupStatus: 1,
				GroupPointsDay: g.PointsDay, GroupPointsWeek: g.PointsWeek,
				GroupPointsMonth: g.PointsMonth, GroupPointsYear: g.PointsYear,
			}
		}
	}
	return nil
}

// groupNameOf 取组名（nil 出空串）。
func groupNameOf(g *dto.UserGroupResp) string {
	if g == nil {
		return ""
	}
	return g.GroupName
}

func (h *Account) updateIndex(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if err := h.svc.UpdateNickname(r.Context(), id, r.PostFormValue("user_nick_name")); err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// currentAccount 从 cookie 还原登录态；失败时已写响应。
func (h *Account) currentAccount(w http.ResponseWriter, r *http.Request) (int64, bool) {
	cUserID, err := r.Cookie(account.CookieUserID)
	if err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return 0, false
	}
	cName, err := r.Cookie(account.CookieUserName)
	if err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return 0, false
	}
	cCheck, err := r.Cookie(account.CookieUserCheck)
	if err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return 0, false
	}
	id, err := h.svc.Authenticate(r.Context(), atoi64(cUserID.Value), cName.Value, cCheck.Value)
	if err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return 0, false
	}
	return id, true
}

// currentAccountOrZero 尝试取登录态；未登录返回 (0,false) 但不写响应。
func (h *Account) currentAccountOrZero(r *http.Request) (int64, bool) {
	cID, err1 := r.Cookie(account.CookieUserID)
	cName, err2 := r.Cookie(account.CookieUserName)
	cCheck, err3 := r.Cookie(account.CookieUserCheck)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	id, err := h.svc.Authenticate(r.Context(), atoi64(cID.Value), cName.Value, cCheck.Value)
	if err != nil {
		return 0, false
	}
	return id, true
}

// accountErrCode 把业务错误映射成响应码。
func accountErrCode(err error) apierr.Code {
	switch {
	case errors.Is(err, service.ErrBadCredentials):
		return apierr.Unauthorized
	case errors.Is(err, service.ErrBanned):
		return apierr.Forbidden
	case errors.Is(err, service.ErrPriceChanged):
		// 409：客户端展示的价与服务端实价不一致，属于"数据变了"而不是参数填错。
		return apierr.Conflict
	case errors.Is(err, service.ErrUsernameTaken),
		errors.Is(err, service.ErrWeakInput),
		errors.Is(err, service.ErrBadSmsCode),
		errors.Is(err, service.ErrMemberDisabled),
		errors.Is(err, service.ErrCardInvalid),
		errors.Is(err, service.ErrWithdrawTooSmall),
		errors.Is(err, service.ErrInsufficientPoints),
		errors.Is(err, service.ErrOrderNotFound),
		errors.Is(err, service.ErrPlanUnavailable),
		// 套餐在售但没开放积分兑换：参数本身没错，只是这一档换不了，
		// 客户端据此把兑换按钮置灰；归 500 会让人以为整条链路挂了。
		errors.Is(err, service.ErrPlanNotRedeemable),
		errors.Is(err, service.ErrPayChannelInvalid):
		return apierr.ParamInvalid
	case errors.Is(err, service.ErrSmsBlocked), errors.Is(err, service.ErrSmsTooOften):
		return apierr.TooManyRequests
	default:
		return apierr.Internal
	}
}

// failMapped 按错误码分流：业务错误回原文，内部错误只回固定文案并记日志。
//
// accountErrCode 把未识别的错误一律归到 apierr.Internal，而那些错误的原文是
// repo/service 的 %w 包装链（"dial tcp 127.0.0.1:3306: connect: connection refused"），
// 回给用户既没用，也把内网拓扑说出去了。
func failMapped(w http.ResponseWriter, r *http.Request, code apierr.Code, msg string, err error) {
	if code == apierr.Internal {
		failInternal(w, r, msg, err)
		return
	}
	transport.FailMsg(w, code, err.Error())
}
