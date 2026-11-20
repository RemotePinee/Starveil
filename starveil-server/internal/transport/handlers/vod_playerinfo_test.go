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

// fakePlayerInfo 是 PlayerInfoSource 的假实现：只验证“配置被接到响应里”，
// 解析逻辑本身在 domain/home 的单测里覆盖。
type fakePlayerInfo struct {
	info home.PlayerInfo
	err  error
}

func (f fakePlayerInfo) PlayerInfo(context.Context) (home.PlayerInfo, error) {
	return f.info, f.err
}

// 红果解密依赖详情里的 player_info.hongguo / hongguo_match；
// 这两项一旦又回到硬编码 "0"，App 的解密模块就永远不会被触发。
func TestDetailEmitsConfiguredPlayerInfo(t *testing.T) {
	reader := &fakeReader{detail: vod.Detail{
		Item: vod.Item{ID: 240, Name: "红果测试剧"},
		Sources: []vod.Source{{
			Index: 0,
			From:  "hema",
			Show:  "hema",
			Episodes: []vod.Episode{{
				Number: 1,
				Title:  "第 1 集",
				URL:    "https://hema.mnuk.cn/hema/41000396065/1.mp4",
			}},
		}},
	}}
	d := transport.NewDispatcher()
	h := NewVod(nil, service.NewVodService(reader), nil)
	h.SetPlayerInfo(fakePlayerInfo{info: home.PlayerInfo{
		Parse2:       "https://jx.example.com/?url=",
		Features:     "m3u8,mp4",
		IsSetHead:    "hema.mnuk.cn",
		Headers:      "Referer:https://hema.mnuk.cn",
		Hongguo:      "1",
		HongguoMatch: "hema.mnuk.cn/hema/",
	}})
	h.Register(d)

	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1.vod/detail?vod_id=240", nil))

	env := decode(t, rec)
	if env.Code != 200 {
		t.Fatalf("code 应为 200，实际 %d（msg=%s）", env.Code, env.Msg)
	}
	raw, _ := json.Marshal(env.Data)
	var out struct {
		PlayList []struct {
			PlayerInfo struct {
				Parse2       string `json:"parse2"`
				Features     string `json:"features"`
				IsSetHead    string `json:"issethead"`
				Headers      string `json:"headers"`
				Hongguo      string `json:"hongguo"`
				HongguoMatch string `json:"hongguo_match"`
			} `json:"player_info"`
		} `json:"vod_play_list"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("响应结构不对: %v", err)
	}
	if len(out.PlayList) != 1 {
		t.Fatalf("线路数 = %d，期望 1", len(out.PlayList))
	}
	pi := out.PlayList[0].PlayerInfo
	if pi.Hongguo != "1" || pi.HongguoMatch != "hema.mnuk.cn/hema/" {
		t.Fatalf("红果字段没下发：%+v", pi)
	}
	if pi.Parse2 != "https://jx.example.com/?url=" || pi.Features != "m3u8,mp4" ||
		pi.IsSetHead != "hema.mnuk.cn" || pi.Headers != "Referer:https://hema.mnuk.cn" {
		t.Fatalf("解析字段没下发：%+v", pi)
	}
}
