package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// ClientContent 承载榜单 / 专题 / 直播 / 消息 / 版本。
//
// 账号相关接口（消息）复用 Account 的 cookie 校验，避免复制一套鉴权。
type ClientContent struct {
	accounts *Account
	svc      *service.ClientContentService
	origins  func(context.Context) []string
}

// NewClientContent 构造处理器。
func NewClientContent(accounts *Account, svc *service.ClientContentService) *ClientContent {
	return &ClientContent{accounts: accounts, svc: svc}
}

// SetEventOrigins 注入埋点来源白名单（后台设置优先、env 回退、30s 缓存）。
func (h *ClientContent) SetEventOrigins(fn func(context.Context) []string) { h.origins = fn }

// Register 挂载接口。
func (h *ClientContent) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.vod", "vodphb", h.rank)
	d.Handle(http.MethodGet, "v1.vod", "vodPhbAll", h.rankAll)
	// 起播时上报一次，榜单热度（vod_play_daily）靠它累计
	d.Handle(http.MethodPost, "v1.vod", "play", h.recordPlay)

	// 客户端契约：v1.topic/topicList、v1.topic/topicDetail；旧名保留为别名
	d.Handle(http.MethodGet, "v1.topic", "topicList", h.topics)
	d.Handle(http.MethodGet, "v1.topic", "topicDetail", h.topicDetail)
	d.Handle(http.MethodGet, "v1.topic", "index", h.topics)
	d.Handle(http.MethodGet, "v1.topic", "detail", h.topicDetail)

	// v1.zhibo 是裸路径（客户端 ApiPaths.LIVE_LIST），同时保留 zhibo/index
	d.Handle(http.MethodGet, "v1.zhibo", "", h.lives)
	d.Handle(http.MethodGet, "v1.zhibo", "index", h.lives)
	d.Handle(http.MethodGet, "v1.zhibo", "group", h.liveGroups)

	d.Handle(http.MethodGet, "v1.main", "push", h.push)
	d.Handle(http.MethodGet, "v1.main", "messages", h.messages)
	d.Handle(http.MethodPost, "v1.main", "messageRead", h.messageRead)
	d.Handle(http.MethodGet, "v1.main", "version", h.version)
	d.Handle(http.MethodGet, "v1.main", "iosSource.json", h.iosSource)
	d.Handle(http.MethodGet, "v1.main", "iosManifest.plist", h.iosManifest)
	h.RegisterOps(d)
	h.RegisterClientExtra(d)
}

// rank 是单分类榜（`vodphb`）。
//
// 参数与客户端的 ApiPaths 对齐：`type` 分类、`order_by` 维度、`page` 翻页、`limit` 条数。
// 维度 → 时间窗由 [rankWindowDays] 决定；`days` 仅作为旧调用的兼容参数。
func (h *ClientContent) rank(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	categoryID := atoi(q.Get("type"))
	if categoryID == 0 {
		categoryID = atoi(q.Get("type_id"))
	}
	days := rankWindowDays(q.Get("order_by"))
	if legacy := atoi(q.Get("days")); days == 0 && legacy > 0 {
		days = legacy
	}
	list, err := h.svc.Rank(r.Context(), categoryID, atoi(q.Get("limit")), atoi(q.Get("page")), days)
	if err != nil {
		failInternal(w, r, "榜单查询失败", err)
		return
	}
	transport.OK(w, dto.RankBoardResp{List: toRankVods(list)})
}

// recordPlay 记一次播放：`vod_id` 走表单，成功回 ok。
//
// 只累计、不返回榜单：客户端起播时打一枪就走，不阻塞播放。
func (h *ClientContent) recordPlay(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求体不合法")
		return
	}
	vodID := atoi(r.PostForm.Get("vod_id"))
	if vodID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少 vod_id")
		return
	}
	if err := h.svc.RecordPlay(r.Context(), vodID); err != nil {
		failInternal(w, r, "记录播放失败", err)
		return
	}
	transport.OK(w, map[string]bool{"ok": true})
}

