package service

import (
	"context"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// fakePriceRepo 只实现判价链路需要的配置读取。
//
// 嵌入 AccountRepo 接口（nil）：其余方法被调用会 panic，正好暴露"判价偷偷多了依赖"。
type fakePriceRepo struct {
	AccountRepo

	settings map[string]int
}

func (f *fakePriceRepo) SettingInt(_ context.Context, key string, def int) (int, error) {
	if v, ok := f.settings[key]; ok {
		return v, nil
	}
	return def, nil
}

// TestEpisodePriceComesFromSetting 钉住单集价的唯一来源。
//
// 影片级的 `vod.episode_price_points` 已在 0060 删除（没有后台入口的收费旋钮）。
// 这条用例防的是"又有人往判价里加一层看不见的覆盖"：价格只认 setting.episode_points，
// 按钮上显示的价与实际扣的价必须是同一个数。
func TestEpisodePriceComesFromSetting(t *testing.T) {
	svc := &AccountService{repo: &fakePriceRepo{
		settings: map[string]int{"episode_points": 50},
	}}

	if got := svc.episodePrice(context.Background()); got != 50 {
		t.Fatalf("单集价 = %d，期望全局配置的 50", got)
	}
}

// TestEpisodePriceUnsetIsZero 没配价就是 0：调用方据此判"暂未开放"，不能自己兜个默认价。
func TestEpisodePriceUnsetIsZero(t *testing.T) {
	svc := &AccountService{repo: &fakePriceRepo{settings: map[string]int{}}}

	if got := svc.episodePrice(context.Background()); got != 0 {
		t.Fatalf("没配价应为 0，实际 %d", got)
	}
}

// fakeUnlockRepo 覆写积分解锁：返回一个与扣减额无关的余额。
//
// 余额必须明显不同于 cost，否则"返回余额"和"返回消耗"两种实现都能过测试。
type fakeUnlockRepo struct {
	fakePriceRepo
	balance float64
	charged int
}

func (f *fakeUnlockRepo) UnlockWithPoints(
	_ context.Context, _ int64, _, _, cost int,
) (mysql.UnlockOutcome, float64, error) {
	f.charged = cost
	return mysql.UnlockSuccess, f.balance, nil
}

// TestUnlockByPointsReturnsBalance 钉住 N8：返回的是**扣完之后的余额**，不是本次消耗。
//
// 字段名曾经叫 unlock_points，客户端一旦按名字做"本次扣除 X 积分"的提示，
// 就会把余额当消耗显示。余额取 920、价取 80，两个数字对不上才算真的分开了。
func TestUnlockByPointsReturnsBalance(t *testing.T) {
	repo := &fakeUnlockRepo{
		fakePriceRepo: fakePriceRepo{settings: map[string]int{"episode_points": 80}},
		balance:       920,
	}
	info, err := (&AccountService{repo: repo}).unlockByPoints(context.Background(), 1, 7, 3)
	if err != nil {
		t.Fatalf("解锁失败: %v", err)
	}
	if repo.charged != 80 {
		t.Fatalf("应按全局价 80 扣，实际 %d", repo.charged)
	}
	if info.PointsBalance != 920 {
		t.Fatalf("points_balance 应是扣完后的余额 920（不是消耗 80），实际 %d", info.PointsBalance)
	}
}

// TestCapabilitySwitchesDefaultOn 钉住两个能力位的默认值：缺配置等于开启。
//
// 必须与 startup 的 member_enabled / ad_enabled（都默认 1）一致，
// 否则启动配置说"能买会员、有广告"，播放页却把两个按钮都藏了。
func TestCapabilitySwitchesDefaultOn(t *testing.T) {
	on := &AccountService{repo: &fakePriceRepo{settings: map[string]int{}}}
	if !on.MemberEnabled(context.Background()) || !on.AdUnlockEnabled(context.Background()) {
		t.Fatal("缺配置时应按开启处理")
	}
	off := &AccountService{repo: &fakePriceRepo{settings: map[string]int{
		"member_enabled": 0, "ad_enabled": 0,
	}}}
	if off.MemberEnabled(context.Background()) || off.AdUnlockEnabled(context.Background()) {
		t.Fatal("显式配 0 时应关掉能力位")
	}
}
