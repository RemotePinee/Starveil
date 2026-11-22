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
	sqlText := query(qBannerList) + " AND (b.category_id = 0 OR b.category_id = ?)"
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
// perBlock<=0 表示不限制。仍然是单条查询（避免"每个专区一次查询"的 N+1），
// 但截断已经挪进库里：perBlock>0 时用 ROW_NUMBER() 只回带每区前 N 行，
// 不再把十几个专区各自的全量影片搬回内存再丢掉（见 blockVodsQuery）。
func (r *HomeRepo) Blocks(ctx context.Context, slot home.Slot, categoryID, perBlock int) ([]home.Block, error) {
	blocks, err := r.blockHeaders(ctx, slot, categoryID)
	if err != nil || len(blocks) == 0 {
		return blocks, err
	}

	sqlText, args := blockVodsQuery(slot, categoryID, perBlock)
	byBlock, err := r.scanBlockVods(ctx, sqlText, args, len(blocks))
	if err != nil {
		return nil, err
	}
	for i := range blocks {
		blocks[i].Vods = byBlock[blocks[i].ID]
	}
	return blocks, nil
}

// blockVodsQuery 拼专区影片查询：perBlock>0 时在库里按专区截断。
//
// 原实现是全量取回（ORDER BY bv.block_id, bv.sort, bv.id），再在内存里每组留下
// 前 perBlock 部。首页常见配置是 10 个专区 × 每区 500 部，而客户端只要 60 部：
// 传输、解码、内存分配都按实际需求的 8 倍以上做，还随专区数线性放大。
// 改成 ROW_NUMBER() OVER (PARTITION BY block_id ORDER BY ...) 后，MySQL 只回带
// rn <= perBlock 的行（窗口函数需要 MySQL 8.0，与 docs/deploy.md 的目标版本一致）。
func blockVodsQuery(slot home.Slot, categoryID, perBlock int) (string, []any) {
	filter := "\n    AND (b.category_id = 0 OR b.category_id = ?)"
	args := []any{string(slot), max(categoryID, 0)}
	if perBlock <= 0 {
		//nolint:gosec // 拼接的只有常量条件，值走占位符
		return query(qBlockVods) + filter + "\n ORDER BY bv.block_id, bv.sort, bv.id", args
	}
	sqlText := strings.Replace(query(qBlockVodsWindow), blockFilterMarker, filter, 1)
	return sqlText, append(args, perBlock)
}

// blockFilterMarker 是 block_vods_window.sql 里留给可选分类条件的位置。
//
// 用占位符而不是把条件拼在字符串末尾，是因为这个条件必须落在**子查询内部**：
// 放到外层 WHERE，MySQL 会先算完整个窗口再过滤，等于一行都没省。
const blockFilterMarker = "/*+filter*/"

// scanBlockVods 执行专区影片查询并按 block_id 分组。
//
// 每区的条数已经由 SQL 的窗口函数裁过（见 blockVodsQuery），这里只负责分组：
// 再在内存里截断一次等于承认库里没裁干净，只会掩盖 SQL 写错。
func (r *HomeRepo) scanBlockVods(
	ctx context.Context, sqlText string, args []any, hint int,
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
		byBlock[blockID] = append(byBlock[blockID], it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历专区影片失败: %w", err)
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