// rankWindowDays 把客户端的维度串翻成时间窗天数；总榜为 0（不限）。
//
// 与客户端 `RankOrder` 的取值一一对应（`vod_hits_day/week/month desc`），
// 其它值一律按总榜处理——不认识的维度不能悄悄变成"日榜"。
func rankWindowDays(orderBy string) int {
	switch orderBy {
	case "vod_hits_day desc", "vod_hits_day", "day":
		return 1
	case "vod_hits_week desc", "vod_hits_week", "week":
		return 7
	case "vod_hits_month desc", "vod_hits_month", "month":
		return 30
	default:
		return 0
	}
}

// rankAll 出 {zhui, list:[{vod_type_id, vod_type_name, vod_list}]}。
//
// list 是真分组：按分类取点击量前 N 组、每组内取前 M 部（仓库一条 SQL 出）。
// 之前只有一个写死 `vod_type_id:1`/「总榜」的假分组——分类标签点不动，
// 换片单也没有任何分类维度。
// `zhui` 保持空数组：客户端取出来后只做空转、不铺 UI，给它假数据等于多养一份假契约。
func (h *ClientContent) rankAll(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	days := rankWindowDays(q.Get("order_by"))
	if legacy := atoi(q.Get("days")); days == 0 && legacy > 0 {
		days = legacy
	}
	groups, err := h.svc.RankCatalog(r.Context(), atoi(q.Get("limit")), days)
	if err != nil {
		failInternal(w, r, "分类榜查询失败", err)
		return
	}
	transport.OK(w, dto.RankCatalogResp{Zhui: []dto.RankGroup{}, List: toRankGroups(groups)})
}

// toRankGroups 把仓库的分类分组转成客户端的 vod_type_* / vod_list 结构。
//
// 分组必须带真实分类 id 与名字：客户端会丢掉 `vod_type_id == 0` 或名字为空的分组
// （标签画不出来、也点不进去），出空名等于把整组分母直接抹掉。
func toRankGroups(groups []mysql.RankGroupRow) []dto.RankGroup {
	out := make([]dto.RankGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, dto.RankGroup{
			TypeID: g.TypeID, TypeName: g.TypeName, Vods: toRankVods(g.Vods),
		})
	}
	return out
}

// topics 出分页壳：客户端 topicList 声明的是 PageDto<TopicDto>。
func (h *ClientContent) topics(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Topics(r.Context(), atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "专题列表失败", err)
		return
	}
	out := toTopicDTOs(list)
	transport.OK(w, dto.NewPage(len(out), 1, len(out), out))
}

func (h *ClientContent) topicDetail(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := atoi(q.Get("topic_id"))
	if id <= 0 {
		// 客户端传 topic_id；旧插件传 id，两条都认
		id = atoi(q.Get("id"))
	}
	vods, err := h.svc.TopicDetail(r.Context(), id, atoi(q.Get("limit")))
	if err != nil {
		accountErrOrFail(w, r, "专题详情失败", err)
		return
	}
	transport.OK(w, h.topicDetailResp(r.Context(), id, vods))
}

// topicDetailResp 组装专题详情：元信息 + 影片数组。
//
// 仓库只给「专题影片」，专题名/封面要另取。运营维护的专题数远小于一页上限，
// 命中不到就出空串（客户端退回默认标题），不让详情整页 404。
func (h *ClientContent) topicDetailResp(ctx context.Context, id int, vods []mysql.RankRow) dto.TopicDetailResp {
	out := dto.TopicDetailResp{VodList: toRankVods(vods)}
	topics, err := h.svc.Topics(ctx, 60)
	if err != nil {
		return out
	}
	for _, t := range topics {
		if t.ID == id {
			out.TopicName, out.TopicPic, out.TopicBlurb = t.Title, t.Cover, t.Blurb
			break
		}
	}
	return out
}

// lives 出直播分页：客户端按分组**名字**筛选，仓库按 group_id，这里换一次。
func (h *ClientContent) lives(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	groups, err := h.svc.LiveGroups(r.Context())
	if err != nil {
		// 分组失败不该连带直播列表一起挂：没有分类照样能播
		groups = nil
	}
	groupID := atoi(q.Get("group_id"))
	if groupID <= 0 {
		groupID = groupIDByName(groups, q.Get("group"))
	}
	list, err := h.svc.Lives(r.Context(), groupID, atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "直播列表失败", err)
		return
	}
	page := atoiDefault(q.Get("page"), 1)
	limit := atoiDefault(q.Get("limit"), 30)
	transport.OK(w, toLivePage(list, groups, page, limit))
}

