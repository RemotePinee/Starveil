package mysql

import (
	"context"
	"fmt"
)

// AdminOpsRepo 是专题 / 直播 / 消息 / 版本四类运营内容的后台读写。
//
// 四者结构相近但字段不同，共用文件是为了"改状态枚举/排序规则"时只改一处；
// SQL 仍各自独立，不做泛型化的表名拼接——那会让审计和索引分析变难。

// AdminOpsRepo 绑定连接池。
type AdminOpsRepo struct {
	db *DB
}

// NewAdminOpsRepo 构造仓库。
func NewAdminOpsRepo(db *DB) *AdminOpsRepo { return &AdminOpsRepo{db: db} }

// TopicRow 是后台视角的专题。
type TopicRow struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Cover    string `json:"cover"`
	Blurb    string `json:"blurb"`
	Sort     int    `json:"sort"`
	Status   string `json:"status"`
	VodIDs   []int  `json:"vod_ids"`
}

// LiveGroupRow 是直播分组。
type LiveGroupRow struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Sort   int    `json:"sort"`
	Status string `json:"status"`
}

// LiveRow 是直播源。
type LiveRow struct {
	ID      int    `json:"id"`
	GroupID int    `json:"group_id"`
	Name    string `json:"name"`
	Cover   string `json:"cover"`
	URL     string `json:"url"`
	EpgURL  string `json:"epg_url"`
	Sort    int    `json:"sort"`
	Status  string `json:"status"`
}

// MessageRow 是一条站内消息/公告，字段集与苹果CMS插件的推送页一致。
//
// Kind 是语义（1 推送 / 2 公告），Template 是弹窗样式，两者互不影响正文；
// Forced/pinned 只影响客户端怎么弹、排在哪，不影响是否发布。
type MessageRow struct {
	ID          int    `json:"id"`
	Kind        int    `json:"kind"`     // 1 推送 / 2 公告
	Template    string `json:"template"` // text/notice/update/card
	Title       string `json:"title"`
	CTA         string `json:"cta"` // 主按钮文案，空=客户端按 Kind 取默认值
	Content     string `json:"content"`
	Icon        string `json:"icon"`
	Badge       string `json:"badge"`
	Cover       string `json:"cover"`
	ActionType  string `json:"action_type"`  // none/vod/type/url
	ActionValue string `json:"action_value"` // vod/type 是 id，url 是地址
	Forced      bool   `json:"forced"`       // 强制弹出，关不掉
	Pinned      bool   `json:"pinned"`       // 置顶
	PublishedAt string `json:"published_at"`
	CreatedAt   string `json:"created_at"`
}

// VersionRow 是版本下发配置。
//
// 库里沿用 version/build 两列，对后台/客户端暴露成 name/code：
// 老列名在 SQL 里出现一次，语义只在 Go 侧定义，避免两套同义字段。
type VersionRow struct {
	ID          int    `json:"id"`
	Platform    string `json:"platform"`     // android / ios
	InstallMode string `json:"install_mode"` // iOS 分发模式：ipa_source / cert_site / ota；Android 为空
	Code        int    `json:"code"`         // 版本号，对应 app_version.build
	Name        string `json:"name"`         // 版本名，对应 app_version.version
	URL         string `json:"url"`
	SHA256      string `json:"sha256"`
	Force       bool   `json:"force"`
	Changelog   string `json:"changelog"`
	Status      string `json:"status"` // draft / published / offline
	CreatedAt   string `json:"created_at"`
}

// ---- 专题 ----

// ListTopics 返回专题（含影片 id）。
//
// 后台表格不翻页，条数靠 LIMIT 兜底（见 limit.go）；要显式指定条数用 ListTopicsLimit。
func (r *AdminOpsRepo) ListTopics(ctx context.Context) ([]TopicRow, error) {
	return r.ListTopicsLimit(ctx, adminListDefaultLimit)
}

// ListTopicsLimit 同 ListTopics，条数由调用方给（超过上限会被收敛）。
func (r *AdminOpsRepo) ListTopicsLimit(ctx context.Context, limit int) ([]TopicRow, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT id, title, subtitle, cover, blurb, sort, status FROM topic ORDER BY sort, id LIMIT ?",
		adminListLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询专题失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]TopicRow, 0, 8)
	index := map[int]int{}
	for rows.Next() {
		var t TopicRow
		if err := rows.Scan(&t.ID, &t.Title, &t.Subtitle, &t.Cover, &t.Blurb, &t.Sort, &t.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描专题失败: %w", err)
		}
		index[t.ID] = len(out)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.attachTopicVods(ctx, out, index); err != nil {
		return nil, err
	}
	return out, nil
}

// attachTopicVods 一次性把专题的影片 id 顺序补上，避免 N+1。
//
//nolint:dupl // 与 attachBlockVods 结构相同但表与结构体不同；合并要引入泛型，反而更难读
func (r *AdminOpsRepo) attachTopicVods(ctx context.Context, topics []TopicRow, index map[int]int) error {
	if len(topics) == 0 {
		return nil
	}
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT topic_id, vod_id FROM topic_vod ORDER BY topic_id, sort, id")
	if err != nil {
		return fmt.Errorf("mysql: 查询专题影片失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var topicID, vodID int
		if err := rows.Scan(&topicID, &vodID); err != nil {
			return fmt.Errorf("mysql: 扫描专题影片失败: %w", err)
		}
		if i, ok := index[topicID]; ok {
			topics[i].VodIDs = append(topics[i].VodIDs, vodID)
		}
	}
	return rows.Err()
}

// SaveTopic 新增或更新专题；VodIDs 非 nil 时重写影片顺序。
func (r *AdminOpsRepo) SaveTopic(ctx context.Context, t TopicRow) (int, error) {
	id := t.ID
	if id == 0 {
		res, err := r.db.db.ExecContext(ctx,
			"INSERT INTO topic (title, subtitle, cover, blurb, sort, status) VALUES (?,?,?,?,?,?)",
			t.Title, t.Subtitle, t.Cover, t.Blurb, t.Sort, t.Status)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增专题失败: %w", err)
		}
		newID, _ := res.LastInsertId()
		id = int(newID)
	} else if _, err := r.db.db.ExecContext(ctx,
		"UPDATE topic SET title=?, subtitle=?, cover=?, blurb=?, sort=?, status=? WHERE id=?",
		t.Title, t.Subtitle, t.Cover, t.Blurb, t.Sort, t.Status, id); err != nil {
		return 0, fmt.Errorf("mysql: 更新专题失败: %w", err)
	}

	if t.VodIDs != nil {
		if err := r.replaceTopicVods(ctx, id, t.VodIDs); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func (r *AdminOpsRepo) replaceTopicVods(ctx context.Context, topicID int, vodIDs []int) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM topic_vod WHERE topic_id=?", topicID); err != nil {
		return fmt.Errorf("mysql: 清空专题影片失败: %w", err)
	}
	for i, vodID := range vodIDs {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO topic_vod (topic_id, vod_id, sort) VALUES (?,?,?)", topicID, vodID, i+1); err != nil {
			return fmt.Errorf("mysql: 写入专题影片失败: %w", err)
		}
	}
	return tx.Commit()
}

// DeleteTopic 删除专题及其关联。
func (r *AdminOpsRepo) DeleteTopic(ctx context.Context, id int) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM topic_vod WHERE topic_id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除专题影片失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM topic WHERE id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除专题失败: %w", err)
	}
	return tx.Commit()
}
