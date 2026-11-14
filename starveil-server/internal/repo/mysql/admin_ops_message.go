package mysql

import (
	"context"
	"fmt"
)

// 消息推送与版本下发：都带"发布"语义，但字段完全不同，故分两段实现。

// ListMessages 返回全部消息。
//
//nolint:dupl // 与其它列表 scan 同形，见 collect_admin.go 说明
func (r *AdminOpsRepo) ListMessages(ctx context.Context) ([]MessageRow, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT id, title, COALESCE(content,''), kind, link_type, link_id, link_url FROM message ORDER BY id DESC")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询消息失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]MessageRow, 0, 16)
	for rows.Next() {
		var m MessageRow
		if err := rows.Scan(&m.ID, &m.Title, &m.Content, &m.Kind, &m.LinkType, &m.LinkID, &m.LinkURL); err != nil {
			return nil, fmt.Errorf("mysql: 扫描消息失败: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveMessage 新增或更新消息；新消息立即发布（published_at 取当前时间）。
func (r *AdminOpsRepo) SaveMessage(ctx context.Context, m MessageRow) (int, error) {
	if m.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, `INSERT INTO message
 (title, content, kind, link_type, link_id, link_url, published_at)
 VALUES (?,?,?,?,?,?, CURRENT_TIMESTAMP(3))`,
			m.Title, m.Content, m.Kind, m.LinkType, m.LinkID, m.LinkURL)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增消息失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE message SET
 title=?, content=?, kind=?, link_type=?, link_id=?, link_url=? WHERE id=?`,
		m.Title, m.Content, m.Kind, m.LinkType, m.LinkID, m.LinkURL, m.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新消息失败: %w", err)
	}
	return m.ID, nil
}

// DeleteMessage 删除消息及已读记录。
func (r *AdminOpsRepo) DeleteMessage(ctx context.Context, id int) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM message_read WHERE message_id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除已读记录失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM message WHERE id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除消息失败: %w", err)
	}
	return tx.Commit()
}

// ListVersions 返回全部版本配置（新版本在前）。
func (r *AdminOpsRepo) ListVersions(ctx context.Context) ([]VersionRow, error) {
	rows, err := r.db.db.QueryContext(ctx, "SELECT id, platform, version, build, url, "+
		"COALESCE(changelog,''), `force`, `gray`, status FROM app_version ORDER BY build DESC, id DESC")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询版本失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]VersionRow, 0, 8)
	for rows.Next() {
		var v VersionRow
		if err := rows.Scan(&v.ID, &v.Platform, &v.Version, &v.Build, &v.URL,
			&v.Changelog, &v.Force, &v.Gray, &v.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描版本失败: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SaveVersion 新增或更新版本。
func (r *AdminOpsRepo) SaveVersion(ctx context.Context, v VersionRow) (int, error) {
	if v.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, "INSERT INTO app_version "+
			"(platform, version, build, url, changelog, `force`, `gray`, status) VALUES (?,?,?,?,?,?,?,?)",
			v.Platform, v.Version, v.Build, v.URL, v.Changelog, v.Force, v.Gray, v.Status)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增版本失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx, "UPDATE app_version SET "+
		"platform=?, version=?, build=?, url=?, changelog=?, `force`=?, `gray`=?, status=? WHERE id=?",
		v.Platform, v.Version, v.Build, v.URL, v.Changelog, v.Force, v.Gray, v.Status, v.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新版本失败: %w", err)
	}
	return v.ID, nil
}

// DeleteVersion 删除版本。
func (r *AdminOpsRepo) DeleteVersion(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM app_version WHERE id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除版本失败: %w", err)
	}
	return nil
}
