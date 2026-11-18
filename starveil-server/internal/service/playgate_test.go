package service

import (
	"context"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
)

// gateNow 是签名过期时间的基准：用固定时钟断言 TTL，不依赖真实时间。
var gateNow = time.Unix(1763318400, 0)

// gateRepo 只实现付费墙判定用到的方法；其余方法靠嵌入接口，
// 被调用即 nil panic——顺带保证判定路径没有偷偷多查别的表。
type gateRepo struct {
	AccountRepo

	settings      map[string]int
	strs          map[string]string
	unlocked      []int
	trySeeSeconds int
	vip           bool
	episodeURL    string

	unlockedCalls int
	profileCalls  int
	// settingCalls 统计配置读取次数：签名配置必须一次读齐，不能按集读。
	settingCalls int
}

func (f *gateRepo) SettingInt(_ context.Context, key string, def int) (int, error) {
	f.settingCalls++
	if v, ok := f.settings[key]; ok {
		return v, nil
	}
	return def, nil
}

func (f *gateRepo) SettingString(_ context.Context, key, def string) (string, error) {
	f.settingCalls++
	if v, ok := f.strs[key]; ok {
		return v, nil
	}
	return def, nil
}

func (f *gateRepo) UnlockedEpisodes(_ context.Context, _ int64, _ int) ([]int, error) {
	f.unlockedCalls++
	return f.unlocked, nil
}

func (f *gateRepo) TrySeeSeconds(_ context.Context, _ int) (int, error) { return f.trySeeSeconds, nil }

func (f *gateRepo) Profile(_ context.Context, id int64, _ time.Time) (account.Account, error) {
	f.profileCalls++
	return account.Account{ID: id, IsVIP: f.vip}, nil
}

func (f *gateRepo) IsUnlocked(context.Context, int64, int, int) (bool, error) { return false, nil }

func (f *gateRepo) EpisodeURL(context.Context, int, int, int) (string, error) {
	return f.episodeURL, nil
}

// newGateSvc 用固定时钟构造服务：签名里的过期时间必须可预期。
func newGateSvc(repo *gateRepo) *AccountService {
	return &AccountService{repo: repo, cool: NewContentGuard(nil), now: func() time.Time { return gateNow }}
}

// paywallOn 是"付费墙 + CDN 签名都开着"的配置；密钥随便给，只要能签出参数。
func paywallOn() *gateRepo {
	return &gateRepo{
		settings: map[string]int{"paywall_enabled": 1, "cdn_enabled": 1},
		strs:     map[string]string{"cdn_sign_key": "k"},
	}
}

// episodes 造 n 集待判定地址，集号从 1 起（与 episode_no 同口径）。
func episodes(n int) []PlayTarget {
	out := make([]PlayTarget, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, PlayTarget{
			SourceIndex: 1,
			Number:      i,
			URL:         "https://play.example.com/e" + strconv.Itoa(i) + ".m3u8",
		})
	}
	return out
}

// signedExpire 断言地址确实带了 CDN 签名，并返回过期秒数。
func signedExpire(t *testing.T, raw string) int64 {
	t.Helper()
	if raw == "" {
		t.Fatal("地址为空，签名没做")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("签名地址不可解析: %v (%s)", err, raw)
	}
	hexTime := u.Query().Get("txTime")
	if hexTime == "" || u.Query().Get("txSecret") == "" {
		t.Fatalf("地址缺 txTime/txSecret，没签名: %s", raw)
	}
	secs, err := strconv.ParseInt(hexTime, 16, 64)
	if err != nil {
		t.Fatalf("txTime 不是 16 进制: %v (%s)", err, hexTime)
	}
	return secs
}

func TestDecidePlayPaywallOffPassesRawURL(t *testing.T) {
	repo := &gateRepo{settings: map[string]int{"paywall_enabled": 0}}
	got, err := newGateSvc(repo).DecidePlay(context.Background(), 9, 101, episodes(3))
	if err != nil {
		t.Fatalf("DecidePlay 出错: %v", err)
	}
	if got != nil {
		t.Fatalf("付费墙关闭应返回 nil（原样下发），实际 %+v", got)
	}
	if repo.unlockedCalls != 0 || repo.profileCalls != 0 {
		t.Fatalf("付费墙关闭不该查库：解锁 %d 次 / 会员 %d 次", repo.unlockedCalls, repo.profileCalls)
	}
}

