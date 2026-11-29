package mysql

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// HomeRepo 提供首页运营内容的读取。
//
// 与 VodRepo 分文件而不是合并：一个是"运营编排"，一个是"影片本体"，
// 生命周期的变更频率不同，放一起会让单文件很快超过规模上限。
type HomeRepo struct {
	db *DB
}

// NewHomeRepo 构造仓库。
func NewHomeRepo(db *DB) *HomeRepo { return &HomeRepo{db: db} }

// Banners 返回启用中的轮播。
//
// categoryID=0 只返回首页（category_id=0）配置；categoryID>0 额外带上该分类，
// 不把其它分类的轮播串进当前分类。
func (r *HomeRepo) Banners(ctx context.Context, categoryID int) ([]home.Banner, error) {
	sqlText := query(qBannerList) + " AND (b.category_id = 0 OR b.category_id = ?)" //nolint:gosec // 查询模板是常量，categoryID 参数化

	args := []any{max(categoryID, 0)}
	sqlText += " ORDER BY b.sort, b.id"

	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询轮播失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []home.Banner
	for rows.Next() {
		var b home.Banner
		if err := rows.Scan(&b.ID, &b.Title, &b.Subtitle, &b.Pic, &b.VodID, &b.URL, &b.Style); err != nil {
			return nil, fmt.Errorf("mysql: 扫描轮播失败: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历轮播失败: %w", err)
	}
	return out, nil
}

// Blocks 返回指定卡片位下的专区，每个专区最多 perBlock 部影片。
//
// perBlock<=0 表示不限制。单条 SQL 按专区顺序读取，扫描阶段按 perBlock 截断，
// 不依赖仅 MySQL 8.0+ 支持的窗口函数，保证 MySQL 5.7 与 8.0 行为一致。
func (r *HomeRepo) Blocks(ctx context.Context, slot home.Slot, categoryID, perBlock int) ([]home.Block, error) {
	blocks, err := r.blockHeaders(ctx, slot, categoryID)
	if err != nil || len(blocks) == 0 {
		return blocks, err
	}

	sqlText, args := blockVodsQuery(slot, categoryID)
	byBlock, err := r.scanBlockVods(ctx, sqlText, args, len(blocks), perBlock)
	if err != nil {
		return nil, err
	}
	for i := range blocks {
		blocks[i].Vods = byBlock[blocks[i].ID]
	}
	return blocks, nil
}

// blockVodsQuery 拼专区影片查询（兼容 MySQL 5.7 与 8.0）。
func blockVodsQuery(slot home.Slot, categoryID int) (string, []any) {
	filter := "\n  AND (b.category_id = 0 OR b.category_id = ?)"
	args := []any{string(slot), max(categoryID, 0)}
	//nolint:gosec // 拼接的只有常量条件，值走占位符
	return query(qBlockVods) + filter + "\nORDER BY bv.block_id, bv.sort, bv.id", args
}

// scanBlockVods 执行专区影片查询、按 block_id 分组，并在 perBlock>0 时截断每区条数。
func (r *HomeRepo) scanBlockVods(
	ctx context.Context, sqlText string, args []any, hint, perBlock int,
) (map[int][]vod.Item, error) {
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询专区影片失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	byBlock := make(map[int][]vod.Item, hint)
	for rows.Next() {
		var (
			blockID int
			it      vod.Item
		)
		if err := rows.Scan(&blockID, &it.ID, &it.Name, &it.Poster, &it.Backdrop, &it.Remarks,
			&it.Year, &it.Area, &it.Score, &it.Blurb, &it.CategoryID,
			&it.Category, &it.ParentName); err != nil {
			return nil, fmt.Errorf("mysql: 扫描专区影片失败: %w", err)
		}
		if perBlock > 0 && len(byBlock[blockID]) >= perBlock {
			continue
		}
		byBlock[blockID] = append(byBlock[blockID], it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历专区影片失败: %w", err)
	}
	// 简介兜底：blurb 列为空时用正文摘要，否则 App 的横卡副标题只能退回年份
	for _, list := range byBlock {
		fillBlurbFallback(ctx, r.db, list)
	}
	return byBlock, nil
}

// blockHeaders 只取专区表头，不含影片。
func (r *HomeRepo) blockHeaders(ctx context.Context, slot home.Slot, categoryID int) ([]home.Block, error) {
	//nolint:gosec // 拼接的只有常量条件，值走占位符
	sqlText := query(qBlockList) + " AND b.slot = ?"
	args := []any{string(slot), max(categoryID, 0)}
	sqlText += " AND (b.category_id = 0 OR b.category_id = ?)"
	sqlText += " ORDER BY b.sort, b.id"

	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询专区失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []home.Block
	for rows.Next() {
		var b home.Block
		if err := rows.Scan(&b.ID, &b.Title, &b.Subtitle, &b.Layout, new(string), &b.CategoryID); err != nil {
			return nil, fmt.Errorf("mysql: 扫描专区失败: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历专区失败: %w", err)
	}
	return out, nil
}

// Links 返回启用中的快捷入口；bg 为空且指向影片时回退到封面（在 SQL 里完成）。
//
// 分类口径与轮播/专区一致：0 只取全局，>0 时带上该分类。
func (r *HomeRepo) Links(ctx context.Context, categoryID int) ([]home.Link, error) {
	rows, err := r.db.db.QueryContext(ctx,
		query(qLinkList)+" AND (l.category_id = 0 OR l.category_id = ?)",
		max(categoryID, 0))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询快捷入口失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []home.Link
	for rows.Next() {
		var l home.Link
		if err := rows.Scan(&l.Title, &l.Subtitle, &l.Bg, &l.TargetType, &l.TargetID, &l.URL); err != nil {
			return nil, fmt.Errorf("mysql: 扫描快捷入口失败: %w", err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历快捷入口失败: %w", err)
	}
	return out, nil
}

// Settings 返回全部配置键值。
func (r *HomeRepo) Settings(ctx context.Context) (map[string]string, error) {
	rows, err := r.db.db.QueryContext(ctx, query(qSettingAll))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询配置失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]string, 128)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("mysql: 扫描配置失败: %w", err)
		}
		out[strings.TrimSpace(k)] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历配置失败: %w", err)
	}
	return out, nil
}

// PayChannels 返回已启用的支付渠道（启动配置下发用）。
//
//nolint:dupl // 与账号域的同名方法查询相同但分属不同仓库，合并会让依赖方向变乱
func (r *HomeRepo) PayChannels(ctx context.Context) ([]map[string]string, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT code, name, icon FROM pay_channel WHERE status = 'published' ORDER BY sort, id")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询支付渠道失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]map[string]string, 0, 4)
	for rows.Next() {
		var code, name, icon string
		if err := rows.Scan(&code, &name, &icon); err != nil {
			return nil, fmt.Errorf("mysql: 扫描支付渠道失败: %w", err)
		}
		out = append(out, map[string]string{"code": code, "name": name, "icon": icon})
	}
	return out, rows.Err()
}

// HomeCategories 返回全部启用分类（含父子关系），供启动配置拼三份短剧分类数据。
//
// 不限条数：分类是运营手工维护的，量级在几十到几百，翻页反而会让
// shortplay_categories 的树缺子节点。
func (r *HomeRepo) HomeCategories(ctx context.Context) ([]home.CategoryNode, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT id, COALESCE(parent_id,0), name FROM category ORDER BY sort, id")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]home.CategoryNode, 0, 64)
	for rows.Next() {
		var c home.CategoryNode
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Name); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类失败: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
