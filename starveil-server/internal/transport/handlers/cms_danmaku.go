package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// CmsDanmaku 兼容苹果CMS 内置弹幕接口（`/api.php/danmaku/...`）。
//
// 客户端弹幕走的是这套路径而不是 v1.*，成功码是 `code == 1`（不是 200），
// 响应形状也完全不同（`info.rows`）。独立后端要接管弹幕库，必须原样实现这两条。
type CmsDanmaku struct {
	repo *mysql.AdminOpsRepo
}

// NewCmsDanmaku 构造处理器。
func NewCmsDanmaku(repo *mysql.AdminOpsRepo) *CmsDanmaku { return &CmsDanmaku{repo: repo} }

// ServeHTTP 分发 /api.php/danmaku/get_list 与 /api.php/danmaku/send。
func (h *CmsDanmaku) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	path := strings.TrimPrefix(r.URL.Path, "/api.php/")
	switch path {
	case "danmaku/get_list":
		h.list(w, r)
	case "danmaku/send":
		h.send(w, r)
	default:
		writeCmsJSON(w, 0, "接口不存在", nil)
	}
}

// list 返回某集弹幕：{code:1, msg, info:{total, rows}}。
func (h *CmsDanmaku) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	vodID := atoi(q.Get("vod_id"))
	sid := atoi(q.Get("sid"))
	nid := atoi(q.Get("nid"))
	limit := atoi(q.Get("limit"))
	if limit <= 0 || limit > 2000 {
		limit = 2000
	}
	rows, err := h.repo.ListDanmakuBySource(r.Context(), vodID, sid, nid, limit)
	if err != nil {
		writeCmsJSON(w, 0, "查询失败", nil)
		return
	}
	writeCmsJSON(w, 1, "ok", map[string]any{
		"total": len(rows),
		"rows":  rows,
	})
}

// send 写入弹幕：表单 vod_id/sid/nid/time/text/type/color。
func (h *CmsDanmaku) send(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeCmsJSON(w, 0, "只接受 POST", nil)
		return
	}
	_ = r.ParseForm()
	vodID := atoi(r.PostFormValue("vod_id"))
	nid := atoi(r.PostFormValue("nid"))
	text := strings.TrimSpace(r.PostFormValue("text"))
	if vodID <= 0 || nid <= 0 || text == "" {
		writeCmsJSON(w, 0, "参数不完整", nil)
		return
	}
	if len([]rune(text)) > 200 {
		text = string([]rune(text)[:200])
	}
	at, _ := strconv.ParseFloat(r.PostFormValue("time"), 64)
	err := h.repo.AddDanmakuFull(r.Context(), mysql.DanmakuInsert{
		VodID:  vodID,
		VodSid: atoi(r.PostFormValue("sid")),
		VodNid: nid,
		Time:   at,
		Type:   atoi(r.PostFormValue("type")),
		Color:  r.PostFormValue("color"),
		Text:   text,
	})
	if err != nil {
		writeCmsJSON(w, 0, "发送失败", nil)
		return
	}
	writeCmsJSON(w, 1, "ok", nil)
}

// writeCmsJSON 输出 CMS 风格响应（code 1=成功）。
func writeCmsJSON(w http.ResponseWriter, code int, msg string, info any) {
	body := map[string]any{"code": code, "msg": msg}
	if info != nil {
		body["info"] = info
	}
	_ = json.NewEncoder(w).Encode(body)
}
