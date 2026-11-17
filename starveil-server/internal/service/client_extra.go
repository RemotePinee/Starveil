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

// PlayInfo 是播放地址接口的返回。
type PlayInfo struct {
	URL         string `json:"url"`
	Episode     int    `json:"episode_index"`
	Locked      bool   `json:"locked"`
	TrySeeSecs  int    `json:"try_see_seconds"`
	Points      int    `json:"unlock_points"`
	AlreadyOpen bool   `json:"unlocked"`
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
	open, err := s.canPlay(ctx, accountID, vodID, nid)
	if err != nil {
		return PlayInfo{}, err
	}
	if open {
		// 已解锁/免费：按常规 6 小时签发
		info.URL = s.signedCDN(ctx, url, 0)
		info.AlreadyOpen = true
		return info, nil
	}
	// 未解锁：先定试看窗口，再按窗口长度签地址——
	// CDN 到点直接 403，等于服务端替客户端兜底，抓包也拿不到更长的片子。
	info = s.withTrySee(ctx, info)
	if info.TrySeeSecs > 0 {
		info.URL = s.signedCDN(ctx, url, info.TrySeeSecs/60)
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

// signedCDN 给播放地址加 CDN 防盗链签名。
//
// 客户端（Media3Player.onAuthExpired）明确按"地址里的 t 过期 → 403 → 重新拉地址"
// 这套逻辑写的，所以签名由服务端生成，有效期 6 小时与客户端注释一致：
//
//	tencent: txTime=<hex 过期秒>&txSecret=md5(key + path + txTime)
//	self   : t=<过期秒>&sign=md5(key + path + t)
//
// cdn_enabled 关着、没配密钥、或地址不是 http(s) 时原样返回——
// 直链（解析站地址）不该被签名改写，否则播放器反而拉不动。
// trialMinutes > 0 表示这是"试看地址"：有效期收紧到该分钟数（+30s 播放起播余量），
// CDN 到点直接 403 —— 这才是抓包也绕不过的试看；
// trialMinutes == 0 时按常规 6 小时签发（已解锁/免费）。
func (s *AccountService) signedCDN(ctx context.Context, raw string, trialMinutes int) string {
	if raw == "" || settingOr(ctx, s, "cdn_enabled") == 0 {
		return raw
	}
	key := settingOrString(ctx, s, "cdn_sign_key")
	if key == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return raw
	}
	applyCDNHost(ctx, s, u)

	expire := s.now().Add(cdnTTL(trialMinutes)).Unix()
	q := u.Query()
	signCDNQuery(q, settingOrString(ctx, s, "cdn_sign_type"), key, u.EscapedPath(), expire)
	// 密钥轮换用：rev 参与缓存 key，改一次旧签名地址立即失效
	if rev := settingOr(ctx, s, "cdn_sign_rev"); rev > 0 {
		q.Set("rev", strconv.Itoa(rev))
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// cdnTTL 是签名有效期：常规 6 小时；试看地址收紧到该分钟数（+30s 起播余量）。
func cdnTTL(trialMinutes int) time.Duration {
	if trialMinutes > 0 {
		return time.Duration(trialMinutes)*time.Minute + 30*time.Second
	}
	return 6 * time.Hour
}

// applyCDNHost 把地址域名换成配置的 CDN 域名；没配就保持原域名。
func applyCDNHost(ctx context.Context, s *AccountService, u *url.URL) {
	domain := settingOrString(ctx, s, "cdn_domain")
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

// withTrySee 给未解锁的地址补上试看信息；不给试看时清空地址。
//
// 试看时长与客户端约定一致（TrySeeDto）：先取 trysee_minutes，为 0 再取
// cdn_trysee_minutes——客户端注释里写的就是"后端按 cdn_trysee_minutes × 60"。
// 试看窗口由客户端按 try_see_seconds 截断；为 0 且需要积分时直接不下发地址。
func (s *AccountService) withTrySee(ctx context.Context, info PlayInfo) PlayInfo {
	trySee := settingOr(ctx, s, "trysee_minutes")
	if trySee == 0 {
		trySee = settingOr(ctx, s, "cdn_trysee_minutes")
	}
	info.Locked = true
	info.TrySeeSecs = trySee * 60
	info.Points = settingOr(ctx, s, "episode_points")
	if info.TrySeeSecs == 0 && info.Points > 0 {
		info.URL = ""
	}
	return info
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
func (s *AccountService) unlockByPoints(ctx context.Context, accountID int64, vodID, nid int) (PlayInfo, error) {
	cost := settingOr(ctx, s, "episode_points")
	if cost <= 0 {
		return PlayInfo{}, ErrEpisodeSaleOff
	}
	ok, balance, err := s.repo.UnlockWithPoints(ctx, accountID, vodID, nid, cost)
	if err != nil {
		return PlayInfo{}, fmt.Errorf("service: 解锁失败: %w", err)
	}
	if !ok {
		return PlayInfo{}, ErrInsufficientPoints
	}
	return PlayInfo{AlreadyOpen: true, Episode: nid, Points: int(balance)}, nil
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
