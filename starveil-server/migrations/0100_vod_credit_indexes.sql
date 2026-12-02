-- 演职员检索索引：修复 AI 助手按 actor / director 检索时在 32 万行 vod 表触发 LIKE '%kw%' 全表扫导致超时的瓶颈。
ALTER TABLE `vod` ADD FULLTEXT INDEX `ft_vod_actor` (`actor`) WITH PARSER ngram;
ALTER TABLE `vod` ADD FULLTEXT INDEX `ft_vod_director` (`director`) WITH PARSER ngram;
