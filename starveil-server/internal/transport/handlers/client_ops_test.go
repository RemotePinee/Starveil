package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/service"
)

// fakeTrySeeRepo 只实现试看判定需要的三件事：读配置、影片级试看窗口、按片价。
//
// 嵌入 nil 的 AccountRepo：其余方法被调到会 panic，正好暴露"试看接口偷偷多了依赖"。
// 游客路径不查会员/解锁记录，所以这里不实现它们是有意的。
type fakeTrySeeRepo struct {
	service.AccountRepo
	vodPrice  int
	vodTrySee int
	settings  map[string]int
	strs      map[string]string
}

func (f *fakeTrySeeRepo) SettingInt(_ context.Context, key string, def int) (int, error) {
	if v, ok := f.settings[key]; ok {
		return v, nil
	}
	return def, nil
}

func (f *fakeTrySeeRepo) SettingString(_ context.Context, key, def string) (string, error) {
	if v, ok := f.strs[key]; ok {
		return v, nil
	}
	return def, nil
}

func (f *fakeTrySeeRepo) TrySeeSeconds(context.Context, int) (int, error) { return f.vodTrySee, nil }

func (f *fakeTrySeeRepo) EpisodePricePoints(context.Context, int) (int, error) {
	return f.vodPrice, nil
}

// fakeTrySeeWindow 只为满足 ClientContentService 的构造：试看判定已经整体
// 挪到 AccountService（与详情页同一套 playRule），内容仓库不再参与。
type fakeTrySeeWindow struct {
	service.ClientContentRepo
}

// newTrySeeHandler 装配一个只跑 trySee 的处理器。
func newTrySeeHandler(vodPrice, vodTrySee int, settings map[string]int, strs map[string]string) *ClientContent {
	accounts := NewAccount(service.NewAccountService(
		&fakeTrySeeRepo{vodPrice: vodPrice, vodTrySee: vodTrySee, settings: settings, strs: strs},
		nil, nil))
	return NewClientContent(accounts, service.NewClientContentService(&fakeTrySeeWindow{}, nil))
}

// trySeeData 请求接口并把 data 解成"线上键 -> 值"的表。
//
// 断言落在原始 JSON 上而不是 DTO 上：struct tag 写错时"编码再解码"看不出来，
// 而客户端的 @SerialName 只认线上那个键。
func trySeeData(t *testing.T, h *ClientContent) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	// nid 是集号：判定按集成立（买没买这一集），缺了它只能回答"这部剧要不要钱"
	req := httptest.NewRequest(http.MethodGet, "/icciu_api.php/v1.user/checkVodTrySee?vod_id=7&nid=1", nil)
	h.trySee(rec, req)
	env := decode(t, rec)
	raw, err := json.Marshal(env.Data)
	if err != nil {
		t.Fatalf("data 不可序列化: %v", err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("data 不是对象: %v (%s)", err, raw)
	}
	return data
}

// numOf 读一个数字字段；键不存在或值为 null 时返回 -1，
// 用来区分"服务端没说（null）"与"服务端说 0"。
func numOf(t *testing.T, data map[string]any, key string) int {
	t.Helper()
	v, ok := data[key]
	if !ok || v == nil {
		return -1
	}
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("%s 不是数字: %#v", key, v)
	}
	return int(f)
}

// signedCDN 是"付费墙开着、CDN 签名可用"的配置：试看窗口成立的前提。
func signedCDN(extra map[string]int) (map[string]int, map[string]string) {
	settings := map[string]int{"paywall_enabled": 1, "cdn_enabled": 1}
	for k, v := range extra {
		settings[k] = v
	}
	return settings, map[string]string{"cdn_sign_key": "k"}
}

