package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// fakeGate 记录 handler 传下来的判定输入，并按预设返回结果。
type fakeGate struct {
	// paywall 是"开关打开吗"：关着时 handler 不该调 DecidePlay。
	paywall   bool
	decisions []service.PlayDecision
	err       error

	calls     int
	accountID int64
	vodID     int
	targets   []service.PlayTarget
}

func (f *fakeGate) PaywallOn(context.Context) bool { return f.paywall }

func (f *fakeGate) DecidePlay(_ context.Context, accountID int64, vodID int,
	targets []service.PlayTarget,
) ([]service.PlayDecision, error) {
	f.calls++
	f.accountID, f.vodID, f.targets = accountID, vodID, targets
	return f.decisions, f.err
}

// gateDetail 是两集的详情：两集都带原始地址，用来验证判定是否真的落到每一集上。
func gateDetail() vod.Detail {
	return vod.Detail{
		Item: vod.Item{ID: 101, Name: "流星花园"},
		Sources: []vod.Source{{
			Index: 1,
			From:  "hema",
			Episodes: []vod.Episode{
				{SourceIndex: 1, Number: 1, Title: "第1集", URL: "https://play.example.com/101/1.m3u8"},
				{SourceIndex: 1, Number: 2, Title: "第2集", URL: "https://play.example.com/101/2.m3u8"},
			},
		}},
	}
}

// newGateServer 装配详情路由；accounts 一律传 nil（按游客处理），
// 登录态的解析由 handlers/account 的测试负责。
func newGateServer(t *testing.T, gate PlayGate) http.Handler {
	t.Helper()
	d := transport.NewDispatcher()
	NewVod(nil, service.NewVodService(&fakeReader{detail: gateDetail()}), gate).Register(d)
	return d
}

// detailItem 请求详情并把 data 反解成 VodItem。
func detailItem(t *testing.T, srv http.Handler) dto.VodItem {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/icciu_api.php/v1.vod/detail?vod_id=101", nil))
	if env := decode(t, rec); env.Code != 200 {
		t.Fatalf("详情应成功，实际 %+v", env)
	}
	raw, err := json.Marshal(decode(t, rec).Data)
	if err != nil {
		t.Fatalf("data 不可序列化: %v", err)
	}
	var item dto.VodItem
	if err := json.Unmarshal(raw, &item); err != nil {
		t.Fatalf("data 不符 VodItem: %v (%s)", err, raw)
	}
	return item
}

func TestDetailAppliesGateDecisions(t *testing.T) {
	gate := &fakeGate{paywall: true, decisions: []service.PlayDecision{
		{URL: "https://cdn.example.com/101/1.m3u8?txTime=1&txSecret=x"},
		{Locked: true},
	}}
	item := detailItem(t, newGateServer(t, gate))

	if gate.calls != 1 || gate.vodID != 101 || gate.accountID != 0 {
		t.Fatalf("判定入参不符: calls=%d vod=%d account=%d", gate.calls, gate.vodID, gate.accountID)
	}
	if len(gate.targets) != 2 || gate.targets[1].Number != 2 ||
		gate.targets[1].URL != "https://play.example.com/101/2.m3u8" {
		t.Fatalf("拍平的集不对（应是原始地址 + 集号）: %+v", gate.targets)
	}

	src := item.PlayList[0]
	if src.URLCount != 2 || len(src.URLs) != 2 {
		t.Fatalf("集数不符: %+v", src)
	}
	if src.URLs[0].URL != "https://cdn.example.com/101/1.m3u8?txTime=1&txSecret=x" || src.URLs[0].Locked {
		t.Fatalf("已放开的集应出签名地址且不锁: %+v", src.URLs[0])
	}
	if src.URLs[1].URL != "" || !src.URLs[1].Locked {
		t.Fatalf("锁住的集应清空地址并标 locked: %+v", src.URLs[1])
	}
	if src.PlayerInfo.PlayLocked != "1" {
		t.Fatalf("线路里有锁住的集，play_locked 应为 \"1\"，实际 %q", src.PlayerInfo.PlayLocked)
	}
	// 判定成功就必须把 gate_degraded 留空（omitempty），否则客户端会误以为
	// 判定挂了而去重拉详情
	if item.GateDegraded {
		t.Fatal("判定成功时不该标 gate_degraded")
	}
}

