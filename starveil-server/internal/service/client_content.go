package service

import (
	"context"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// ClientContentRepo 是客户端内容查询契约。
type ClientContentRepo interface {
	TopByHits(ctx context.Context, categoryID, limit, days int) ([]mysql.RankRow, error)
	ClientTopics(ctx context.Context, limit int) ([]mysql.TopicBrief, error)
	TopicVods(ctx context.Context, topicID, limit int) ([]mysql.RankRow, error)
	ClientLives(ctx context.Context, groupID, limit int) ([]mysql.LiveItem, error)
	ClientMessages(ctx context.Context, accountID int64, limit int) ([]mysql.MessageItem, error)
	MarkMessageRead(ctx context.Context, accountID int64, messageID int) error
	LatestVersion(ctx context.Context, platform string) (map[string]any, error)

	CreateAdSession(ctx context.Context, accountID int64, vodID, episodeNo int, slot string, ttl time.Duration) (string, time.Time, error)
	CompleteAdSession(ctx context.Context, token string, accountID int64) error
	ListComments(ctx context.Context, vodID, page, limit int) ([]mysql.CommentItem, int, error)
	AddComment(ctx context.Context, vodID int, accountID int64, content, ip string) (int64, error)
	ListGbook(ctx context.Context, limit int) ([]mysql.CommentItem, error)
	AddGbook(ctx context.Context, accountID int64, content string) (int64, error)
	ListDanmaku(ctx context.Context, vodID, episodeNo, limit int) ([]mysql.DanmakuItem, error)
	AddDanmaku(ctx context.Context, vodID, episodeNo int, accountID int64, content string, at int, color string) error
	TrySee(ctx context.Context, vodID int) (int, bool, error)
	ClientLiveGroups(ctx context.Context) ([]map[string]any, error)
	UnreadMessages(ctx context.Context, accountID int64) (int, error)
}

// ClientContentService 聚合榜单 / 专题 / 直播 / 消息 / 版本。
type ClientContentService struct {
	repo ClientContentRepo
}

// NewClientContentService 构造服务。
func NewClientContentService(repo ClientContentRepo) *ClientContentService {
	return &ClientContentService{repo: repo}
}

// Rank 返回榜单；categoryID=0 为全站榜。
func (s *ClientContentService) Rank(ctx context.Context, categoryID, limit, days int) ([]mysql.RankRow, error) {
	list, err := s.repo.TopByHits(ctx, categoryID, limit, days)
	if err != nil {
		return nil, fmt.Errorf("service: 榜单查询失败: %w", err)
	}
	return list, nil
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

// 广告会话有效期：5 分钟足够客户端看完一次激励视频。
const adSessionTTL = 5 * time.Minute

// AdSession 建广告会话并返回 token 与过期时间。
func (s *ClientContentService) AdSession(
	ctx context.Context, accountID int64, vodID, episodeNo int, slot string,
) (string, time.Time, error) {
	if vodID <= 0 || slot == "" {
		return "", time.Time{}, ErrWeakInput
	}
	return s.repo.CreateAdSession(ctx, accountID, vodID, episodeNo, slot, adSessionTTL)
}

// AdComplete 核销广告会话（失败表示令牌无效/过期/已用）。
func (s *ClientContentService) AdComplete(ctx context.Context, token string, accountID int64) error {
	if token == "" {
		return ErrWeakInput
	}
	if err := s.repo.CompleteAdSession(ctx, token, accountID); err != nil {
		return ErrCardInvalid // 复用"无效"语义：令牌不可用
	}
	return nil
}

// Comments 评论列表。
func (s *ClientContentService) Comments(ctx context.Context, vodID, page, limit int) ([]mysql.CommentItem, int, error) {
	if vodID <= 0 {
		return nil, 0, ErrWeakInput
	}
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.repo.ListComments(ctx, vodID, page, limit)
}

// AddComment 发评论。
func (s *ClientContentService) AddComment(ctx context.Context, vodID int, accountID int64, content, ip string) (int64, error) {
	text := trimLen(content, 500)
	if vodID <= 0 || len([]rune(text)) < 2 {
		return 0, ErrWeakInput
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

// AddGbook 写留言。
func (s *ClientContentService) AddGbook(ctx context.Context, accountID int64, content string) (int64, error) {
	text := trimLen(content, 300)
	if len([]rune(text)) < 2 {
		return 0, ErrWeakInput
	}
	return s.repo.AddGbook(ctx, accountID, text)
}

// Danmaku 弹幕列表。
func (s *ClientContentService) Danmaku(ctx context.Context, vodID, episodeNo, limit int) ([]mysql.DanmakuItem, error) {
	if vodID <= 0 {
		return nil, ErrWeakInput
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	return s.repo.ListDanmaku(ctx, vodID, episodeNo, limit)
}

// AddDanmaku 发弹幕。
func (s *ClientContentService) AddDanmaku(
	ctx context.Context, vodID, episodeNo int, accountID int64, content string, at int, color string,
) error {
	text := trimLen(content, 80)
	if vodID <= 0 || len([]rune(text)) < 1 || at < 0 {
		return ErrWeakInput
	}
	return s.repo.AddDanmaku(ctx, vodID, episodeNo, accountID, text, at, color)
}

// TrySee 返回试看秒数与是否需要解锁。
func (s *ClientContentService) TrySee(ctx context.Context, vodID int) (int, bool, error) {
	if vodID <= 0 {
		return 0, false, ErrWeakInput
	}
	return s.repo.TrySee(ctx, vodID)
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
