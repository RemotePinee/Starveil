package service

import (
	"context"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// fakePlanAdminRepo 只实现保存套餐用到的那个方法。
//
// 嵌入接口而不是实现整套后台仓库：SavePlan 只该调 AdminSavePlan，
// 多调了别的（比如保存后又查一次列表）会因 nil 接口 panic 而当场暴露。
type fakePlanAdminRepo struct {
	AdminCatalogRepo
	saved []mysql.PlanAdminRow
}

func (f *fakePlanAdminRepo) AdminSavePlan(
	_ context.Context, p mysql.PlanAdminRow,
) (int, error) {
	f.saved = append(f.saved, p)
	return 11, nil
}

// validPlan 是一档配置完整的月卡：30 元 / 500 积分 / 30 天。
func validPlan() mysql.PlanAdminRow {
	return mysql.PlanAdminRow{
		GroupID: 3, Title: "月卡", Period: "month", Days: 30,
		PriceYuan: 30, PointsPrice: 500, Status: "published", Sort: 30,
	}
}

// TestSavePlanKeepsPointsPrice 是后台的正面用例：积分价原样落到仓库。
//
// 少了这一步，后台「填了 500 积分」看着保存成功，价目表却下发 points_price=0，
// 表现是所有套餐都不开放积分兑换，而且没有任何报错。
func TestSavePlanKeepsPointsPrice(t *testing.T) {
	repo := &fakePlanAdminRepo{}
	id, err := NewAdminCatalogService(repo).SavePlan(context.Background(), validPlan())
	if err != nil {
		t.Fatalf("正常套餐不该保存失败: %v", err)
	}
	if id != 11 || len(repo.saved) != 1 {
		t.Fatalf("应落库一次，实际 id=%d 次数=%d", id, len(repo.saved))
	}
	if repo.saved[0].PointsPrice != 500 {
		t.Fatalf("积分价丢失: %+v", repo.saved[0])
	}
}

// TestSavePlanAllowsZeroPointsPrice 锁住 0 的语义：只卖现金。
//
// 0 不是错误值——运营完全可能先只上现金价。若这里改成「必须大于 0」，
// 所有纯现金套餐都存不进去。
func TestSavePlanAllowsZeroPointsPrice(t *testing.T) {
	p := validPlan()
	p.PointsPrice = 0
	repo := &fakePlanAdminRepo{}
	if _, err := NewAdminCatalogService(repo).SavePlan(context.Background(), p); err != nil {
		t.Fatalf("积分价 0 应允许保存: %v", err)
	}
	if len(repo.saved) != 1 || repo.saved[0].PointsPrice != 0 {
		t.Fatalf("0 应原样落库: %+v", repo.saved)
	}
}

// TestSavePlanRejectsNegativePointsPrice 挡住负数积分价。
//
// 负数在业务上没有含义（不是「不开放」，那是 0），落库后会变成
// 「兑换倒贴积分」或者每次兑换都被仓库层当脏数据拒掉，两种都很难查。
func TestSavePlanRejectsNegativePointsPrice(t *testing.T) {
	p := validPlan()
	p.PointsPrice = -1
	repo := &fakePlanAdminRepo{}
	_, err := NewAdminCatalogService(repo).SavePlan(context.Background(), p)
	if err == nil {
		t.Fatal("负积分价必须被拒")
	}
	if !strings.Contains(err.Error(), "积分价") {
		t.Fatalf("错误文案要指向出错的字段，实际 %q", err.Error())
	}
	if len(repo.saved) != 0 {
		t.Fatal("校验失败时不能落库")
	}
}

// TestSavePlanStillRejectsZeroPrice 提醒：加了积分价校验不能顶掉现金价校验。
//
// 两套价各自独立——现金价 0 仍然建不出来（0 元套餐会被客户端当成不展示），
// 而积分价 0 是合法的「只卖现金」。
func TestSavePlanStillRejectsZeroPrice(t *testing.T) {
	p := validPlan()
	p.PriceYuan = 0
	p.PointsPrice = 500
	repo := &fakePlanAdminRepo{}
	if _, err := NewAdminCatalogService(repo).SavePlan(context.Background(), p); err == nil {
		t.Fatal("现金价 0 仍必须被拒")
	}
	if len(repo.saved) != 0 {
		t.Fatal("校验失败时不能落库")
	}
}
