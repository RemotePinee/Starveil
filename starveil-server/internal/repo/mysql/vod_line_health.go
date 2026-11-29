package mysql

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// attachLineHealth 给每条线路补总集数与不可播集数。
//
// 详情页的剧集列表按契约不含 broken 行，客户端看不到「缺了什么」；
// 这两个计数是它对线路做排序与提示的唯一依据。统计失败不阻塞详情。
func (r *VodRepo) attachLineHealth(ctx context.Context, vodID int, sources []vod.Source) error {
	rows, err := r.db.db.QueryContext(ctx, `SELECT source_index, COUNT(*), SUM(status <> 'ready')
 FROM vod_episode WHERE vod_id = ? GROUP BY source_index`, vodID)
	if err != nil {
		return fmt.Errorf("mysql: 统计线路集数失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	health := make(map[int][2]int, len(sources))
	for rows.Next() {
		var (
			sid    int
			total  int
			broken sql.NullInt64
		)
		if err := rows.Scan(&sid, &total, &broken); err != nil {
			return fmt.Errorf("mysql: 扫描线路集数失败: %w", err)
		}
		health[sid] = [2]int{total, int(broken.Int64)}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("mysql: 遍历线路集数失败: %w", err)
	}
	for i := range sources {
		if h, ok := health[sources[i].Index]; ok {
			sources[i].EpisodeCount = h[0]
			sources[i].BrokenCount = h[1]
		}
	}
	return nil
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
