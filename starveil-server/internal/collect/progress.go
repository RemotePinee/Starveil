package collect

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// errCanceled 表示运营从后台把这次任务停了。
//
// 它不是失败：不重入队、不进死信，任务行落成 status='canceled'。
var errCanceled = errors.New("collect: 任务已取消")

// progress 把运行期状态与断点游标（next_page）写回 collect_job / collect_log。
type progress struct {
	repo       *mysql.CollectRepo
	queue      *Queue
	log        *slog.Logger
	jobID      int64
	id         string
	pages      int
	totalPages int
	nextPage   int
	added      int
	updated    int
	skip       int
}

func newProgress(w *Worker, job Job) *progress {
	total := job.Pages
	if job.PageLimit > 0 {
		total = job.PageLimit
	}
	return &progress{
		repo:       w.repo,
		queue:      w.queue,
		log:        w.log,
		jobID:      job.JobID,
		id:         job.ID,
		totalPages: total,
		nextPage:   max(job.PageFrom, 1),
	}
}

// seed 在断点续采/重试出队时加载此前已累计完成的页数、剧数与续采起点。
func (p *progress) seed(snap mysql.CollectJobSnapshot) {
	p.pages = snap.PagesDone
	p.added = snap.Imported
	p.updated = snap.Updated
	p.skip = snap.Skipped
	if snap.Pages > 0 {
		p.totalPages = snap.Pages
	}
	if snap.NextPage > 0 && snap.NextPage > p.nextPage {
		p.nextPage = snap.NextPage
	}
}

// totals 返回含历史断点累计在内的当前 (新增, 更新, 跳过) 部数。
func (p *progress) totals() (int, int, int) {
	return p.added, p.updated, p.skip
}

// addPage 累加「本页」新增、更新与跳过部数，并把累计值与下一页断点游标回写 collect_job。
func (p *progress) addPage(pageAdded, pageUpdated, pageSkipped, nextPage int) {
	p.pages++
	p.added += pageAdded
	p.updated += pageUpdated
	p.skip += pageSkipped
	if nextPage > p.nextPage {
		p.nextPage = nextPage
	}
	if p.repo == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	if err := p.repo.UpdateJobProgress(ctx, p.jobID, mysql.CollectJobProgress{
		PagesDone: p.pages,
		NextPage:  p.nextPage,
		Imported:  p.added,
		Updated:   p.updated,
		Skipped:   p.skip,
	}); err != nil {
		p.log.Warn("回写采集进度失败", "id", p.id, "err", err)
	}
}

// setPages 在「采全部」首次拿到源站真实总页数后补写进 DB 与当前指针。
func (p *progress) setPages(total int) {
	if total <= 0 || p.totalPages > 0 {
		return
	}
	p.totalPages = total
	p.queue.setCurrentPages(total)
	if p.repo == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	if err := p.repo.UpdateJobPages(ctx, p.jobID, total); err != nil {
		p.log.Warn("回写采集总页数失败", "id", p.id, "err", err)
	}
}

// event 追加一条任务日志（页面按 job_id 拉，和进度同源）。
func (p *progress) event(level, msg string) {
	if p.repo == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	if err := p.repo.LogJob(ctx, p.jobID, level, msg); err != nil {
		p.log.Warn("写采集日志失败", "id", p.id, "err", err)
	}
}

// canceled 检查后台有没有请求停止。
func (p *progress) canceled() bool {
	return p.queue != nil && p.queue.CancelRequested(p.jobID)
}

func jobEndPage(job Job, from int) int {
	if job.PageLimit > 0 {
		orig := max(job.OrigFrom, 1)
		return orig + job.PageLimit - 1
	}
	if job.Pages > 0 && job.OrigFrom > 0 {
		return job.OrigFrom + job.Pages - 1
	}
	if job.Pages > 0 {
		return from + job.Pages - 1
	}
	return from + MaxPagesPerJob - 1
}

func pageTarget(job Job, sourcePageCount int) int {
	if job.PageLimit > 0 {
		return job.PageLimit
	}
	if job.Pages > 0 {
		return job.Pages
	}
	if sourcePageCount <= 0 {
		return 0
	}
	orig := max(job.OrigFrom, 1)
	return min(max(sourcePageCount-orig+1, 1), MaxPagesPerJob)
}

func formatPageLog(page, totalPages, pageAdded, pageUpdated, pageSkipped, totalAdded, totalUpdated int) string {
	if totalPages > 0 {
		return fmt.Sprintf("第 %d/%d 页：新增 %d 部，更新 %d 部，跳过 %d 部（累计新增 %d 部 · 更新 %d 部）",
			page, totalPages, pageAdded, pageUpdated, pageSkipped, totalAdded, totalUpdated)
	}
	return fmt.Sprintf("第 %d 页：新增 %d 部，更新 %d 部，跳过 %d 部（累计新增 %d 部 · 更新 %d 部）",
		page, pageAdded, pageUpdated, pageSkipped, totalAdded, totalUpdated)
}
