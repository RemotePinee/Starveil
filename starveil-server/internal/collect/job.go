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
	JobID     int64  `json:"job_id,omitempty"`
	SourceID  int    `json:"source_id"`
	SourceURL string `json:"source_url"`
	// APIType 对齐苹果CMS collect_type：0 自动 / 1 XML / 2 JSON。
	// 入队时就把源站类型定下来，重试时不会因为后台改了配置而换协议。
	APIType int `json:"api_type"`
	// Param 是采集源上的附加参数（&ct=1 之类），原样拼在请求末尾。
	Param string `json:"param,omitempty"`
	// RecentHours 只采最近 N 小时内更新的条目（苹果CMS 的 h 参数）。
	// 0 表示不限制，做全量采集。
	RecentHours int `json:"recent_hours,omitempty"`
	// Keyword 只采片名/简介含该词的条目（苹果CMS 的 wd 参数）。
	// 空表示不筛选。
	Keyword string `json:"keyword,omitempty"`
	// IDs 只采指定的源站影片 id（苹果CMS 的 ac=detail&ids=）。
	// 非空时忽略 Pages / PageFrom / RecentHours / Keyword：这是"采这几部"，
	// 不是"按条件扫一批"。
	IDs []int `json:"ids,omitempty"`
	// SourceTypeID 只采该源站分类（苹果CMS 的 t 参数）。
	// 与 IDs 互斥：给了 IDs 就按 id 取详情，不再按分类翻页。
	SourceTypeID int `json:"source_type_id,omitempty"`
	// PageFrom 起始页码（1 起）。运营想「从上次断的地方接着采」时用；
	// 0 与 1 等价，都从第一页开始。
	PageFrom   int       `json:"page_from,omitempty"`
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
	Queued int64 `json:"queued"`
	Dead   int64 `json:"dead"`
	// Paused 表示 worker 已停止取新任务（队列原样保留）。
	Paused bool `json:"paused"`
	// Current 是正在执行的任务；空闲时为 nil。
	Current *CurrentJob `json:"current,omitempty"`
	Last    string      `json:"last"`
	Updated time.Time   `json:"updated"`
}

// CurrentJob 是「正在采什么」的最小信息，给采集页的状态标签用。
type CurrentJob struct {
	ID        string    `json:"id"`
	SourceID  int       `json:"source_id"`
	Pages     int       `json:"pages"`
	StartedAt time.Time `json:"started_at"`
}
