package service

import (
	"context"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 苹果CMS 兼容弹幕接口：某集弹幕列表与发送。
//
// 客户端弹幕走的是 `/api.php/danmaku/*` 这套路径，不是 v1.*；
// 登录态与频控仍由 transport 侧把住，这里只管弹幕库的读写与文案截断。

// CmsDanmakuRepo 是 CMS 弹幕库的读写契约。
type CmsDanmakuRepo interface {
	ListDanmakuBySource(ctx context.Context, q mysql.DanmakuQuery) ([]mysql.DanmakuRow, int, error)
	AddDanmakuPending(ctx context.Context, in mysql.DanmakuPending) error
}

// maxDanmakuText 是单条弹幕的字数上限；超出按前缀截断而不是拒收。
const maxDanmakuText = 200

// CmsDanmakuService 承载 CMS 弹幕的校验。
type CmsDanmakuService struct {
	repo  CmsDanmakuRepo
	guard *ContentGuard
}

// NewCmsDanmakuService 构造服务；guard 为 nil 时不限频（单测用）。
func NewCmsDanmakuService(repo CmsDanmakuRepo, guard *ContentGuard) *CmsDanmakuService {
	return &CmsDanmakuService{repo: repo, guard: guard}
}

// Episode 返回某集可见弹幕与筛选后的总数。
func (s *CmsDanmakuService) Episode(
	ctx context.Context, q mysql.DanmakuQuery,
) ([]mysql.DanmakuRow, int, error) {
	rows, total, err := s.repo.ListDanmakuBySource(ctx, q)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 读取弹幕失败: %w", err)
	}
	return rows, total, nil
}

// Send 写入一条待审弹幕。
//
// 截断放在这里而不是 handler：长度上限是弹幕本身的规则，与 CMS 的响应形状无关。
// ip 只用于冷却的兜底维度（这条接口要求登录，正常都按账号计）。
func (s *CmsDanmakuService) Send(ctx context.Context, in mysql.DanmakuPending, ip string) error {
	if runes := []rune(in.Text); len(runes) > maxDanmakuText {
		in.Text = string(runes[:maxDanmakuText])
	}
	if err := s.guard.Cool(ctx, scopeCooldownDanmaku, in.UserID, ip); err != nil {
		return err
	}
	if err := s.repo.AddDanmakuPending(ctx, in); err != nil {
		return fmt.Errorf("service: 写弹幕失败: %w", err)
	}
	return nil
}

// 编译期断言。
var _ CmsDanmakuRepo = (*mysql.AdminOpsRepo)(nil)
