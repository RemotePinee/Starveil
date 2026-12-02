package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrCommentReplyTarget 表示回复的目标评论不存在或不可见。
var ErrCommentReplyTarget = errors.New("mysql: 回复的目标评论不存在")

// CommentItem 是评论（含点赞/点踩统计与被回复评论摘要）。
type CommentItem struct {
	ID             int64  `json:"id"`
	Username       string `json:"username"`
	Avatar         string `json:"avatar"`
	Content        string `json:"content"`
	CreatedAt      string `json:"created_at"`
	ReplyTo        int64  `json:"reply_to"`
	ReplyToName    string `json:"reply_to_name"`
	ReplyToContent string `json:"reply_to_content"`
	UpCount        int    `json:"up_count"`
	DownCount      int    `json:"down_count"`
	MyVote         int    `json:"my_vote"`
}

// CommentVoteResult 是点赞/点踩操作后的最新计数与本人态度。
type CommentVoteResult struct {
	CommentID int64 `json:"comment_id"`
	UpCount   int   `json:"up_count"`
	DownCount int   `json:"down_count"`
	MyVote    int   `json:"my_vote"`
}

// ListComments 按影片取评论（新在前），同时带出赞踩数、本人态度与父评论摘要。
//
// accountID 是当前登录账号，未登录传 0：只返回已发布行，且 my_vote 恒为 0。
func (r *AdminOpsRepo) ListComments(
	ctx context.Context, vodID, page, limit int, accountID int64,
) ([]CommentItem, int, error) {
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM comment c WHERE c.vod_id = ? AND "+commentVisibleSQL,
		vodID, accountID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计评论失败: %w", err)
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT c.id, COALESCE(a.username,''), COALESCE(a.avatar,''),
 c.content, c.created_at, c.reply_to,
 COALESCE(NULLIF(p.user_name,''), pa.username, ''),
 COALESCE(p.content, ''),
 c.comment_up, c.comment_down, COALESCE(cv.vote, 0)
FROM comment c
LEFT JOIN account a ON a.id = c.account_id
LEFT JOIN comment p ON p.id = c.reply_to AND p.vod_id = c.vod_id
 AND (p.status = 'published' OR (p.account_id = ? AND p.account_id > 0 AND p.status = 'pending'))
LEFT JOIN account pa ON pa.id = p.account_id
LEFT JOIN comment_vote cv ON cv.comment_id = c.id AND cv.account_id = ? AND ? > 0
WHERE c.vod_id = ? AND `+commentVisibleSQL+`
ORDER BY c.id DESC LIMIT ? OFFSET ?`,
		accountID, accountID, accountID, vodID, accountID, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询评论失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CommentItem, 0, limit)
	for rows.Next() {
		var c CommentItem
		var created interface{ Format(string) string }
		if err := rows.Scan(&c.ID, &c.Username, &c.Avatar, &c.Content, &created,
			&c.ReplyTo, &c.ReplyToName, &c.ReplyToContent, &c.UpCount, &c.DownCount, &c.MyVote); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描评论失败: %w", err)
		}
		c.CreatedAt = created.Format("2006-01-02 15:04")
		out = append(out, c)
	}
	return out, total, rows.Err()
}

// AddComment 写评论或回复（待审）；replyTo > 0 时校验父评论存在且属于同一部影片。
func (r *AdminOpsRepo) AddComment(
	ctx context.Context, vodID int, accountID int64, content, ip string, replyTo int64,
) (int64, error) {
	if replyTo > 0 {
		var exists int
		err := r.db.db.QueryRowContext(ctx,
			"SELECT 1 FROM comment c WHERE c.id = ? AND c.vod_id = ? AND "+commentVisibleSQL+" LIMIT 1",
			replyTo, vodID, accountID).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrCommentReplyTarget
		}
		if err != nil {
			return 0, fmt.Errorf("mysql: 校验回复目标失败: %w", err)
		}
	} else {
		replyTo = 0
	}

	res, err := r.db.db.ExecContext(ctx,
		`INSERT INTO comment (vod_id, account_id, user_name, content, reply_to, ip, status)
 VALUES (?,?, COALESCE((SELECT username FROM account WHERE id = ?), ''), ?,?,?,'pending')`,
		vodID, accountID, accountID, content, replyTo, ip)
	if err != nil {
		return 0, fmt.Errorf("mysql: 写评论失败: %w", err)
	}
	return res.LastInsertId()
}

// VoteComment 对评论点赞（1）、点踩（-1）或取消（再点同一方或传 0）。
//
// 在 Go 侧完成非负加减后再回写 UNSIGNED 列，避免 MySQL 0 - 1 触发无符号溢出。
func (r *AdminOpsRepo) VoteComment(
	ctx context.Context, commentID, accountID int64, vote int,
) (CommentVoteResult, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return CommentVoteResult{}, fmt.Errorf("mysql: 开启投票事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var upCount, downCount int
	err = tx.QueryRowContext(ctx,
		`SELECT c.comment_up, c.comment_down FROM comment c
 WHERE c.id = ? AND `+commentVisibleSQL+` FOR UPDATE`,
		commentID, accountID).Scan(&upCount, &downCount)
	if errors.Is(err, sql.ErrNoRows) {
		return CommentVoteResult{}, sql.ErrNoRows
	}
	if err != nil {
		return CommentVoteResult{}, fmt.Errorf("mysql: 锁定评论失败: %w", err)
	}

	oldVote, hasVote, err := readCommentVoteTx(ctx, tx, commentID, accountID)
	if err != nil {
		return CommentVoteResult{}, err
	}

	nextVote, upDelta, downDelta := computeCommentVoteDelta(oldVote, hasVote, vote)
	newUp := clampNonNegative(upCount + upDelta)
	newDown := clampNonNegative(downCount + downDelta)

	if err := applyCommentVoteTx(ctx, tx, commentID, accountID, hasVote, nextVote, newUp, newDown); err != nil {
		return CommentVoteResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return CommentVoteResult{}, fmt.Errorf("mysql: 提交评论投票失败: %w", err)
	}
	return CommentVoteResult{
		CommentID: commentID,
		UpCount:   newUp,
		DownCount: newDown,
		MyVote:    nextVote,
	}, nil
}

func readCommentVoteTx(ctx context.Context, tx *sql.Tx, commentID, accountID int64) (int, bool, error) {
	var oldVote int
	err := tx.QueryRowContext(ctx,
		"SELECT vote FROM comment_vote WHERE comment_id = ? AND account_id = ? FOR UPDATE",
		commentID, accountID).Scan(&oldVote)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("mysql: 查询评论投票失败: %w", err)
	}
	return oldVote, true, nil
}

func computeCommentVoteDelta(oldVote int, hasVote bool, requested int) (nextVote, upDelta, downDelta int) {
	if !hasVote {
		switch requested {
		case 1:
			return 1, 1, 0
		case -1:
			return -1, 0, 1
		default:
			return 0, 0, 0
		}
	}
	if oldVote == 1 {
		upDelta = -1
	} else if oldVote == -1 {
		downDelta = -1
	}
	if requested == 0 || requested == oldVote {
		return 0, upDelta, downDelta
	}
	if requested == 1 {
		upDelta++
		return 1, upDelta, downDelta
	}
	if requested == -1 {
		downDelta++
		return -1, upDelta, downDelta
	}
	return 0, upDelta, downDelta
}

func applyCommentVoteTx(
	ctx context.Context, tx *sql.Tx,
	commentID, accountID int64,
	hasVote bool, nextVote, newUp, newDown int,
) error {
	switch {
	case nextVote == 0 && hasVote:
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM comment_vote WHERE comment_id = ? AND account_id = ?",
			commentID, accountID); err != nil {
			return fmt.Errorf("mysql: 删除评论投票失败: %w", err)
		}
	case nextVote != 0 && !hasVote:
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO comment_vote (comment_id, account_id, vote) VALUES (?,?,?)",
			commentID, accountID, nextVote); err != nil {
			return fmt.Errorf("mysql: 写入评论投票失败: %w", err)
		}
	case nextVote != 0 && hasVote:
		if _, err := tx.ExecContext(ctx,
			"UPDATE comment_vote SET vote = ? WHERE comment_id = ? AND account_id = ?",
			nextVote, commentID, accountID); err != nil {
			return fmt.Errorf("mysql: 更新评论投票失败: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE comment SET comment_up = ?, comment_down = ? WHERE id = ?",
		newUp, newDown, commentID); err != nil {
		return fmt.Errorf("mysql: 更新评论计数失败: %w", err)
	}
	return nil
}

func clampNonNegative(v int) int {
	if v < 0 {
		return 0
	}
	return v
}
