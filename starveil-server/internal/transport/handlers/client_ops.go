package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 广告 / 评论 / 留言 / 弹幕 / 试看。

// 激励视频的口径：秒数默认 5、夹在 1..60；可播片源优先后台上传，其次外链。
// 键名与旧插件 Support\AdReward 逐字一致（三处共用同一组设置）。
const (
	adDefaultSeconds = 5
	adMinSeconds     = 1
	adMaxSeconds     = 60
	adSecondsKey     = "ad_reward_seconds"
	adVideoUploadKey = "ad_reward_video_upload"
	adVideoURLKey    = "ad_reward_video"
)

// RegisterOps 挂载互动类接口。
func (h *ClientContent) RegisterOps(d *transport.Dispatcher) {
	d.Handle(http.MethodPost, "v1.ad", "session", h.adSession)
	d.Handle(http.MethodPost, "v1.ad", "progress", h.adProgress)
	d.Handle(http.MethodPost, "v1.ad", "complete", h.adComplete)

	// 客户端用裸路径 v1.comment / v1.gbook / v1.danmu，动词区分读写
	d.Handle(http.MethodGet, "v1.comment", "", h.comments)
	d.Handle(http.MethodPost, "v1.comment", "", h.addComment)
	d.Handle(http.MethodGet, "v1.comment", "index", h.comments)
	d.Handle(http.MethodPost, "v1.comment", "add", h.addComment)

	d.Handle(http.MethodGet, "v1.gbook", "", h.gbook)
	d.Handle(http.MethodPost, "v1.gbook", "", h.addGbook)
	d.Handle(http.MethodGet, "v1.gbook", "index", h.gbook)
	d.Handle(http.MethodPost, "v1.gbook", "add", h.addGbook)

	d.Handle(http.MethodGet, "v1.danmu", "", h.danmaku)
	d.Handle(http.MethodPost, "v1.danmu", "", h.addDanmaku)
	d.Handle(http.MethodGet, "v1.danmu", "index", h.danmaku)
	d.Handle(http.MethodPost, "v1.danmu", "add", h.addDanmaku)

	d.Handle(http.MethodGet, "v1.user", "checkVodTrySee", h.trySee)
}

// adSession 领会话：客户端只读 token / seconds / video_url，
// 服务端算出的过期时间不给客户端（它按 token 失效与否判断即可）。
func (h *ClientContent) adSession(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	token, _, err := h.svc.AdSession(r.Context(), id,
		atoi(r.PostFormValue("vod_id")), atoi(r.PostFormValue("episode_number")), r.PostFormValue("slot"))
	if err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	// video_url 取后台配的激励片源（上传优先、其次外链）。没配时出空串：
	// 客户端回落到自有广告素材，会话照签——挡在这里等于"没配广告就永远解不了锁"。
	transport.OK(w, dto.AdSessionResp{
		Token:    token,
		Seconds:  h.adRewardSeconds(r.Context()),
		VideoURL: h.adRewardVideo(r.Context()),
	})
}

// adRewardVideo 返回激励视频可播地址：上传优先、其次外链，都没配出空串。
//
// 原样下发不补域名：运营可以填站内相对路径（/upload/ad/x.mp4），拼域名是客户端的事
// （与 AvatarDto 的约定一致）。
func (h *ClientContent) adRewardVideo(ctx context.Context) string {
	return adRewardVideoFrom(h.settingString(ctx, adVideoUploadKey), h.settingString(ctx, adVideoURLKey))
}

// adRewardVideoFrom 是"上传优先、其次外链"的唯一实现。
//
// 两个入口共用：startup 的 `ads.ad_reward_video`（告诉客户端配没配片源）与
// v1.ad/session 的 `video_url`（真正要播的地址）。各写一遍"谁优先"迟早漂移成
// "启动配置说配了、签会话时又说没配"，而这种漂移只有用户点开广告才会发现。
func adRewardVideoFrom(upload, external string) string {
	if up := strings.TrimSpace(upload); up != "" {
		return up
	}
	return strings.TrimSpace(external)
}

// adRewardSeconds 是看满多少秒算完成，夹在 1..60（旧插件 AdReward::videoSeconds 同口径）。
//
// 上限 60 而不是 30：客户端倒计时读 startup 的 sdk_excitation.seconds（那边夹 1..30），
// 这里判的是真实播放秒数，运营偶尔会放 30 秒以上的素材。填 3600 等于永远看不完。
func (h *ClientContent) adRewardSeconds(ctx context.Context) int {
	n := atoi(h.settingString(ctx, adSecondsKey))
	if n <= 0 {
		n = adDefaultSeconds
	}
	if n < adMinSeconds {
		return adMinSeconds
	}
	if n > adMaxSeconds {
		return adMaxSeconds
	}
	return n
}

// settingString 读字符串配置；读失败按空串处理（缺配置等于该特性未启用）。
func (h *ClientContent) settingString(ctx context.Context, key string) string {
	v, err := h.accounts.svc.Setting(ctx, key, "")
	if err != nil {
		return ""
	}
	return v
}

// adProgress 记录观看进度（客户端播放广告时上报，服务端只做心跳，不改状态）。
//
// `data` 必须是 `{"ok":1}`：客户端声明 AdProgressDto 并走 requireData，
// 出 null 会被判成业务失败，播放器会以为进度没记上。
func (h *ClientContent) adProgress(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.accounts.currentAccount(w, r); !ok {
		return
	}
	transport.OK(w, dto.AdProgressResp{OK: 1})
}