func TestDetailPaywallOffKeepsRawURLs(t *testing.T) {
	// 开关关着：handler 连登录态都不解析，更不该调 DecidePlay
	gate := &fakeGate{paywall: false}
	item := detailItem(t, newGateServer(t, gate))

	if gate.calls != 0 {
		t.Fatalf("付费墙关闭时不该做判定，实际调用 %d 次", gate.calls)
	}

	src := item.PlayList[0]
	if src.URLs[0].URL != "https://play.example.com/101/1.m3u8" || src.URLs[0].Locked {
		t.Fatalf("付费墙关闭时地址应原样下发: %+v", src.URLs[0])
	}
	if src.PlayerInfo.PlayLocked != "0" || src.PlayerInfo.Hongguo != "0" {
		t.Fatalf("未锁时 play_locked 应为 \"0\": %+v", src.PlayerInfo)
	}
}

func TestDetailGateFailureLocksEverything(t *testing.T) {
	item := detailItem(t, newGateServer(t, &fakeGate{paywall: true, err: errors.New("库挂了")}))

	src := item.PlayList[0]
	for _, u := range src.URLs {
		if u.URL != "" || !u.Locked {
			t.Fatalf("判定失败必须按未解锁下发: %+v", u)
		}
	}
	if src.PlayerInfo.PlayLocked != "1" {
		t.Fatalf("全锁时 play_locked 应为 \"1\"，实际 %q", src.PlayerInfo.PlayLocked)
	}
	// 防白送的同时必须能区分"判定挂了"和"真的没买"：已付费用户看到前者会去投诉
	if !item.GateDegraded {
		t.Fatal("判定失败时 gate_degraded 必须为 true")
	}
}

func TestDetailWithoutGateKeepsRawURLs(t *testing.T) {
	// 未接支付 / 单测装配：不注入 gate 就完全不做判定
	item := detailItem(t, newGateServer(t, nil))

	if got := item.PlayList[0].URLs[1].URL; got != "https://play.example.com/101/2.m3u8" {
		t.Fatalf("没有 gate 时地址应原样下发，实际 %q", got)
	}
	if item.GateDegraded {
		t.Fatal("没有 gate 时谈不上判定失败，不该标 gate_degraded")
	}
}

// countHandler 只数 Error 条数：用来断言"装配漏传 gate"只喊一次。
type countHandler struct{ errors int }

func (c *countHandler) Enabled(context.Context, slog.Level) bool { return true }

func (c *countHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		c.errors++
	}
	return nil
}

func (c *countHandler) WithAttrs([]slog.Attr) slog.Handler { return c }

func (c *countHandler) WithGroup(string) slog.Handler { return c }

// TestDetailWithoutGateLogsOnce 是 N5 的兜底：gate 为 nil 时详情照常原样下发，
// 但必须留下一条能定位的 Error，且同一个处理器只留一条——详情页会被反复重拉，
// 逐请求刷屏反而把真正的错误淹掉。
func TestDetailWithoutGateLogsOnce(t *testing.T) {
	d := transport.NewDispatcher()
	NewVod(nil, service.NewVodService(&fakeReader{detail: gateDetail()}), nil).Register(d)
	counter := &countHandler{}
	logger := slog.New(counter)
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/icciu_api.php/v1.vod/detail?vod_id=101", nil)
		req = req.WithContext(applog.Into(req.Context(), logger))
		d.ServeHTTP(httptest.NewRecorder(), req)
	}
	if counter.errors != 1 {
		t.Fatalf("gate 为 nil 时 3 次请求只应打 1 条 Error，实际 %d 条", counter.errors)
	}
}

// TestDetailGateShortResultLocksEverything 挡住"判定结果条数对不上"的漏网：
// 结果按下标对齐，条数少了就会有集带着原始地址下发。
func TestDetailGateShortResultLocksEverything(t *testing.T) {
	item := detailItem(t, newGateServer(t, &fakeGate{
		paywall:   true,
		decisions: []service.PlayDecision{{URL: "https://cdn.example.com/only-one.m3u8"}},
	}))

	for _, u := range item.PlayList[0].URLs {
		if u.URL != "" || !u.Locked {
			t.Fatalf("判定条数不足时必须整片按未解锁: %+v", u)
		}
	}
	if !item.GateDegraded {
		t.Fatal("条数对不上同样是判定失败，必须标 gate_degraded")
	}
}