func (h *ClientContent) liveGroups(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.LiveGroups(r.Context())
	if err != nil {
		failInternal(w, r, "直播分组失败", err)
		return
	}
	transport.OK(w, dto.LiveGroupListResp{List: toLiveGroupDTOs(list)})
}

// messages 出 {list,total,unread}：客户端铃铛红点直接用 unread，不自己数。
//
// total 与 unread 来自同一条聚合 SQL（仓库 MessageTotals）：
// 拿本页条数当 total，分页页数就会算错；unread 猜成「今天发了几条」，
// 结果是读完消息红点也不灭。
func (h *ClientContent) messages(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Messages(r.Context(), id, atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "消息列表失败", err)
		return
	}
	total, unread, err := h.svc.MessageTotals(r.Context(), id)
	if err != nil {
		// 统计失败退回「本页条数 + 不亮红点」：内容已经拿到了，
		// 不该因为一次计数失败整页报错（红点宁可少亮，不可乱亮）。
		total, unread = len(list), 0
	}
	transport.OK(w, dto.MessageListResp{List: toMessageDTOs(list), Total: total, Unread: unread})
}

func (h *ClientContent) push(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	n, err := h.svc.Unread(r.Context(), id)
	if err != nil {
		failInternal(w, r, "未读统计失败", err)
		return
	}
	transport.OK(w, dto.PushResp{Count: n})
}

// messageRead 批量标记已读：客户端发 JSON `{"ids":[1,2,3]}`，
// 老版本/表单调用发 `ids=1,2,3` 或单条 `message_id=1`，三种都认。JSON 优先。
//
// 三种都接是为了不让"请求体格式变了"变成静默失败：客户端声明 data 为 Unit、只看
// code==200，字段读错的表现是"铃铛红点永远不灭"，日志里一句错都没有。
func (h *ClientContent) messageRead(w http.ResponseWriter, r *http.Request) {
	id, ok := h.accounts.currentAccount(w, r)
	if !ok {
		return
	}
	ids := readMessageIDs(r)
	if len(ids) == 0 {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	for _, messageID := range ids {
		if err := h.svc.MarkRead(r.Context(), id, messageID); err != nil {
			transport.Fail(w, apierr.ParamInvalid)
			return
		}
	}
	transport.OKMsg(w, "已读", nil)
}

// readMessageIDs 解析三种输入，返回去重后的消息 id。
func readMessageIDs(r *http.Request) []int {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		// body 有全局 1 MiB 上限（main.go 的 BodyLimit），这里不再包一层 MaxBytesReader。
		var body struct {
			IDs []int `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return nil
		}
		return dedupeIDs(body.IDs)
	}
	_ = r.ParseForm()
	if raw := r.FormValue("ids"); raw != "" {
		return dedupeIDs(parseIDList(raw))
	}
	return dedupeIDs(parseIDList(r.FormValue("message_id")))
}

// dedupeIDs 去重并丢掉 0/负数：重复 id 会让同一条消息被更新两次（多一次写放大），
// 非法 id 交给 MarkRead 会整批失败。
func dedupeIDs(ids []int) []int {
	out := make([]int, 0, len(ids))
	seen := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func (h *ClientContent) version(w http.ResponseWriter, r *http.Request) {
	platform := r.URL.Query().Get("platform")
	v, err := h.svc.Version(r.Context(), platform)
	if err != nil {
		failInternal(w, r, "版本查询失败", err)
		return
	}
	resp := toVersionDTO(v)
	if platform == "ios" {
		h.enrichIOSVersionResp(r, v, &resp)
	}
	transport.OK(w, resp)
}

// accountErrOrFail 把参数错误映射成 400，其余按 500 处理。
func accountErrOrFail(w http.ResponseWriter, r *http.Request, msg string, err error) {
	if errors.Is(err, service.ErrWeakInput) {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	failInternal(w, r, msg, err)
}
