package mysql

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
)

// AdminHomeRepo 是后台的首页编排写接口。
//
// 与 HomeRepo 分开：前台只读、后台读写，权限与压测特征都不同；
// 放一起会让"某次重构误把写方法用在前台"变得难以发现。
type AdminHomeRepo struct {
	db *DB
}

// NewAdminHomeRepo 构造后台仓库。
func NewAdminHomeRepo(db *DB) *AdminHomeRepo { return &AdminHomeRepo{db: db} }

// BannerRow 是后台视角的轮播（含未发布）。
//
// 字段标签必须与前端表单一致（snake_case）：这些结构体直接作为 API 响应体，
// 少一个标签，运营看到的就是"未命名"。
type BannerRow struct {
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Pic        string `json:"pic"`
	VodID      int    `json:"vod_id"`
	URL        string `json:"url"`
	Style      string `json:"style"`
	CategoryID int    `json:"category_id"`
	Sort       int    `json:"sort"`
	Status     string `json:"status"`
}

// BlockRow 是后台视角的专区。
type BlockRow struct {
	ID         int       `json:"id"`
	Title      string    `json:"title"`
	Subtitle   string    `json:"subtitle"`
	Layout     string    `json:"layout"`
	Slot       home.Slot `json:"slot"`
	CategoryID int       `json:"category_id"`
	Sort       int       `json:"sort"`
	Status     string    `json:"status"`
	VodIDs     []int     `json:"vod_ids"`
}

// LinkRow 是后台视角的快捷入口。
type LinkRow struct {
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Bg         string `json:"bg"`
	Icon       string `json:"icon"`
	TargetType string `json:"target_type"`
	TargetID   int    `json:"target_id"`
	URL        string `json:"url"`
	CategoryID int    `json:"category_id"`
	Sort       int    `json:"sort"`
	Status     string `json:"status"`
}

// ValidStatus 判断状态值是否合法（白名单，避免后台写入拼错的值）。
func ValidStatus(s string) bool {
	switch s {
	case "draft", "published", "offline":
		return true
	default:
		return false
	}
}

// UpsertBanner 新增或更新轮播（id=0 为新增）。
func (r *AdminHomeRepo) UpsertBanner(ctx context.Context, b BannerRow) (int, error) {
	if b.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, `INSERT INTO banner
 (title, subtitle, pic, vod_id, url, style, category_id, sort, status)
 VALUES (?,?,?,?,?,?,?,?,?)`,
			b.Title, b.Subtitle, b.Pic, b.VodID, b.URL, b.Style, b.CategoryID, b.Sort, b.Status)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增轮播失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	_, err := r.db.db.ExecContext(ctx, `UPDATE banner SET
 title=?, subtitle=?, pic=?, vod_id=?, url=?, style=?, category_id=?, sort=?, status=?
 WHERE id=?`,
		b.Title, b.Subtitle, b.Pic, b.VodID, b.URL, b.Style, b.CategoryID, b.Sort, b.Status, b.ID)
	if err != nil {
		return 0, fmt.Errorf("mysql: 更新轮播失败: %w", err)
	}
	return b.ID, nil
}

// DeleteBanner 删除轮播。
func (r *AdminHomeRepo) DeleteBanner(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM banner WHERE id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除轮播失败: %w", err)
	}
	return nil
}

// ListBanners 返回轮播（含草稿与下线），供后台编辑。
//
// 后台表格不翻页，条数靠 LIMIT 兜底（见 limit.go）；要显式指定条数用 ListBannersLimit。
func (r *AdminHomeRepo) ListBanners(ctx context.Context) ([]BannerRow, error) {
	return r.ListBannersLimit(ctx, adminListDefaultLimit)
}

