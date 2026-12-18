// Command smoke 对运行中的服务做端到端冒烟。
//
// 为什么要有它：单测覆盖不到"真实 HTTP + 真实库"的组合，
// 而每次改动都手工点一遍接口不可持续。这个工具按业务链路走一遍，
// 任何一步失败都打印具体响应，退出码非 0 便于 CI 拦截。
//
// 用法：
//
//	BASE=http://127.0.0.1:8080 ADMIN_PASSWORD=... go run ./tools/smoke
//	BASE=... ADMIN_PASSWORD=... SMOKE_SKIP_WRITE=1 go run ./tools/smoke   # 只读校验
//
// 只读是默认姿势（deploy.sh 会强制打开）：除了后台登录，不产生任何写入。
// 账号链路改吃 SMOKE_USER / SMOKE_PASSWORD 指定的**已有**账号——工具不再自己注册，
// 早先每跑一次就留一个 smoke_xxxxxx 账号、且没有删除接口，生产库只会越积越脏。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/transport"
)

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type client struct {
	base      string
	http      *http.Client
	csrf      string
	apiSecret string
}

var failures int //nolint:gochecknoglobals // 冒烟工具的全局失败计数，只在 main 里用

func main() {
	base := env("BASE", "http://127.0.0.1:8080")
	jar, _ := cookiejar.New(nil)
	c := &client{
		base:      strings.TrimRight(base, "/"),
		http:      &http.Client{Jar: jar, Timeout: 15 * time.Second},
		apiSecret: env("API_SIGNATURE_SECRET", ""),
	}

	c.probeSmoke()
	c.publicSmoke()
	c.danmakuSmoke()
	if pw := env("ADMIN_PASSWORD", ""); pw != "" {
		c.adminSmoke(env("ADMIN_USERNAME", "admin"), pw)
	}
	c.accountSmoke()

	if failures > 0 {
		fmt.Printf("\n✗ %d 项失败\n", failures)
		os.Exit(1)
	}
	fmt.Println("\n✓ 冒烟全部通过")
}

// publicSmoke 校验无需登录的接口。
func (c *client) publicSmoke() {
	c.expectGET("公共", "v1.main/startup", []string{"app_theme_ui", "force_login", "bottom_tabs", "payments"})
	c.expectGET("公共", "v1.main/banner", []string{"list"})
	c.expectGET("公共", "v1.vod?limit=3", []string{"list", "total"})
	c.expectGET("公共", "v1.vod/types", []string{"list"})
	c.expectGET("公共", "v1.vod/vodPhbAll?limit=3", []string{"list"})
	c.expectGET("公共", "v1.zhibo", []string{"list"})
	c.expectGET("公共", "v1.topic/topicList", []string{"list"})
	c.expectGET("公共", "v1.main/version?platform=android", []string{"platform"})
}

// probeSmoke 校验两个探针：/livez 只证明进程活着，/readyz 还要求 DB 可 ping 且 schema 一致。
// 它们不在 /api/ 前缀下，所以用 rawGET 直连。
func (c *client) probeSmoke() {
	status, body := c.rawGET("/livez")
	if status != http.StatusOK || strings.TrimSpace(body) != "ok" {
		c.fail("/livez", fmt.Sprintf("HTTP %d %s", status, truncate(body, 120)))
	} else {
		ok("/livez", "")
	}

	status, body = c.rawGET("/readyz")
	if status != http.StatusOK {
		c.fail("/readyz", fmt.Sprintf("HTTP %d %s（依赖未就绪或 schema 落后，见服务端日志）",
			status, truncate(body, 160)))
		return
	}
	var env envelope
	if err := json.Unmarshal([]byte(body), &env); err != nil || env.Code != http.StatusOK {
		c.fail("/readyz", "响应壳异常: "+truncate(body, 160))
		return
	}
	ok("/readyz", "")
}

/*
 * danmakuSmoke 校验弹幕列表：v1.danmu，走 /api/ 前缀，成功码 code==200。
 *
 * 探针没有真实影片 id：以前传占位值 vod_id=0，必然被参数校验拒（code 400），
 * 而断言只接受 0/1，于是"每次部署都在冒烟处中止"和"接口真挂了"分不开。
 * 现在先取一条真实影片再探：参数合法就一定 200（空列表 total=0 也是合法结果），
 * 所以 code!=200 只可能是路由掉了或服务端出错。
 */
