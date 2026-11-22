package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// fakeHome 记录调用参数并返回固定数据。
type fakeHome struct {
	lastSlot         home.Slot
	lastCategory     int
	lastLinkCategory int
	blocks           []home.Block
	banners          []home.Banner
	links            []home.Link
	settings         map[string]string
}

func (f *fakeHome) Banners(_ context.Context, categoryID int) ([]home.Banner, error) {
	f.lastCategory = categoryID
	return f.banners, nil
}

func (f *fakeHome) Blocks(_ context.Context, slot home.Slot, categoryID, _ int) ([]home.Block, error) {
	f.lastSlot = slot
	f.lastCategory = categoryID
	return f.blocks, nil
}

func (f *fakeHome) Links(_ context.Context, categoryID int) ([]home.Link, error) {
	f.lastLinkCategory = categoryID
	return f.links, nil
}

func (f *fakeHome) Settings(context.Context) (map[string]string, error) { return f.settings, nil }

// HomeCategories 供 startup 拼短剧分类树；测试里给空即可，
// 分类组装逻辑在 service 层另有覆盖。
func (f *fakeHome) HomeCategories(context.Context) ([]home.CategoryNode, error) { return nil, nil }

func newHomeServer(f *fakeHome) http.Handler {
	d := transport.NewDispatcher()
	NewHome(service.NewHomeService(f)).Register(d)
	return d
}

func homeRequest(t *testing.T, h http.Handler, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var env struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应不是 JSON: %v (%s)", err, rec.Body.String())
	}
	var data map[string]any
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &data); err != nil {
			// data 可能是数组或标量，这里只关心对象形态的用例
			data = nil
		}
	}
	return env.Code, data
}

func TestBannerPassesCategoryFilter(t *testing.T) {
	f := &fakeHome{banners: []home.Banner{{ID: 1, Title: "轮播一", Pic: "a.jpg", VodID: 3}}}
	h := newHomeServer(f)

	code, data := homeRequest(t, h, "/api/v1.main/banner?type_id=7")
	if code != 200 {
		t.Fatalf("code 应为 200，实际 %d", code)
	}
	if f.lastCategory != 7 {
		t.Fatalf("type_id 未透传，实际 %d", f.lastCategory)
	}
	list, _ := data["list"].([]any)
	if len(list) != 1 {
		t.Fatalf("期望 1 条轮播，实际 %d", len(list))
	}
	item, _ := list[0].(map[string]any)
	if item["vod_id"].(float64) != 3 || item["title"].(string) != "轮播一" {
		t.Fatalf("轮播字段不符: %#v", item)
	}
}

func TestCategoryReturnsBlocksWithVods(t *testing.T) {
	f := &fakeHome{blocks: []home.Block{{
		ID: 9, Title: "热播", Layout: "row",
		Vods: []vod.Item{{ID: 5, Name: "谷雨", Category: "甜宠"}},
	}}}
	h := newHomeServer(f)

	code, data := homeRequest(t, h, "/api/v1.main/category")
	if code != 200 {
		t.Fatalf("code 应为 200，实际 %d", code)
	}
	if f.lastSlot != home.SlotHome {
		t.Fatalf("首页专区应使用 home 位，实际 %q", f.lastSlot)
	}
	list, _ := data["list"].([]any)
	block, _ := list[0].(map[string]any)
	vods, _ := block["vods"].([]any)
	if len(vods) != 1 {
		t.Fatalf("专区应带 1 部影片，实际 %d", len(vods))
	}
}

func TestSpotlightPassesCategoryFilter(t *testing.T) {
	f := &fakeHome{blocks: []home.Block{
		{Title: "全局精选", CategoryID: 0},
		{Title: "分类精选", CategoryID: 7},
	}}
	h := newHomeServer(f)

	_, data := homeRequest(t, h, "/api/v1.main/featured?type_id=7")
	if data["title"] != "分类精选" {
		t.Fatalf("分类 Tab 应优先用分类自己的卡片位: %#v", data)
	}
	if f.lastCategory != 7 {
		t.Fatalf("featured 的 type_id 未透传到专区查询，实际 %d", f.lastCategory)
	}
}

