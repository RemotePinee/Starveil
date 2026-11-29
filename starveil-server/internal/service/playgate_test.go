package service

import (
	"context"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// gateNow 是签名过期时间的基准：用固定时钟断言 TTL，不依赖真实时间。
var gateNow = time.Unix(1763318400, 0) //nolint:gochecknoglobals // 测试固定时钟，只读

// gateRepo 只实现付费墙判定用到的方法；其余方法靠嵌入接口，
// 被调用即 nil panic——顺带保证判定路径没有偷偷多查别的表。
type gateRepo struct {
	AccountRepo

	settings   map[string]int
	strs       map[string]string
	unlocked   []int
	vip        bool
	episodeURL string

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

func (f *gateRepo) Profile(_ context.Context, id int64, _ time.Time) (account.Account, error) {
	f.profileCalls++
	return account.Account{ID: id, IsVIP: f.vip}, nil
}

func (f *gateRepo) IsUnlocked(context.Context, int64, int, int) (bool, error) { return false, nil }

func (f *gateRepo) EpisodeURL(context.Context, int, int, int) (string, error) {
	return f.episodeURL, nil
}

// EpisodeLines 必须跟着 EpisodeURL 一起实现：PlayURL 现在走「多线路 + 自动换源」，
// 只给一条可播线路，行为与旧的单线路口径一致。
func (f *gateRepo) EpisodeLines(context.Context, int, int) ([]mysql.EpisodeLine, error) {
	return []mysql.EpisodeLine{{SID: 1, From: "test", URL: f.episodeURL, LineReady: true, EpReady: true}}, nil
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
	repo.settings["trysee_minutes"] = 2 // 2 分钟 → 120 秒；签名窗口就是这 120 秒 + 30 秒余量
	got, err := newGateSvc(repo).DecidePlay(context.Background(), 0, 101, episodes(1))
	if err != nil {
		t.Fatalf("DecidePlay 出错: %v", err)
	}
	if !got[0].Locked {
		t.Fatal("只给试看时这一集仍是锁着的")
	}
	expire := signedExpire(t, got[0].URL)
	// 有效期 = 试看秒数 + 30 秒起播余量。分钟配置在这里只换算一次：
	// 若签名按"分钟"另算一遍，抓包就能多看几十秒。
	if want := gateNow.Add(150 * time.Second).Unix(); expire != want {
		t.Fatalf("试看地址过期时间 = %d，期望 %d", expire, want)
	}
}

// TestPlayURLSignsTrialWindowInSeconds 钉住单集接口的签名单位是秒：
// 参数从"分钟"改成"秒"时最容易漏掉某个调用方，2 分钟被当成 2 秒/2 小时都是事故。
// 入口已收进 PlayURL 内部（配置只读一次），断言口径不变。
func TestPlayURLSignsTrialWindowInSeconds(t *testing.T) {
	repo := paywallOn()
	repo.settings["trysee_minutes"] = 2
	repo.episodeURL = "https://play.example.com/101/1.m3u8"
	info, err := newGateSvc(repo).PlayURL(context.Background(), 0, 101, 1, 1)
	if err != nil {
		t.Fatalf("PlayURL 出错: %v", err)
	}
	if expire, want := signedExpire(t, info.URL), gateNow.Add(150*time.Second).Unix(); expire != want {
		t.Fatalf("120 秒试看的签名过期时间 = %d，期望 %d（120 秒 + 30 秒余量）", expire, want)
	}
}

// TestResolveTrySeePriority 钉住试看窗口的唯一口径：返回值是**秒**，两个全局来源
// 各自换算正确，且 `trysee_minutes` 优先于 `cdn_trysee_minutes`。
func TestResolveTrySeePriority(t *testing.T) {
	cases := []struct {
		name     string
		settings map[string]int
		want     int
	}{
		{"trysee 优先于 cdn 并换算成秒", map[string]int{"trysee_minutes": 6, "cdn_trysee_minutes": 3}, 360},
		{"只有 cdn 值", map[string]int{"cdn_trysee_minutes": 3}, 180},
		{"都没配", map[string]int{"paywall_enabled": 1}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &gateRepo{settings: c.settings}
			if got := newGateSvc(repo).resolveTrySee(context.Background()); got != c.want {
				t.Fatalf("试看窗口 = %d 秒，期望 %d", got, c.want)
			}
		})
	}
}

// TestDecidePlayWithoutCDNUsesClientOnlyTrial 钉住"没接 CDN 也能试看"这条降级模式。
//
// 窗口照给、地址照发（未签名），执行端变成客户端自己到点停播——抓包能绕过，
// 这是后台「试看分钟数」提示里写明的取舍；接上 CDN 才由签名兜底。
// 这条用例的存在是为了防止有人"顺手"把无 CDN 的试看也关掉：
// 那会让所有直链部署（签不了名的源）彻底没有试看，而不是变得更安全。
func TestDecidePlayWithoutCDNUsesClientOnlyTrial(t *testing.T) {
	repo := &gateRepo{
		settings: map[string]int{"paywall_enabled": 1, "trysee_minutes": 6},
	}
	got, err := newGateSvc(repo).DecidePlay(context.Background(), 0, 101, episodes(1))
	if err != nil {
		t.Fatalf("DecidePlay 出错: %v", err)
	}
	if !got[0].Locked {
		t.Fatal("只给试看时这一集仍是锁着的")
	}
	// CDN 没开：sign 原样返回，地址就是源地址（客户端据此起播，到点自己停）
	if want := "https://play.example.com/e1.m3u8"; got[0].URL != want {
		t.Fatalf("无 CDN 时试看地址 = %q，期望原始地址 %q", got[0].URL, want)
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

// TestPlayURLUsesTrialWindow 保证单集接口与详情页共用同一个试看口径（秒）。
func TestPlayURLUsesTrialWindow(t *testing.T) {
	repo := paywallOn()
	repo.settings["trysee_minutes"] = 2
	repo.episodeURL = "https://play.example.com/e1.m3u8"
	info, err := newGateSvc(repo).PlayURL(context.Background(), 0, 101, 1, 1)
	if err != nil {
		t.Fatalf("PlayURL 出错: %v", err)
	}
	if info.TrySeeSecs != 120 {
		t.Fatalf("试看秒数 = %d，期望全局 2 分钟换算出的 120", info.TrySeeSecs)
	}
	if !info.Locked {
		t.Fatal("未解锁的集必须标 locked")
	}
	// 签名窗口与下发秒数必须对齐：120 秒试看 + 30 秒余量 = 150 秒
	if expire := signedExpire(t, info.URL); expire != gateNow.Add(150*time.Second).Unix() {
		t.Fatalf("试看地址过期时间 = %d，期望 120 秒窗口 + 30 秒余量", expire)
	}
}

// TestTrySeeGateMemberIsNotBlocked 会员点付费集不该被判"需解锁"。
//
// 旧实现只看 setting 里的试看秒数，会员照样拿到 status=1：播放器先正常起播，
// 到试看秒数被 applyTrySeeGate 拦下并提示"开通会员"——会员本人。
func TestTrySeeGateMemberIsNotBlocked(t *testing.T) {
	repo := paywallOn()
	repo.vip = true
	repo.settings["trysee_minutes"] = 6
	got, err := newGateSvc(repo).TrySeeGate(context.Background(), 7, 101, 1)
	if err != nil {
		t.Fatalf("TrySeeGate 出错: %v", err)
	}
	if got.Blocked {
		t.Fatal("会员不该被判需解锁")
	}
	if got.TrySeeSeconds != 0 {
		t.Fatalf("会员不该带试看窗口，实际 %d 秒", got.TrySeeSeconds)
	}
}

// TestTrySeeGateUnlockedEpisodeIsNotBlocked 已购的集不该要求再买一次。
//
// 这条是 client_ops 丢掉 nid 的直接后果：丢掉集号就只能回答"这部剧要不要钱"，
// 买过第 2 集的账号再看第 2 集还是 status=1。
func TestTrySeeGateUnlockedEpisodeIsNotBlocked(t *testing.T) {
	repo := paywallOn()
	repo.unlocked = []int{2}
	repo.settings["trysee_minutes"] = 6
	svc := newGateSvc(repo)

	bought, err := svc.TrySeeGate(context.Background(), 7, 101, 2)
	if err != nil {
		t.Fatalf("TrySeeGate 出错: %v", err)
	}
	if bought.Blocked {
		t.Fatal("已购的集不该再要求解锁")
	}

	other, err := svc.TrySeeGate(context.Background(), 7, 101, 3)
	if err != nil {
		t.Fatalf("TrySeeGate 出错: %v", err)
	}
	if !other.Blocked || other.TrySeeSeconds != 360 {
		t.Fatalf("没买的集应仍需解锁且带 360 秒试看，实际 %+v", other)
	}
}

// TestTrySeeGateGuestGetsWindow 游客不写 401：试看本来就是给未登录用户看的。
func TestTrySeeGateGuestGetsWindow(t *testing.T) {
	repo := paywallOn()
	repo.settings["trysee_minutes"] = 10 // 10 分钟 → 600 秒
	got, err := newGateSvc(repo).TrySeeGate(context.Background(), 0, 101, 1)
	if err != nil {
		t.Fatalf("TrySeeGate 出错: %v", err)
	}
	if !got.Blocked {
		t.Fatal("游客看付费集必须判需解锁")
	}
	if got.TrySeeSeconds != 600 {
		t.Fatalf("试看窗口 = %d 秒，期望全局 10 分钟换算出的 600", got.TrySeeSeconds)
	}
	if !got.MemberEnabled || !got.AdEnabled {
		t.Fatalf("能力位应跟随配置（会员、广告默认开），实际 %+v", got)
	}
	if got.PointsPrice != 0 {
		t.Fatalf("没配价时单价应为 0，实际 %d", got.PointsPrice)
	}
}

// TestTrySeeGatePaywallOff 付费墙关着：与 DecidePlay 同口径，不拦也不查库。
func TestTrySeeGatePaywallOff(t *testing.T) {
	repo := &gateRepo{settings: map[string]int{"paywall_enabled": 0, "trysee_minutes": 6}}
	got, err := newGateSvc(repo).TrySeeGate(context.Background(), 9, 101, 1)
	if err != nil {
		t.Fatalf("TrySeeGate 出错: %v", err)
	}
	if got.Blocked {
		t.Fatal("付费墙关闭时不该判需解锁")
	}
	if repo.unlockedCalls != 0 || repo.profileCalls != 0 {
		t.Fatalf("付费墙关闭不该查库：解锁 %d 次 / 会员 %d 次", repo.unlockedCalls, repo.profileCalls)
	}
}

// TestTrySeeGateNoOutletFreesEpisode 三个解锁出口全没配时按放行处理。
//
// 锁住之后播放浮层上一个按钮都没有，用户唯一出路是退出——那是把人关在门外，
// 不是付费墙。能力位必须如实为 0，标志位让 handler 留一条 Warn。
func TestTrySeeGateNoOutletFreesEpisode(t *testing.T) {
	repo := paywallOn()
	repo.settings["trysee_minutes"] = 10
	repo.settings["member_enabled"] = 0
	repo.settings["ad_enabled"] = 0
	got, err := newGateSvc(repo).TrySeeGate(context.Background(), 0, 101, 1)
	if err != nil {
		t.Fatalf("TrySeeGate 出错: %v", err)
	}
	if got.Blocked {
		t.Fatal("三个出口都没配时锁住没有意义，应按放行处理")
	}
	if !got.FreedByNoOutlet {
		t.Fatal("放行是因为没有出口，必须置 FreedByNoOutlet 以便留痕")
	}
	if got.MemberEnabled || got.AdEnabled || got.PointsPrice != 0 {
		t.Fatalf("出口都没配，能力位应全为 0，实际 %+v", got)
	}
}

// TestTrySeeGateWithoutCDNStillGivesWindow 没接 CDN 也要给窗口（客户端到点停播）。
//
// 两层里这一层是体验层：CDN 那层是防"抓包"，客户端这层是防"看到一半被 403"。
// 没有 CDN 时只剩体验层，窗口不能因此变 0——否则等于把试看这功能删了。
func TestTrySeeGateWithoutCDNStillGivesWindow(t *testing.T) {
	repo := &gateRepo{settings: map[string]int{"paywall_enabled": 1, "trysee_minutes": 6}}
	got, err := newGateSvc(repo).TrySeeGate(context.Background(), 0, 101, 1)
	if err != nil {
		t.Fatalf("TrySeeGate 出错: %v", err)
	}
	if !got.Blocked {
		t.Fatal("未解锁的集仍是要解锁的")
	}
	if got.TrySeeSeconds != 360 {
		t.Fatalf("无 CDN 时试看窗口 = %d 秒，期望 360（客户端截断）", got.TrySeeSeconds)
	}
}
