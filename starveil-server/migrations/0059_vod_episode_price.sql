-- 0059_vod_episode_price.sql
--
-- 单集解锁价格按片可配。
--
-- 现状是全局一个 `setting.episode_points`：热门剧与冷门剧同价、会员剧与普通剧同价，
-- 运营想给某部剧单独定价只能改全局。这一维迟早要补，晚补就要回头把结算与展示都改一遍。
--
-- 语义：
--   NULL / 0 → 走全局 setting（与现在完全一致，不改任何现有行为）
--   > 0      → 该片所有集都用这个价
--
-- 不做"按集定价"：一集一个价会让解锁面板、后台编辑、客诉解释同时变复杂，
-- 而收益几乎没有——用户是按集买，不是按集比价。真要做，再在这列旁边加一张
-- (vod_id, episode_no, points) 的小表，不影响这一列的语义。
--
-- 放在 vod 上而不是新建表：一个"覆盖值"用单列表达最省，查询也不额外 JOIN。
ALTER TABLE `vod`
  ADD COLUMN `episode_price_points` INT UNSIGNED NULL DEFAULT NULL
    COMMENT '该片单集解锁积分价；NULL/0 = 用 setting.episode_points'
    AFTER `try_see_seconds`;
