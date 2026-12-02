-- 评论点赞/点踩记录表：每人每条评论最多保留一票（1=点赞，-1=点踩），支持切换或取消。
CREATE TABLE IF NOT EXISTS `comment_vote` (
  `comment_id` BIGINT UNSIGNED NOT NULL,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `vote`       TINYINT NOT NULL COMMENT '1=点赞,-1=点踩',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`comment_id`, `account_id`),
  KEY `idx_comment_vote_account` (`account_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='评论赞踩记录';
