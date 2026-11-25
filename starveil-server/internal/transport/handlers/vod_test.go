package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// fakeReader 记录收到的过滤条件，返回固定数据。
type fakeReader struct {
	listFilter vod.Filter
	items      []vod.Item
	total      int
	detail     vod.Detail
	err        error
}

func (f *fakeReader) List(_ context.Context, filter vod.Filter) ([]vod.Item, int, error) {
	f.listFilter = filter
	if f.err != nil {
		return nil, 0, f.err
	}
	return f.items, f.total, nil
}

func (f *fakeReader) Detail(_ context.Context, _ int, _ int) (vod.Detail, error) {
	if f.err != nil {
		return vod.Detail{}, f.err
	}
	return f.detail, nil
}

func (f *fakeReader) Categories(context.Context) ([]vod.Category, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []vod.Category{{ID: 3, Name: "短剧"}, {ID: 4, Name: "电影", ParentID: 3}}, nil
}

// CategoryFacets 给空实现：handler 只关心 extend 的序列化形状（四维全空出 null），
// 合并逻辑在 service 层，这里返回空分布即可。
func (f *fakeReader) CategoryFacets(context.Context) (map[int]vod.CategoryExtend, error) {
	return nil, nil
}

func newTestServer(t *testing.T, reader *fakeReader) http.Handler {
	t.Helper()
	d := transport.NewDispatcher()
	NewVod(nil, service.NewVodService(reader), nil).Register(d)
	return d
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) transport.Envelope {
	t.Helper()
	var env transport.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应不是 JSON: %v (%s)", err, rec.Body.String())
	}
	return env
}

