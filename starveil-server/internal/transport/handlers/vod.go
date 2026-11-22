package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/domain/home"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// Vod 是内容域 HTTP 处理器。
type Vod struct {
	// accounts 只用来解析登录态；允许为 nil，此时一律按游客处理。
	// 详情页游客必须能看，所以鉴权缺失不是错误，只是"0 = 未登录"。
	accounts *Account
	svc      *service.VodService
	// gate 是付费墙判定；nil 表示不做判断、原样下发地址。
	// **nil 只允许出现在单测里**：真装配必须把 AccountService 传进来（main.go 无条件传）。
	// 漏传时付费墙整体失效，而进程照常启动、接口照常 200、测试照常全绿，
	// 线上只表现为"付费内容被白嫖"——所以 applyPlayGate 会为它打一条 Error。
	gate PlayGate
	// warnNoGate 让"没注入 gate"这条 Error 每个处理器只打一次：
	// 详情页会被反复重拉，逐请求刷屏反而把真正的错误淹掉。
	warnNoGate sync.Once
	// playerInfo 提供 setting.player_info（解析接口 / 直链正则 / 红果解密开关）。
	// 允许为 nil（单测）：nil 时下发默认"全关"配置，与老数据行为一致。
	playerInfo PlayerInfoSource
	// theme 提供 setting.app_theme_ui，让分享播放页也跟随后台皮肤；
	// 允许为 nil（单测）：nil 时用默认青色。
	theme ThemeSource
	// filterType 提供 setting.filter_type_id（过滤分类 id）。
	// 允许为 nil（单测）：nil 时不过滤任何分类。
	filterType FilterTypeSource
}

// ThemeSource 是主题配置的读取抽象（实现见 service.HomeService）。
type ThemeSource interface {
	Startup(ctx context.Context) (home.Startup, error)
}

// PlayerInfoSource 是播放器全局配置的读取抽象（实现见 service.HomeService）。
//
// 收接口而不是直接收 *service.HomeService：handler 单测不必起整套首页服务，
// 也让"详情页依赖的是配置读取"这件事在类型上写清楚。
type PlayerInfoSource interface {
	PlayerInfo(ctx context.Context) (home.PlayerInfo, error)
}

// FilterTypeSource 是「过滤分类」的读取抽象（实现见 service.HomeService）。
//
// 单独一个接口而不是并进 PlayerInfoSource：两者读同一张 setting 表，但语义无关，
// 合并会让「只要播放器配置」的调用点被迫依赖过滤分类。
type FilterTypeSource interface {
	// FilterTypeIDs 返回要隐藏的分类 id；空切片表示不过滤。
	FilterTypeIDs(ctx context.Context) ([]int, error)
}

// PlayGate 是付费墙判定的抽象，实现见 service.AccountService.DecidePlay。
//
// 收接口而不是直接收 *service.AccountService：handler 测试不必造一个真账号
// 服务就能覆盖"锁住 / 试看 / 放开"三种形态，装配也允许留空。
type PlayGate interface {
	// PaywallOn 报告开关：关着时 handler 连登录态都不解析，零额外查询。
	PaywallOn(ctx context.Context) bool
	DecidePlay(ctx context.Context, accountID int64, vodID int,
		targets []service.PlayTarget) ([]service.PlayDecision, error)
}

// NewVod 构造处理器。
//
// gate 传 nil 只允许出现在单测里：付费墙开着却没有判定器时，详情接口会把库里的
// 原始地址原样下发，而响应仍然是 200——编译、静态检查、契约快照都发现不了，
// 只有 applyPlayGate 的一次性 Error 会喊出来。
func NewVod(accounts *Account, svc *service.VodService, gate PlayGate) *Vod {
	return &Vod{accounts: accounts, svc: svc, gate: gate}
}