func TestDecidePlayGuestGetsNoURLWithoutTrySee(t *testing.T) {
	repo := paywallOn()
	got, err := newGateSvc(repo).DecidePlay(context.Background(), 0, 101, episodes(2))
	if err != nil {
		t.Fatalf("DecidePlay 出错: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("判定条数 = %d，期望 2", len(got))
	}
	for i, d := range got {
		if d.URL != "" {
			t.Fatalf("第 %d 集：未登录且无试看不该下发地址，实际 %q", i+1, d.URL)
		}
		if !d.Locked {
			t.Fatalf("第 %d 集：未解锁必须标 locked", i+1)
		}
	}
	if repo.unlockedCalls != 0 || repo.profileCalls != 0 {
		t.Fatalf("游客不该查解锁/会员：解锁 %d 次 / 会员 %d 次", repo.unlockedCalls, repo.profileCalls)
	}
}

func TestDecidePlayUnlockedEpisodeIsSignedAndOpen(t *testing.T) {
	repo := paywallOn()
	repo.unlocked = []int{1}
	got, err := newGateSvc(repo).DecidePlay(context.Background(), 7, 101, episodes(2))
	if err != nil {
		t.Fatalf("DecidePlay 出错: %v", err)
	}
	if expire := signedExpire(t, got[0].URL); expire != gateNow.Add(6*time.Hour).Unix() {
		t.Fatalf("已解锁地址的过期时间 = %d，期望常规 6 小时", expire)
	}
	if got[0].Locked {
		t.Fatal("已解锁的集不该标 locked")
	}
	if got[1].URL != "" || !got[1].Locked {
		t.Fatalf("第 2 集未解锁：url 应为空且 locked，实际 %+v", got[1])
	}
	if repo.unlockedCalls != 1 {
		t.Fatalf("解锁记录查了 %d 次，批量判定只应查 1 次", repo.unlockedCalls)
	}
}

func TestDecidePlayVIPOpensEverything(t *testing.T) {
	repo := paywallOn()
	repo.vip = true
	got, err := newGateSvc(repo).DecidePlay(context.Background(), 7, 101, episodes(3))
	if err != nil {
		t.Fatalf("DecidePlay 出错: %v", err)
	}
	for i, d := range got {
		if expire := signedExpire(t, d.URL); expire != gateNow.Add(6*time.Hour).Unix() {
			t.Fatalf("第 %d 集：会员地址的过期时间 = %d，期望 6 小时", i+1, expire)
		}
		if d.Locked {
			t.Fatalf("第 %d 集：会员不该被锁", i+1)
		}
	}
}

func TestDecidePlayTrySeeSignsShortWindow(t *testing.T) {
	repo := paywallOn()
	repo.trySeeSeconds = 90 // 影片级 90 秒：签名窗口就是 90 秒，不再向上取整成 2 分钟
	got, err := newGateSvc(repo).DecidePlay(context.Background(), 0, 101, episodes(1))
	if err != nil {
		t.Fatalf("DecidePlay 出错: %v", err)
	}
	if !got[0].Locked {
		t.Fatal("只给试看时这一集仍是锁着的")
	}
	expire := signedExpire(t, got[0].URL)
	// 有效期 = 试看秒数 + 30 秒起播余量。以前按"向上取整的分钟"签，90 秒变成
	// 120 秒地址，多出来的那 30 秒正是抓包能多看的部分。
	if want := gateNow.Add(120 * time.Second).Unix(); expire != want {
		t.Fatalf("试看地址过期时间 = %d，期望 %d", expire, want)
	}
}

// TestSignEpisodeURLUsesSeconds 钉住单集签名入口的单位：参数从"分钟"改成"秒"时
// 最容易漏掉某个调用方，90 秒被当成 90 分钟就等于整部片白送。
func TestSignEpisodeURLUsesSeconds(t *testing.T) {
	svc := newGateSvc(paywallOn())
	raw := svc.SignEpisodeURL(context.Background(), "https://play.example.com/101/1.m3u8", 90)
	if expire, want := signedExpire(t, raw), gateNow.Add(120*time.Second).Unix(); expire != want {
		t.Fatalf("SignEpisodeURL(url, 90) 过期时间 = %d，期望 %d（90 秒试看 + 30 秒余量）",
			expire, want)
	}
}

// TestResolveTrySeePriority 钉住试看窗口的唯一口径：返回值是**秒**，三种来源
// 各自换算正确，且优先级是"影片级 > 全局 trysee > cdn"。
func TestResolveTrySeePriority(t *testing.T) {
	cases := []struct {
		name     string
		vodSecs  int
		settings map[string]int
		want     int
	}{
		{"影片级秒数原样返回", 90, map[string]int{"trysee_minutes": 6, "cdn_trysee_minutes": 3}, 90},
		{"全局 trysee 优先于 cdn 并换算成秒", 0, map[string]int{"trysee_minutes": 6, "cdn_trysee_minutes": 3}, 360},
		{"只有 cdn 值", 0, map[string]int{"cdn_trysee_minutes": 3}, 180},
		{"都没配", 0, map[string]int{"paywall_enabled": 1}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &gateRepo{settings: c.settings, trySeeSeconds: c.vodSecs}
			if got := newGateSvc(repo).resolveTrySee(context.Background(), 101); got != c.want {
				t.Fatalf("试看窗口 = %d 秒，期望 %d", got, c.want)
			}
		})
	}
}