func TestListMapsQueryAndPageShape(t *testing.T) {
	reader := &fakeReader{
		items: []vod.Item{{ID: 7, Name: "谷雨", CategoryID: 3, Category: "短剧"}},
		total: 42,
	}
	srv := newTestServer(t, reader)

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1.vod?type=3&page=2&limit=10&wd=%E8%B0%B7&by=hits&type_ids=25,26,abc", nil))

	env := decode(t, rec)
	if env.Code != int(200) {
		t.Fatalf("code 应为 200，实际 %d（msg=%s）", env.Code, env.Msg)
	}
	data, _ := json.Marshal(env.Data)
	var page struct {
		Total int `json:"total"`
		Page  int `json:"page"`
		Limit int `json:"limit"`
		List  []struct {
			ID       int    `json:"vod_id"`
			Name     string `json:"vod_name"`
			TypeName string `json:"type_name"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("分页壳字段不符: %v (%s)", err, data)
	}
	if page.Total != 42 || page.Page != 2 || page.Limit != 10 || len(page.List) != 1 {
		t.Fatalf("分页字段不符: %+v", page)
	}
	if page.List[0].ID != 7 || page.List[0].TypeName != "短剧" {
		t.Fatalf("条目字段不符: %+v", page.List[0])
	}

	// 过滤条件要按契约落到 domain.Filter 上。
	got := reader.listFilter
	if got.CategoryID != 3 || got.Keyword != "谷" || got.Order != vod.OrderHits {
		t.Fatalf("过滤条件映射不符: %+v", got)
	}
	if len(got.TypeIDs) != 2 || got.TypeIDs[0] != 25 || got.TypeIDs[1] != 26 {
		t.Fatalf("type_ids 解析不符: %+v", got.TypeIDs)
	}
}

func TestDetailNotFound(t *testing.T) {
	srv := newTestServer(t, &fakeReader{err: mysql.ErrNotFound})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1.vod/detail?vod_id=9", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("找不到详情应回 404，实际 %d", rec.Code)
	}
	if env := decode(t, rec); env.Code != 404 || env.Data != nil {
		t.Fatalf("错误壳不符: %+v", env)
	}
}

func TestTypesReturnsList(t *testing.T) {
	srv := newTestServer(t, &fakeReader{})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1.vod/types", nil))

	env := decode(t, rec)
	data, _ := json.Marshal(env.Data)
	// 客户端 VodTypeDto 需要 type_pid（父子层级）与 extend（地区/年份/题材筛选维度）。
	// 补齐后即使 extend 为空也要显式出 null：客户端用可空类型接，缺键与 null 等价，
	// 但少出 type_pid 会让层级关系退化成全部平级。
	want := `{"list":[{"extend":null,"type_id":3,"type_name":"短剧","type_pid":0},` +
		`{"extend":null,"type_id":4,"type_name":"电影","type_pid":3}]}`
	if string(data) != want {
		t.Fatalf("分类响应不符:\n got=%s\nwant=%s", data, want)
	}
}

// fakeFilterType 固定回一组过滤分类 id，用来验证排除逻辑。
type fakeFilterType struct{ ids []int }

func (f fakeFilterType) FilterTypeIDs(context.Context) ([]int, error) { return f.ids, nil }

// newFilterServer 与 newTestServer 相同，只是额外注入过滤分类。
func newFilterServer(t *testing.T, reader *fakeReader, ids []int) http.Handler {
	t.Helper()
	d := transport.NewDispatcher()
	h := NewVod(nil, service.NewVodService(reader), nil)
	h.SetFilterType(fakeFilterType{ids: ids})
	h.Register(d)
	return d
}

// 过滤分类不能出现在分类树里：顶部分类、筛选页、Web 分类列表都读这一个接口。
//
// 顺带覆盖「父分类连带子分类」：fake 里 4 是 3 的子分类，传 3 时两级都不下发——
// 运营把过滤分类配成父分类时，子分类的片子同样不可见。
func TestTypesHidesFilterCategories(t *testing.T) {
	cases := []struct {
		ids  []int
		want string
	}{
		{[]int{4}, `{"list":[{"extend":null,"type_id":3,"type_name":"短剧","type_pid":0}]}`},
		{[]int{3}, `{"list":[]}`},
		// 多个过滤分类：逗号分隔的那条配置要整组生效。
		{[]int{3, 4}, `{"list":[]}`},
	}
	for _, tc := range cases {
		srv := newFilterServer(t, &fakeReader{}, tc.ids)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1.vod/types", nil))

		data, _ := json.Marshal(decode(t, rec).Data)
		if string(data) != tc.want {
			t.Fatalf("过滤分类 %v 的分类树不符:\n got=%s\nwant=%s", tc.ids, data, tc.want)
		}
	}
}

// 片库列表默认排除过滤分类；显式点名其中某个时不排除它——首页预告模块靠这条拿数据。
//
// 「点名」包括 type 与 type_ids 两种写法：客户端分类页一级选父分类时下发的是
// type_ids，漏掉它会让预告模块在那种入口下永远空列表。
//
// 多分类时只放行被点名的那个：点一个不等于整个过滤集合都放行。
func TestListExcludesFilterCategories(t *testing.T) {
	reader := &fakeReader{}
	srv := newFilterServer(t, reader, []int{3, 4})

	fetch := func(query string) []int {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1.vod"+query, nil))
		return reader.listFilter.ExcludeCategoryIDs
	}

	if got := fetch(""); len(got) != 2 || got[0] != 3 || got[1] != 4 {
		t.Fatalf("默认列表应排除 3 和 4，实际 %+v", got)
	}
	if got := fetch("?type=4"); len(got) != 1 || got[0] != 3 {
		t.Fatalf("点名 4 时只该排除 3，实际 %+v", got)
	}
	if got := fetch("?type_ids=3,4"); len(got) != 0 {
		t.Fatalf("type_ids 点名两个分类时都不该排除，实际 %+v", got)
	}
}

func TestDetailIncludesBannerAndSlideImages(t *testing.T) {
	reader := &fakeReader{
		detail: vod.Detail{
			Item: vod.Item{
				ID:       44277,
				Name:     "爱在无尽夏",
				Poster:   "https://cdn.example.com/poster.jpg",
				Backdrop: "https://cdn.example.com/backdrop.jpg",
			},
			BannerPic: "https://cdn.example.com/banner.jpg",
		},
	}
	srv := newTestServer(t, reader)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1.vod/detail?vod_id=44277", nil))

	env := decode(t, rec)
	if env.Code != 200 {
		t.Fatalf("code 应为 200，实际 %d", env.Code)
	}
	raw, _ := json.Marshal(env.Data)
	var got struct {
		VodPic       string `json:"vod_pic"`
		VodPicSlide  string `json:"vod_pic_slide"`
		VodPicBanner string `json:"vod_pic_banner"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("详情解析失败: %v (%s)", err, raw)
	}
	if got.VodPicSlide != "https://cdn.example.com/backdrop.jpg" ||
		got.VodPicBanner != "https://cdn.example.com/banner.jpg" ||
		got.VodPic != "https://cdn.example.com/poster.jpg" {
		t.Fatalf("详情图字段不符: %+v", got)
	}
}
