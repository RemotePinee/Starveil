package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// ErrNotFound 表示按条件没查到；上层翻译成 404。
var ErrNotFound = errors.New("mysql: 记录不存在")

// VodRepo 实现内容域读取。
type VodRepo struct {
	db *DB
}

// NewVodRepo 构造仓库。
func NewVodRepo(db *DB) *VodRepo { return &VodRepo{db: db} }

// List 返回一页影片与总数。
func (r *VodRepo) List(ctx context.Context, f vod.Filter) ([]vod.Item, int, error) {
	f = r.expandFilter(ctx, f)
	joins, joinArgs, where, whereArgs := vodFilterSQL(ctx, r.db, f)
	args := make([]any, 0, len(joinArgs)+len(whereArgs)+2)
	args = append(args, joinArgs...)
	args = append(args, whereArgs...)

	total, err := r.count(ctx, joins, where, args)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 || f.Offset() >= total {
		return nil, total, nil
	}

	//nolint:gosec // 拼接的只有常量列名与白名单排序，值全部走占位符
	sqlText := injectJoins(query(qVodList), joins) + where + " ORDER BY " + orderClause(f.Order) + " LIMIT ? OFFSET ?"
	rows, err := r.db.db.QueryContext(ctx, sqlText, append(args, f.Limit, f.Offset())...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询列表失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items, err := scanItems(rows)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListPage 只返回当前页影片列表而不执行 COUNT(*)，供后台选片等不需要总条数的场景使用。
func (r *VodRepo) ListPage(ctx context.Context, f vod.Filter) ([]vod.Item, error) {
	f = r.expandFilter(ctx, f)
	joins, joinArgs, where, whereArgs := vodFilterSQL(ctx, r.db, f)
	args := make([]any, 0, len(joinArgs)+len(whereArgs)+2)
	args = append(args, joinArgs...)
	args = append(args, whereArgs...)

	//nolint:gosec // 拼接的只有常量列名与白名单排序，值全部走占位符
	sqlText := injectJoins(query(qVodList), joins) + where + " ORDER BY " + orderClause(f.Order) + " LIMIT ? OFFSET ?"
	rows, err := r.db.db.QueryContext(ctx, sqlText, append(args, f.Limit, f.Offset())...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询列表失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanItems(rows)
}

func injectJoins(sqlText, joins string) string {
	if joins == "" {
		return sqlText
	}
	return strings.Replace(sqlText, "WHERE ", joins+"\nWHERE ", 1)
}

// ByIDs 按 id 批量取影片，用于后台选片与预览回显。
//
// ids 为空返回空；顺序按传入顺序重排，保证运营看到的顺序和配置一致。
func (r *VodRepo) ByIDs(ctx context.Context, ids []int) ([]vod.Item, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	//nolint:gosec // 占位符数量来自 ids 长度，值全部走参数
	sqlText := query(qVodByIDs) + " AND v.id IN (" + placeholders(len(ids)) + ")"
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 按 id 查询影片失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items, err := scanItems(rows)
	if err != nil {
		return nil, err
	}
	// 后台轮播/卡片位按 id 回填副标题时也要拿到简介；macCMS 的 vod_blurb
	// 经常为空，正文只存在 vod_content 里。只给空的行补，避免无谓查询。
	for i := range items {
		if strings.TrimSpace(items[i].Blurb) == "" {
			items[i].Blurb = r.contentBlurb(ctx, items[i].ID)
		}
	}
	byID := make(map[int]vod.Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	out := make([]vod.Item, 0, len(items))
	for _, id := range ids {
		if it, ok := byID[id]; ok {
			out = append(out, it)
		}
	}
	return out, nil
}

// Detail 返回详情（含剧集与相关推荐）。relLimit 由调用方夹取。
func (r *VodRepo) Detail(ctx context.Context, id int, relLimit int) (vod.Detail, error) {
	row := r.db.db.QueryRowContext(ctx, query(qVodByID), id)
	item, err := scanItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return vod.Detail{}, ErrNotFound
	}
	if err != nil {
		return vod.Detail{}, err
	}

	// 简介缺省：macCMS 那边 vod_blurb 常年为空，正文在 vod_content（HTML）里。
	// 客户端「简介」块只读 blurb，兜底不在这里补就等于详情页永远没有简介。
	if strings.TrimSpace(item.Blurb) == "" {
		item.Blurb = r.contentBlurb(ctx, id)
	}

	sources, err := r.sources(ctx, id)
	if err != nil {
		return vod.Detail{}, err
	}

	related, err := r.smartRelated(ctx, id, relLimit)
	if err != nil {
		return vod.Detail{}, err
	}
	bannerPic := r.bannerPic(ctx, id)
	return vod.Detail{Item: item, BannerPic: bannerPic, Sources: sources, Related: related}, nil
}

// bannerPic 查 banner 表中关联该影片的启用中幻灯片图；没配或查询失败返回空串，
// 作为详情页横图与竖图之间的可选降级图，不阻塞详情主流程。
func (r *VodRepo) bannerPic(ctx context.Context, vodID int) string {
	var pic string
	err := r.db.db.QueryRowContext(ctx, query(qVodBanner), vodID).Scan(&pic)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(pic)
}

// contentBlurb 把正文（HTML）压成一段纯文本，作为简介的兜底。
//
// 只取一条、只在 blurb 为空时调用：列表页不碰 content（那是长文本，
// 给几百行都捎上会把列表接口的响应体撑大一个数量级）。
// 失败返回空串——补一个可选字段不该让详情整页 500。
func (r *VodRepo) contentBlurb(ctx context.Context, id int) string {
	return contentBlurbByID(ctx, r.db, id)
}

// stripHTML 去掉标签与常见实体，保留可读文本。
//
// 不引第三方 HTML 解析器：这里只处理采集来的正文（<p>/<br>/<strong>/&nbsp;），
// 目标是把一段 HTML 压成一句话，不是还原 DOM 结构。
func stripHTML(raw string) string {
	if raw == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"<br>", "\n", "<br/>", "\n", "<br />", "\n",
		"</p>", "\n", "</div>", "\n",
		"&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", "\"", "&#39;", "'",
	)
	text := replacer.Replace(raw)
	// 去标签：`<...>` 整段删掉
	for {
		start := strings.IndexByte(text, '<')
		if start < 0 {
			break
		}
		end := strings.IndexByte(text[start:], '>')
		if end < 0 {
			break
		}
		text = text[:start] + text[start+end+1:]
	}
	// 压空白：连续空白/空行只留一个换行或空格
	lines := make([]string, 0, 8)
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(strings.Join(strings.Fields(line), " ")); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	return strings.Join(lines, "\n")
}

// Categories 返回分类树（扁平列表，父 id 由调用方组装）。
func (r *VodRepo) Categories(ctx context.Context) ([]vod.Category, error) {
	rows, err := r.db.db.QueryContext(ctx, query(qCategoryAll))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []vod.Category
	for rows.Next() {
		var c vod.Category
		// extend_filter 原样搬给 service 解析：这一列是历史手填数据的混合体，
		// 让 repo 去理解它只会把容错逻辑散到两层。
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Name, &c.Sort, &c.ExtendFilter); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类失败: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历分类失败: %w", err)
	}
	return out, nil
}

func (r *VodRepo) count(ctx context.Context, joins, where string, args []any) (int, error) {
	var total int
	//nolint:gosec // joins/where 仅含常量 SQL 片段，用户输入全部走参数
	err := r.db.db.QueryRowContext(ctx, injectJoins(query(qVodCount), joins)+where, args...).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("mysql: 统计列表失败: %w", err)
	}
	return total, nil
}