// ListBannersLimit 同 ListBanners，条数由调用方给（超过上限会被收敛）。
//
// 上限是硬顶而不是建议：后台表格没有翻页控件，运营把轮播配到几百条时
// 宁可少显示几条，也不要让页面每次打开都拉一遍全表。
//
//nolint:dupl // 与 ListLinksLimit 结构相同但列清单不同；抽公共扫描器会牺牲字段可读性
func (r *AdminHomeRepo) ListBannersLimit(ctx context.Context, limit int) ([]BannerRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, title, subtitle, pic, vod_id, url, style, category_id, sort, status
FROM banner ORDER BY sort, id LIMIT ?`, adminListLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询轮播失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []BannerRow
	for rows.Next() {
		var b BannerRow
		if err := rows.Scan(&b.ID, &b.Title, &b.Subtitle, &b.Pic, &b.VodID, &b.URL,
			&b.Style, &b.CategoryID, &b.Sort, &b.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描轮播失败: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// UpsertBlock 新增或更新专区；vodIDs 非 nil 时同步重写该专区的影片顺序。
func (r *AdminHomeRepo) UpsertBlock(ctx context.Context, b BlockRow) (int, error) {
	id, err := r.saveBlock(ctx, b)
	if err != nil {
		return 0, err
	}
	if b.VodIDs != nil {
		if err := r.ReplaceBlockVods(ctx, id, b.VodIDs); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// saveBlock 只写表头，返回专区 id；影片顺序由调用方决定是否重写。
func (r *AdminHomeRepo) saveBlock(ctx context.Context, b BlockRow) (int, error) {
	if b.ID > 0 {
		_, err := r.db.db.ExecContext(ctx, `UPDATE home_block SET
 title=?, subtitle=?, layout=?, slot=?, category_id=?, sort=?, status=? WHERE id=?`,
			b.Title, b.Subtitle, b.Layout, string(b.Slot), b.CategoryID, b.Sort, b.Status, b.ID)
		if err != nil {
			return 0, fmt.Errorf("mysql: 更新专区失败: %w", err)
		}
		return b.ID, nil
	}
	res, err := r.db.db.ExecContext(ctx, `INSERT INTO home_block
 (title, subtitle, layout, slot, category_id, sort, status) VALUES (?,?,?,?,?,?,?)`,
		b.Title, b.Subtitle, b.Layout, string(b.Slot), b.CategoryID, b.Sort, b.Status)
	if err != nil {
		return 0, fmt.Errorf("mysql: 新增专区失败: %w", err)
	}
	newID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取新专区 id 失败: %w", err)
	}
	return int(newID), nil
}

// ReplaceBlockVods 用给定顺序重写专区影片（事务内先删后插）。
func (r *AdminHomeRepo) ReplaceBlockVods(ctx context.Context, blockID int, vodIDs []int) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM home_block_vod WHERE block_id=?", blockID); err != nil {
		return fmt.Errorf("mysql: 清空专区影片失败: %w", err)
	}
	for i, vodID := range vodIDs {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO home_block_vod (block_id, vod_id, sort) VALUES (?,?,?)",
			blockID, vodID, i+1); err != nil {
			return fmt.Errorf("mysql: 写入专区影片失败: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("mysql: 提交专区影片失败: %w", err)
	}
	return nil
}

// DeleteBlock 删除专区及其影片关联。
func (r *AdminHomeRepo) DeleteBlock(ctx context.Context, id int) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM home_block_vod WHERE block_id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除专区影片失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM home_block WHERE id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除专区失败: %w", err)
	}
	return tx.Commit()
}

// ListBlocks 返回全部专区（含影片 id 顺序），供后台编辑。
func (r *AdminHomeRepo) ListBlocks(ctx context.Context) ([]BlockRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, title, subtitle, layout, slot, category_id, sort, status
FROM home_block ORDER BY slot, sort, id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询专区失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []BlockRow
	index := map[int]int{}
	for rows.Next() {
		var b BlockRow
		var slot string
		if err := rows.Scan(&b.ID, &b.Title, &b.Subtitle, &b.Layout, &slot,
			&b.CategoryID, &b.Sort, &b.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描专区失败: %w", err)
		}
		b.Slot = home.Slot(slot)
		index[b.ID] = len(out)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.attachBlockVods(ctx, out, index); err != nil {
		return nil, err
	}
	return out, nil
}

// attachBlockVods 一次性把每个专区的影片 id 顺序补上，避免 N+1。
//
//nolint:dupl // 与 attachTopicVods 同形；见那边的说明
func (r *AdminHomeRepo) attachBlockVods(ctx context.Context, blocks []BlockRow, index map[int]int) error {
	if len(blocks) == 0 {
		return nil
	}
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT block_id, vod_id FROM home_block_vod ORDER BY block_id, sort, id")
	if err != nil {
		return fmt.Errorf("mysql: 查询专区影片失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var blockID, vodID int
		if err := rows.Scan(&blockID, &vodID); err != nil {
			return fmt.Errorf("mysql: 扫描专区影片失败: %w", err)
		}
		if i, ok := index[blockID]; ok {
			blocks[i].VodIDs = append(blocks[i].VodIDs, vodID)
		}
	}
	return rows.Err()
}

// UpsertLink 新增或更新快捷入口。
func (r *AdminHomeRepo) UpsertLink(ctx context.Context, l LinkRow) (int, error) {
	if l.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, `INSERT INTO home_link
 (title, subtitle, bg, icon, target_type, target_id, url, category_id, sort, status)
 VALUES (?,?,?,?,?,?,?,?,?,?)`,
			l.Title, l.Subtitle, l.Bg, l.Icon, l.TargetType, l.TargetID, l.URL, l.CategoryID, l.Sort, l.Status)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增入口失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE home_link SET
 title=?, subtitle=?, bg=?, icon=?, target_type=?, target_id=?, url=?, category_id=?, sort=?, status=?
 WHERE id=?`,
		l.Title, l.Subtitle, l.Bg, l.Icon, l.TargetType, l.TargetID, l.URL, l.CategoryID, l.Sort, l.Status, l.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新入口失败: %w", err)
	}
	return l.ID, nil
}

