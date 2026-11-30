package app

import (
	"context"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// MySQLSettings 从 setting 表读数值配置。
type MySQLSettings struct{ Repo *mysql.AdminHomeRepo }

// SettingInt 读一个整数配置；缺行/非法/为空返回 def。
func (s MySQLSettings) SettingInt(ctx context.Context, key string, def int) (int, error) {
	pairs, err := s.Repo.ListSettings(ctx)
	if err != nil {
		return def, err
	}
	for _, p := range pairs {
		if p.Key != key {
			continue
		}
		v, perr := strconv.Atoi(strings.TrimSpace(p.Value))
		if perr != nil || v < 0 {
			return def, nil
		}
		return v, nil
	}
	return def, nil
}

// MySQLSearch 用现有片库查询拼卡片；不经过模型。
type MySQLSearch struct{ Vod *mysql.VodRepo }

// Search 按意图查库；detail 直接按 vod_id 取详情。
func (s MySQLSearch) Search(ctx context.Context, in intent.Intent, limit int) ([]Card, error) {
	if in.Intent == "detail" && in.VodID > 0 {
		d, err := s.Vod.Detail(ctx, in.VodID, 0)
		if err != nil {
			return nil, nil
		}
		c := cardOf(d.Item, d)
		return []Card{c}, nil
	}
	if strings.TrimSpace(in.Keyword) == "" && in.Area == "" && in.Year == "" && in.Language == "" {
		return nil, nil
	}
	items, _, err := s.Vod.List(ctx, vod.Filter{
		Keyword: in.Keyword, Area: in.Area, Year: in.Year, Lang: in.Language,
		Page: 1, Limit: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]Card, 0, len(items))
	for _, it := range items {
		c := cardOf(it, vod.Detail{})
		if d, derr := s.Vod.Detail(ctx, it.ID, 0); derr == nil {
			c = cardOf(it, d)
		}
		out = append(out, c)
	}
	return out, nil
}

func cardOf(it vod.Item, d vod.Detail) Card {
	c := Card{
		VodID: it.ID, VodName: it.Name, VodPic: it.Poster, VodPicSlide: it.Backdrop,
		VodYear: it.Year, VodArea: it.Area, TypeName: it.Category,
		VodBlurb: truncRunes(it.Blurb, 80), VodScore: it.Score,
	}
	for _, src := range d.Sources {
		if len(src.Episodes) > 0 {
			c.URLCount++
			if !c.HasPlay {
				c.HasPlay = true
				c.PlaySID = src.Index
				c.PlayEpisode = src.Episodes[0].Number
			}
		}
	}
	return c
}

func truncRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n])
}

// MySQLUsage 写模型成本表。
type MySQLUsage struct{ Repo *mysql.AssistantRepo }

// RecordUsage 落一行 assistant_usage；失败只丢成本数据，不影响回答。
func (u MySQLUsage) RecordUsage(ctx context.Context, r UsageRecord) error {
	return u.Repo.InsertUsage(ctx, mysql.AssistantUsage{
		Caller: r.Caller, AdminID: r.AdminID, SessionID: r.SessionID, RequestID: r.RequestID,
		CallType: r.CallType, Tier: r.Tier,
		Provider: r.Provider, Model: r.Model,
		InputTokens: r.InputTokens, OutputTokens: r.OutputTokens,
		LatencyMS: r.LatencyMS, TTFBMS: r.TTFBMS, FinishReason: r.FinishReason, At: r.At,
	})
}
