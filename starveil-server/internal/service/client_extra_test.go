package service

import (
	"context"
	"errors"
	"testing"
	"time"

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

func episodeLine(sid int, ready, epReady bool, url string) mysql.EpisodeLine {
	return mysql.EpisodeLine{SID: sid, From: "f", URL: url, LineReady: ready, EpReady: epReady}
}

func TestPickEpisodeLine(t *testing.T) {
	ok0 := episodeLine(0, true, true, "u0")
	ok1 := episodeLine(1, true, true, "u1")
	broken := episodeLine(2, true, false, "ub")
	retired := episodeLine(3, false, true, "ur")
	missingURL := episodeLine(4, true, true, "")

	cases := []struct {
		name    string
		lines   []mysql.EpisodeLine
		prefer  int
		wantSID int
		wantNil bool
	}{
		{"请求线路可播就用它", []mysql.EpisodeLine{ok0, ok1}, 1, 1, false},
		{"请求线路缺集时落到下一条可播", []mysql.EpisodeLine{ok0, broken, ok1}, 2, 0, false},
		{"请求线路退役时落到可播", []mysql.EpisodeLine{ok0, retired}, 3, 0, false},
		{"URL 为空不算可播", []mysql.EpisodeLine{missingURL, ok1}, 4, 1, false},
		{"没有可播线路", []mysql.EpisodeLine{broken, retired}, 0, 0, true},
		{"空列表", nil, 0, 0, true},
	}
	for _, tc := range cases {
		got := pickEpisodeLine(tc.lines, tc.prefer)
		if tc.wantNil {
			if got != nil {
				t.Fatalf("%s: 期望 nil，实际 sid=%d", tc.name, got.SID)
			}
			continue
		}
		if got == nil {
			t.Fatalf("%s: 期望 sid=%d，实际 nil", tc.name, tc.wantSID)
		}
		if got.SID != tc.wantSID {
			t.Fatalf("%s: 期望 sid=%d，实际 %d", tc.name, tc.wantSID, got.SID)
		}
	}
}

func TestPlayLineStatus(t *testing.T) {
	cases := []struct {
		name string
		in   mysql.EpisodeLine
		want string
	}{
		{"线路下线", episodeLine(0, false, true, "u"), "retired"},
		{"没有该集", episodeLine(1, true, false, ""), "missing"},
		{"该集损坏", episodeLine(2, true, false, "u"), "broken"},
		{"可播", episodeLine(3, true, true, "u"), "ready"},
	}
	for _, tc := range cases {
		if got := playLineStatus(tc.in); got != tc.want {
			t.Fatalf("%s: 期望 %s，实际 %s", tc.name, tc.want, got)
		}
	}
}

// fakeLineRepo 只实现失败上报需要的写入；其余方法靠嵌入接口。
type fakeLineRepo struct {
	AccountRepo
	calls int
}

func (f *fakeLineRepo) ReportLineFailure(context.Context, int, int, int) (mysql.EpisodeFailure, error) {
	f.calls++
	return mysql.EpisodeFailure{FailCount: 1, Status: "ready"}, nil
}

func TestReportLineFailureRejectsWeakInput(t *testing.T) {
	repo := &fakeLineRepo{}
	svc := &AccountService{repo: repo, cool: NewContentGuard(nil)}
	cases := []struct{ vod, sid, nid int }{{0, 0, 1}, {-1, 0, 1}, {1, -1, 1}, {1, 0, 0}}
	for _, c := range cases {
		if _, err := svc.ReportLineFailure(context.Background(), 0, "", c.vod, c.sid, c.nid); !errors.Is(err, ErrWeakInput) {
			t.Fatalf("vod=%d sid=%d nid=%d 应回 ErrWeakInput，实际 %v", c.vod, c.sid, c.nid, err)
		}
	}
	if repo.calls != 0 {
		t.Fatalf("弱参数不应写库，实际调用 %d 次", repo.calls)
	}
}

// fakeEventRepo 只实现埋点写入。
type fakeEventRepo struct {
	AccountRepo
	calls int
}

func (f *fakeEventRepo) InsertClientEvent(context.Context, string, int, string, string, string) error {
	f.calls++
	return nil
}

func TestReportClientEventDropsUnknownEvent(t *testing.T) {
	repo := &fakeEventRepo{}
	svc := &AccountService{repo: repo, cool: NewContentGuard(nil)}
	if err := svc.ReportClientEvent(context.Background(), 0, "", "page_view", "detail", "assistant:1", "web", 1); err != nil {
		t.Fatalf("未知事件应静默丢弃，实际 %v", err)
	}
	if repo.calls != 0 {
		t.Fatalf("未知事件不应写库，实际 %d", repo.calls)
	}
}

func TestReportClientEventValidatesFields(t *testing.T) {
	repo := &fakeEventRepo{}
	svc := &AccountService{repo: repo, cool: NewContentGuard(nil)}
	cases := []struct {
		event, target, position, platform string
		vod                               int
	}{
		{"vod_card_click", "other", "assistant:1", "web", 1},
		{"vod_card_click", "play", "assistant:1", "windows", 1},
		{"vod_card_click", "play", "assistant:abc", "web", 1},
		{"vod_card_click", "play", "assistant:", "web", 1},
		{"vod_card_click", "play", "assistant:1", "web", 0},
	}
	for _, c := range cases {
		if err := svc.ReportClientEvent(context.Background(), 0, "", c.event, c.target, c.position, c.platform, c.vod); !errors.Is(err, ErrWeakInput) {
			t.Fatalf("%+v 应拒绝，实际 %v", c, err)
		}
	}
	if repo.calls != 0 {
		t.Fatalf("非法字段不应写库，实际 %d", repo.calls)
	}
}

func TestReportClientEventWritesWithLimiter(t *testing.T) {
	repo := &fakeEventRepo{}
	svc := &AccountService{repo: repo, cool: NewContentGuard(nil), eventGuard: allowLimiter{}}
	if err := svc.ReportClientEvent(context.Background(), 7, "1.2.3.4", "vod_card_click", "play", "assistant:2", "android", 952); err != nil {
		t.Fatalf("合法埋点应通过: %v", err)
	}
	// iOS 与 Android 同为原生端：白名单必须放行，否则 iOS 端卡片点击的埋点会被整批丢掉。
	if err := svc.ReportClientEvent(context.Background(), 7, "1.2.3.4", "vod_card_click", "play", "assistant:2", "ios", 952); err != nil {
		t.Fatalf("iOS 埋点应通过: %v", err)
	}
	if repo.calls != 2 {
		t.Fatalf("应写 2 次，实际 %d", repo.calls)
	}
}

func TestReportClientEventDropsWhenLimiterUnavailable(t *testing.T) {
	repo := &fakeEventRepo{}
	svc := &AccountService{repo: repo, cool: NewContentGuard(nil)}
	if err := svc.ReportClientEvent(context.Background(), 7, "1.2.3.4", "vod_card_click", "play", "assistant:2", "android", 952); err != nil {
		t.Fatalf("限频不可用应静默丢弃: %v", err)
	}
	if repo.calls != 0 {
		t.Fatalf("限频不可用时不得写库，实际 %d", repo.calls)
	}
}

type allowLimiter struct{}

func (allowLimiter) Allow(context.Context, string, int, time.Duration) (bool, time.Duration, error) {
	return true, 0, nil
}
