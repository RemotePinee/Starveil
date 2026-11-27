package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// ClientContentRepo 是客户端内容查询契约。
type ClientContentRepo interface {
	TopByHeat(ctx context.Context, categoryID, limit, offset, days int) ([]mysql.RankRow, error)
	RecordPlay(ctx context.Context, vodID int) error
	ClientTopics(ctx context.Context, limit int) ([]mysql.TopicBrief, error)
	TopicVods(ctx context.Context, topicID, limit int) ([]mysql.RankRow, error)
	ClientLives(ctx context.Context, groupID, limit int) ([]mysql.LiveItem, error)
	ClientMessages(ctx context.Context, accountID int64, limit int) ([]mysql.MessageItem, error)
	MessageTotals(ctx context.Context, accountID int64) (int, int, error)
	RankCatalog(ctx context.Context, categoryLimit, perCategory, days int) ([]mysql.RankGroupRow, error)
	MarkMessageRead(ctx context.Context, accountID int64, messageID int) error
	LatestVersion(ctx context.Context, platform string) (map[string]any, error)

	CreateAdSession(ctx context.Context, accountID int64, vodID, episodeNo int, slot string, requiredSec int, ttl time.Duration) (string, time.Time, error)
	RecordAdProgress(ctx context.Context, token string, accountID int64, positionSec int) error
	CompleteAdSession(ctx context.Context, token string, accountID int64) error
	ListComments(ctx context.Context, vodID, page, limit int, accountID int64) ([]mysql.CommentItem, int, error)
	AddComment(ctx context.Context, vodID int, accountID int64, content, ip string) (int64, error)
	ListGbook(ctx context.Context, limit int) ([]mysql.CommentItem, error)
	AddGbook(ctx context.Context, accountID int64, content string) (int64, error)
	ListDanmaku(ctx context.Context, in mysql.DanmakuSend) ([]mysql.DanmakuItem, int, error)
	AddDanmaku(ctx context.Context, in mysql.DanmakuSend) error

	ClientLiveGroups(ctx context.Context) ([]map[string]any, error)
	UnreadMessages(ctx context.Context, accountID int64) (int, error)
}

const (
	rankCacheTTL     = 60 * time.Second
	rankQueryTimeout = 15 * time.Second
	rankCacheMax     = 128
)

type rankCatalogKey struct {
	perCategory int
	days        int
}

type rankBoardKey struct {
	categoryID int
	limit      int
	page       int
	days       int
}

// ClientContentService 聚合榜单 / 专题 / 直播 / 消息 / 版本。
type ClientContentService struct {
	repo             ClientContentRepo
	guard            *ContentGuard
	rankCatalogCache *ttlCache[rankCatalogKey, []mysql.RankGroupRow]
	rankBoardCache   *ttlCache[rankBoardKey, []mysql.RankRow]
}

// NewClientContentService 构造服务；guard 为 nil 时不限频（单测用）。
func NewClientContentService(repo ClientContentRepo, guard *ContentGuard) *ClientContentService {
	return &ClientContentService{
		repo:  repo,
		guard: guard,
		rankCatalogCache: newBoundedTTLCache[rankCatalogKey, []mysql.RankGroupRow](
			rankCacheTTL, rankQueryTimeout, rankCacheMax, time.Now,
		),
		rankBoardCache: newBoundedTTLCache[rankBoardKey, []mysql.RankRow](
			rankCacheTTL, rankQueryTimeout, rankCacheMax, time.Now,
		),
	}
}

// InvalidateRanks 在后台硬删/下架影片后清空榜单缓存，让改动立刻生效。
//
// 榜单是 play_log 的聚合，硬删影片会连带删掉它的播放记录；缓存不清的话，
// 榜单在 TTL（60s）内还会把它算在里面，点进去就是 404。
func (s *ClientContentService) InvalidateRanks() {
	if s == nil {
		return
	}
	s.rankCatalogCache.invalidateAll()
	s.rankBoardCache.invalidateAll()
}

// rankCatalogCategories 是分类榜最多出几组分类。
// 榜单标签条是横向可滚动的，20 组足够覆盖一个站点的末级分类；
// 组数固定由服务端给，不接受客户端传（传大了就是一次拉全站影片）。
const rankCatalogCategories = 12

