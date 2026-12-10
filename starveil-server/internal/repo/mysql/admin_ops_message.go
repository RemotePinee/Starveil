package mysql

import (
	"context"
	"fmt"
)

// 消息推送与版本下发：都带"发布"语义，但字段完全不同，故分两段实现。

// ListMessages 返回消息（置顶在前）。
//
// 后台表格不翻页，条数靠 LIMIT 兜底（见 limit.go）；要显式指定条数用 ListMessagesLimit。
func (r *AdminOpsRepo) ListMessages(ctx context.Context) ([]MessageRow, error) {
	return r.ListMessagesLimit(ctx, adminListDefaultLimit)
}

// ListMessagesLimit 同 ListMessages，条数由调用方给（超过上限会被收敛）。
//
//nolint:dupl // 与其它列表 scan 同形，见 collect_admin.go 说明
func (r *AdminOpsRepo) ListMessagesLimit(ctx context.Context, limit int) ([]MessageRow, error) {
	rows, err := r.db.db.QueryContext(ctx, "SELECT id, kind, template, title, COALESCE(cta,''), "+
		"COALESCE(content,''), COALESCE(icon,''), COALESCE(badge,''), COALESCE(cover,''), "+
		"COALESCE(action_type,'none'), COALESCE(action_value,''), `forced`, `pinned`, "+
		"COALESCE(DATE_FORMAT(published_at,'%Y-%m-%d %H:%i'),''), "+
		"COALESCE(DATE_FORMAT(created_at,'%Y-%m-%d %H:%i'),'') "+
		"FROM message ORDER BY pinned DESC, id DESC LIMIT ?", adminListLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询消息失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]MessageRow, 0, 16)
	for rows.Next() {
		var m MessageRow
		if err := rows.Scan(&m.ID, &m.Kind, &m.Template, &m.Title, &m.CTA, &m.Content,
			&m.Icon, &m.Badge, &m.Cover, &m.ActionType, &m.ActionValue,
			&m.Forced, &m.Pinned, &m.PublishedAt, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("mysql: 扫描消息失败: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveMessage 新增或更新消息；新消息立即发布（published_at 取当前时间）。
func (r *AdminOpsRepo) SaveMessage(ctx context.Context, m MessageRow) (int, error) {
	if m.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, "INSERT INTO message "+
			"(kind, template, title, cta, content, icon, badge, cover, action_type, action_value, `forced`, `pinned`, "+
			"published_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?, CURRENT_TIMESTAMP(3))",
			m.Kind, m.Template, m.Title, m.CTA, m.Content, m.Icon, m.Badge, m.Cover,
			m.ActionType, m.ActionValue, m.Forced, m.Pinned)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增消息失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx, "UPDATE message SET "+
		"kind=?, template=?, title=?, cta=?, content=?, icon=?, badge=?, cover=?, "+
		"action_type=?, action_value=?, `forced`=?, `pinned`=? WHERE id=?",
		m.Kind, m.Template, m.Title, m.CTA, m.Content, m.Icon, m.Badge, m.Cover,
		m.ActionType, m.ActionValue, m.Forced, m.Pinned, m.ID); err != nil {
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

// ListVersions 返回版本配置（新版本在前）。
//
// 后台表格不翻页，条数靠 LIMIT 兜底（见 limit.go）；要显式指定条数用 ListVersionsLimit。
func (r *AdminOpsRepo) ListVersions(ctx context.Context) ([]VersionRow, error) {
	return r.ListVersionsLimit(ctx, adminListDefaultLimit)
}

// ListVersionsLimit 同 ListVersions，条数由调用方给（超过上限会被收敛）。
//
//nolint:dupl // 与其它列表 scan 同形，见 collect_admin.go 说明
func (r *AdminOpsRepo) ListVersionsLimit(ctx context.Context, limit int) ([]VersionRow, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT id, platform, COALESCE(install_mode,''), build, version, url, COALESCE(sha256,''), "+
			"`force`, COALESCE(changelog,''), COALESCE(status,'published'), "+
			"COALESCE(DATE_FORMAT(created_at,'%Y-%m-%d %H:%i'),'') "+
			"FROM app_version ORDER BY build DESC, id DESC LIMIT ?", adminListLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询版本失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]VersionRow, 0, 8)
	for rows.Next() {
		var v VersionRow
		if err := rows.Scan(&v.ID, &v.Platform, &v.InstallMode, &v.Code, &v.Name, &v.URL, &v.SHA256,
			&v.Force, &v.Changelog, &v.Status, &v.CreatedAt); err != nil {
			return nil, fmt.Errorf("mysql: 扫描版本失败: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SaveVersion 新增或更新版本（支持 android / ios 平台与 iOS 分发模式）。
func (r *AdminOpsRepo) SaveVersion(ctx context.Context, v VersionRow) (int, error) {
	platform := "android"
	if v.Platform == "ios" {
		platform = "ios"
	}
	installMode := v.InstallMode
	if platform != "ios" {
		installMode = ""
	}
	if v.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, "INSERT INTO app_version "+
			"(platform, install_mode, version, build, url, sha256, changelog, `force`, `gray`, status) "+
			"VALUES (?,?,?,?,?,?,?,?,100,'published')",
			platform, installMode, v.Name, v.Code, v.URL, v.SHA256, v.Changelog, v.Force)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增版本失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx, "UPDATE app_version SET "+
		"platform=?, install_mode=?, version=?, build=?, url=?, sha256=?, changelog=?, `force`=? WHERE id=?",
		platform, installMode, v.Name, v.Code, v.URL, v.SHA256, v.Changelog, v.Force, v.ID); err != nil {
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