func (r *VodRepo) sources(ctx context.Context, vodID int) ([]vod.Source, error) {
	sources, err := r.sourcesFromLines(ctx, vodID)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		// 回填完成前 vod_line 还是空的：回落到旧查询，避免详情页整体空窗。
		if sources, err = r.sourcesLegacy(ctx, vodID); err != nil {
			return nil, err
		}
	}
	if len(sources) == 0 {
		return nil, nil
	}
	if err := r.attachPlayers(ctx, sources); err != nil {
		return nil, err
	}
	return sources, nil
}

// sourcesFromLines 从 vod_line 出发取线路，空线与退役线也会返回（只带线路信息、没有集）。
//
// LEFT JOIN 里的 l.status='ready' 是刻意的：退役线的存量剧集要留在库里（拆分/恢复要用），
// 但不能再下发。写在 ON 而不是 WHERE，否则整条线会被过滤掉，违反"包含全部 vod_line"。
func (r *VodRepo) sourcesFromLines(ctx context.Context, vodID int) ([]vod.Source, error) {
	rows, err := r.db.db.QueryContext(ctx, query(qVodEpisodes), vodID)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询线路失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var sources []vod.Source
	for rows.Next() {
		var (
			sid        int
			from       string
			number     sql.NullInt64
			title, url sql.NullString
		)
		if err := rows.Scan(&sid, &from, &number, &title, &url); err != nil {
			return nil, fmt.Errorf("mysql: 扫描线路失败: %w", err)
		}
		if len(sources) == 0 || sources[len(sources)-1].Index != sid {
			sources = append(sources, vod.Source{Index: sid, From: from})
		}
		if !number.Valid {
			continue // 空线路：保留线路行，不追加剧集
		}
		last := &sources[len(sources)-1]
		last.Episodes = append(last.Episodes, vod.Episode{
			SourceIndex: sid, Number: int(number.Int64), Title: title.String, URL: url.String,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历线路失败: %w", err)
	}
	return sources, nil
}

// sourcesLegacy 是回填前的兜底：按 vod_episode 反推线路（与 0088 之前的查询一致）。
func (r *VodRepo) sourcesLegacy(ctx context.Context, vodID int) ([]vod.Source, error) {
	rows, err := r.db.db.QueryContext(ctx, query(qVodEpisodesLegacy), vodID)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询剧集失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var sources []vod.Source
	for rows.Next() {
		var (
			idx, number int
			from        string
			title, url  string
		)
		if err := rows.Scan(&idx, &from, &number, &title, &url); err != nil {
			return nil, fmt.Errorf("mysql: 扫描剧集失败: %w", err)
		}
		if len(sources) == 0 || sources[len(sources)-1].Index != idx {
			sources = append(sources, vod.Source{Index: idx, From: from})
		}
		last := &sources[len(sources)-1]
		last.Episodes = append(last.Episodes, vod.Episode{
			SourceIndex: idx, Number: number, Title: title, URL: url,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历剧集失败: %w", err)
	}
	return sources, nil
}

// attachPlayers 补播放器配置。
//
// 一条查询捞全表再在内存里匹配：播放器是运营手工维护的，量级在几十条，
// 为每条线路各查一次只会增加故障点。查不到的行保持零值，客户端回落显示 From。
func (r *VodRepo) attachPlayers(ctx context.Context, sources []vod.Source) error {
	players, err := r.playerConfigs(ctx)
	if err != nil {
		return err
	}
	for i := range sources {
		if cfg, ok := players[sources[i].From]; ok {
			sources[i].HasPlayer = true
			sources[i].Show = cfg.ShowName
			sources[i].NeedParse = cfg.NeedParse
			sources[i].ParseURL = cfg.ParseURL
			sources[i].ParseJSONURL = cfg.ParseJSONURL
			sources[i].Target = cfg.Target
			sources[i].Tip = cfg.Tip
		}
	}
	return nil
}

// playerConfig 是 vodplayer 表里一行对客户端有用的部分。
type playerConfig struct {
	ShowName     string
	NeedParse    int
	ParseURL     string
	ParseJSONURL string
	Target       string
	Tip          string
}

// playerConfigs 返回「线路标识 → 播放器配置」，只取上架的。
func (r *VodRepo) playerConfigs(ctx context.Context) (map[string]playerConfig, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT code, show_name, need_parse, parse_url, COALESCE(parse_json_url,''), "+
			"COALESCE(target,''), tip FROM vodplayer WHERE status = 'published'")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询播放器配置失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]playerConfig, 16)
	for rows.Next() {
		var code string
		var cfg playerConfig
		if err := rows.Scan(&code, &cfg.ShowName, &cfg.NeedParse, &cfg.ParseURL,
			&cfg.ParseJSONURL, &cfg.Target, &cfg.Tip); err != nil {
			return nil, fmt.Errorf("mysql: 扫描播放器配置失败: %w", err)
		}
		out[code] = cfg
	}
	return out, rows.Err()
}

// scanner 兼容 *sql.Row 与 *sql.Rows 的单行读取。
type scanner interface {
	Scan(dest ...any) error
}

func scanItem(s scanner) (vod.Item, error) {
	var it vod.Item
	err := s.Scan(
		&it.ID, &it.Name, &it.Poster, &it.Backdrop, &it.Remarks, &it.Year, &it.Area,
		&it.Score, &it.Blurb, &it.CategoryID, &it.Category, &it.ParentName,
	)
	if err != nil {
		return vod.Item{}, err
	}
	return it, nil
}

// orderClause 把领域排序枚举映射为带表别名的 SQL 片段。
//
// 为什么放在 repo：SQL 需要 `v.` 前缀（列表查询 JOIN 了两次 category，
// 裸列名 updated_at 会歧义），而领域层不应该知道表结构和别名。
// 只允许白名单值，未知排序退回默认，**绝不拼接调用方传入的原始字符串**。
func orderClause(o vod.Order) string {
	switch o {
	case vod.OrderHits:
		return "v.hits DESC, v.id DESC"
	case vod.OrderScore:
		return "v.score DESC, v.hits DESC, v.id DESC"
	default:
		return "v.updated_at DESC, v.id DESC"
	}
}

func scanItems(rows *sql.Rows) ([]vod.Item, error) {
	var out []vod.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("mysql: 扫描列表失败: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历列表失败: %w", err)
	}
	return out, nil
}
