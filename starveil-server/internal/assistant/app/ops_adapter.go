package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/assistant/skill"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// MySQLOpsData 为后台 Agent 技能提供只读站点数据洞察（禁止返回密钥与 SQL）。
type MySQLOpsData struct {
	Settings *mysql.AdminHomeRepo
	Vod      *mysql.VodRepo
	Ops      *mysql.AdminOpsRepo
	Assist   *mysql.AssistantRepo
}

var _ skill.OpsData = (*MySQLOpsData)(nil)

// SettingsSnapshot 只读导出非密钥配置摘要。
func (m *MySQLOpsData) SettingsSnapshot(ctx context.Context, group string) string {
	pairs, err := m.Settings.ListSettings(ctx)
	if err != nil {
		return "读取设置失败"
	}
	var b strings.Builder
	for _, p := range pairs {
		if isSensitiveSettingKey(p.Key) {
			continue
		}
		if !matchesSettingsGroup(p.Key, group) {
			continue
		}
		fmt.Fprintf(&b, "%s = %s\n", p.Key, p.Value)
	}
	if b.Len() == 0 {
		return "该分组暂无公开配置项"
	}
	return truncRunes(b.String(), 900)
}

func isSensitiveSettingKey(key string) bool {
	lower := strings.ToLower(key)
	for _, s := range []string{
		"key", "secret", "password", "token", "private",
		"dsn", "salt", "cert", "webhook", "appid", "cookie",
	} {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

func matchesSettingsGroup(key, group string) bool {
	if group == "" || group == "all" {
		return true
	}
	if strings.HasPrefix(key, group) {
		return true
	}
	switch group {
	case "shortplay":
		return strings.Contains(key, "shortplay") || strings.Contains(key, "filter_type")
	case "pay":
		return strings.Contains(key, "pay")
	case "cdn":
		return strings.Contains(key, "cdn") || strings.Contains(key, "sign")
	default:
		return false
	}
}

// VodInspect 查看片库总量与缺横图数，或按关键词检索片目状态。
func (m *MySQLOpsData) VodInspect(ctx context.Context, keyword string) string {
	if keyword == "" {
		total, missing, err := m.Assist.CatalogHealth(ctx)
		if err != nil {
			return "片库统计查询失败"
		}
		return fmt.Sprintf("已上架影片：%d 部；缺横版封面图：%d 部", total, missing)
	}
	items, total, err := m.Vod.List(ctx, vod.Filter{Keyword: keyword, Page: 1, Limit: 5})
	if err != nil || total == 0 {
		return "片库未查到包含「" + keyword + "」的已上架影片"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "匹配 %d 部，前 %d 部：\n", total, len(items))
	for _, it := range items {
		fmt.Fprintf(&b, "- [%d] %s（%s/%s/%s）%s\n", it.ID, it.Name, it.Category, it.Year, it.Area, it.Remarks)
	}
	return strings.TrimSpace(b.String())
}

// CollectInspect 查看最近 5 条采集任务运行状况。
func (m *MySQLOpsData) CollectInspect(ctx context.Context) string {
	jobs, err := m.Ops.ListCollectJobs(ctx, 5, 0)
	if err != nil || len(jobs) == 0 {
		return "暂无采集任务记录"
	}
	var b strings.Builder
	for _, j := range jobs {
		fmt.Fprintf(&b, "#%d status=%s 页=%d/%d 新增=%d 更新=%d err=%s\n",
			j.ID, j.Status, j.PagesDone, j.Pages, j.Imported, j.Updated, truncRunes(j.Error, 60))
	}
	return strings.TrimSpace(b.String())
}

// AssistantInsights 查看近 24h 调用成本与未收录求片热榜。
func (m *MySQLOpsData) AssistantInsights(ctx context.Context) string {
	sum, err := m.Assist.UsageSummary(ctx)
	if err != nil {
		return "助手统计查询失败"
	}
	wishes, _ := m.Assist.ListWishlist(ctx, "pending", 8)
	var b strings.Builder
	fmt.Fprintf(&b, "近24小时调用：%d 次，输入Token %d，输出Token %d，待处理求片：%d 条\n",
		sum.Calls24h, sum.InputTokens, sum.OutputTokens, sum.PendingWishes)
	if len(wishes) > 0 {
		b.WriteString("热门未收录求片：\n")
		for _, w := range wishes {
			fmt.Fprintf(&b, "- %s（%s/%s）求片 %d 次\n", w.VodName, w.VodYear, w.TypeName, w.Hits)
		}
	}
	return strings.TrimSpace(b.String())
}