// TestTrySeeCarriesPriceAndCapabilities 是 N6 的主用例：
// 单价与四个能力位都必须真的下发，价是 0 时 can_points 必须是明确的 0。
func TestTrySeeCarriesPriceAndCapabilities(t *testing.T) {
	cases := []struct {
		name     string
		vodPrice int
		extra    map[string]int
		// 依次是 points_price / can_points / can_vip / can_ad
		want [4]int
	}{
		{"按片定价", 80, map[string]int{"episode_points": 50, "member_enabled": 1, "ad_enabled": 1},
			[4]int{80, 1, 1, 1}},
		{"没配按片价回落全局", 0, map[string]int{"episode_points": 50},
			[4]int{50, 1, 1, 1}},
		{"全局也没配价", 0, map[string]int{"episode_points": 0},
			[4]int{0, 0, 1, 1}},
		{"会员与广告开关都关", 50, map[string]int{"member_enabled": 0, "ad_enabled": 0},
			[4]int{50, 1, 0, 0}},
	}
	keys := []string{"points_price", "can_points", "can_vip", "can_ad"}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			settings, strs := signedCDN(c.extra)
			data := trySeeData(t, newTrySeeHandler(c.vodPrice, 90, settings, strs))
			if got := numOf(t, data, "status"); got != 1 {
				t.Fatalf("status 应为 1（需解锁），实际 %d", got)
			}
			// 试看窗口与签名的秒数是同一份口径：影片级 90 秒原样下发
			if got := numOf(t, data, "trysee_seconds"); got != 90 {
				t.Fatalf("trysee_seconds = %d，期望影片级的 90", got)
			}
			for i, key := range keys {
				if got := numOf(t, data, key); got != c.want[i] {
					t.Fatalf("%s = %d，期望 %d", key, got, c.want[i])
				}
			}
			// member_enabled 与 can_vip 同源：一个说"会员体系开着"、一个说"会员按钮可用"，
			// 两者不同值会让客户端按不同字段得出相反的结论。
			if got := numOf(t, data, "member_enabled"); got != c.want[2] {
				t.Fatalf("member_enabled = %d，应与 can_vip 同值 %d", got, c.want[2])
			}
		})
	}
}

// TestTrySeeFreeEpisodeSendsNoCapabilities 不需要解锁的集（status=0）不下发能力位：
// 客户端没有解锁入口可画，发了反而可能多渲染一个点了没用的入口。
func TestTrySeeFreeEpisodeSendsNoCapabilities(t *testing.T) {
	// 付费墙关闭：与详情页同口径，任何片子都不再判定解锁
	data := trySeeData(t, newTrySeeHandler(80, 90, map[string]int{"paywall_enabled": 0, "episode_points": 80}, nil))
	if got := numOf(t, data, "status"); got != 0 {
		t.Fatalf("付费墙关闭时 status 应为 0，实际 %d", got)
	}
	for _, key := range []string{"can_points", "can_vip", "can_ad"} {
		if got := numOf(t, data, key); got != -1 {
			t.Fatalf("免费集 %s 应为 null，实际 %d", key, got)
		}
	}
}

// TestTrySeeWithoutCDNStillGivesWindow 没接 CDN 时窗口照发：执行端是客户端。
//
// 这条是"两层"里的体验层——CDN 那层负责防抓包，这层负责让播放器在正确时刻停。
// 无 CDN 的部署（直链源签不了名）不该因此失去试看。
func TestTrySeeWithoutCDNStillGivesWindow(t *testing.T) {
	// 付费墙开着、配了 6 分钟试看，但 cdn_enabled 没配（= 关）
	data := trySeeData(t, newTrySeeHandler(0, 0,
		map[string]int{"paywall_enabled": 1, "trysee_minutes": 6}, nil))
	if got := numOf(t, data, "status"); got != 1 {
		t.Fatalf("未解锁的集 status 应为 1，实际 %d", got)
	}
	if got := numOf(t, data, "trysee_seconds"); got != 360 {
		t.Fatalf("无 CDN 时 trysee_seconds = %d，期望 360（客户端截断）", got)
	}
}

// TestTrySeeWithoutEpisodeRejects 集号缺失按参数错误拒绝，而不是当成整部剧判定：
// 丢掉集号只能回答"这部剧要不要钱"，已购用户会被要求再买一次。
func TestTrySeeWithoutEpisodeRejects(t *testing.T) {
	h := newTrySeeHandler(0, 0, map[string]int{"paywall_enabled": 1}, nil)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/icciu_api.php/v1.user/checkVodTrySee?vod_id=7", nil)
	h.trySee(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺 nid 应回 400，实际 %d", rec.Code)
	}
}
