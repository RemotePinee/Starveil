package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/service"
)

// fakeTrySeeRepo 只实现试看接口需要的两件事：读配置与按片价。
//
// 嵌入 nil 的 AccountRepo：其余方法被调到会 panic，正好暴露"试看接口偷偷多了依赖"。
type fakeTrySeeRepo struct {
	service.AccountRepo
	vodPrice int
	settings map[string]int
}

func (f *fakeTrySeeRepo) SettingInt(_ context.Context, key string, def int) (int, error) {
	if v, ok := f.settings[key]; ok {
		return v, nil
	}
	return def, nil
}

func (f *fakeTrySeeRepo) EpisodePricePoints(context.Context, int) (int, error) {
	return f.vodPrice, nil
}

// fakeTrySeeWindow 是试看窗口的来源（内容仓库侧）。
type fakeTrySeeWindow struct {
	service.ClientContentRepo
	seconds int
	needPay bool
}

func (f *fakeTrySeeWindow) TrySee(context.Context, int) (int, bool, error) {
	return f.seconds, f.needPay, nil
}

// newTrySeeHandler 装配一个只跑 trySee 的处理器。
func newTrySeeHandler(vodPrice, seconds int, needPay bool, settings map[string]int) *ClientContent {
	accounts := NewAccount(service.NewAccountService(
		&fakeTrySeeRepo{vodPrice: vodPrice, settings: settings}, nil, nil))
	content := service.NewClientContentService(
		&fakeTrySeeWindow{seconds: seconds, needPay: needPay}, nil)
	return NewClientContent(accounts, content)
}

// trySeeData 请求接口并把 data 解成"线上键 -> 值"的表。
//
// 断言落在原始 JSON 上而不是 DTO 上：struct tag 写错时"编码再解码"看不出来，
// 而客户端的 @SerialName 只认线上那个键。
func trySeeData(t *testing.T, h *ClientContent) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/icciu_api.php/v1.user/checkVodTrySee?vod_id=7", nil)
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

// TestTrySeeCarriesPriceAndCapabilities 是 N6 的主用例：
// 单价与四个能力位都必须真的下发，价是 0 时 can_points 必须是明确的 0。
func TestTrySeeCarriesPriceAndCapabilities(t *testing.T) {
	cases := []struct {
		name     string
		vodPrice int
		settings map[string]int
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
			data := trySeeData(t, newTrySeeHandler(c.vodPrice, 90, true, c.settings))
			if got := numOf(t, data, "status"); got != 1 {
				t.Fatalf("status 应为 1（需解锁），实际 %d", got)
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

// TestTrySeeFreeEpisodeSendsNoCapabilities 免费集（status=0）不下发能力位：
// 客户端没有解锁入口可画，发了反而可能多渲染一个点了没用的入口。
func TestTrySeeFreeEpisodeSendsNoCapabilities(t *testing.T) {
	data := trySeeData(t, newTrySeeHandler(80, 0, false, map[string]int{"episode_points": 80}))
	if got := numOf(t, data, "status"); got != 0 {
		t.Fatalf("免费集 status 应为 0，实际 %d", got)
	}
	for _, key := range []string{"can_points", "can_vip", "can_ad"} {
		if got := numOf(t, data, key); got != -1 {
			t.Fatalf("免费集 %s 应为 null，实际 %d", key, got)
		}
	}
}
