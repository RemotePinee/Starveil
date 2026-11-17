package mysql

import (
	"context"
	"fmt"
)

// 后台播放器配置：对齐苹果CMS 的 vodplayer。
//
// 这张表决定「某条线路用什么方式播」——from 是线路标识（vod_play_from 的标签），
// show_name 是客户端 tab 上显示的名字，need_parse 决定是否拼解析地址。

// PlayerAdminRow 是后台播放器行。
type PlayerAdminRow struct {
	ID        int    `json:"id"`
	Code      string `json:"code"`
	ShowName  string `json:"show_name"`
	NeedParse int    `json:"need_parse"`
	ParseURL  string `json:"parse_url"`
	// CodeFile / CodeJS 是 Web 端渲染用的两块：播放器脚本路径与注入代码。
	// App 不读它们（有自己的 Media3 渲染层），但同一个播放器配置要同时喂两端。
	CodeFile string `json:"code_file"`
	CodeJS   string `json:"code_js"`
	Target   string `json:"target"`
	Tip      string `json:"tip"`
	Des      string `json:"des"`
	Sort     int    `json:"sort"`
	Status   string `json:"status"`
}

// AdminListPlayers 返回全部播放器配置。
//
// 不翻页：量级是几十条，运营手工维护。
func (r *AdminOpsRepo) AdminListPlayers(ctx context.Context) ([]PlayerAdminRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, code, show_name, need_parse,
 parse_url, code_file, COALESCE(code_js,''), target, tip, des, sort, status
FROM vodplayer ORDER BY sort DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询播放器失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PlayerAdminRow, 0, 16)
	for rows.Next() {
		var p PlayerAdminRow
		if err := rows.Scan(&p.ID, &p.Code, &p.ShowName, &p.NeedParse,
			&p.ParseURL, &p.CodeFile, &p.CodeJS, &p.Target, &p.Tip, &p.Des,
			&p.Sort, &p.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描播放器失败: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AdminSavePlayer 新增或更新播放器。
func (r *AdminOpsRepo) AdminSavePlayer(ctx context.Context, p PlayerAdminRow) (int, error) {
	return upsertRow(ctx, r.db.db, p.ID, upsertSpec{
		noun: "播放器",
		insertSQL: `INSERT INTO vodplayer
 (code, show_name, need_parse, parse_url, code_file, code_js, target, tip, des, sort, status)
 VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		insertArgs: []any{p.Code, p.ShowName, p.NeedParse, p.ParseURL,
			p.CodeFile, p.CodeJS, p.Target, p.Tip, p.Des, p.Sort, p.Status},
		updateSQL: `UPDATE vodplayer SET code=?, show_name=?, need_parse=?, parse_url=?,
 code_file=?, code_js=?, target=?, tip=?, des=?, sort=?, status=? WHERE id=?`,
		updateArgs: []any{p.Code, p.ShowName, p.NeedParse, p.ParseURL,
			p.CodeFile, p.CodeJS, p.Target, p.Tip, p.Des, p.Sort, p.Status, p.ID},
	})
}

// AdminDeletePlayer 删除播放器。
//
// 不检查引用：删掉配置只让那条线路回到「无配置」状态（客户端回落显示 code、
// 按直链播），已经入库的剧集与地址都不受影响，不是破坏性操作。
func (r *AdminOpsRepo) AdminDeletePlayer(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM vodplayer WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除播放器失败: %w", err)
	}
	return nil
}
