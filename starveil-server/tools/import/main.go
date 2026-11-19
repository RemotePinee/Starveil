// Command import 把旧 macCMS 库的分类、影片与播放源导入新库。
//
//	go run ./tools/import -source "u:p@tcp(127.0.0.1:13306)/cms" \
//	                      -target "u:p@tcp(192.168.1.2:3306)/starveil" -limit 500
//
// 设计：
//   - 主键沿用旧 id（vod_id / type_id），这样 vod.category_id、vod_episode.vod_id
//     不需要任何映射表，导入即可对照；
//   - 幂等：按主键 upsert，重复执行只会覆盖，不会产生重复行；
//   - 播放源每次重写（先删后插），因为旧库允许同一部片反复换源；
//   - 分批事务：每批 200 部片，失败只回滚当前批，已导入的部分保留。
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// batchSize 是单事务处理的影片数：太大占用内存与锁时间，太小事务开销高。
const batchSize = 200

// importSourceSiteID 是旧库导入专用的采集源 id。
//
// 刻意与线上采集源（collect_source 的 1、2、…）隔离：导入进来的影片属于"历史库"，
// 不能被某个线上采集源的增量同步按 (source_site_id, source_vod_id) 命中后覆盖，
// 也不该因为线上删源而被当成同一部片。9001 不写 collect_source，
// 只作为 vod.source_site_id 的命名空间占位。
const importSourceSiteID = 9001

func main() {
	source := flag.String("source", "", "旧 macCMS 库 DSN")
	target := flag.String("target", "", "新库 DSN")
	prefix := flag.String("prefix", "mac_", "旧库表前缀")
	limit := flag.Int("limit", 0, "最多导入多少部影片，0 表示全部")
	flag.Parse()

	if *source == "" || *target == "" {
		fail("需要 -source 与 -target")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()

	src, err := sql.Open("mysql", *source)
	if err != nil {
		fail("连接旧库失败: " + err.Error())
	}
	defer func() { _ = src.Close() }()

	dst, err := sql.Open("mysql", *target)
	if err != nil {
		fail("连接新库失败: " + err.Error())
	}
	defer func() { _ = dst.Close() }()

	if err := importCategories(ctx, src, dst, *prefix); err != nil {
		fail("导入分类失败: " + err.Error())
	}
	if err := importVods(ctx, src, dst, *prefix, *limit); err != nil {
		fail("导入影片失败: " + err.Error())
	}
	fmt.Println("done")
}

func fail(msg string) {
	_, _ = os.Stderr.WriteString(msg + "\n")
	os.Exit(1)
}

// importCategories 导入分类；主键沿用 type_id，父分类同理。
func importCategories(ctx context.Context, src, dst *sql.DB, prefix string) error {
	//nolint:gosec // 表前缀来自命令行参数，不接受外部输入；值是常量列名
	rows, err := src.QueryContext(ctx, fmt.Sprintf(
		"SELECT type_id, type_pid, type_name, type_sort, type_pic, type_extend FROM %stype WHERE type_status = 1", prefix))
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	const upsert = `INSERT INTO category (id, parent_id, name, sort, icon, extend_filter)
VALUES (?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE parent_id=VALUES(parent_id), name=VALUES(name),
  sort=VALUES(sort), icon=VALUES(icon), extend_filter=VALUES(extend_filter)`

	count := 0
	for rows.Next() {
		var (
			id, pid, sort int
			name, pic     string
			extend        sql.NullString
		)
		if err := rows.Scan(&id, &pid, &name, &sort, &pic, &extend); err != nil {
			return err
		}
		if _, err := dst.ExecContext(ctx, upsert, id, pid, name, sort, pic, extend.String); err != nil {
			return fmt.Errorf("category %d: %w", id, err)
		}
		count++
	}
	fmt.Printf("categories: %d\n", count)
	return rows.Err()
}

// vodRow 是旧库一部片的导入视图。
type vodRow struct {
	id, categoryID           int
	name, subName, class     string
	area, year, lang, remark string
	poster, blurb, content   string
	serial                   string
	score                    float64
	hits                     int64
	isFinished               bool
	trySee                   int
	publishAt                sql.NullInt64
	playFrom, playURL        string
}

// importVods 分批导入影片与播放源。
func importVods(ctx context.Context, src, dst *sql.DB, prefix string, limit int) error {
	//nolint:gosec // 同上：只有表前缀是变量，其余为常量列名
	query := fmt.Sprintf(`SELECT vod_id, type_id, vod_name, vod_sub, vod_class, vod_area, vod_year,
       vod_lang, vod_remarks, vod_serial, vod_pic, vod_blurb, vod_content,
       vod_score, vod_hits, vod_isend, vod_trysee, vod_publish_time,
       vod_play_from, vod_play_url
FROM %svod WHERE vod_status = 1 ORDER BY vod_id`, prefix)
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}
	rows, err := src.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	total, withSource := 0, 0
	for {
		batch, err := readVods(rows, batchSize)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			break
		}
		n, err := writeVods(ctx, dst, batch)
		if err != nil {
			return err
		}
		withSource += n
		total += len(batch)
		fmt.Printf("vods: %d（含播放源 %d）\n", total, withSource)
	}
	return rows.Err()
}

