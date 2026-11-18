package service

import (
	"context"
	//nolint:gosec // 广告平台协议规定 MD5 签名
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 播放地址、剧集解锁、广告 SSV。

// PlayInfo 是播放地址 / 解锁接口的返回。
//
// 两个接口共用这一个结构，但填的字段不同：playUrl 只填 PointsPrice（未解锁时
// 告诉客户端"解锁要多少积分"），unlock 只填 PointsBalance（扣完之后还剩多少）。
// 曾经这两件事挤在同一个 `unlock_points` 里，于是同名键在两条链路上分别是
// "单价"和"余额"——客户端按名字取一次，就会把余额显示成价格，或反过来。
type PlayInfo struct {
	URL        string `json:"url"`
	Episode    int    `json:"episode_index"`
	Locked     bool   `json:"locked"`
	TrySeeSecs int    `json:"try_see_seconds"`
	// PointsPrice 是这一集的解锁单价（积分），与试看接口的 points_price 同源。
	PointsPrice int `json:"points_price"`
	// PointsBalance 是**解锁后的积分余额**，不是本次消耗。
	//
	// 这个字段曾经叫 `unlock_points`：名字说"解锁消耗"，装的值却是余额，
	// 客户端按名字做"本次扣除 X 积分"的提示时，会把余额（980）当成消耗（扣了 980）。
	// 契约改为 `points_balance`；本次消耗由客户端拿 points_price 自己算。
	PointsBalance int  `json:"points_balance"`
	AlreadyOpen   bool `json:"unlocked"`
}

// PlayURL 按集取播放地址；付费墙开启且未解锁时按试看规则处理。
func (s *AccountService) PlayURL(ctx context.Context, accountID int64, vodID, sid, nid int) (PlayInfo, error) {
	if vodID <= 0 || nid <= 0 {
		return PlayInfo{}, ErrWeakInput
	}
	url, err := s.repo.EpisodeURL(ctx, vodID, sid, nid)
	if errors.Is(err, mysql.ErrNotFound) {
		return PlayInfo{}, ErrOrderNotFound
	}
	if err != nil {
		return PlayInfo{}, fmt.Errorf("service: 读取播放地址失败: %w", err)
	}

	info := PlayInfo{Episode: nid}
	// 签名配置一次读齐：解不解锁、试看窗口、签名有效期三处共用同一份，
	// 两次读之间改配置会让"下发的秒数"和"签出的有效期"对不上。
	cdn := s.loadCDNConfig(ctx)
	open, err := s.canPlay(ctx, accountID, vodID, nid)
	if err != nil {
		return PlayInfo{}, err
	}
	if open {
		// 已解锁/免费：按常规 6 小时签发
		info.URL = cdn.sign(url, 0)
		info.AlreadyOpen = true
		return info, nil
	}
	// 未解锁：先定试看窗口，再按窗口长度签地址——
	// CDN 到点直接 403，等于服务端替客户端兜底，抓包也拿不到更长的片子。
	// 两处都是秒：以前这里 /60 向下取整，90 秒的试看只签 1 分钟，客户端还没看到
	// 标称时长就被 403。
	info = s.withTrySee(ctx, vodID, info)
	if info.TrySeeSecs > 0 {
		info.URL = cdn.sign(url, info.TrySeeSecs)
	}
	return info, nil
}

// canPlay 判断当前账号能否直接播放：付费墙关闭 / 已解锁 / 会员。
func (s *AccountService) canPlay(ctx context.Context, accountID int64, vodID, nid int) (bool, error) {
	if settingOr(ctx, s, "paywall_enabled") == 0 {
		return true, nil
	}
	unlocked, err := s.repo.IsUnlocked(ctx, accountID, vodID, nid)
	if err != nil {
		return false, fmt.Errorf("service: 查询解锁状态失败: %w", err)
	}
	if unlocked {
		return true, nil
	}
	if accountID > 0 {
		profile, perr := s.repo.Profile(ctx, accountID, s.now())
		if perr == nil && profile.IsVIP {
			return true, nil
		}
	}
	return false, nil
}

// cdnConfig 是一次请求内固定下来的 CDN 防盗链配置。
//
// 为什么要有这一层：详情页要按集签名，如果每集都去 setting 表读 5 个键，
// 几百集就是上千次查询——比"逐集查解锁"还糟。这里一次读齐，之后纯内存签名。
type cdnConfig struct {
	enabled  bool
	key      string
	signType string
	domain   string
	rev      int
	// now 在装配时取一次：同一响应里所有地址共用一个过期时间基准，
	// 也顺手省掉 N 次 time.Now。
	now time.Time
}

// loadCDNConfig 一次读完签名配置；值全在内存里，签名时不再查库。
func (s *AccountService) loadCDNConfig(ctx context.Context) cdnConfig {
	return cdnConfig{
		enabled:  settingOr(ctx, s, "cdn_enabled") != 0,
		key:      settingOrString(ctx, s, "cdn_sign_key"),
		signType: settingOrString(ctx, s, "cdn_sign_type"),
		domain:   settingOrString(ctx, s, "cdn_domain"),
		rev:      settingOr(ctx, s, "cdn_sign_rev"),
		now:      s.now(),
	}
}

// sign 给单条播放地址加 CDN 防盗链签名。
//
// 客户端（Media3Player.onAuthExpired）明确按"地址里的 t 过期 → 403 → 重新拉地址"
// 这套逻辑写的，所以签名由服务端生成，有效期 6 小时与客户端注释一致：
//
//	tencent: txTime=<hex 过期秒>&txSecret=md5(key + path + txTime)
//	self   : t=<过期秒>&sign=md5(key + path + t)
//
// cdn_enabled 关着、没配密钥、或地址不是 http(s) 时原样返回——
// 直链（解析站地址）不该被签名改写，否则播放器反而拉不动。
// trialSeconds > 0 表示这是"试看地址"：有效期收紧到该秒数（+30s 播放起播余量），
// CDN 到点直接 403 —— 这才是抓包也绕不过的试看；
// trialSeconds == 0 时按常规 6 小时签发（已解锁/免费）。
//
// 单位是秒，不是分钟：试看窗口的配置粒度是秒（vod.try_see_seconds），下发给客户端
// 的也是秒。签名窗口若按分钟算，非 60 整数倍的配置（90/150/210）就比客户端多放出
// 几十秒，抓包即可多看。
func (c cdnConfig) sign(raw string, trialSeconds int) string {
	if raw == "" || !c.usable() {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return raw
	}
	applyCDNHost(u, c.domain)

	expire := c.now.Add(cdnTTL(trialSeconds)).Unix()
	q := u.Query()
	signCDNQuery(q, c.signType, c.key, u.EscapedPath(), expire)
	// 密钥轮换用：rev 参与缓存 key，改一次旧签名地址立即失效
	if c.rev > 0 {
		q.Set("rev", strconv.Itoa(c.rev))
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// usable 报告签名链路是否真的能用：开关开着但没配密钥时，sign 会原样返回地址，
// 那等于"没签名"。所有"能不能靠 CDN 兜底"的判断都必须走它，而不是只看开关——
// 试看窗口、下发地址、防盗链三处都依赖这个口径。
func (c cdnConfig) usable() bool { return c.enabled && c.key != "" }

// cdnTTL 是签名有效期：常规 6 小时；试看地址收紧到该秒数 + 30 秒起播余量。
//
// 这 30 秒是给播放器拉流、起播、首帧的缓冲：卡在试看时长那一刻断流，用户会以为
// 片子坏了。余量必须远小于"客户端停播的时长"，否则多出来的部分就是白送的试看。
func cdnTTL(trialSeconds int) time.Duration {
	if trialSeconds > 0 {
		return time.Duration(trialSeconds)*time.Second + 30*time.Second
	}
	return 6 * time.Hour
}

// applyCDNHost 把地址域名换成配置的 CDN 域名；没配就保持原域名。
func applyCDNHost(u *url.URL, domain string) {
	host := strings.TrimPrefix(strings.TrimPrefix(domain, "https://"), "http://")
	if host != "" {
		u.Host = host
	}
}

// signCDNQuery 按 CDN 厂商的取址规则写入过期时间与签名：self 用 t+sign，其余按腾讯 txTime+txSecret。
func signCDNQuery(q url.Values, signType, key, path string, expire int64) {
	if signType == "self" {
		ts := strconv.FormatInt(expire, 10)
		q.Set("t", ts)
		q.Set("sign", md5Hex(key+path+ts))
		return
	}
	txTime := strconv.FormatInt(expire, 16)
	q.Set("txTime", txTime)
	q.Set("txSecret", md5Hex(key+path+txTime))
}

func md5Hex(v string) string {
	//nolint:gosec // CDN 签名协议固定使用 MD5，非用于口令或完整性校验
	sum := md5.Sum([]byte(v))
	return hex.EncodeToString(sum[:])
}

// settingOrString 读字符串配置，失败按空串处理（缺配置等于不启用该特性）。
func settingOrString(ctx context.Context, s *AccountService, key string) string {
	v, err := s.repo.SettingString(ctx, key, "")
	if err != nil {
		return ""
	}
	return v
}

// withTrySee 给未解锁的单集补上试看信息；不给试看时清空地址。
//
// 试看窗口只从 resolveTrySee 取：它是影片级与全局配置的唯一口径（秒），
// 详情页与单集接口共用同一份，否则两边会算出不同的窗口——
// 详情按影片级给 90 秒、这里按全局给 300 秒，用户看到的就是"试看时长忽长忽短"，
// 而签名窗口跟着更短的那一份走时，抓包还能多看。
func (s *AccountService) withTrySee(ctx context.Context, vodID int, info PlayInfo) PlayInfo {
	info.Locked = true
	info.TrySeeSecs = s.resolveTrySee(ctx, vodID)
	// 下发的必须是**实际**单价：客户端拿它显示"解锁需要 N 积分"，
	// 用全局价会让按片定价的剧在按钮上显示错价，点下去却按另一个数扣。
	info.PointsPrice = s.episodePrice(ctx, vodID)
	if info.TrySeeSecs == 0 && info.PointsPrice > 0 {
		info.URL = ""
	}
	return info
}

// episodePrice 单集解锁价：影片级优先，缺省回落全局 setting。
//
// 用类型断言而不是往 AccountRepo 接口上加方法：加接口方法会让所有手写 fake 一起编译失败，
// 而这条能力只有真实的 MySQL 仓库需要。断言失败（测试里的 fake）直接走全局配置，
// 与加这一列之前的行为完全一致。
func (s *AccountService) episodePrice(ctx context.Context, vodID int) int {
	if pricer, ok := s.repo.(interface {
		EpisodePricePoints(ctx context.Context, vodID int) (int, error)
	}); ok {
		if p, err := pricer.EpisodePricePoints(ctx, vodID); err == nil && p > 0 {
			return p
		}
	}
	return settingOr(ctx, s, "episode_points")
}

// EpisodePrice 是 episodePrice 的导出入口：试看接口要下发 points_price，
// 而 handler 在 package handlers，拿不到未导出的方法。
//
// 不把定价逻辑复制到 handler：单价必须只有一份口径（影片级优先、缺省回落全局），
// 两边各算一遍，迟早在"按钮上显示的价"和"实际扣的价"上分叉。
func (s *AccountService) EpisodePrice(ctx context.Context, vodID int) int {
	return s.episodePrice(ctx, vodID)
}

// MemberEnabled 会员体系是否开启（试看接口的 can_vip 能力位）。
//
// 缺配置按**开启**处理：startup 的 member_enabled 默认值就是 1，
// 两处默认值必须一致——否则启动配置说"能买会员"、播放页却把会员按钮藏了。
// 读到 0 才算关；读失败返回 false（拿不准时不宣称有这个能力）。
func (s *AccountService) MemberEnabled(ctx context.Context) bool {
	v, err := s.repo.SettingInt(ctx, "member_enabled", 1)
	if err != nil {
		return false
	}
	return v != 0
}

// AdUnlockEnabled 激励广告解锁是否可用（试看接口的 can_ad 能力位）。
//
// 只认广告总开关 ad_enabled（缺配置默认 1，与 startup 的 ads 组装同源）：
// 广告位 id 与直投素材"配没配"由客户端拿 startup.ads.sdk_excitation 自己判
// （渲染不出素材它就不画按钮），服务端再判一遍只会造出
// "启动配置说有素材、试看接口说没广告"这种自相矛盾。
// 会话签名也不依赖广告配置（v1.ad/session 只要求客户端带一个非空 slot），
// 所以总开关开着就是真能用。
func (s *AccountService) AdUnlockEnabled(ctx context.Context) bool {
	v, err := s.repo.SettingInt(ctx, "ad_enabled", 1)
	if err != nil {
		return false
	}
	return v != 0
}

// UnlockEpisode 解锁单集：会员免费，否则按积分扣。
func (s *AccountService) UnlockEpisode(ctx context.Context, accountID int64, vodID, nid int) (PlayInfo, error) {
	if vodID <= 0 || nid <= 0 || accountID <= 0 {
		return PlayInfo{}, ErrWeakInput
	}
	// 付费墙关着的时候不需要解锁，直接当作已开放（客户端可能仍会调用）
	if settingOr(ctx, s, "paywall_enabled") == 0 {
		return PlayInfo{AlreadyOpen: true, Episode: nid}, nil
	}
	done, err := s.repo.IsUnlocked(ctx, accountID, vodID, nid)
	if err != nil {
		return PlayInfo{}, fmt.Errorf("service: 查询解锁状态失败: %w", err)
	}
	if done {
		return PlayInfo{AlreadyOpen: true, Episode: nid}, nil
	}

	vip, err := s.isVIP(ctx, accountID)
	if err != nil {
		return PlayInfo{}, err
	}
	if vip {
		return s.unlockAsVIP(ctx, accountID, vodID, nid)
	}
	return s.unlockByPoints(ctx, accountID, vodID, nid)
}

// unlockAsVIP 会员解锁：只写记录，不扣积分。
func (s *AccountService) unlockAsVIP(ctx context.Context, accountID int64, vodID, nid int) (PlayInfo, error) {
	if err := s.repo.AddUnlock(ctx, accountID, vodID, nid, "vip"); err != nil {
		return PlayInfo{}, fmt.Errorf("service: 写解锁记录失败: %w", err)
	}
	return PlayInfo{AlreadyOpen: true, Episode: nid}, nil
}

// unlockByPoints 积分解锁：余额不足返回 ErrInsufficientPoints。
//
// 没配 `episode_points`（付费墙开着、单价却是 0）时返回 ErrEpisodeSaleOff 而不是参数错误：
// 这是运营侧的配置缺口，用户重试多少次都不会好，文案要能说清"暂未开放"。
//
// 三态要分开：`UnlockAlreadyOpen` 是"之前买过/并发重复提交"，用户本来就能看，
// 报积分不足会让人以为余额不够而反复充值。
func (s *AccountService) unlockByPoints(ctx context.Context, accountID int64, vodID, nid int) (PlayInfo, error) {
	// 按片定价优先：热门剧可以比全局价贵，冷门剧可以便宜，缺省仍是全局那一档。
	cost := s.episodePrice(ctx, vodID)
	if cost <= 0 {
		return PlayInfo{}, ErrEpisodeSaleOff
	}
	outcome, balance, err := s.repo.UnlockWithPoints(ctx, accountID, vodID, nid, cost)
	if err != nil {
		return PlayInfo{}, fmt.Errorf("service: 解锁失败: %w", err)
	}
	if outcome == mysql.UnlockInsufficient {
		return PlayInfo{}, ErrInsufficientPoints
	}
	return PlayInfo{AlreadyOpen: true, Episode: nid, PointsBalance: int(balance)}, nil
}

// isVIP 判断账号当前是否会员。
func (s *AccountService) isVIP(ctx context.Context, accountID int64) (bool, error) {
	profile, err := s.repo.Profile(ctx, accountID, s.now())
	if err != nil {
		return false, fmt.Errorf("service: 读取账号失败: %w", err)
	}
	return profile.IsVIP, nil
}

// AdSsv 处理广告平台服务端回调：验签 + 幂等 + 解锁。
//
// 签名串与易支付同构：按 key 升序 k=v&... 追加 ssv 密钥后取 MD5。
func (s *AccountService) AdSsv(ctx context.Context, params map[string]string, secret string) error {
	if secret == "" {
		return ErrSmsNotConfigured
	}
	transID := params["trans_id"]
	if transID == "" {
		return ErrWeakInput
	}
	if !verifySsvSign(params, secret) {
		return ErrPayRejected
	}

	seen, err := s.repo.SsvSeen(ctx, transID)
	if err != nil {
		return fmt.Errorf("service: 查询 SSV 记录失败: %w", err)
	}
	if seen {
		return nil // 已处理，直接成功
	}
	accountID, _ := strconv.ParseInt(params["user_id"], 10, 64)
	vodID, _ := strconv.Atoi(params["vod_id"])
	episode, _ := strconv.Atoi(params["episode"])
	if err := s.repo.RecordSsv(ctx, transID, accountID, vodID, episode); err != nil {
		return fmt.Errorf("service: 记录 SSV 失败: %w", err)
	}
	return nil
}

// verifySsvSign 校验广告平台回调签名：key 升序 k=v&... + secret，取 MD5。
//
// 两处按安全要求改过：
//  1. 空值参数也进签名串。旧实现跳过 v=="" 的键，于是"给参数传空"与
//     "不带这个参数"算出同一个签名，参数语义可以被悄悄改掉；
//  2. 比较用常量时间。strings.EqualFold 逐字符短路返回，攻击者可以按
//     响应时间一位一位试出签名——签名是这条回调的唯一凭证，试出来就能
//     伪造"看完广告"、白拿积分。
func verifySsvSign(params map[string]string, secret string) bool {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "sign" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(params[k])
	}
	b.WriteString(secret)
	//nolint:gosec // 见文件头：协议规定 MD5
	sum := md5.Sum([]byte(b.String()))
	want := hex.EncodeToString(sum[:])
	got := strings.ToLower(strings.TrimSpace(params["sign"]))
	if len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}
