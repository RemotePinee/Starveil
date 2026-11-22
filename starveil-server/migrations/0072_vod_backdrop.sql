-- 0072_vod_backdrop.sql
-- 横版海报（vod_pic_slide）。
--
-- 用途：首页预告模块的背景层、详情页顶部大图这类横向画幅的位置。
-- poster 是竖版 2:3，硬拉成横图会裁掉人脸，所以两者必须分开存。
--
-- 为什么不在应用层拼装：源站给的横图是单独一张，不是从竖图推导出来的。
-- 没有就是没有，前端在空值时自己降级（poster 模糊放大或纯色底）。
--
-- 默认空串而不是 NULL：与 poster 一致，读取侧不用为 NULL 再写一次兜底。

ALTER TABLE `vod`
  ADD COLUMN `backdrop` VARCHAR(512) NOT NULL DEFAULT ''
  COMMENT '横版海报，来源字段 vod_pic_slide' AFTER `poster`;
