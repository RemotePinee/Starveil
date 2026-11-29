package mysql

import (
	"context"
	"fmt"
	"strings"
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
	// ParseURL 网页型解析站（Web iframe）；ParseJSONURL 返回 JSON 的接口（App 直取）。
	ParseURL     string `json:"parse_url"`
	ParseJSONURL string `json:"parse_json_url"`
	// CodeFile / CodeJS 是 Web 端渲染用的两块：播放器脚本路径与注入代码。
	// App 不读它们（有自己的 Media3 渲染层），但同一个配置要同时喂两端。
	CodeFile string `json:"code_file"`
	CodeJS   string `json:"code_js"`
	Target   string `json:"target"`
	Tip      string `json:"tip"`
	Des      string `json:"des"`
	Sort     int    `json:"sort"`
	Status   string `json:"status"`
}

// AdminListPlayers 分页查播放器，wd 同时匹配 code / show_name。
//
// 播放器只有几十条，分页的意义不在于省流量，而是与其它资源页保持一致的
// 交互（同一个表格组件、同一套「翻页 + 搜索」），运营不用记哪页有哪页没有。
// 计数与列表各建一条 SQL：同一个 Query 上先 COUNT 再 SELECT 会污染绑定参数。
func (r *AdminOpsRepo) AdminListPlayers(ctx context.Context, wd string, page, limit int) ([]PlayerAdminRow, int, error) {
	where, args := "", []any{}
	if wd = strings.TrimSpace(wd); wd != "" {
		where = " WHERE (code LIKE ? OR show_name LIKE ?)"
		like := "%" + wd + "%"
		args = append(args, like, like)
	}

	// 计数与列表必须是两条独立 Query：同一个 Query 先 COUNT 再 SELECT 会污染绑定
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM vodplayer"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计播放器失败: %w", err)
	}

	per := adminListLimit(limit)
	if page <= 0 {
		page = 1
	}
	listArgs := append(append([]any{}, args...), per, (page-1)*per)
	//nolint:gosec // where 只由本文件拼 ? 占位符，取值全部参数化
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, code, show_name, need_parse,
 parse_url, COALESCE(parse_json_url,''), code_file, COALESCE(code_js,''), target, tip, des, sort, status
FROM vodplayer`+where+` ORDER BY sort DESC, id LIMIT ? OFFSET ?`, listArgs...)

	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询播放器失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PlayerAdminRow, 0, per)
	for rows.Next() {
		var p PlayerAdminRow
		if err := rows.Scan(&p.ID, &p.Code, &p.ShowName, &p.NeedParse,
			&p.ParseURL, &p.ParseJSONURL, &p.CodeFile, &p.CodeJS, &p.Target, &p.Tip, &p.Des,
			&p.Sort, &p.Status); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描播放器失败: %w", err)
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// AdminSavePlayer 新增或更新播放器。
func (r *AdminOpsRepo) AdminSavePlayer(ctx context.Context, p PlayerAdminRow) (int, error) {
	return upsertRow(ctx, r.db.db, p.ID, upsertSpec{
		noun: "播放器",
		insertSQL: `INSERT INTO vodplayer
 (code, show_name, need_parse, parse_url, parse_json_url, code_file, code_js, target, tip, des, sort, status)
 VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		insertArgs: []any{p.Code, p.ShowName, p.NeedParse, p.ParseURL, p.ParseJSONURL,
			p.CodeFile, p.CodeJS, p.Target, p.Tip, p.Des, p.Sort, p.Status},
		updateSQL: `UPDATE vodplayer SET code=?, show_name=?, need_parse=?, parse_url=?,
 parse_json_url=?, code_file=?, code_js=?, target=?, tip=?, des=?, sort=?, status=? WHERE id=?`,
		updateArgs: []any{p.Code, p.ShowName, p.NeedParse, p.ParseURL, p.ParseJSONURL,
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