// DeleteLink 删除快捷入口。
func (r *AdminHomeRepo) DeleteLink(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM home_link WHERE id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除入口失败: %w", err)
	}
	return nil
}

// ListLinks 返回快捷入口（含草稿）。
//
// 后台表格不翻页，条数靠 LIMIT 兜底（见 limit.go）；要显式指定条数用 ListLinksLimit。
func (r *AdminHomeRepo) ListLinks(ctx context.Context) ([]LinkRow, error) {
	return r.ListLinksLimit(ctx, adminListDefaultLimit)
}

// ListLinksLimit 同 ListLinks，条数由调用方给（超过上限会被收敛）。
//
//nolint:dupl // 见 ListBannersLimit 的说明：列不同，共用扫描器反而更难读
func (r *AdminHomeRepo) ListLinksLimit(ctx context.Context, limit int) ([]LinkRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, title, subtitle, bg, icon, target_type, target_id, url, category_id, sort, status
FROM home_link ORDER BY sort, id LIMIT ?`, adminListLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询入口失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []LinkRow
	for rows.Next() {
		var l LinkRow
		if err := rows.Scan(&l.ID, &l.Title, &l.Subtitle, &l.Bg, &l.Icon, &l.TargetType,
			&l.TargetID, &l.URL, &l.CategoryID, &l.Sort, &l.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描入口失败: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// SettingPair 是一条配置键值。
type SettingPair struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ListSettings 返回全部配置键值（后台需要用完整键集合做校验）。
func (r *AdminHomeRepo) ListSettings(ctx context.Context) ([]SettingPair, error) {
	rows, err := r.db.db.QueryContext(ctx, "SELECT key_name, value FROM setting ORDER BY key_name")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询配置失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []SettingPair
	for rows.Next() {
		var p SettingPair
		if err := rows.Scan(&p.Key, &p.Value); err != nil {
			return nil, fmt.Errorf("mysql: 扫描配置失败: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SaveSettings 批量 upsert 配置项（键名由 service 白名单校验）。
func (r *AdminHomeRepo) SaveSettings(ctx context.Context, pairs map[string]string) error {
	if len(pairs) == 0 {
		return nil
	}
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	keys := make([]any, 0, len(pairs)*2)
	holders := make([]string, 0, len(pairs))
	for k, v := range pairs {
		holders = append(holders, "(?,?)")
		keys = append(keys, k, v)
	}
	//nolint:gosec // 占位符数量来自 map 长度，值全部走参数
	sqlText := "INSERT INTO setting (key_name, value) VALUES " + strings.Join(holders, ",") +
		" ON DUPLICATE KEY UPDATE value=VALUES(value)"
	if _, err := tx.ExecContext(ctx, sqlText, keys...); err != nil {
		return fmt.Errorf("mysql: 保存配置失败: %w", err)
	}
	return tx.Commit()
}
