package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// TrailerCutoutRepo 存预告板块的透明主视觉。
//
// 独立于 VodRepo：这是"预告专用"的运营产物（人工抠图 / 以后接 API 生成），
// 与片库自身的海报字段没有任何同步关系，混进 vod 模型会让人误以为它是内容字段。
type TrailerCutoutRepo struct {
	db *DB
}

func NewTrailerCutoutRepo(db *DB) *TrailerCutoutRepo {
	return &TrailerCutoutRepo{db: db}
}

// Cutout 是一条抠图记录。
type Cutout struct {
	VodID  int
	URL    string
	Source string
	Width  int
	Height int
}

// intArgs 把 id 列表转成 []any，供 IN 占位符绑定。
func intArgs(ids []int) []any {
	out := make([]any, 0, len(ids))
	for _, id := range ids {
		out = append(out, id)
	}
	return out
}

// List 取指定片子的抠图，返回 vod_id → URL。
//
// ids 为空直接返回空表：调用方（列表接口）不该为了空集合再打一次库。
func (r *TrailerCutoutRepo) List(ctx context.Context, ids []int) (map[int]string, error) {
	out := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	holders := placeholders(len(ids))
	args := intArgs(ids)
	//nolint:gosec // 只有占位符由长度生成，值全部走参数
	q := "SELECT vod_id, url FROM trailer_cutout WHERE vod_id IN (" + holders + ") AND url <> ''"
	rows, err := r.db.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 读取抠图失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int
		var url string
		if err := rows.Scan(&id, &url); err != nil {
			return nil, err
		}
		out[id] = url
	}
	return out, rows.Err()
}

// ListByTypeIDs 按分类整批取抠图：后台配置页与首页板块都用它，
// 省得前端先把该分类的片子全部拉下来再回传一遍 id。
func (r *TrailerCutoutRepo) ListByTypeIDs(ctx context.Context, typeIDs []int) (map[int]string, error) {
	out := make(map[int]string)
	if len(typeIDs) == 0 {
		return out, nil
	}
	holders := placeholders(len(typeIDs))
	args := intArgs(typeIDs)
	//nolint:gosec // 同上：占位符按长度生成，分类 id 走参数
	q := "SELECT c.vod_id, c.url FROM trailer_cutout c JOIN vod v ON v.id = c.vod_id " +
		"WHERE c.url <> '' AND v.category_id IN (" + holders + ")"
	rows, err := r.db.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 按分类读取抠图失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int
		var url string
		if err := rows.Scan(&id, &url); err != nil {
			return nil, err
		}
		out[id] = url
	}
	return out, rows.Err()
}

// Save 写入/覆盖一条抠图记录。
func (r *TrailerCutoutRepo) Save(ctx context.Context, c Cutout) error {
	if c.VodID <= 0 || c.URL == "" {
		return errors.New("mysql: 抠图记录缺少 vod_id 或 url")
	}
	source := c.Source
	if source != "api" {
		source = "manual"
	}
	_, err := r.db.db.ExecContext(ctx,
		"INSERT INTO trailer_cutout (vod_id, url, source, width, height) VALUES (?, ?, ?, ?, ?) "+
			"ON DUPLICATE KEY UPDATE url = VALUES(url), source = VALUES(source), "+
			"width = VALUES(width), height = VALUES(height)",
		c.VodID, c.URL, source, c.Width, c.Height)
	if err != nil {
		return fmt.Errorf("mysql: 保存抠图失败: %w", err)
	}
	return nil
}

// Delete 清掉一条抠图记录：运营可能想退回"不抠图"的展示。
func (r *TrailerCutoutRepo) Delete(ctx context.Context, vodID int) error {
	if vodID <= 0 {
		return errors.New("mysql: 非法的 vod_id")
	}
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM trailer_cutout WHERE vod_id = ?", vodID); err != nil {
		return fmt.Errorf("mysql: 删除抠图失败: %w", err)
	}
	return nil
}

