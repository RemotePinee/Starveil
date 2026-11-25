package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/RemotePinee/starveil-server/internal/apk"
)

const (
	apkInspectTimeout        = 3 * time.Minute
	maxConcurrentAPKInspects = 3
	maxAPKInspectHistory     = 20
	progressUpdateStepBytes  = 128 * 1024
)

// APKInspectStatus 是在线校验安装包下载链接的任务快照（同步/轮询共用同结构）。
type APKInspectStatus struct {
	ID               string `json:"id"`
	URL              string `json:"url"`
	Status           string `json:"status"`
	Downloaded       int64  `json:"downloaded"`
	Total            int64  `json:"total"`
	Code             int    `json:"code"`
	Name             string `json:"name"`
	Package          string `json:"package"`
	SHA256           string `json:"sha256"`
	HasContentLength bool   `json:"has_content_length"`
	Error            string `json:"error,omitempty"`
}

type apkInspectRunner struct {
	validate func(string) error
	fetch    func(ctx context.Context, rawURL string, onProgress func(downloaded, total int64)) (apk.Result, error)

	mu    sync.Mutex
	seq   int
	order []string
	tasks map[string]*APKInspectStatus
}

func newAPKInspectRunner() *apkInspectRunner {
	return &apkInspectRunner{
		validate: apk.ValidateHTTPSURL,
		fetch: func(ctx context.Context, rawURL string, onProgress func(downloaded, total int64)) (apk.Result, error) {
			return apk.FetchAndInspect(ctx, nil, rawURL, onProgress)
		},
		tasks: make(map[string]*APKInspectStatus, maxAPKInspectHistory),
	}
}

func (r *apkInspectRunner) start(rawURL string) (APKInspectStatus, error) {
	target := strings.TrimSpace(rawURL)
	if err := r.validate(target); err != nil {
		return APKInspectStatus{}, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if existing, ok := r.findRunningLocked(target); ok {
		return existing, nil
	}
	if r.runningCountLocked() >= maxConcurrentAPKInspects {
		return APKInspectStatus{}, fmt.Errorf("service: 当前已有安装包正在校验，请稍候再试")
	}

	r.seq++
	id := "apk_" + strconv.Itoa(r.seq)
	snap := &APKInspectStatus{
		ID:     id,
		URL:    target,
		Status: "running",
	}
	r.tasks[id] = snap
	r.order = append(r.order, id)
	r.pruneLocked()

	go r.runTask(id, target)
	return *snap, nil
}

func (r *apkInspectRunner) get(id string) (APKInspectStatus, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	snap, ok := r.tasks[strings.TrimSpace(id)]
	if !ok {
		return APKInspectStatus{}, false
	}
	return *snap, true
}

func (r *apkInspectRunner) findRunningLocked(target string) (APKInspectStatus, bool) {
	for _, id := range r.order {
		if t := r.tasks[id]; t != nil && t.Status == "running" && t.URL == target {
			return *t, true
		}
	}
	return APKInspectStatus{}, false
}

func (r *apkInspectRunner) runningCountLocked() int {
	n := 0
	for _, t := range r.tasks {
		if t.Status == "running" {
			n++
		}
	}
	return n
}

func (r *apkInspectRunner) pruneLocked() {
	if len(r.order) <= maxAPKInspectHistory {
		return
	}
	kept := make([]string, 0, len(r.order))
	excess := len(r.order) - maxAPKInspectHistory
	for _, id := range r.order {
		t := r.tasks[id]
		if excess > 0 && (t == nil || t.Status != "running") {
			delete(r.tasks, id)
			excess--
			continue
		}
		kept = append(kept, id)
	}
	r.order = kept
}

func (r *apkInspectRunner) runTask(id, target string) {
	ctx, cancel := context.WithTimeout(context.Background(), apkInspectTimeout)
	defer cancel()

	var lastReported int64
	res, err := r.fetch(ctx, target, func(downloaded, total int64) {
		if downloaded-lastReported < progressUpdateStepBytes && downloaded != total {
			return
		}
		lastReported = downloaded
		r.updateProgress(id, downloaded, total)
	})
	r.finishTask(id, res, err)
}

func (r *apkInspectRunner) updateProgress(id string, downloaded, total int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t := r.tasks[id]; t != nil && t.Status == "running" {
		t.Downloaded = downloaded
		t.Total = total
	}
}

func (r *apkInspectRunner) finishTask(id string, res apk.Result, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.tasks[id]
	if t == nil {
		return
	}
	if err != nil {
		t.Status = "error"
		t.Error = err.Error()
		return
	}
	t.Status = "done"
	t.Downloaded = res.SizeBytes
	t.Total = res.SizeBytes
	t.Code = res.Code
	t.Name = res.Name
	t.Package = res.Package
	t.SHA256 = res.SHA256
	t.HasContentLength = res.HasContentLength
}
