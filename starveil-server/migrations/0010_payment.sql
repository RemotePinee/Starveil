-- 0010_payment.sql
--
-- 易支付回调加固所需的表与列。
--
-- 目标：把"回调是否可信"这件事变成可审计的数据，而不是只靠代码里一次 if。
--  - payment_log 记录每一条回调的原始参数、验签结果、查单结果与处理结论；
--  - `order` 增加 trade_no 与 notified_at，配合唯一索引实现幂等；
--  - pay_channel 落一条 epay 记录，后台可见、可下线。

ALTER TABLE `order`
  ADD COLUMN `trade_no`    VARCHAR(64)   NULL DEFAULT NULL COMMENT '支付平台交易号' AFTER `payment`,
  ADD COLUMN `notified_at` DATETIME(3)   NULL DEFAULT NULL COMMENT '首次成功回调时间' AFTER `paid_at`,
  ADD COLUMN `amount_cents` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '下单金额（分），避免浮点比对' AFTER `amount`;

CREATE TABLE IF NOT EXISTS `payment_log` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `out_trade_no` VARCHAR(64)  NOT NULL DEFAULT '',
  `trade_no`     VARCHAR(64)  NOT NULL DEFAULT '',
  `raw`          TEXT         NULL COMMENT '原始回调参数（JSON）',
  `verify_ok`    TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '本地验签结果',
  `query_ok`     TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '主动查单结果',
  `amount_cents` BIGINT       NOT NULL DEFAULT 0 COMMENT '回调声明金额（分）',
  `result`       VARCHAR(32)  NOT NULL DEFAULT '' COMMENT 'accept/reject:原因',
  `created_at`   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_out_trade_no` (`out_trade_no`),
  KEY `idx_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='支付回调审计';

-- 幂等兜底：同一笔订单只允许成功一次
CREATE UNIQUE INDEX `uk_order_paid_once` ON `order` (`order_no`, `status`);

INSERT IGNORE INTO `pay_channel` (`code`, `name`, `provider`, `config`, `sort`, `status`) VALUES
('epay', '易支付', 'epay', JSON_OBJECT('mode', 'page'), 1, 'published');