func TestLinksPassesCategoryFilter(t *testing.T) {
	f := &fakeHome{}
	h := newHomeServer(f)

	if code, _ := homeRequest(t, h, "/api/v1.main/links?type_id=7"); code != 200 {
		t.Fatalf("code 应为 200，实际 %d", code)
	}
	if f.lastLinkCategory != 7 {
		t.Fatalf("links 的 type_id 未透传，实际 %d", f.lastLinkCategory)
	}
}

func TestSpotlightFallsBackToDefaultTitle(t *testing.T) {
	h := newHomeServer(&fakeHome{}) // 该 slot 没有可用组

	code, data := homeRequest(t, h, "/api/v1.main/hot")
	if code != 200 {
		t.Fatalf("空卡片位不应报错，实际 code=%d", code)
	}
	if data["title"] != "热度榜" {
		t.Fatalf("应回退到默认标题，实际 %v", data["title"])
	}
	if vods, _ := data["vods"].([]any); len(vods) != 0 {
		t.Fatalf("空卡片位应返回空数组，实际 %d 条", len(vods))
	}
}

func TestSpotlightUsesConfiguredTitle(t *testing.T) {
	f := &fakeHome{blocks: []home.Block{{Title: "本周必看", Subtitle: "编辑推荐"}}}
	h := newHomeServer(f)

	_, data := homeRequest(t, h, "/api/v1.main/featured")
	if data["title"] != "本周必看" || data["subtitle"] != "编辑推荐" {
		t.Fatalf("应使用运营配置的标题: %#v", data)
	}
	if f.lastSlot != home.SlotFeatured {
		t.Fatalf("featured 应使用 featured 位，实际 %q", f.lastSlot)
	}
}

func TestStartupMapsToClientContract(t *testing.T) {
	f := &fakeHome{settings: map[string]string{
		"app_theme_ui": "3", "app_force_login": "1", "member_enabled": "0",
		"login_modes": `["device"]`, "collect_concurrency": "4",
	}}
	h := newHomeServer(f)

	code, data := homeRequest(t, h, "/api/v1.main/startup")
	if code != 200 {
		t.Fatalf("code 应为 200，实际 %d", code)
	}
	// 客户端字段名与后台键名不同，必须由服务端显式映射
	if data["app_theme_ui"] != "3" {
		t.Fatalf("app_theme_ui 未下发: %#v", data["app_theme_ui"])
	}
	if data["force_login"] != "1" {
		t.Fatalf("app_force_login 应映射成 force_login: %#v", data["force_login"])
	}
	// 旧客户端的会员售卖开关已下线：新客户端只看 member_enabled，避免两个开关打架
	for _, retired := range []string{
		"app_cc_fd_jc", "app_home_ads", "vip_close_ad",
		"app_user_adurl", "vip_purchase", "online_recharge",
	} {
		if _, ok := data[retired]; ok {
			t.Fatalf("%s 已下线，不应再下发: %#v", retired, data[retired])
		}
	}
	// JSON 解码后数字是 float64；轮播条数等死键已随客户端契约清理
	if _, ok := data["banner_limit"]; ok {
		t.Fatalf("banner_limit 已下线，不应再下发: %#v", data["banner_limit"])
	}
	modes, _ := data["login_modes"].([]any)
	if len(modes) != 1 || modes[0] != "device" {
		t.Fatalf("login_modes 应解析成数组: %#v", data["login_modes"])
	}
}

func TestLinksShape(t *testing.T) {
	f := &fakeHome{links: []home.Link{{Title: "排行榜", TargetType: "url", URL: "https://x"}}}
	h := newHomeServer(f)

	_, data := homeRequest(t, h, "/api/v1.main/links")
	list, _ := data["list"].([]any)
	if len(list) != 1 {
		t.Fatalf("期望 1 条入口，实际 %d", len(list))
	}
	item, _ := list[0].(map[string]any)
	if item["target_type"] != "url" || item["url"] != "https://x" {
		t.Fatalf("入口字段不符: %#v", item)
	}
}

// PayChannels 供 StartupPayload 使用；测试里不需要真实渠道。
func (f *fakeHome) PayChannels(context.Context) ([]map[string]string, error) {
	return nil, nil
}
