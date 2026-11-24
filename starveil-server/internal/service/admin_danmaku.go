package service

import (
	"context"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 弹幕审核：三态（0 待审 / 1 通过 / 2 拒绝）+ 批量删除。
//
// 单独成文件而不是继续堆在 admin_catalog.go：那边是"资源增删改查"的注册表，
// 弹幕审核有自己的状态机（三态、批量、不可恢复删除），混在一起两边都读不清。

// SetDanmakuStatus 审核单条弹幕，返回实际改动行数。
func (s *AdminCatalogService) SetDanmakuStatus(ctx context.Context, id int64, status int) (int, error) {
	return s.SetDanmakuStatusBatch(ctx, []int64{id}, status)
}

// SetDanmakuStatusBatch 批量审核弹幕（0 待审 / 1 通过 / 2 拒绝），返回实际改动行数。
//
// 三态各自有明确含义：待审只有作者本人看得到，通过后所有人可见，
// 拒绝则任何人（含作者）都看不到。旧数据的 0 一律按"待审"理解。
func (s *AdminCatalogService) SetDanmakuStatusBatch(ctx context.Context, ids []int64, status int) (int, error) {
	if status != mysql.DanmakuStatusPending &&
		status != mysql.DanmakuStatusPublished &&
		status != mysql.DanmakuStatusRejected {
		return 0, fmt.Errorf("service: 非法弹幕状态 %d", status)
	}
	clean, err := reviewIDs(ids)
	if err != nil {
		return 0, err
	}
	return s.repo.AdminSetDanmakuStatusBatch(ctx, clean, status)
}

// DeleteDanmaku 删除单条弹幕。
func (s *AdminCatalogService) DeleteDanmaku(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法弹幕 id")
	}
	return s.repo.AdminDeleteDanmaku(ctx, id)
}

// DeleteDanmakuBatch 批量删除弹幕，返回实际删除行数。
//
// 删除不可恢复，所以只接受显式 id 列表：后台必须在勾选后二次确认。
func (s *AdminCatalogService) DeleteDanmakuBatch(ctx context.Context, ids []int64) (int, error) {
	clean, err := reviewIDs(ids)
	if err != nil {
		return 0, err
	}
	return s.repo.AdminDeleteDanmakuBatch(ctx, clean)
}
