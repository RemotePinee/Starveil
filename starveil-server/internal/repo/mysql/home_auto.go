package mysql

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// 首页卡片位在后台没配置时的自动切片取数。
//
// 与运营配置的 Block 走同一套返回结构：客户端只认 {title,subtitle,vods}，
// 不关心这一排是手挑的还是算出来的。放在独立文件里，
// 改切片算法不会碰到 Block / Banner 这些配置读取。

// TopCategoryIDs 返回全部一级分类 id（电影/剧集/动漫/综艺…），自动切片按它们轮转。
func (r *HomeRepo) TopCategoryIDs(ctx context.Context) ([]int, error) {
	rows, err := r.db.db.QueryContext(ctx, query(qTopCategories))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询一级分类失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]int, 0, 12)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("mysql: 扫描一级分类失败: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PromotedVodIDs 返回已经上运营位（轮播 + 指定 slot 的卡片位）的影片 id。
//
// 自动切片要避开它们，否则首页会出现「轮播第一张 = 热度榜第一个」的重复感。
func (r *HomeRepo) PromotedVodIDs(ctx context.Context, slots []string) ([]int, error) {
	if len(slots) == 0 {
		return nil, nil
	}
	args := make([]any, len(slots))
	for i, s := range slots {
		args[i] = s
	}
	//nolint:gosec // 只拼占位符数量，slot 值全部走参数
	sqlText := fmt.Sprintf(query(qPromotedVods), placeholders(len(slots)))

	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询运营位影片失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]int, 0, 32)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("mysql: 扫描运营位影片失败: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// 自动切片的两种排序口径。
const (
	// AutoModeHot 按热度：播放量 → 评分 → 最近更新。库里播放数据还稀疏时，
	// 后两段决定顺序，不会出现「全是 0 播放、顺序随机」。
	AutoModeHot = "hot"
	// AutoModeGuess 按评分优先 + 每日轮换：同一部片当天位置稳定，隔天换一批，
	// 避免「猜你喜欢」每天都是一模一样的一排。
	AutoModeGuess = "guess"
)

// AutoSpotlight 在某个一级分类下取候选影片（已上架、未删除、排除指定分类与影片）。
//
// 每类多取一些交给服务层轮转合并：单条 SQL 取全量再截断会让某个分类的头部
// 长期霸屏，轮转才能保证首页一排里电影/剧集/动漫/综艺都有。
func (r *HomeRepo) AutoSpotlight(
	ctx context.Context, topID, limit int, mode string,
	excludeCats, excludeVods []int,
) ([]vod.Item, error) {
	if topID <= 0 || limit <= 0 {
		return nil, nil
	}
	where := []string{"p.id = ?"}
	args := []any{topID}
	if len(excludeCats) > 0 {
		where = append(where, "v.category_id NOT IN ("+placeholders(len(excludeCats))+")")
		for _, id := range excludeCats {
			args = append(args, id)
		}
	}
	if len(excludeVods) > 0 {
		where = append(where, "v.id NOT IN ("+placeholders(len(excludeVods))+")")
		for _, id := range excludeVods {
			args = append(args, id)
		}
	}

	/*
	 * 两段式取数，两段都落在索引上：
	 *
	 * 1) 热度段：hits > 0 走 idx_vod_pub_hits，按 (hits,id) 倒序，真播放数据优先；
	 * 2) 补齐段：按 updated_at,id 倒序走 idx_vod_pub_updated（~50ms）。
	 *
	 * 之前把 hits、score、updated_at 三段一起 ORDER BY，索引给不出这个顺序，
	 * MySQL 对整个一级分类 filesort：电影 6.4 万行单次 1.3s，综艺更差到 4s，
	 * 五个分类串行直接撞上加载超时，只剩前三个分类有结果。
	 */
	picked := make([]vod.Item, 0, limit)
	if mode == AutoModeHot {
		heat, err := r.autoQuery(ctx, where, args, "v.hits DESC, v.id DESC", "v.hits > 0", limit)
		if err != nil {
			return nil, err
		}
		picked = append(picked, heat...)
	}
	if len(picked) < limit {
		// 补齐时排除刚取到的片，避免同一部出现两次
		fillWhere := where
		fillArgs := args
		if len(picked) > 0 {
			ids := make([]any, 0, len(picked))
			marks := make([]string, 0, len(picked))
			for _, it := range picked {
				marks = append(marks, "?")
				ids = append(ids, it.ID)
			}
			fillWhere = append(append([]string{}, where...), "v.id NOT IN ("+strings.Join(marks, ",")+")")
			fillArgs = append(append([]any{}, args...), ids...)
		}
		rest, err := r.autoQuery(ctx, fillWhere, fillArgs, "v.updated_at DESC, v.id DESC", "", limit-len(picked))
		if err != nil {
			return nil, err
		}
		picked = append(picked, rest...)
	}
	return picked, nil
}

// autoQuery 执行一次自动切片取数（where 只含常量条件与占位符）。
func (r *HomeRepo) autoQuery(
	ctx context.Context, where []string, args []any, order, extra string, limit int,
) ([]vod.Item, error) {
	cond := append([]string{}, where...)
	if extra != "" {
		cond = append(cond, extra)
	}
	queryArgs := append(append([]any{}, args...), limit)

	//nolint:gosec // cond 只含常量条件与占位符，order 来自调用处常量
	sqlText := query(qAutoSpotlight) + "\n  AND " +
		strings.Join(cond, "\n  AND ") + "\nORDER BY " + order + "\nLIMIT ?"

	rows, err := r.db.db.QueryContext(ctx, sqlText, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询自动切片候选失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]vod.Item, 0, limit)
	for rows.Next() {
		var it vod.Item
		if err := rows.Scan(&it.ID, &it.Name, &it.Poster, &it.Backdrop, &it.Remarks,
			&it.Year, &it.Area, &it.Score, &it.Blurb, &it.CategoryID,
			&it.Category, &it.ParentName); err != nil {
			return nil, fmt.Errorf("mysql: 扫描自动切片候选失败: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// 简介兜底：未配置卡片位时走这条自动切片，blurb 为空会让横卡副标题只剩年份
	fillBlurbFallback(ctx, r.db, out)
	return out, nil
}
