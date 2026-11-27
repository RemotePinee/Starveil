package service

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// 补图配置的读写：TMDB key、要补的分类、请求间隔、运行标志。
//
// 四项都落在 setting 表而不是新表：它们就是一组站点级开关，跟其它后台配置
// 放在一起才能被设置页、配置导出与备份一并覆盖。

// setting 表的键名。四个键在 0073 迁移里预置，设置页才认得它们。
const (
	backdropKeyAPIKey     = "backdrop_api_key"
	backdropKeyCategories = "backdrop_categories"
	backdropKeyIntervalMS = "backdrop_interval_ms"
	backdropKeyRunning    = "backdrop_running"
)

// BackdropConfigInput 是保存配置的请求体。
//
// api_key 为空表示"不修改已存的 key"：后台只回显掩码，运营不重新输入就不该被清空。
// categories 为 nil（请求里没这个字段）同样表示不修改，空数组才表示"全部分类"。
type BackdropConfigInput struct {
	APIKey     string `json:"api_key"`
	Categories []int  `json:"categories"`
	IntervalMS int    `json:"interval_ms"`
}

// Restore 从库里的配置恢复状态，进程启动时调用一次。
//
// backdrop_running=1 就自动续跑：运营点的"开始"不该被一次发版打断，
// 而队列本来就在库里，续跑不需要任何交接动作。
func (s *BackdropService) Restore(ctx context.Context) {
	pairs, err := s.settings.ListSettings(ctx)
	if err != nil {
		s.appendLog("读取补图配置失败：" + err.Error())
		return
	}
	conf := make(map[string]string, len(pairs))
	for _, p := range pairs {
		conf[p.Key] = p.Value
	}
	interval := backdropDefaultInterval
	if ms, convErr := strconv.Atoi(strings.TrimSpace(conf[backdropKeyIntervalMS])); convErr == nil {
		interval = time.Duration(clampBackdropInterval(ms)) * time.Millisecond
	}
	apiKey := strings.TrimSpace(conf[backdropKeyAPIKey])
	resume := strings.TrimSpace(conf[backdropKeyRunning]) == "1" && apiKey != ""

	s.mu.Lock()
	s.apiKey = apiKey
	s.categories = parseBackdropCategories(conf[backdropKeyCategories])
	s.interval = interval
	s.running = resume
	s.mu.Unlock()

	s.refreshStatsAsync(ctx)
	if resume {
		s.appendLog("服务重启，按上次状态继续补图")
	}
}

// Configure 保存配置并立刻生效，不等重启。
func (s *BackdropService) Configure(ctx context.Context, in BackdropConfigInput) error {
	key := strings.TrimSpace(in.APIKey)
	cats, err := normalizeBackdropCategories(in.Categories)
	if err != nil {
		return err
	}

	pairs := make(map[string]string, 3)
	if key != "" {
		pairs[backdropKeyAPIKey] = key
	}
	if in.Categories != nil {
		pairs[backdropKeyCategories] = joinBackdropCategories(cats)
	}
	intervalMS := 0
	if in.IntervalMS > 0 {
		intervalMS = clampBackdropInterval(in.IntervalMS)
		pairs[backdropKeyIntervalMS] = strconv.Itoa(intervalMS)
	}
	if len(pairs) > 0 {
		if err := s.settings.SaveSettings(ctx, pairs); err != nil {
			return fmt.Errorf("service: 保存补图配置失败: %w", err)
		}
	}

	s.mu.Lock()
	if key != "" {
		s.apiKey = key
	}
	if in.Categories != nil {
		s.categories = cats
	}
	if intervalMS > 0 {
		s.interval = time.Duration(intervalMS) * time.Millisecond
	}
	s.mu.Unlock()

	// 分类变了异步重算进度条存量，避免保存配置请求在 31 万行全表统计上阻塞。
	s.refreshStatsAsync(ctx)
	return nil
}

// refreshStatsAsync 合并并发刷新请求并在独立超时下异步更新补图进度。
func (s *BackdropService) refreshStatsAsync(parent context.Context) {
	s.mu.Lock()
	if s.refreshing {
		s.mu.Unlock()
		return
	}
	s.refreshing = true
	s.mu.Unlock()

	if parent == nil {
		parent = context.Background()
	}
	go func() {
		defer func() {
			s.mu.Lock()
			s.refreshing = false
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(parent, 15*time.Second)
		defer cancel()
		s.refreshStats(ctx)
	}()
}

// persistRunning 把运行标志写回 setting，供服务重启后决定是否续跑。
//
// 写失败只 Warn：运行状态是"方便下次续跑"，这一次的 worker 已经在内存里跑着了，
// 不该因为一次写库失败把整个后台操作报错。
func (s *BackdropService) persistRunning(ctx context.Context, running bool) {
	value := "0"
	if running {
		value = "1"
	}
	if err := s.settings.SaveSettings(ctx, map[string]string{backdropKeyRunning: value}); err != nil {
		s.log.Warn("保存补图运行状态失败", slog.String("err", err.Error()))
	}
}

// clampBackdropInterval 把运营手填的间隔夹到安全区间。
//
// 填 0 用默认值（TMDB 免费档上限附近），填 1 夹到 200ms：
// 真按 1ms 跑，一分钟 6 万次请求，key 当天就会被封。
func clampBackdropInterval(ms int) int {
	if ms <= 0 {
		return int(backdropDefaultInterval / time.Millisecond)
	}
	minMS := int(backdropMinInterval / time.Millisecond)
	maxMS := int(backdropMaxInterval / time.Millisecond)
	if ms < minMS {
		return minMS
	}
	if ms > maxMS {
		return maxMS
	}
	return ms
}

// normalizeBackdropCategories 去重并拒绝非正数；nil 表示"全部分类"。
func normalizeBackdropCategories(ids []int) ([]int, error) {
	out := make([]int, 0, len(ids))
	seen := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, fmt.Errorf("service: 分类 id 必须是正整数")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

// joinBackdropCategories 序列化成 setting 表的逗号分隔形式。
func joinBackdropCategories(ids []int) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.Itoa(id))
	}
	return strings.Join(parts, ",")
}

// parseBackdropCategories 读回逗号分隔的分类 id，非法片段直接丢弃：
// 配置是人工可改的，一个拼错的 id 不该让整个 worker 起不来。
func parseBackdropCategories(raw string) []int {
	fields := strings.Split(raw, ",")
	out := make([]int, 0, len(fields))
	for _, f := range fields {
		id, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil || id <= 0 {
			continue
		}
		out = append(out, id)
	}
	return out
}

// maskBackdropKey 只露首尾 4 位：面板要能认出"是不是这把 key"，
// 但不能让后台页面（及其源码、内存快照、XSS）拿到完整值。
func maskBackdropKey(key string) string {
	runes := []rune(key)
	if len(runes) == 0 {
		return ""
	}
	if len(runes) <= 8 {
		return strings.Repeat("*", len(runes))
	}
	return string(runes[:4]) + "****" + string(runes[len(runes)-4:])
}
