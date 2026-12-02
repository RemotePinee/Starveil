package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// 本文件只做一件事：把「源响应里的线路」映射成 vod_line 里稳定的 sid 并摊平成待写行。
// 从 collect.go 拆出来是因为那个文件已经过了 450 行触发线；这里的内聚单元是
// 「线路身份与编号」，与「采集写入参数/剧集 upsert」不是同一个变更理由。

// sourceLine 是同一次源响应里合并后的线路。
type sourceLine struct {
	from     string
	episodes []vod.Episode
}

// mergeSourceLines 合并同一响应里 from_code 相同的线路。
//
// 源站/老库可能给重复标签：收敛成一条，集号取并集，冲突集号取集数多的主组
// （等长取先出现的）。直接入库会撞 uk_source_from 1062，等于丢整条线。
// 空标签无法按标签识别，按出现顺序各自成线（分配时按顺序复用已有空线）。
// 0 集的组直接跳过：源站抖一下不该造出空线，也不该清掉上一次的好数据。
func mergeSourceLines(sources []vod.Source) []sourceLine {
	lines := make([]sourceLine, 0, len(sources))
	byFrom := make(map[string]int, len(sources))
	for _, src := range sources {
		if len(src.Episodes) == 0 {
			continue
		}
		if src.From != "" {
			key := strings.ToLower(src.From)
			if at, ok := byFrom[key]; ok {
				lines[at].episodes = unionEpisodes(lines[at].episodes, src.Episodes)
				continue
			}
			byFrom[key] = len(lines)
		}
		lines = append(lines, sourceLine{
			from:     src.From,
			episodes: append([]vod.Episode(nil), src.Episodes...),
		})
	}
	return lines
}

// unionEpisodes 把 b 里 a 没有的集号追加进来；冲突集号保留 a 的地址。
// 调用方保证 a 是集数多的那一组（等长时 a 是先出现的）。
func unionEpisodes(a, b []vod.Episode) []vod.Episode {
	if len(b) > len(a) {
		a, b = b, a
	}
	seen := make(map[int]struct{}, len(a))
	for _, ep := range a {
		seen[ep.Number] = struct{}{}
	}
	for _, ep := range b {
		if _, ok := seen[ep.Number]; ok {
			continue
		}
		seen[ep.Number] = struct{}{}
		a = append(a, ep)
	}
	return a
}

// mappedLine 是分配好 sid 的一条待写线路。
type mappedLine struct {
	sid      int
	from     string
	episodes []vod.Episode
}

// maxSidPerVod 是分配器硬上限：sid 必须 <200。
//
// vod_episode.source_index 与 danmaku.vod_sid 都是 TINYINT（上限 255），
// 200..255 留给存量重排的哨兵区，不开放给采集，也不做整表扩容。
const maxSidPerVod = 200

// ensureSourceLines 为本次采集的每条线取回稳定 sid，缺失的按作品内 max+1 追加。
//
// 读现有线路时 FOR UPDATE 拿到写锁；并发插入同一 sid 会撞主键或 uk_source_from，
// 上层 retryLineRace 会整段重试（线路与剧集是一体的，不能半提交）。
func ensureSourceLines(ctx context.Context, tx *sql.Tx, vodID, sourceID int, lines []sourceLine) ([]mappedLine, error) {
	index, err := loadLineIndex(ctx, tx, vodID, sourceID)
	if err != nil {
		return nil, err
	}
	out := make([]mappedLine, 0, len(lines))
	for _, ln := range lines {
		sid, err := index.take(ctx, tx, vodID, sourceID, ln.from)
		if err != nil {
			return nil, err
		}
		out = append(out, mappedLine{sid: sid, from: ln.from, episodes: ln.episodes})
	}
	return out, nil
}

// lineIndex 是一次采集期间该作品/该源的线路映射。
type lineIndex struct {
	byFrom  map[string]int // 非空 from_code（小写）→ sid
	empties []int          // 空标签线路，按 sid 升序，逐个复用
	next    int            // 下一个可用 sid（作品内 max+1）
}

// loadLineIndex 一次读出该作品全部线路并加行锁，同时算出作品内最大 sid。
// 只按 sourceID 收进映射；别的源的线路只影响 next，不参与匹配。
func loadLineIndex(ctx context.Context, tx *sql.Tx, vodID, sourceID int) (*lineIndex, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT sid, from_code, source_site_id FROM vod_line WHERE vod_id = ? ORDER BY sid FOR UPDATE", vodID)
	if err != nil {
		return nil, fmt.Errorf("mysql: 读取线路失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	idx := &lineIndex{byFrom: make(map[string]int), next: 0}
	maxSid := -1
	for rows.Next() {
		var (
			sid    int
			from   string
			siteID int
		)
		if err := rows.Scan(&sid, &from, &siteID); err != nil {
			return nil, fmt.Errorf("mysql: 扫描线路失败: %w", err)
		}
		if sid > maxSid {
			maxSid = sid
		}
		if siteID != sourceID {
			continue
		}
		if from == "" {
			idx.empties = append(idx.empties, sid)
			continue
		}
		idx.byFrom[strings.ToLower(from)] = sid
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历线路失败: %w", err)
	}
	idx.next = maxSid + 1
	return idx, nil
}

// take 返回一条线对应的 sid；没有就追加一行。返回 errLineRace 时由上层重试。
func (x *lineIndex) take(ctx context.Context, tx *sql.Tx, vodID, sourceID int, from string) (int, error) {
	if from != "" {
		if sid, ok := x.byFrom[strings.ToLower(from)]; ok {
			return sid, nil
		}
	}
	if from == "" && len(x.empties) > 0 {
		sid := x.empties[0]
		x.empties = x.empties[1:]
		return sid, nil
	}
	if x.next >= maxSidPerVod {
		return 0, fmt.Errorf("mysql: 线路数已达上限（sid<%d），拒绝继续追加", maxSidPerVod)
	}
	sid := x.next
	x.next++
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO vod_line (vod_id, sid, source_site_id, from_code) VALUES (?,?,?,?)",
		vodID, sid, sourceID, from); err != nil {
		if isDuplicateKey(err) {
			return 0, fmt.Errorf("%w: %w", errLineRace, err)
		}
		return 0, fmt.Errorf("mysql: 新建线路失败: %w", err)
	}
	return sid, nil
}

// flattenLine 把一条线路的剧集摊平成待写行。
func flattenLine(vodID int, srcVodID int64, sid int, from string, episodes []vod.Episode) []episodeRow {
	out := make([]episodeRow, 0, len(episodes))
	for _, ep := range episodes {
		out = append(out, episodeRow{
			vodID: vodID, srcVodID: srcVodID, sid: sid, from: from,
			no: ep.Number, title: ep.Title, url: ep.URL,
		})
	}
	return out
}

// errLineRace 表示 sid 分配被并发写抢先（插入线路时撞主键/唯一键）。
// 整段事务重试即可：第二次会读到对方已经落库的线路。
var errLineRace = errors.New("mysql: 线路并发分配冲突")

// retryLineRace 重试两类并发错误：sid 分配被抢先（1062）与 InnoDB 死锁/锁等待（1213/1205）。
// 线路与剧集是一体的，任何一步失败都整段重开，不能半提交。
func retryLineRace(ctx context.Context, op func() error) error {
	var err error
	for i := range 3 {
		if err = op(); err == nil || (!errors.Is(err, errLineRace) && !isLockConflict(err)) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Duration(i+1) * 20 * time.Millisecond):
		}
	}
	return err
}
