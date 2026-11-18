package service

import (
	"context"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 详情页付费墙：一次批量判定整部剧每一集能不能出地址。
//
// 为什么必须批量：详情页一次下发几百集，客户端每次进播放页都会重拉详情。
// 逐集查询解锁状态等于把详情接口变成几百条 SQL 的慢查询，且随集数线性劣化；
// 这里只取三个**与集数无关**的量——解锁记录集合、会员状态、试看窗口，
// 然后全部在内存里判定。

// PlayTarget 是一集待判定的地址：URL 是库里的原始地址，只有本包会把它换成签名地址。
type PlayTarget struct {
	SourceIndex int
	Number      int
	URL         string
}

// PlayDecision 是一集的判定结果：URL 为空表示不下发地址；Locked 表示这一集仍锁着。
type PlayDecision struct {
	URL    string
	Locked bool
}

// PaywallOn 报告付费墙是否开启。
//
// 单独导出是给 handler 用的：付费墙关着时连登录态都不用解析（不查 session、
// 不查会员），详情页走的还是原来那条零额外查询的路径。
func (s *AccountService) PaywallOn(ctx context.Context) bool {
	return settingOr(ctx, s, "paywall_enabled") != 0
}

// DecidePlay 按请求者的登录态与付费墙配置，批量决定整部片每一集的地址。
//
// 返回值约定：
//   - (nil, nil)：付费墙关闭，调用方原样下发地址，这条路径零额外查询；
//   - 与 targets 等长的切片：调用方按下标取用。
//
// accountID <= 0 是游客：按未解锁处理，但试看照给——试看本来就是给游客看的。
func (s *AccountService) DecidePlay(
	ctx context.Context, accountID int64, vodID int, targets []PlayTarget,
) ([]PlayDecision, error) {
	if len(targets) == 0 || vodID <= 0 {
		return nil, nil
	}
	// 先读开关再查库：付费墙关着时整条路径零额外查询（性能要求见文件头）。
	if !s.PaywallOn(ctx) {
		return nil, nil
	}
	rule, err := s.playRule(ctx, accountID, vodID)
	if err != nil {
		return nil, err
	}
	// 签名配置也一次读齐：每集读一遍 setting 会把"批量"白做掉
	cdn := s.loadCDNConfig(ctx)
	out := make([]PlayDecision, len(targets))
	for i, t := range targets {
		out[i] = decideByRule(rule, cdn, t)
	}
	return out, nil
}

// playRule 是一次请求内整部片通用的判定依据，与集数无关——批量判定的前提。
type playRule struct {
	// vip 为真时全集放开，不必再看 open。
	vip bool
	// open 是已解锁的集号集合。
	open map[int]struct{}
	// trySee 是未解锁集的试看窗口（秒），0 表示不给试看。
	trySee int
}

// playRule 取判定依据：解锁记录与会员状态各一次查询，试看窗口走唯一口径。
//
// Profile 读失败按非会员处理，与 canPlay 同口径：宁可让会员重试一次，
// 也不能凭"可能是会员"就把整部剧放开——读不到身份就不该有权限。
func (s *AccountService) playRule(ctx context.Context, accountID int64, vodID int) (playRule, error) {
	r := playRule{trySee: s.resolveTrySee(ctx, vodID)}
	if accountID <= 0 {
		// 游客没有解锁记录、也没有会员身份，这两次查询直接省掉。
		return r, nil
	}
	nos, err := s.repo.UnlockedEpisodes(ctx, accountID, vodID)
	if err != nil {
		return playRule{}, fmt.Errorf("service: 查询解锁记录失败: %w", err)
	}
	r.open = make(map[int]struct{}, len(nos))
	for _, n := range nos {
		r.open[n] = struct{}{}
	}
	if p, perr := s.repo.Profile(ctx, accountID, s.now()); perr == nil && p.IsVIP {
		r.vip = true
	}
	return r, nil
}

// decideByRule 决定单集：会员/已解锁签常规地址；否则按试看窗口签；连试看都没有就不下发地址。
//
// 纯函数：判定依据与签名配置都已在内存里，这里不该再产生任何查询——
// 详情页一次几百集，多一次查询就多几百次。
func decideByRule(r playRule, cdn cdnConfig, t PlayTarget) PlayDecision {
	if r.vip {
		return PlayDecision{URL: cdn.sign(t.URL, 0)}
	}
	if _, ok := r.open[t.Number]; ok {
		return PlayDecision{URL: cdn.sign(t.URL, 0)}
	}
	if r.trySee > 0 {
		// 试看地址同样要签名：CDN 到点 403 才是"抓到地址也看不完"。
		// 不签名只靠客户端截断，等于把完整片子写进 JSON 交给任何会读响应的人。
		return PlayDecision{URL: cdn.sign(t.URL, r.trySee), Locked: true}
	}
	return PlayDecision{Locked: true}
}

// resolveTrySee 是试看窗口的**唯一口径**，单位秒。优先级：
// vod.try_see_seconds（>0 优先）→ setting.trysee_minutes → setting.cdn_trysee_minutes。
//
// 影片级必须优先：单部剧配的试看时长就是这一部的定价策略，被全局值盖掉等于
// 运营改了没生效。旧实现只读全局，且按 key_name 字母序取值
// （cdn_trysee_minutes 排在 trysee_minutes 前面），CDN 值反而盖掉主值——
// 两处各写一套，才会两处都错。
//
// 单位统一到秒：`vod.try_see_seconds` 本来就是秒，两个 setting 是分钟。以前这里
// 把秒向上取整成分钟、调用方再乘回 60，90 秒的配置被算成 120 秒的签名窗口，
// 而 checkVodTrySee 下发的是原始 90 秒——两处对"能看多久"各说一套，抓包正好
// 多出那 30~60 秒。换算只在 mysql.ResolveTrySeeSeconds 里做一次，
// checkVodTrySee 走的是同一个函数，口径不会再分叉。
//
// 读影片级失败按"没有影片级配置"处理：补一个可选配置不该让详情页整页 500。
func (s *AccountService) resolveTrySee(ctx context.Context, vodID int) int {
	filmLevel := 0
	if secs, err := s.repo.TrySeeSeconds(ctx, vodID); err == nil && secs > 0 {
		filmLevel = secs
	}
	return mysql.ResolveTrySeeSeconds(filmLevel,
		settingOr(ctx, s, "trysee_minutes"), settingOr(ctx, s, "cdn_trysee_minutes"))
}

// SignEpisodeURL 给单集地址加 CDN 防盗链签名，有效期规则见 cdnTTL。
//
// 导出是为了让详情页能按集签名：整片共用一份签名意味着过期时间取最长的那一集，
// 试看窗口会被放大到整部片的时长。trySeeSeconds > 0 表示这是试看地址，
// 有效期 = 该秒数 + 30 秒起播余量；参数曾经是"分钟"，与下发给客户端的秒数是
// 两套口径，现在两端都只认秒。
func (s *AccountService) SignEpisodeURL(ctx context.Context, url string, trySeeSeconds int) string {
	return s.signedCDN(ctx, url, trySeeSeconds)
}
