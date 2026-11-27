package collect

import (
	"context"
	"fmt"
)

/*
 * 拆分模式的互斥：同一个采集源，「按分类」与「按页码区间」两种拆法只能选一种。
 *
 * 两种拆法扫的是同一批片：分类任务按 t 各翻各的，区间任务按页码切段，
 * 一起入队就会有两类任务落到同一批 vod 上——重复 upsert、白烧源站配额，
 * 还会因为并发写同一行触发死锁重试。所以入队前先看一段：正在跑的和排队的
 * 里面有没有另一个模式的，有就拒绝，让运营先停掉再切。
 */

const (
	// SplitModeTypes 按源分类拆（每条任务带一个 t）。
	SplitModeTypes = "types"
	// SplitModeRange 按页码区间拆（每条任务带 PageFrom + Pages）。
	SplitModeRange = "range"
)

// ConflictingSplitMode 返回与 mode 冲突的另一个模式；没有冲突返回空串。
//
// 只看当前源：不同采集源互不影响（各自的地址与分类完全独立）。
// 队列只扫前 200 条——够判定了，89 个分类也在此范围内；更深的条目
// 不影响结论，因为只要存在一条同源的另一模式任务就应该拒绝。
func (q *Queue) ConflictingSplitMode(ctx context.Context, sourceID int, mode string) (string, error) {
	if sourceID <= 0 || mode == "" {
		return "", nil
	}
	if cur := q.Current(); cur != nil && cur.SourceID == sourceID {
		if cur.SplitMode != "" && cur.SplitMode != mode {
			return cur.SplitMode, nil
		}
	}
	raw, err := q.Peek(ctx, false, 200)
	if err != nil {
		return "", err
	}
	for _, item := range raw {
		j, derr := DecodeJob(item)
		if derr != nil {
			// 队列里混进了坏元素：worker 会把它丢进死信，这里不该因为一条坏数据
			// 把整次入队判成失败，跳过继续找。
			continue
		}
		if j.SourceID == sourceID && j.SplitMode != "" && j.SplitMode != mode {
			return j.SplitMode, nil
		}
	}
	return "", nil
}

// splitModeLabel 把模式转成给运营看的中文。
func splitModeLabel(mode string) string {
	switch mode {
	case SplitModeTypes:
		return "按分类"
	case SplitModeRange:
		return "按页码区间"
	default:
		return "其它"
	}
}

// SplitConflictError 构造给运营看的拒绝原因。
func SplitConflictError(sourceID int, want, other string) error {
	return fmt.Errorf("采集源 %d 已有「%s」的任务在排队或运行中："+
		"两种拆法扫的是同一批片，同时跑会重复入库并挤爆并发。"+
		"请先点「停止当前任务」并清空队列，再切到「%s」",
		sourceID, splitModeLabel(other), splitModeLabel(want))
}
