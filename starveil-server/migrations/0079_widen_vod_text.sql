-- 采集字段加宽。
--
-- 聚合源的文本字段没有长度约束：lang 出现过「国语,英语,粤语,日语,韩语,泰语…」这种
-- 一整串，而 vod.lang 原来是 varchar(32)，一条超长就把整批采集打断
-- （Error 1406 Data too long for column 'lang'），这条片永远进不去、任务重试三次进死信。
--
-- 加宽按"实际会出现的上限"给，不是无限放宽：这些列都参与列表/筛选查询，
-- varchar 只是上限，不会因为加宽而占空间。
--
-- 采集侧另有 clip 截断兜底（见 internal/collect/source.go 的字段上限表），
-- 两边任一条单独成立都不会再让一条脏数据拖垮整批。

ALTER TABLE `vod`
  MODIFY `lang`     varchar(128) NOT NULL DEFAULT '',
  MODIFY `area`     varchar(64)  NOT NULL DEFAULT '',
  MODIFY `class`    varchar(128) NOT NULL DEFAULT '',
  MODIFY `remarks`  varchar(128) NOT NULL DEFAULT '',
  MODIFY `year`     varchar(16)  NOT NULL DEFAULT '',
  MODIFY `sub_name` varchar(255) NOT NULL DEFAULT '';
