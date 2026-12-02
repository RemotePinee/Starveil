package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// ErrCommentNotFound 表示目标评论不存在或当前账号无权操作。
var ErrCommentNotFound = errors.New("service: 评论不存在")

// Comments 评论列表。
//
// accountID=0 时只出已发布评论；登录账号会多出自己刚发的待审行，
// 避免"发完刷新一次以为丢了"的错觉。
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

// AddComment 发评论或回复（待审）。
//
// 顺序是校验 → 冷却 → 落库：被拒的那次不该占掉用户的 30 秒额度，
// 但落库失败时额度已经用掉——文案重复提交就会撞冷却，比直接发出两条更可接受。
func (s *ClientContentService) AddComment(
	ctx context.Context, vodID int, accountID int64, content, ip string, replyTo int64,
) (int64, error) {
	text := trimLen(strings.TrimSpace(content), 500)
	if vodID <= 0 || len([]rune(text)) < 2 || replyTo < 0 {
		return 0, ErrWeakInput
	}
	if err := s.guard.Cool(ctx, scopeCooldownComment, accountID, ip); err != nil {
		return 0, err
	}
	return s.repo.AddComment(ctx, vodID, accountID, text, ip, replyTo)
}

// VoteComment 对评论点赞（1）、点踩（-1）或取消（0 / 同态再点）。
func (s *ClientContentService) VoteComment(
	ctx context.Context, commentID, accountID int64, vote int,
) (mysql.CommentVoteResult, error) {
	if commentID <= 0 || accountID <= 0 || (vote != -1 && vote != 0 && vote != 1) {
		return mysql.CommentVoteResult{}, ErrWeakInput
	}
	res, err := s.repo.VoteComment(ctx, commentID, accountID, vote)
	if errors.Is(err, sql.ErrNoRows) {
		return mysql.CommentVoteResult{}, ErrCommentNotFound
	}
	return res, err
}
