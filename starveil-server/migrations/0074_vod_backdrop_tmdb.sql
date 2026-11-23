-- 补图存证：把匹配到的 TMDB 记录 id 一起落下。
--
-- 之前只存图片 URL，出了问题查不出这张图来自哪一条记录——运营在后台看到
-- 一张不对的横图，既没法核对也没法定向重查。存下 id 之后可以直接打开
-- https://www.themoviedb.org/movie/<id> 对照，误配一眼就能确认。
--
-- 格式：movie:637536 / tv:94686，前缀就是 media_type，省得再开一列。

ALTER TABLE `vod`
  ADD COLUMN `backdrop_tmdb` VARCHAR(32) NOT NULL DEFAULT ''
  COMMENT '横版海报来源：TMDB 的 movie:{id} / tv:{id}，空表示未匹配或人工填写'
  AFTER `backdrop`;

-- 已有的已补记录没有来源信息，按空处理即可，不回填。