// Get 取单条，供后台保存后回显尺寸。
func (r *TrailerCutoutRepo) Get(ctx context.Context, vodID int) (Cutout, bool, error) {
	var c Cutout
	err := r.db.db.QueryRowContext(ctx,
		"SELECT vod_id, url, source, width, height FROM trailer_cutout WHERE vod_id = ?", vodID).
		Scan(&c.VodID, &c.URL, &c.Source, &c.Width, &c.Height)
	if errors.Is(err, sql.ErrNoRows) {
		return Cutout{}, false, nil
	}
	if err != nil {
		return Cutout{}, false, fmt.Errorf("mysql: 读取抠图失败: %w", err)
	}
	return c, true, nil
}

// BoundAsset 是"已经绑定过抠图"的片子：后台列表要把它们列出来，
// 不管它是否还在预告分类里——运营上传完就应该能看到自己刚才传的那条，
// 而不是因为没配分类就整页空白、以为上传失败。
type BoundAsset struct {
	VodID    int
	VodName  string
	Year     string
	Poster   string
	Backdrop string
	URL      string
}

// ListBound 取所有已绑定抠图的片子（按更新时间倒序）。
func (r *TrailerCutoutRepo) ListBound(ctx context.Context, limit int) ([]BoundAsset, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT c.vod_id, COALESCE(v.name,''), COALESCE(v.year,''), COALESCE(v.poster,''), "+
			"COALESCE(v.backdrop,''), c.url "+
			"FROM trailer_cutout c LEFT JOIN vod v ON v.id = c.vod_id "+
			"WHERE c.url <> '' ORDER BY c.updated_at DESC LIMIT ?", limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 读取已绑定抠图失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []BoundAsset
	for rows.Next() {
		var b BoundAsset
		if err := rows.Scan(&b.VodID, &b.VodName, &b.Year, &b.Poster, &b.Backdrop, &b.URL); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// PickedIDs 返回「上首页清单」里的 vod_id，按运营排的顺序。
//
// 排序 stable：sort 相同按 vod_id 升序，避免同一批配置在不同请求里顺序抖动。
func (r *TrailerCutoutRepo) PickedIDs(ctx context.Context) ([]int, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT vod_id FROM trailer_pick ORDER BY sort ASC, vod_id ASC")
	if err != nil {
		return nil, fmt.Errorf("mysql: 读取预告上首页清单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SetPicked 把一部片加入/移出上首页清单。
//
// 新加入的排到末尾（sort = 当前最大值 + 10）：运营勾选时看到的顺序
// 就是首页顺序，不用再手动填序号。移出直接删行。
func (r *TrailerCutoutRepo) SetPicked(ctx context.Context, vodID int, picked bool) error {
	if vodID <= 0 {
		return errors.New("mysql: 非法的 vod_id")
	}
	if !picked {
		if _, err := r.db.db.ExecContext(ctx, "DELETE FROM trailer_pick WHERE vod_id = ?", vodID); err != nil {
			return fmt.Errorf("mysql: 移出预告清单失败: %w", err)
		}
		return nil
	}
	_, err := r.db.db.ExecContext(ctx,
		"INSERT INTO trailer_pick (vod_id, sort) VALUES (?, "+
			"(SELECT COALESCE(MAX(sort), 0) + 10 FROM (SELECT sort FROM trailer_pick) t)) "+
			"ON DUPLICATE KEY UPDATE vod_id = vod_id", vodID)
	if err != nil {
		return fmt.Errorf("mysql: 加入预告清单失败: %w", err)
	}
	return nil
}

// ReorderPicked 按传入顺序重排（只影响清单内的片，未出现的保持原 sort）。
func (r *TrailerCutoutRepo) ReorderPicked(ctx context.Context, ids []int) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for i, id := range ids {
		if _, err := tx.ExecContext(ctx,
			"UPDATE trailer_pick SET sort = ? WHERE vod_id = ?", (i+1)*10, id); err != nil {
			return fmt.Errorf("mysql: 调整预告顺序失败: %w", err)
		}
	}
	return tx.Commit()
}