// Rank 返回榜单；categoryID=0 为全站榜，days 是播放次数的时间窗（0=总榜）。
func (s *ClientContentService) Rank(ctx context.Context, categoryID, limit, page, days int) ([]mysql.RankRow, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	key := rankBoardKey{categoryID: categoryID, limit: limit, page: page, days: days}
	list, err := s.rankBoardCache.getStale(ctx, key, func(c context.Context) ([]mysql.RankRow, error) {
		rows, qerr := s.repo.TopByHeat(c, categoryID, limit, (page-1)*limit, days)
		if qerr != nil {
			return nil, fmt.Errorf("service: 榜单查询失败: %w", qerr)
		}
		return rows, nil
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(list), nil
}

// RecordPlay 记一次播放（榜单热度来源）。
//
// 只做参数校验：热度是"看得多"，没必要在服务端再按账号去重——排行榜要的是播放量，
// 刷量由接口频控兜住；写失败也不该影响播放本身，调用方只记日志。
func (s *ClientContentService) RecordPlay(ctx context.Context, vodID int) error {
	if vodID <= 0 {
		return fmt.Errorf("service: vod_id 非法")
	}
	if err := s.repo.RecordPlay(ctx, vodID); err != nil {
		return fmt.Errorf("service: 记录播放失败: %w", err)
	}
	return nil
}

// RankCatalog 返回按分类分组的榜单（vodPhbAll 的 list 部分）。
//
// perCategory 是一组里出几部片，days 是时间窗（0 表示不限）。
func (s *ClientContentService) RankCatalog(
	ctx context.Context, perCategory, days int,
) ([]mysql.RankGroupRow, error) {
	key := rankCatalogKey{perCategory: perCategory, days: days}
	list, err := s.rankCatalogCache.getStale(ctx, key, func(c context.Context) ([]mysql.RankGroupRow, error) {
		rows, qerr := s.repo.RankCatalog(c, rankCatalogCategories, perCategory, days)
		if qerr != nil {
			return nil, fmt.Errorf("service: 分类榜查询失败: %w", qerr)
		}
		return rows, nil
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(list), nil
}

// WarmRank 在启动期预热榜单缓存（总榜/周榜/日榜），避免首个访问者等待。
func (s *ClientContentService) WarmRank(ctx context.Context) {
	if s == nil {
		return
	}
	for _, days := range []int{0, 7, 1} {
		_, _ = s.RankCatalog(ctx, 14, days)
	}
}

// Topics 返回专题列表。
func (s *ClientContentService) Topics(ctx context.Context, limit int) ([]mysql.TopicBrief, error) {
	list, err := s.repo.ClientTopics(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 专题列表失败: %w", err)
	}
	return list, nil
}

// TopicDetail 返回专题与其影片。
func (s *ClientContentService) TopicDetail(ctx context.Context, id, limit int) ([]mysql.RankRow, error) {
	if id <= 0 {
		return nil, ErrWeakInput
	}
	list, err := s.repo.TopicVods(ctx, id, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 专题详情失败: %w", err)
	}
	return list, nil
}

// Lives 返回直播列表。
func (s *ClientContentService) Lives(ctx context.Context, groupID, limit int) ([]mysql.LiveItem, error) {
	list, err := s.repo.ClientLives(ctx, groupID, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 直播列表失败: %w", err)
	}
	return list, nil
}

// Messages 返回消息列表。
func (s *ClientContentService) Messages(ctx context.Context, accountID int64, limit int) ([]mysql.MessageItem, error) {
	list, err := s.repo.ClientMessages(ctx, accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 消息列表失败: %w", err)
	}
	return list, nil
}

// MessageTotals 返回可见消息总数与当前账号未读数。
//
// total 是「所有已发布消息」，与本页条数无关——列表分页时它不应该跟着变小；
// unread 是「当前账号没在 message_read 里留过记录的那些」，铃铛红点直接用它。
func (s *ClientContentService) MessageTotals(ctx context.Context, accountID int64) (int, int, error) {
	total, unread, err := s.repo.MessageTotals(ctx, accountID)
	if err != nil {
		return 0, 0, fmt.Errorf("service: 消息统计失败: %w", err)
	}
	return total, unread, nil
}

// MarkRead 标记消息已读。
func (s *ClientContentService) MarkRead(ctx context.Context, accountID int64, messageID int) error {
	if messageID <= 0 {
		return ErrWeakInput
	}
	return s.repo.MarkMessageRead(ctx, accountID, messageID)
}

// Version 返回最新版本；platform 缺省按 android。
func (s *ClientContentService) Version(ctx context.Context, platform string) (map[string]any, error) {
	if platform != "ios" {
		platform = "android"
	}
	v, err := s.repo.LatestVersion(ctx, platform)
	if err != nil {
		return nil, fmt.Errorf("service: 版本查询失败: %w", err)
	}
	return v, nil
}

// adSessionTTL 是广告会话有效期：5 分钟足够客户端看完一次激励视频。
const adSessionTTL = 5 * time.Minute

// 服务端认可的观看门槛范围，与 handlers 的 adRewardSeconds 保持同一口径。
const (
	adSessionMinSeconds = 1
	adSessionMaxSeconds = 60
)

// ErrAdIncomplete 表示广告会话有效，但观看进度/真实时长没有达到解锁门槛。
var ErrAdIncomplete = errors.New("service: 广告未观看完成")

// defaultAdSlot 是激励视频的默认广告位标识，与启动配置里的 `sdk_excitation` 对齐。
//
// 旧版 Android 客户端只发 vod_id / episode_number，服务端要求 slot 非空导致
// 激励视频解锁恒 400。这里保留"缺省就落默认位"的兼容路径，同时把 slot 写进契约：
// 新客户端显式传，旧客户端也能用，审计里不会出现空 slot。
const defaultAdSlot = "sdk_excitation"

// AdSession 建广告会话并返回 token 与过期时间。
func (s *ClientContentService) AdSession(
	ctx context.Context, accountID int64, vodID, episodeNo int, slot string, requiredSec int,
) (string, time.Time, error) {
	if vodID <= 0 {
		return "", time.Time{}, ErrWeakInput
	}
	if slot == "" {
		slot = defaultAdSlot
	}
	if len(slot) > 64 {
		return "", time.Time{}, ErrWeakInput
	}
	if requiredSec < adSessionMinSeconds {
		requiredSec = adSessionMinSeconds
	}
	if requiredSec > adSessionMaxSeconds {
		requiredSec = adSessionMaxSeconds
	}
	return s.repo.CreateAdSession(ctx, accountID, vodID, episodeNo, slot, requiredSec, adSessionTTL)
}

// AdProgress 记录观看进度心跳；complete 会按服务端保存的进度与真实时长复核。
func (s *ClientContentService) AdProgress(ctx context.Context, token string, accountID int64, positionSec int) error {
	if token == "" || positionSec < 0 {
		return ErrWeakInput
	}
	if err := s.repo.RecordAdProgress(ctx, token, accountID, positionSec); err != nil {
		return ErrCardInvalid
	}
	return nil
}

// AdComplete 核销广告会话（失败表示令牌无效/过期/已用，或观看未完成）。
func (s *ClientContentService) AdComplete(ctx context.Context, token string, accountID int64) error {
	if token == "" {
		return ErrWeakInput
	}
	if err := s.repo.CompleteAdSession(ctx, token, accountID); err != nil {
		if errors.Is(err, mysql.ErrAdIncomplete) {
			return ErrAdIncomplete
		}
		return ErrCardInvalid // 复用"无效"语义：令牌不可用
	}
	return nil
}

// Comments 评论列表。
//
// accountID 传当前账号（未登录 0）：待审评论只有作者自己看得见，
// 否则用户发完刷新列表找不到自己那条，只会再发一遍。
func (s *ClientContentService) Comments(
	ctx context.Context, vodID, page, limit int, accountID int64,
) ([]mysql.CommentItem, int, error) {
	if vodID <= 0 {
		return nil, 0, ErrWeakInput
	}
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.repo.ListComments(ctx, vodID, page, limit, accountID)
}

// AddComment 发评论（待审）。
//
// 顺序是校验 → 冷却 → 落库：被拒的那次不该占掉用户的 30 秒额度，
// 但落库失败时额度已经用掉——文案重复提交就会撞冷却，比直接发出两条更可接受。
func (s *ClientContentService) AddComment(ctx context.Context, vodID int, accountID int64, content, ip string) (int64, error) {
	text := trimLen(content, 500)
	if vodID <= 0 || len([]rune(text)) < 2 {
		return 0, ErrWeakInput
	}
	if err := s.guard.Cool(ctx, scopeCooldownComment, accountID, ip); err != nil {
		return 0, err
	}
	return s.repo.AddComment(ctx, vodID, accountID, text, ip)
}

// Gbook 留言列表。
func (s *ClientContentService) Gbook(ctx context.Context, limit int) ([]mysql.CommentItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	return s.repo.ListGbook(ctx, limit)
}

// AddGbook 写留言（写入即可见）。
//
// ip 只用于冷却的兜底维度：账号为 0 时按 IP 计。
func (s *ClientContentService) AddGbook(ctx context.Context, accountID int64, content, ip string) (int64, error) {
	text := trimLen(content, 300)
	if len([]rune(text)) < 2 {
		return 0, ErrWeakInput
	}
	if err := s.guard.Cool(ctx, scopeCooldownGbook, accountID, ip); err != nil {
		return 0, err
	}
	return s.repo.AddGbook(ctx, accountID, text)
}

// 弹幕的条数与长度口径：正文 200 字、缺省 200 条、上限 500 条。
// 与 handler 里的夹取同值——那边按契约拒收非法参数（400），这边兜住内部调用方，
// 写死两次比让两边各自漂移要好。
const (
	danmakuMaxText      = 200
	danmakuDefaultLimit = 200
	danmakuMaxLimit     = 500
)

// Danmaku 弹幕列表：vod_id + sid + nid 定位一集，keyset 游标翻页。
//
// accountID 语义同 Comments：自己的待审弹幕也要出现，过审后才轮到别人看见。
// sid / nid 的合法性在 transport 层已按契约校验（400），这里只拦内部调用方的
// 明显错值。
func (s *ClientContentService) Danmaku(
	ctx context.Context, in mysql.DanmakuSend,
) ([]mysql.DanmakuItem, int, error) {
	if in.VodID <= 0 || in.SID < 0 || in.NID < 0 {
		return nil, 0, ErrWeakInput
	}
	if in.Limit <= 0 {
		in.Limit = danmakuDefaultLimit
	}
	if in.Limit > danmakuMaxLimit {
		in.Limit = danmakuMaxLimit
	}
	return s.repo.ListDanmaku(ctx, in)
}

// AddDanmaku 发弹幕（待审）。
//
// 长度与颜色在 transport 层已按契约校验，这里只做兜底截断：入口多了之后，
// 总有一条路径绕过了那层校验，而列宽（VARCHAR(200)）不会替你兜。
func (s *ClientContentService) AddDanmaku(ctx context.Context, in mysql.DanmakuSend) error {
	in.Content = trimLen(in.Content, danmakuMaxText)
	if in.VodID <= 0 || in.SID < 0 || in.NID < 0 || len([]rune(in.Content)) < 1 || in.At < 0 {
		return ErrWeakInput
	}
	if err := s.guard.Cool(ctx, scopeCooldownDanmaku, in.AccountID, in.IP); err != nil {
		return err
	}
	return s.repo.AddDanmaku(ctx, in)
}

// trimLen 去掉首尾空白并截断到 n 个字符。
func trimLen(s string, n int) string {
	runes := []rune(s)
	if len(runes) > n {
		runes = runes[:n]
	}
	return string(runes)
}

// LiveGroups 返回直播分组。
func (s *ClientContentService) LiveGroups(ctx context.Context) ([]map[string]any, error) {
	list, err := s.repo.ClientLiveGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 直播分组查询失败: %w", err)
	}
	return list, nil
}

// Unread 返回未读消息条数（铃铛红点）。
func (s *ClientContentService) Unread(ctx context.Context, accountID int64) (int, error) {
	n, err := s.repo.UnreadMessages(ctx, accountID)
	if err != nil {
		return 0, fmt.Errorf("service: 未读统计失败: %w", err)
	}
	return n, nil
}