func TestDecidePlayQueriesUnlockedOnce(t *testing.T) {
	repo := paywallOn()
	repo.unlocked = []int{1}
	if _, err := newGateSvc(repo).DecidePlay(context.Background(), 7, 101, episodes(200)); err != nil {
		t.Fatalf("DecidePlay 出错: %v", err)
	}
	// 200 集也只能查一次：这是"不要在循环里查库"的机器化断言
	if repo.unlockedCalls != 1 || repo.profileCalls != 1 {
		t.Fatalf("解锁记录 %d 次 / 会员 %d 次，都应各查 1 次", repo.unlockedCalls, repo.profileCalls)
	}
}

// TestDecidePlaySettingReadsAreConstant 断言签名配置不按集读库。
//
// 每集读一遍 cdn_enabled / cdn_sign_key …（5 个键）在 300 集的剧上就是 1500 次
// 查询，比"逐集查解锁"更糟；这条用例把"与集数无关"钉成上限。
func TestDecidePlaySettingReadsAreConstant(t *testing.T) {
	repo := paywallOn()
	repo.unlocked = []int{1}
	if _, err := newGateSvc(repo).DecidePlay(context.Background(), 7, 101, episodes(200)); err != nil {
		t.Fatalf("DecidePlay 出错: %v", err)
	}
	if repo.settingCalls > 12 {
		t.Fatalf("200 集读了 %d 次配置，应与集数无关（≤12）", repo.settingCalls)
	}
}

// TestPlayURLUsesFilmLevelTrySee 保证单集接口与详情页共用同一个试看口径（秒）。
func TestPlayURLUsesFilmLevelTrySee(t *testing.T) {
	repo := paywallOn()
	repo.trySeeSeconds = 120
	repo.episodeURL = "https://play.example.com/e1.m3u8"
	info, err := newGateSvc(repo).PlayURL(context.Background(), 0, 101, 1, 1)
	if err != nil {
		t.Fatalf("PlayURL 出错: %v", err)
	}
	if info.TrySeeSecs != 120 {
		t.Fatalf("试看秒数 = %d，期望影片级的 120", info.TrySeeSecs)
	}
	if !info.Locked {
		t.Fatal("未解锁的集必须标 locked")
	}
	// 签名窗口与下发秒数必须对齐：120 秒试看 + 30 秒余量 = 150 秒
	if expire := signedExpire(t, info.URL); expire != gateNow.Add(150*time.Second).Unix() {
		t.Fatalf("试看地址过期时间 = %d，期望 120 秒窗口 + 30 秒余量", expire)
	}
}
