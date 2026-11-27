package collect

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// 单条数据的写入与"这条该不该跳过"的判定。
//
// 从 worker.go 拆出来：那里的主循环已经够长，而"逐条写库 + 什么错误该跳过"
// 是一块独立规则（超长 / 未绑定 / 其他），放在一起才好改。

// importList 逐条转换并写库，区分「新增 / 更新 / 跳过」；单条脏数据与未绑定分类只跳过这一条，不整批失败。
func (w *Worker) importList(
	ctx context.Context, sourceID int, list []SourceItem, prog *progress,
) (added, updated, skipped int, err error) {
	for _, item := range list {
		converted, cerr := Convert(item)
		if cerr != nil {
			skipped++
			continue // 单条脏数据跳过，不整批失败
		}
		created, serr := w.save(ctx, sourceID, converted)
		if serr == nil {
			if created {
				added++
			} else {
				updated++
			}
			continue
		}
		// 分类未绑定：按苹果 CMS 的做法拒收这一条，而不是猜个分类塞进去
		if errors.Is(serr, errUnbound) {
			skipped++
			continue
		}
		// 单条超长/脏数据毁不掉整批：这一类错误跳过这一条并留日志，
		// 否则一条七万多条里的脏记录会让整次采集停在那里（重试三次后进死信）。
		if isSkippableRowError(serr) {
			w.log.Warn("跳过一条脏数据", "source", sourceID, "vod", converted.SourceVodID, "err", serr)
			if prog != nil {
				prog.event("warn", fmt.Sprintf("跳过脏数据（源剧 id=%d）：%v", converted.SourceVodID, serr))
			}
			skipped++
			continue
		}
		return added, updated, skipped, serr
	}
	return added, updated, skipped, nil
}

// isSkippableRowError 判断"这一条数据本身有问题"的写库错误。
//
// 只有列值超长（1406）与类型/取值范围不符（1366/1264）属于这一类：
// 换一条数据就能继续，不该让整批停在原地。死锁（1213）不在此列 ——
// 那是并发冲突，重试同一批才有意义（见 repo 层 retryLockConflict）。
func isSkippableRowError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1406") || // Data too long
		strings.Contains(msg, "Error 1366") || // Incorrect string value
		strings.Contains(msg, "Error 1264") // Out of range
}
