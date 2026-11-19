-- 0065_vod_value_lists.sql
--
-- 多值字段的规范化副本。源站的 vod_area 这类列不是单值：
-- `中国大陆,美国`、`瑞典,西班牙` 都是真实数据，精确匹配会让合拍片永远筛不出来。
--
-- 格式：JSON 数组文本（`["中国大陆","美国"]`），元素已 trim / 去重 / 限长 32。
-- 空 = NULL（这部片没有这个维度，与空数组语义不同）。
-- 读写口径见 internal/domain/vod/values.go。
--
-- 回填：本迁移只加列，历史数据由 `go run ./cmd/backfill -task=vod-values` 补齐。
-- 部署顺序：migrate → backfill，中间筛选会对全部影片失效（JSON_CONTAINS 对 NULL 不匹配）。
ALTER TABLE `vod`
  ADD COLUMN `area_list`  TEXT NULL COMMENT '旧 vod_area 规范化：JSON 数组，筛选用 JSON_CONTAINS',
  ADD COLUMN `year_list`  TEXT NULL COMMENT '旧 vod_year 规范化',
  ADD COLUMN `class_list` TEXT NULL COMMENT '旧 vod_class 规范化',
  ADD COLUMN `lang_list`  TEXT NULL COMMENT '旧 vod_lang 规范化';