func (c *client) danmakuSmoke() {
	status, body := c.do(http.MethodGet, "v1.vod?limit=1", nil, false)
	if status != http.StatusOK {
		c.fail("弹幕 v1.danmu", "取影片列表失败: "+truncate(body, 120))
		return
	}
	vodID := firstVodID(body)
	if vodID <= 0 {
		c.fail("弹幕 v1.danmu", "影片列表为空，无法定位一集：先采一批影片再跑冒烟")
		return
	}
	path := fmt.Sprintf("v1.danmu?vod_id=%d&sid=0&nid=0&limit=2", vodID)
	status, body = c.do(http.MethodGet, path, nil, false)
	if status != http.StatusOK {
		c.fail("弹幕 v1.danmu", fmt.Sprintf("HTTP %d %s", status, truncate(body, 160)))
		return
	}
	var env envelope
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		c.fail("弹幕 v1.danmu", "响应不是合法 JSON: "+truncate(body, 120))
		return
	}
	if env.Code != http.StatusOK {
		c.fail("弹幕 v1.danmu", fmt.Sprintf("code=%d msg=%s", env.Code, env.Msg))
		return
	}
	var data struct {
		Total int               `json:"total"`
		List  []json.RawMessage `json:"list"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || data.List == nil {
		c.fail("弹幕 v1.danmu", "data 不是 {total,list}: "+truncate(string(env.Data), 120))
		return
	}
	if data.Total < 0 {
		c.fail("弹幕 v1.danmu", fmt.Sprintf("total=%d 为负", data.Total))
		return
	}
	ok("弹幕 v1.danmu", fmt.Sprintf("vod_id=%d total=%d", vodID, data.Total))
}

// firstVodID 从 v1.vod 的响应里取第一条的 vod_id；0 表示没有可用影片。
func firstVodID(body string) int {
	var env envelope
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		return 0
	}
	var data struct {
		List []struct {
			VodID int `json:"vod_id"`
		} `json:"list"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || len(data.List) == 0 {
		return 0
	}
	return data.List[0].VodID
}

// adminSmoke 校验后台登录、总览与关键列表。
func (c *client) adminSmoke(username, password string) {
	status, body := c.do(http.MethodPost, "admin/api/login",
		map[string]string{"username": username, "password": password}, false)
	if status != http.StatusOK {
		c.fail("后台登录", fmt.Sprintf("HTTP %d %s", status, body))
		return
	}
	var env envelope
	_ = json.Unmarshal([]byte(body), &env)
	var data struct {
		CSRF string `json:"csrf"`
	}
	_ = json.Unmarshal(env.Data, &data)
	c.csrf = data.CSRF

	c.expectAdminGET("总览", "admin/api/overview", []string{"vod_total"})
	c.expectAdminGET("片库", "admin/api/vods/list?limit=5", []string{"list", "total"})
	c.expectAdminGET("分类", "admin/api/categories", []string{"list"})
	c.expectAdminGET("会员组", "admin/api/groups", []string{"list"})
	c.expectAdminGET("弹幕", "admin/api/danmaku", []string{"list"})
	c.expectAdminGET("评论", "admin/api/comments", []string{"list"})
	c.expectAdminGET("卡密", "admin/api/cards?limit=5", []string{"list"})
	c.expectAdminGET("支付渠道", "admin/api/paychannels", []string{"list"})
	c.expectAdminGET("编排-轮播", "admin/api/home/banners", []string{"list"})
	c.expectAdminGET("设置", "admin/api/settings", []string{"list"})
	c.expectAdminGET("采集源", "admin/api/collect/sources", []string{"list"})
	c.expectAdminGET("采集历史", "admin/api/collect/jobs", []string{"list"})
}