// adComplete 核销会话。`unlocked == 1` 才表示服务端真写了本集解锁记录。
func (h *ClientContent) adComplete(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if err := h.svc.AdComplete(r.Context(), r.PostFormValue("token"), id); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	transport.OK(w, dto.AdCompleteResp{Unlocked: 1})
}

// comments 出分页壳：客户端 CommentListDto 需要 total/page/limit/list 四项。
//
// 列表不要求登录（游客也要能看评论），但照样带上当前账号：自己的待审评论
// 只有本人看得见，否则发完刷新一次就以为丢了。
func (h *ClientContent) comments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := atoiDefault(q.Get("page"), 1)
	limit := atoiDefault(q.Get("limit"), 20)
	accountID, _ := h.accounts.currentAccountOrZero(r)
	list, total, err := h.svc.Comments(r.Context(), atoi(q.Get("vod_id")), page, limit, accountID)
	if err != nil {
		accountErrOrFail(w, r, "评论列表失败", err)
		return
	}
	transport.OK(w, dto.CommentListResp{
		Total: total, Page: page, Limit: limit, List: toCommentDTOs(list),
	})
}

// addComment 客户端声明 data 为 Unit，发 null（只按 code 判成功）。
//
// 文案改成"待审"而不是"已发布"：评论现在要过审才出现在别人面前，
// 说已发布会让用户以为审核不存在，下一刷看不到就来找客服。
func (h *ClientContent) addComment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if _, err := h.svc.AddComment(r.Context(), atoi(r.PostFormValue("vod_id")), id,
		r.PostFormValue("content"), clientIP(r)); err != nil {
		contentErrOrFail(w, r, "发评论失败", err)
		return
	}
	transport.OKMsg(w, "评论已提交，审核通过后可见", nil)
}

func (h *ClientContent) gbook(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Gbook(r.Context(), atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "留言列表失败", err)
		return
	}
	transport.OK(w, dto.GbookListResp{List: toGbookDTOs(list)})
}

// addGbook 的 data 必须是**字符串**：客户端声明 ApiEnvelopeDto<String>，
// 下发 {"id":1} 这种对象会在反序列化时直接失败（提示"数据解析失败"）。
func (h *ClientContent) addGbook(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if _, err := h.svc.AddGbook(r.Context(), id, r.PostFormValue("content"), clientIP(r)); err != nil {
		contentErrOrFail(w, r, "留言失败", err)
		return
	}
	transport.OK(w, "留言已提交")
}

// danmaku 弹幕列表；accountID 用来把自己的待审弹幕也列出来。
func (h *ClientContent) danmaku(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	accountID, _ := h.accounts.currentAccountOrZero(r)
	list, err := h.svc.Danmaku(r.Context(), atoi(q.Get("vod_id")), atoi(q.Get("episode_index")),
		atoi(q.Get("limit")), accountID)
	if err != nil {
		accountErrOrFail(w, r, "弹幕列表失败", err)
		return
	}
	transport.OK(w, dto.DanmuListResp{List: toDanmuDTOs(list)})
}

// addDanmaku 写弹幕（待审）。IP 只用于冷却的兜底维度，账号维度优先。
func (h *ClientContent) addDanmaku(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	in := mysql.DanmakuSend{
		VodID:     atoi(r.PostFormValue("vod_id")),
		EpisodeNo: atoi(r.PostFormValue("episode_index")),
		AccountID: id,
		Content:   r.PostFormValue("content"),
		At:        atoi(r.PostFormValue("at")),
		Color:     r.PostFormValue("color"),
		IP:        clientIP(r),
	}
	if err := h.svc.AddDanmaku(r.Context(), in); err != nil {
		contentErrOrFail(w, r, "发弹幕失败", err)
		return
	}
	transport.OKMsg(w, "ok", nil)
}

// contentErrOrFail 把"发得太快"翻成 429 + 可读文案，其余错误走通用映射。
//
// 429 而不是 400：客户端据此显示「请 N 秒后再试」并做倒计时；归到参数错误
// 会让用户以为是内容不合规，改一遍再撞一次墙。
func contentErrOrFail(w http.ResponseWriter, r *http.Request, msg string, err error) {
	var te *service.ContentThrottleError
	if errors.As(err, &te) {
		transport.FailMsg(w, apierr.TooManyRequests, te.UserMessage())
		return
	}
	accountErrOrFail(w, r, msg, err)
}

// trySee 出客户端 TrySeeDto。
//
// 内层 code/msg 是播放页提示码（旧样例 code=1 / "开启试看模式"），不是成功判定；
// 客户端真正读的是 `trysee_seconds` 与 `status`（0 免费 / 1 需解锁）。
// 参数兼容两种写法：客户端传 id，旧插件传 vod_id。
func (h *ClientContent) trySee(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	vodID := atoi(q.Get("id"))
	if vodID <= 0 {
		vodID = atoi(q.Get("vod_id"))
	}
	seconds, needPay, err := h.svc.TrySee(r.Context(), vodID)
	if err != nil {
		accountErrOrFail(w, r, "试看查询失败", err)
		return
	}
	out := dto.TrySeeResp{Code: 1, Msg: "开启试看模式", TrySeeSeconds: seconds}
	if needPay {
		out.Status = 1
	}
	transport.OK(w, out)
}
