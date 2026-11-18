package service

import (
	"context"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// fakePriceRepo 只实现判价链路需要的两个方法。
//
// 嵌入 AccountRepo 接口（nil）：其余方法被调用会 panic，正好暴露"判价偷偷多了依赖"。
type fakePriceRepo struct {
	AccountRepo

	vodPoints int
	settings  map[string]int
}

func (f *fakePriceRepo) EpisodePricePoints(context.Context, int) (int, error) {
	return f.vodPoints, nil
}

func (f *fakePriceRepo) SettingInt(_ context.Context, key string, def int) (int, error) {
	if v, ok := f.settings[key]; ok {
		return v, nil
	}
	return def, nil
}

// TestEpisodePricePrefersVodLevel 钉住按片定价的优先级。
//
// 影片级 > 0 时必须用它：热门剧贵一点、冷门剧便宜一点，是这一列存在的唯一理由；
// 拿全局价覆盖等于这列白加。
func TestEpisodePricePrefersVodLevel(t *testing.T) {
	svc := &AccountService{repo: &fakePriceRepo{
		vodPoints: 120,
		settings:  map[string]int{"episode_points": 50},
	}}

	if got := svc.episodePrice(context.Background(), 7); got != 120 {
		t.Fatalf("影片级 120 应压过全局 50，实际 %d", got)
	}
}

// TestEpisodePriceFallsBackToGlobal 覆盖"没配影片级"的两种情况。
//
// 0 与未配置同一个语义：走全局。加这一列之前的所有片子都落在这里，
// 行为必须与改动前逐字一致。
func TestEpisodePriceFallsBackToGlobal(t *testing.T) {
	svc := &AccountService{repo: &fakePriceRepo{
		vodPoints: 0,
		settings:  map[string]int{"episode_points": 50},
	}}

	if got := svc.episodePrice(context.Background(), 7); got != 50 {
		t.Fatalf("影片级未配应回落全局 50，实际 %d", got)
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
		fakePriceRepo: fakePriceRepo{
			vodPoints: 80,
			settings:  map[string]int{"episode_points": 50},
		},
		balance: 920,
	}
	info, err := (&AccountService{repo: repo}).unlockByPoints(context.Background(), 1, 7, 3)
	if err != nil {
		t.Fatalf("解锁失败: %v", err)
	}
	if repo.charged != 80 {
		t.Fatalf("应按影片级 80 扣，实际 %d", repo.charged)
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
