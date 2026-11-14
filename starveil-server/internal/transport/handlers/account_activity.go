package handlers

import (
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// 收藏 / 签到 / 播放进度 / 观看时长：都是"登录后才有意义"的接口。

// RegisterActivity 挂载账号域的活动类接口。
//
//nolint:dupl // 路由注册表逐条列路径，重复的是"路径→处理器"声明本身，抽象反而更难读
func (h *Account) RegisterActivity(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.user", "favs", h.favs)
	d.Handle(http.MethodPost, "v1.user", "ulog", h.addUlog)
	d.Handle(http.MethodDelete, "v1.user", "ulog", h.removeUlog)

	d.Handle(http.MethodGet, "v1.user", "sign", h.signState)
	d.Handle(http.MethodPost, "v1.user", "sign", h.sign)
	d.Handle(http.MethodPost, "v1.user", "viewSeconds", h.viewSeconds)

	d.Handle(http.MethodGet, "v1.vod", "videoProgress", h.progress)
	d.Handle(http.MethodPost, "v1.vod", "videoProgress", h.saveProgress)
	d.Handle(http.MethodGet, "v1.user", "videoProgressList", h.progressList)
}

func (h *Account) favs(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, total, err := h.svc.Favorites(r.Context(), id, atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "收藏列表失败", err)
		return
	}
	list := make([]map[string]any, 0, len(items))
	for _, it := range items {
		list = append(list, map[string]any{
			"vod_id": it.VodID, "vod_name": it.Name, "vod_pic": it.Poster,
			"vod_remarks": it.Remarks, "created_at": it.CreatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

func (h *Account) addUlog(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if err := h.svc.AddFavorite(r.Context(), id, atoi(r.PostFormValue("id"))); err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OKMsg(w, "已收藏", nil)
}

func (h *Account) removeUlog(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	// DELETE 请求的 body 不会被 ParseForm 解析（只解析 query），
	// 客户端按表单提交 ids，这里手动读一次 body 兜住。
	raw := r.URL.Query().Get("ids")
	if raw == "" {
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if vals, err := url.ParseQuery(string(body)); err == nil {
			raw = vals.Get("ids")
		}
	}
	if err := h.svc.RemoveFavorites(r.Context(), id, parseIDs(raw)); err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OKMsg(w, "已取消", nil)
}

func (h *Account) signState(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	signed, points, err := h.svc.SignState(r.Context(), id)
	if err != nil {
		failInternal(w, r, "签到状态查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"signed": signed, "points": points})
}

func (h *Account) sign(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	res, err := h.svc.Sign(r.Context(), id)
	if err != nil {
		failInternal(w, r, "签到失败", err)
		return
	}
	transport.OK(w, map[string]any{
		"signed": true, "already": res.AlreadySigned,
		"points": res.Points, "balance": res.Balance,
	})
}

func (h *Account) viewSeconds(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	total, awarded, err := h.svc.ViewSeconds(r.Context(), id, atoi(r.PostFormValue("view_seconds")))
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OK(w, map[string]any{"today_seconds": total, "awarded": awarded})
}

func (h *Account) progress(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	p, err := h.svc.Progress(r.Context(), id, atoi(r.URL.Query().Get("vod_id")))
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OK(w, p)
}

func (h *Account) saveProgress(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	p := mysql.Progress{
		VodID:       atoi(r.PostFormValue("vod_id")),
		SourceIndex: atoi(r.PostFormValue("source_index")),
		EpisodeNo:   atoi(r.PostFormValue("episode_index")),
		Position:    atoi(r.PostFormValue("progress")),
	}
	if err := h.svc.SaveProgress(r.Context(), id, p); err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OKMsg(w, "已保存", nil)
}

func (h *Account) progressList(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ProgressList(r.Context(), id, atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "进度列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// parseIDs 解析 "1,2,3" 形式的影片 id 列表。
func parseIDs(raw string) []int {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if v, err := strconv.Atoi(strings.TrimSpace(p)); err == nil && v > 0 {
			out = append(out, v)
		}
	}
	return out
}