// SetPlayerInfo 注入播放器配置读取器（见 cmd/api/wiring.go）。
//
// 单独一个 setter 而不是加构造参数：现有单测与 Web 播放页都只关心付费墙，
// 加必填参数会把所有调用点改成传 nil，反而更容易漏。
func (h *Vod) SetPlayerInfo(source PlayerInfoSource) { h.playerInfo = source }

// SetTheme 注入主题配置读取器；失败或未注入时页面用默认强调色。
func (h *Vod) SetTheme(source ThemeSource) { h.theme = source }

// SetFilterType 注入过滤分类读取器（见 cmd/api/wiring.go）。
//
// 未注入时 handler 完全不过滤，老部署与单测的行为都与加这个功能之前一致。
func (h *Vod) SetFilterType(source FilterTypeSource) { h.filterType = source }

// Register 把内容域接口挂到分发器上。
//
// 路径与客户端 ApiPaths 一一对应：`v1.vod`（无 action 段）就是列表/搜索。
func (h *Vod) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.vod", "", h.list)
	d.Handle(http.MethodGet, "v1.vod", "detail", h.detail)
	d.Handle(http.MethodGet, "v1.vod", "types", h.types)
}

func (h *Vod) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := vod.Filter{
		CategoryID: atoi(q.Get("type")),
		TypeIDs:    parseTypeIDs(q.Get("type_ids")),
		Keyword:    q.Get("wd"),
		Area:       q.Get("area"),
		Year:       q.Get("year"),
		Lang:       q.Get("lang"),
		Class:      q.Get("class"),
		Order:      orderOf(q.Get("by")),
		Page:       atoi(q.Get("page")),
		Limit:      atoi(q.Get("limit")),
	}
	// 预告分类默认从片库视图里消失：列表、搜索都拿不到它的片子。
	// 首页预告模块要它时显式传 type=<预告分类>，这条排除自动让路。
	if ids := h.filterTypeIDs(r); len(ids) > 0 {
		f.ExcludeCategoryIDs = unmarked(f, ids)
	}

	page, err := h.svc.List(r.Context(), f)
	if err != nil {
		applog.From(r.Context()).Error("vod 列表失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, dto.NewPage(page.Total, page.Page, page.Limit, toItemsDTO(page.Items)))
}

func (h *Vod) detail(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := atoi(q.Get("vod_id"))
	relLimit := atoi(q.Get("rel_limit"))

	detail, err := h.svc.Detail(r.Context(), id, relLimit)
	if errors.Is(err, mysql.ErrNotFound) {
		transport.Fail(w, apierr.NotFound)
		return
	}
	if err != nil {
		applog.From(r.Context()).Error("vod 详情失败", "err", err.Error(), "vod_id", id)
		transport.Fail(w, apierr.Internal)
		return
	}
	degraded := h.applyPlayGate(r, &detail)
	pi := h.loadPlayerInfo(r)
	out := toDetailDTO(detail, pi)
	// gate_degraded 是"判定挂了、不是你没买"的唯一信号：客户端据此重试一次详情
	out.GateDegraded = degraded
	transport.OK(w, out)
}

// loadPlayerInfo 读全局播放器配置；失败只记日志并下发默认值。
//
// 读不到时必须按"红果关闭"处理：宁可红果片暂时放不了，
// 也不能让普通片源误入解密分支。
func (h *Vod) loadPlayerInfo(r *http.Request) home.PlayerInfo {
	defaults := home.PlayerInfo{Hongguo: "0"}
	if h.playerInfo == nil {
		return defaults
	}
	info, err := h.playerInfo.PlayerInfo(r.Context())
	if err != nil {
		applog.From(r.Context()).Error("播放器配置读取失败", "err", err.Error())
		return defaults
	}
	return info
}

// loadSkin 读后台皮肤并归一成 0-5；失败时回到 0（默认青色）。
func (h *Vod) loadSkin(r *http.Request) string {
	if h.theme == nil {
		return "0"
	}
	cfg, err := h.theme.Startup(r.Context())
	if err != nil {
		applog.From(r.Context()).Error("主题配置读取失败", "err", err.Error())
		return "0"
	}
	return themeCode(cfg.Settings["app_theme_ui"])
}

// applyPlayGate 对详情页每一集做付费墙判定，就地改写 URL 与 locked。
//
// 返回 degraded 表示"判定不可用、整片已按未解锁下发"：调用方把它写进 dto 的
// gate_degraded，客户端据此提示"播放信息获取失败，正在重试"并自动重拉一次详情。
// 没有这个字段时，"判定挂了"与"真的没买"在响应里完全一样，已付费用户只会看到
// 会员失效然后去投诉。
//
// 判定失败时按"整片锁住"下发而不是放行：这是防盗链的最后一道闸，
// 读不到解锁记录就当成没买——宁可让已购用户重试一次，也不能把整部剧白送出去。
func (h *Vod) applyPlayGate(r *http.Request, d *vod.Detail) (degraded bool) {
	// 装配漏传 gate：付费墙整体失效而进程照常启动、接口照常 200，日志里一片安静。
	// 这里必须喊一声，且每个处理器只喊一次。
	if h.gate == nil {
		h.warnNoGate.Do(func() {
			applog.From(r.Context()).Error("付费墙处理器未注入，详情接口会下发原始地址",
				"hint", "NewVod 的第三个参数必须是付费墙判定器（AccountService）")
		})
		return false
	}
	if len(d.Sources) == 0 {
		return false
	}
	// 开关先看：付费墙关着就不解析登录态，详情页走的还是原来那条零额外查询的路径
	if !h.gate.PaywallOn(r.Context()) {
		return false
	}
	targets := playTargets(d)
	decisions, err := h.gate.DecidePlay(r.Context(), h.viewerID(r), d.ID, targets)
	// 判定途中配置被关掉（DecidePlay 自己也会读开关）：原样下发
	if err == nil && decisions == nil {
		return false
	}
	// 判定出错、或结果条数与集数对不上，都按"整片未解锁"处理：
	// 地址按下标对齐，条数不对就有集会被漏掉、带着原始地址下发。
	if err != nil || len(decisions) != len(targets) {
		applog.From(r.Context()).Error("付费墙判定不可用，按未解锁下发",
			"err", err, "vod_id", d.ID, "want", len(targets), "got", len(decisions))
		lockAllEpisodes(d)
		return true
	}
	applyPlayDecisions(d, decisions)
	return false
}

// viewerID 解析登录态，未登录返回 0。
//
// 必须用 "OrZero" 这一版：详情页游客也要能看，换成会写 401 的 currentAccount
// 等于把未登录用户整页挡掉——付费墙要挡的是地址，不是页面本身。
func (h *Vod) viewerID(r *http.Request) int64 {
	if h.accounts == nil {
		return 0
	}
	id, _ := h.accounts.currentAccountOrZero(r)
	return id
}

// playTargets 按「线路顺序 → 集顺序」拍平每一集的原始地址。
//
// 这个顺序必须与 applyPlayDecisions 严格一致：判定结果按下标对齐，
// 两边遍历顺序不同就会把 A 集的签名地址贴到 B 集上。
func playTargets(d *vod.Detail) []service.PlayTarget {
	var out []service.PlayTarget
	for _, s := range d.Sources {
		for _, e := range s.Episodes {
			out = append(out, service.PlayTarget{SourceIndex: s.Index, Number: e.Number, URL: e.URL})
		}
	}
	return out
}

// applyPlayDecisions 把判定结果写回详情；遍历顺序与 playTargets 一致。
func applyPlayDecisions(d *vod.Detail, decisions []service.PlayDecision) {
	i := 0
	for si := range d.Sources {
		for ei := range d.Sources[si].Episodes {
			if i >= len(decisions) {
				return
			}
			ep := &d.Sources[si].Episodes[ei]
			ep.URL, ep.Locked = decisions[i].URL, decisions[i].Locked
			i++
		}
	}
}

// lockAllEpisodes 清空所有地址并标锁：判定本身失败时的兜底。
func lockAllEpisodes(d *vod.Detail) {
	for si := range d.Sources {
		for ei := range d.Sources[si].Episodes {
			d.Sources[si].Episodes[ei].URL = ""
			d.Sources[si].Episodes[ei].Locked = true
		}
	}
}

func (h *Vod) types(w http.ResponseWriter, r *http.Request) {
	cats, err := h.svc.Categories(r.Context())
	if err != nil {
		applog.From(r.Context()).Error("分类读取失败", "err", err.Error())
		transport.Fail(w, apierr.Internal)
		return
	}
	out := make([]dto.VodType, 0, len(cats))
	// 过滤分类不进分类树：它们不该出现在 App 顶部分类、筛选页、Web 分类列表里。
	// 要它们出内容的只有 **Web 首页**的预告模块，走的是 list 的显式 type/type_ids。
	// 客户端没有对应模块，这些分类对它来说永远不存在。
	skip := h.filterTypeIDs(r)
	for _, c := range cats {
		// 父分类连带子分类：运营把过滤分类配成父分类时，子分类的片子同样不可见。
		// 空列表必须整段跳过——一级分类的 type_pid 正好是 0，而 containsID 对空切片
		// 恒为 false，所以只有 len(skip) 判断能防住"把所有顶级分类一起过滤掉"。
		if len(skip) > 0 && (containsID(skip, c.ID) || containsID(skip, c.ParentID)) {
			continue
		}
		// type_pid 客户端用来拼父分类名。extend 四维全空必须出 null：
		// 客户端对 null / {} 都降级成空列表，但 null 让"这个分类没配筛选"一眼可见，
		// 契约快照里就有这种用例。
		var extend *dto.VodTypeExtend
		if ext := c.Extend; !ext.Empty() {
			extend = &dto.VodTypeExtend{Area: ext.Area, Year: ext.Year, Class: ext.Class, Lang: ext.Lang}
		}
		out = append(out, dto.VodType{TypeID: c.ID, TypeName: c.Name, TypePID: c.ParentID, Extend: extend})
	}
	transport.OK(w, dto.VodTypeListResp{List: out})
}

// atoi 解析失败一律当 0（客户端历史行为：缺参即默认值，不报错）。
func atoi(raw string) int {
	if raw == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return v
}

// filterTypeIDs 读要隐藏的分类 id；没注入、读失败、没配置都返回空。
//
// 读失败按"不过滤"处理并记日志：配置读不出来时宁可让被过滤的片子短暂出现在
// 片库里，也不该让整个列表接口 500——但日志必须留，否则「为什么它们又冒出来」
// 只能靠翻代码。
func (h *Vod) filterTypeIDs(r *http.Request) []int {
	if h.filterType == nil {
		return nil
	}
	ids, err := h.filterType.FilterTypeIDs(r.Context())
	if err != nil {
		applog.From(r.Context()).Error("过滤分类读取失败", "err", err.Error())
		return nil
	}
	return ids
}

// unmarked 返回过滤列表里「这次请求没点名」的那些。
//
// 点名的（首页预告模块带 type / type_ids 来取）不排除，其余一律排除。
// 多个过滤分类时逐个判断：点了一个不等于整个过滤集合都放行。
func unmarked(f vod.Filter, ids []int) []int {
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if !targetsCategory(f, id) {
			out = append(out, id)
		}
	}
	return out
}

// targetsCategory 报告这次请求是不是点名要这个分类。
//
// 点名了就不排除——首页预告模块靠这条拿到数据；没点名的列表与搜索一律排除。
func targetsCategory(f vod.Filter, id int) bool {
	if f.CategoryID == id {
		return true
	}
	for _, v := range f.TypeIDs {
		if v == id {
			return true
		}
	}
	return false
}

// containsID 判断 id 是否在列表里；空列表恒为 false。
func containsID(ids []int, id int) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