func readVods(rows *sql.Rows, want int) ([]vodRow, error) {
	out := make([]vodRow, 0, want)
	for len(out) < want && rows.Next() {
		var v vodRow
		var isEnd, trySee sql.NullInt64
		if err := rows.Scan(&v.id, &v.categoryID, &v.name, &v.subName, &v.class, &v.area,
			&v.year, &v.lang, &v.remark, &v.serial, &v.poster, &v.blurb, &v.content,
			&v.score, &v.hits, &isEnd, &trySee, &v.publishAt, &v.playFrom, &v.playURL); err != nil {
			return nil, err
		}
		v.isFinished = isEnd.Int64 == 1
		v.trySee = int(trySee.Int64)
		out = append(out, v)
	}
	return out, rows.Err()
}

// writeVods 在单事务内 upsert 影片并重写其播放源，返回写了播放源的影片数。
func writeVods(ctx context.Context, dst *sql.DB, batch []vodRow) (int, error) {
	tx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	withSource := 0
	for _, v := range batch {
		if err := upsertVod(ctx, tx, v); err != nil {
			return 0, err
		}
		n, err := rewriteEpisodes(ctx, tx, v)
		if err != nil {
			return 0, err
		}
		if n > 0 {
			withSource++
		}
	}
	return withSource, tx.Commit()
}

// upsertVod 写入一部片，*_list 是 class / area / year / lang 的规范化副本。
//
// 四列都要写：重导入时必须连 *_list 一起刷新，否则旧清单会让筛选结果和刚覆盖的
// 源字段对不上。采集链路也能拿到 class / lang（见 collect.Convert），两条写入路径
// 口径一致，都走 vod.ValueList。
func upsertVod(ctx context.Context, tx *sql.Tx, v vodRow) error {
	const q = `INSERT INTO vod
 (id, name, sub_name, category_id, class, area, year, lang, remarks, serial,
  poster, blurb, content, score, hits, is_finished, try_see_seconds,
  class_list, area_list, year_list, lang_list,
  published_at, status, source_site_id, source_vod_id)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?, 'published', ?, ?)
ON DUPLICATE KEY UPDATE
  name=VALUES(name), sub_name=VALUES(sub_name), category_id=VALUES(category_id),
  class=VALUES(class), area=VALUES(area), year=VALUES(year), lang=VALUES(lang),
  class_list=VALUES(class_list), area_list=VALUES(area_list),
  year_list=VALUES(year_list), lang_list=VALUES(lang_list),
  remarks=VALUES(remarks), serial=VALUES(serial), poster=VALUES(poster),
  blurb=VALUES(blurb), content=VALUES(content), score=VALUES(score),
  hits=VALUES(hits), is_finished=VALUES(is_finished),
  try_see_seconds=VALUES(try_see_seconds), published_at=VALUES(published_at),
  status='published', source_site_id=VALUES(source_site_id), source_vod_id=VALUES(source_vod_id)`

	var published any
	if v.publishAt.Valid && v.publishAt.Int64 > 0 {
		published = time.Unix(v.publishAt.Int64, 0).UTC()
	}
	_, err := tx.ExecContext(ctx, q,
		v.id, v.name, v.subName, v.categoryID, v.class, v.area, v.year, v.lang,
		v.remark, v.serial, v.poster, v.blurb, v.content, v.score, v.hits,
		v.isFinished, v.trySee,
		vod.ValueList(v.class), vod.ValueList(v.area),
		vod.ValueList(v.year), vod.ValueList(v.lang),
		published, importSourceSiteID, v.id)
	if err != nil {
		return fmt.Errorf("vod %d: %w", v.id, err)
	}
	return nil
}

// rewriteEpisodes 用解析后的播放源替换该片的全部集。
func rewriteEpisodes(ctx context.Context, tx *sql.Tx, v vodRow) (int, error) {
	if _, err := tx.ExecContext(ctx, "DELETE FROM vod_episode WHERE vod_id = ?", v.id); err != nil {
		return 0, err
	}
	sources := vod.ParsePlaySources(v.playFrom, v.playURL)
	const q = `INSERT INTO vod_episode
 (vod_id, source_index, source_name, episode_no, title, url, status)
VALUES (?,?,?,?,?,?, 'ready')`
	total := 0
	for _, s := range sources {
		for _, ep := range s.Episodes {
			if _, err := tx.ExecContext(ctx, q, v.id, s.Index, s.From, ep.Number, ep.Title, ep.URL); err != nil {
				return 0, fmt.Errorf("vod %d episode %d: %w", v.id, ep.Number, err)
			}
			total++
		}
	}
	return total, nil
}