// accountSmoke 用已有测试账号走登录与个人页（不新建账号，生产也能安全跑）。
func (c *client) accountSmoke() {
	if env("SMOKE_SKIP_WRITE", "") == "1" {
		fmt.Println("- 账号链路：跳过（SMOKE_SKIP_WRITE=1）")
		return
	}
	name, password := env("SMOKE_USER", ""), env("SMOKE_PASSWORD", "")
	if name == "" || password == "" {
		fmt.Println("- 账号链路：跳过（没给 SMOKE_USER / SMOKE_PASSWORD，不新建账号）")
		return
	}
	status, body := c.form("v1.auth/login", url.Values{"user_name": {name}, "user_pwd": {password}})
	if status != http.StatusOK {
		c.fail("登录", fmt.Sprintf("HTTP %d %s", status, body))
		return
	}
	ok("登录", name)
	c.expectGET("账号详情", "v1.user/detail", []string{"user_id", "user_name"})
	c.expectGET("任务中心", "v1.user/task", []string{"list"})
	c.expectGET("收藏", "v1.user/favs", []string{"list"})
	c.expectGET("播放进度", "v1.user/videoProgressList", []string{"list"})
}

func (c *client) expectGET(label, path string, want []string) {
	status, body := c.do(http.MethodGet, path, nil, false)
	if status != http.StatusOK {
		c.fail(label, fmt.Sprintf("HTTP %d %s", status, body))
		return
	}
	c.checkFields(label, body, want)
}

func (c *client) expectAdminGET(label, path string, want []string) {
	status, body := c.do(http.MethodGet, path, nil, true)
	if status != http.StatusOK {
		c.fail(label, fmt.Sprintf("HTTP %d %s", status, body))
		return
	}
	c.checkFields(label, body, want)
}

func (c *client) checkFields(label, body string, want []string) {
	var env envelope
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		c.fail(label, "响应不是合法 JSON: "+body)
		return
	}
	if env.Code != 200 {
		c.fail(label, fmt.Sprintf("code=%d msg=%s", env.Code, env.Msg))
		return
	}
	s := string(env.Data)
	missing := make([]string, 0, len(want))
	for _, w := range want {
		if !strings.Contains(s, `"`+w+`"`) {
			missing = append(missing, w)
		}
	}
	if len(missing) > 0 {
		c.fail(label, "缺少字段 "+strings.Join(missing, ",")+"；data="+truncate(s, 120))
		return
	}
	ok(label, "")
}

func (c *client) do(method, path string, body any, admin bool) (int, string) {
	var reader io.Reader
	contentType := ""
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
		contentType = "application/json"
	}
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+apiPath(path), reader)
	if err != nil {
		return 0, err.Error()
	}
	if !admin {
		c.signAPI(req)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if admin && c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, string(b)
}

func (c *client) form(path string, values url.Values) (int, string) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, c.base+apiPath(path), strings.NewReader(values.Encode()))
	if err != nil {
		return 0, err.Error()
	}
	c.signAPI(req)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, string(b)
}

// rawGET 直连不带 /api/ 前缀的路径（/livez、/readyz 两个探针）。
func (c *client) rawGET(path string) (int, string) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, c.base+path, nil)
	if err != nil {
		return 0, err.Error()
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, string(b)
}

// signAPI 给 /api/ 客户端冒烟请求追加 HMAC-SHA256 签名，使冒烟同时覆盖强制签名门。
func (c *client) signAPI(req *http.Request) {
	if c.apiSecret == "" || !strings.HasPrefix(req.URL.Path, transport.APIPrefix) {
		return
	}
	ts := time.Now().Unix()
	q := req.URL.Query()
	q.Set("apikey", transport.SignRequest(c.apiSecret, req.Method, req.URL.Path, ts))
	q.Set("keytime", strconv.FormatInt(ts, 10))
	req.URL.RawQuery = q.Encode()
}

// apiPath 客户端接口统一挂在 /api/ 下，后台走 /admin/api/。
func apiPath(path string) string {
	if strings.HasPrefix(path, "admin/") {
		return "/" + path
	}
	return "/api/" + path
}

func ok(label, extra string) {
	if extra != "" {
		extra = " " + extra
	}
	fmt.Printf("✓ %s%s\n", label, extra)
}

func (c *client) fail(label, detail string) {
	failures++
	fmt.Printf("✗ %s: %s\n", label, detail)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
