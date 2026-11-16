// Package collect 实现采集：抓取 macCMS 兼容接口 → 写库。
//
// 队列用 Redis 列表：采集是"低频、可重试、不能阻塞 HTTP 请求"的任务，
// 放进程内 goroutine 会随重启丢任务，落库又要自己实现轮询，Redis 列表最合适。
package collect

import (
	"encoding/json"
	"time"
)

// Job 是一次采集任务。
type Job struct {
	ID string `json:"id"`
	// JobID 是 collect_job 的行 id：第一次 attempt 建行后写回这里，
	// 重试时随队列元素一起回来，保证整次采集只在历史里占一行。
	JobID      int64     `json:"job_id,omitempty"`
	SourceID   int       `json:"source_id"`
	SourceURL  string    `json:"source_url"`
	Pages      int       `json:"pages"`
	Attempts   int       `json:"attempts"`
	EnqueuedAt time.Time `json:"enqueued_at"`
}

// Encode 序列化为队列元素。
func (j Job) Encode() string {
	// 字段全是基础类型，json.Marshal 不会失败
	b, _ := json.Marshal(j)
	return string(b)
}

// DecodeJob 反序列化；失败返回错误让调用方丢进死信。
func DecodeJob(raw string) (Job, error) {
	var j Job
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		return Job{}, err
	}
	return j, nil
}

// 队列键名。
const (
	// QueueKey 是待处理队列（LPUSH 入 / BRPOP 出，先进先出）。
	QueueKey = "starveil:collect:queue"
	// DeadKey 是重试耗尽的任务。
	DeadKey = "starveil:collect:dead"
	// LastKey 记录最近一次任务的 JSON（供后台展示）。
	LastKey = "starveil:collect:last"
)

// MaxAttempts 是单任务最大重试次数。
const MaxAttempts = 3

// Status 是任务状态（后台展示用）。
type Status struct {
	Queued  int64     `json:"queued"`
	Dead    int64     `json:"dead"`
	Last    string    `json:"last"`
	Updated time.Time `json:"updated"`
}
