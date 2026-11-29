package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// AliasList 是同源别名的分页结果。
type AliasList struct {
	List  []mysql.AliasRow `json:"list"`
	Total int              `json:"total"`
	Page  int              `json:"page"`
	Limit int              `json:"limit"`
}

// ListAliases 分页列出同源别名；page 从 1 起，limit 夹在 1..100。
func (s *AdminCollectService) ListAliases(ctx context.Context, primaryVodID, sourceID, page, limit int) (AliasList, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	list, total, err := s.repo.ListAliases(ctx, primaryVodID, sourceID, limit, (page-1)*limit)
	if err != nil {
		return AliasList{}, fmt.Errorf("service: 别名列表失败: %w", err)
	}
	return AliasList{List: list, Total: total, Page: page, Limit: limit}, nil
}

// UndoAlias 撤销同源别名。
//
// promote：保留在原作品下，把绑定改回 active（其实同一部片、只是被误标别名）。
// new_vod：复制当前作品字段生成 draft 新作品，把绑定迁过去（其实是两部不同作品）。
// 两种模式都不会立刻补剧集——采集没有单条目任务，等该源下一轮翻页采集自然补齐；
// 后台文案要说明这一点，避免运营以为点完就能播。
func (s *AdminCollectService) UndoAlias(ctx context.Context, sourceSiteID int, sourceVodID, mode string) (int, error) {
	if sourceSiteID <= 0 || strings.TrimSpace(sourceVodID) == "" {
		return 0, ErrWeakInput
	}
	switch mode {
	case "promote", "new_vod":
	default:
		return 0, ErrWeakInput
	}
	id, err := s.repo.UndoAlias(ctx, sourceSiteID, strings.TrimSpace(sourceVodID), mode)
	if err != nil {
		return 0, fmt.Errorf("service: 撤销别名失败: %w", err)
	}
	return id, nil
}
