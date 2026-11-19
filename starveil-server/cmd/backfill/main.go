// Command backfill 一次性补齐派生列，补完即弃。
//
//	go run ./cmd/backfill -task=vod-values            # 用 DB_DSN
//	go run ./cmd/backfill -task=vod-values -limit=500 # 先试跑一批
//
// 为什么不塞进迁移：迁移只改结构，加列是一瞬间的事；回填要扫全表、分批写回，
// 放进迁移会让 migrate 的单条语句跑上几分钟，中途失败还会把整个迁移链条卡在
// running 状态等人修。拆开以后回填可以随时重跑（幂等），也能先拿 -limit 试一批。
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

const (
	// taskVodValues 把 vod.area/year/class/lang 拆成 *_list 的 JSON 数组副本。
	// 迁移 0065 只加列，历史行由这个任务补。
	taskVodValues = "vod-values"

	// batchSize 是一批读多少行。太大则单批扫描与写回时间变长、和线上读写抢锁更久；
	// 太小则网络往返成为瓶颈。500 行的四个小字段一屏就能装下，是个折中值。
	batchSize = 500

	// runTimeout 是整轮回填的时间上限。按批推进、每行独立提交，超时不会留下半行脏数据，
	// 直接重跑即可，所以给一个宽松但有限的值——没有上限就等于一个卡死的任务。
	runTimeout = 30 * time.Minute
)

func main() {
	if err := run(); err != nil {
		_, _ = os.Stderr.WriteString("backfill failed: " + err.Error() + "\n")
		os.Exit(1)
	}
}

func run() error {
	task := flag.String("task", "", "回填任务，可用："+taskVodValues)
	limit := flag.Int("limit", 0, "最多处理多少行，0 表示全部")
	flag.Parse()

	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		return fmt.Errorf("需要 DB_DSN 环境变量")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()

	// 只登记 vod-values 一个任务：留个空壳分支（比如把所有 task 都接成 no-op）
	// 比没有分支更糟，看到的人会以为别的任务也能跑。以后真要加任务，单独加 case
	// 并在帮助里列出来。
	switch *task {
	case taskVodValues:
		return backfillVodValues(ctx, db, *limit)
	default:
		return fmt.Errorf("未知 task %q，可用：%s", *task, taskVodValues)
	}
}

// vodValueRow 是重建 *_list 所需的源列。库里这四列都是 NOT NULL 且默认空串，
// 所以直接扫成 string，空串交给 vod.SplitValues 判成"没有值"。
type vodValueRow struct {
	id    int
	area  string
	year  string
	class string
	lang  string
}

// backfillVodValues 重算 vod 的四个多值列。
//
// 幂等：每行都从源列重新拆一遍，既不读 *_list 的旧值，也不加
// "WHERE area_list IS NULL" 之类的条件，所以重复跑结果完全一样，
// 中途失败或加了 -limit 只跑一半，再跑一次就能收敛。
func backfillVodValues(ctx context.Context, db *sql.DB, limit int) error {
	lastID, done := 0, 0
	for limit <= 0 || done < limit {
		want := batchSize
		if limit > 0 && limit-done < want {
			want = limit - done
		}
		batch, err := readVodRows(ctx, db, lastID, want)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			break
		}
		for _, row := range batch {
			if err := writeVodValueLists(ctx, db, row); err != nil {
				return err
			}
			lastID = row.id
			done++
		}
		fmt.Printf("%s: 已处理 %d 行（最后 id=%d）\n", taskVodValues, done, lastID)
	}
	return reportVodValueLists(ctx, db, done)
}

// readVodRows 按 id 游标读一批。不用 LIMIT/OFFSET 是因为：offset 越翻越慢，
// 而且回填本身在改行，分页边界会随并发写入漂移、漏掉行。
func readVodRows(ctx context.Context, db *sql.DB, afterID, want int) ([]vodValueRow, error) {
	// deleted_at IS NULL 与业务查询同口径：软删的片不参与筛选，补了也没人看。
	rows, err := db.QueryContext(ctx, `SELECT id, area, year, class, lang FROM vod
 WHERE deleted_at IS NULL AND id > ? ORDER BY id LIMIT ?`, afterID, want)
	if err != nil {
		return nil, fmt.Errorf("backfill: 读 vod 失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]vodValueRow, 0, want)
	for rows.Next() {
		var row vodValueRow
		if err := rows.Scan(&row.id, &row.area, &row.year, &row.class, &row.lang); err != nil {
			return nil, fmt.Errorf("backfill: 扫描 vod 失败: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// writeVodValueLists 重算并写回一行的四列。
//
// 没有值的列写 NULL 而不是空数组：NULL 在 JSON_CONTAINS 下不参与匹配，
// 正好表达"这部片没有这个维度"；写成 "[]" 会让这条行永远筛不出来，看起来一模一样却语义不同。
func writeVodValueLists(ctx context.Context, db *sql.DB, row vodValueRow) error {
	_, err := db.ExecContext(ctx, `UPDATE vod
 SET area_list = ?, year_list = ?, class_list = ?, lang_list = ?
 WHERE id = ?`,
		vod.ValueList(row.area), vod.ValueList(row.year),
		vod.ValueList(row.class), vod.ValueList(row.lang), row.id)
	if err != nil {
		return fmt.Errorf("backfill: 更新 vod %d 失败: %w", row.id, err)
	}
	return nil
}

// reportVodValueLists 收尾时用一条聚合查询报数。
//
// COUNT(列) 只数非 NULL 的行，正好是"有地区的片数""有语种的片数"。
// 数字取自库而不是内存计数器：顺便证明写入真的落到了行上。
func reportVodValueLists(ctx context.Context, db *sql.DB, processed int) error {
	var total, area, year, class, lang int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(area_list), COUNT(year_list),
 COUNT(class_list), COUNT(lang_list) FROM vod WHERE deleted_at IS NULL`).
		Scan(&total, &area, &year, &class, &lang); err != nil {
		return fmt.Errorf("backfill: 统计失败: %w", err)
	}
	fmt.Printf("%s: 完成 %d 行；库内未删除 %d 行（有 area %d / year %d / class %d / lang %d）\n",
		taskVodValues, processed, total, area, year, class, lang)
	if processed < total {
		fmt.Printf("%s: 还有 %d 行没处理（-limit 生效），去掉 -limit 重跑即可补齐\n",
			taskVodValues, total-processed)
	}
	return nil
}
