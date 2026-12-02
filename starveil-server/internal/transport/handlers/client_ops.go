package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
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
	d.Handle(http.MethodPost, "v1.comment", "vote", h.voteComment)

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
	seconds := h.adRewardSeconds(r.Context())
	token, _, err := h.svc.AdSession(r.Context(), id,
		atoi(r.PostFormValue("vod_id")), atoi(r.PostFormValue("episode_number")),
		r.PostFormValue("slot"), seconds)
	if err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	// video_url 取后台配的激励片源（上传优先、其次外链）。没配时出空串：
	// 客户端回落到自有广告素材，会话照签——挡在这里等于"没配广告就永远解不了锁"。
	transport.OK(w, dto.AdSessionResp{
		Token:    token,
		Seconds:  seconds,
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

// adProgress 记录观看进度（客户端播放广告时上报）。
//
// `data` 必须是 `{"ok":1}`：客户端声明 AdProgressDto 并走 requireData，
// 出 null 会被判成业务失败，播放器会以为进度没记上。
func (h *ClientContent) adProgress(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if err := h.svc.AdProgress(r.Context(), r.PostFormValue("token"), id,
		atoi(r.PostFormValue("position"))); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "广告会话无效或已过期")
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
		if errors.Is(err, service.ErrAdIncomplete) {
			transport.FailMsg(w, apierr.ParamInvalid, "广告未看完，无法解锁")
			return
		}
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
// 支持 reply_to（或兼容 pid）指定被回复评论。
//
// 文案改成"待审"而不是"已发布"：评论现在要过审才出现在别人面前，
// 说已发布会让用户以为审核不存在，下一刷看不到就来找客服。
func (h *ClientContent) addComment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	replyRaw := strings.TrimSpace(r.PostFormValue("reply_to"))
	if replyRaw == "" {
		replyRaw = strings.TrimSpace(r.PostFormValue("pid"))
	}
	var replyTo int64
	if replyRaw != "" {
		v, err := strconv.ParseInt(replyRaw, 10, 64)
		if err != nil || v < 0 {
			transport.Fail(w, apierr.ParamInvalid)
			return
		}
		replyTo = v
	}
	if _, err := h.svc.AddComment(r.Context(), atoi(r.PostFormValue("vod_id")), id,
		r.PostFormValue("content"), clientIP(r), replyTo); err != nil {
		if errors.Is(err, mysql.ErrCommentReplyTarget) {
			transport.FailMsg(w, apierr.ParamInvalid, "回复的目标评论不存在或已不可见")
			return
		}
		contentErrOrFail(w, r, "发评论失败", err)
		return
	}
	transport.OKMsg(w, "评论已提交，审核通过后可见", nil)
}

// voteComment 对评论点赞（1/up）、点踩（-1/down）或取消（0/clear）。
func (h *ClientContent) voteComment(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	commentID, err := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("comment_id")), 10, 64)
	if err != nil || commentID <= 0 {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	vote, ok := parseCommentVote(r.PostFormValue("vote"))
	if !ok {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	res, err := h.svc.VoteComment(r.Context(), commentID, id, vote)
	if err != nil {
		if errors.Is(err, service.ErrCommentNotFound) {
			transport.FailMsg(w, apierr.NotFound, "评论不存在或未公开")
			return
		}
		accountErrOrFail(w, r, "评论投票失败", err)
		return
	}
	transport.OK(w, dto.CommentVoteResp{
		CommentID: res.CommentID,
		UpCount:   res.UpCount,
		DownCount: res.DownCount,
		MyVote:    res.MyVote,
	})
}

func parseCommentVote(raw string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "up":
		return 1, true
	case "-1", "down":
		return -1, true
	case "0", "clear":
		return 0, true
	default:
		return 0, false
	}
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

// danmaku 弹幕列表：{total, list}。
//
// 不要求登录（游客也要能看），但照样带上当前账号：自己的待审弹幕只有本人
// 看得见，否则发完刷新一次就以为丢了，再发一遍——审核队列里堆满重复稿。
func (h *ClientContent) danmaku(w http.ResponseWriter, r *http.Request) {
	in, err := parseDanmakuList(r.URL.Query())
	if err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	in.AccountID, _ = h.accounts.currentAccountOrZero(r)
	list, total, err := h.svc.Danmaku(r.Context(), in)
	if err != nil {
		accountErrOrFail(w, r, "弹幕列表失败", err)
		return
	}
	transport.OK(w, dto.DanmuListResp{Total: total, List: toDanmuDTOs(list)})
}

// addDanmaku 写弹幕（待审）。
//
// 参数非法一律 400，不给任何默认值兜底：vod_id / sid / nid 决定这条弹幕贴在哪
// 一集哪一秒，猜一个值等于把它写到别处，却回一句"发送成功"。
// IP 只用于发送冷却的兜底维度（账号维度优先），同时落库供后台审核追人。
func (h *ClientContent) addDanmaku(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	in, err := parseDanmakuForm(r, id)
	if err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	if err := h.svc.AddDanmaku(r.Context(), in); err != nil {
		contentErrOrFail(w, r, "发弹幕失败", err)
		return
	}
	transport.OKMsg(w, "弹幕已提交，审核通过后可见", nil)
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
// 客户端真正读的是 `trysee_seconds`、`status`（0 免费 / 1 需解锁）和四个能力位。
//
// 参数：客户端传 id，旧插件传 vod_id；集号走 nid（1 起，与集号同口径）。
// 集号必须参与判定——"这个人买没买这一集"是按集成立的，丢一个 nid 就只能回答
// "这部剧要不要钱"，于是已购用户被要求再买一次。
//
// 判定整体交给 service.TrySeeGate：与详情页、单集接口同一套 playRule。
// 这条接口过去自己按 setting 算秒数、既不看账号也不看付费墙开关，
// 会员看到一半被拦、已购的集被再次收费、关掉付费墙后全站到点被拦，都长在那份私有判定上。
func (h *ClientContent) trySee(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	vodID := atoi(q.Get("id"))
	if vodID <= 0 {
		vodID = atoi(q.Get("vod_id"))
	}
	episode := atoi(q.Get("nid"))
	// 游客按 accountID=0 判定、不写 401：试看本来就是给未登录用户看的，
	// 会员与已购只是"有账号才成立"的额外条件。
	accountID, _ := h.accounts.currentAccountOrZero(r)
	decision, err := h.accounts.svc.TrySeeGate(r.Context(), accountID, vodID, episode)
	if err != nil {
		accountErrOrFail(w, r, "试看查询失败", err)
		return
	}
	out := dto.TrySeeResp{Code: 1, Msg: "开启试看模式", TrySeeSeconds: decision.TrySeeSeconds}
	if decision.Blocked {
		// 只有"需解锁"的集才谈得上解锁按钮：免费集也发能力位，
		// 客户端会多出一个点了没用的入口。
		// 能力位一律显式下发 0/1，不留 null：null 在客户端等于"服务端没说"，
		// 会退回老后端那套推断，没配价的片子照样冒出积分按钮。
		out.Status = 1
		out.PointsPrice = decision.PointsPrice
		out.CanPoints = boolToPtr(decision.PointsPrice > 0)
		out.CanVIP = boolToPtr(decision.MemberEnabled)
		out.MemberEnabled = boolToPtr(decision.MemberEnabled)
		out.CanAd = boolToPtr(decision.AdEnabled)
	}
	if decision.FreedByNoOutlet {
		// 锁死没意义所以放行，但要留痕：这是运营少配了开关，不是正常状态
		applog.From(r.Context()).Warn("付费墙三个解锁出口都没配，该集按放行处理",
			"vod_id", vodID, "episode", episode)
	}
	transport.OK(w, out)
}

// boolToPtr 把开关转成 DTO 里的 *int：nil 是"服务端没说"，0/1 才是明确结论。
func boolToPtr(v bool) *int {
	n := 0
	if v {
		n = 1
	}
	return &n
}
