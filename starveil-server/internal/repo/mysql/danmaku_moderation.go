package mysql

import (
	"context"
	"fmt"
	"time"
)

// 弹幕状态值，对齐 mac_danmaku：1 正常可见 / 0 待审或屏蔽。
//
// 待审与屏蔽共用一个值（后台"屏蔽"就是把 1 改回 0），这一点从旧表继承而来，
// 客户端与 macCMS 兼容接口都按 0/1 判断，改不动。两个常量各有名字是为了
// 让调用点读得出意图：写入是"待审"，审核是"放行"。
const (
	// DanmakuStatusPending 待审 / 屏蔽（不可见）。
	DanmakuStatusPending = 0
	// DanmakuStatusPublished 过审可见。
	DanmakuStatusPublished = 1
)

// DanmakuPending 是待审弹幕的入参。
//
// 单独定义而不复用 DanmakuInsert：后者没有作者字段（旧 CMS 接口写死 user_id=0），
// 而鉴权后的写入必须记下账号 id，运营在后台才能判断是谁在刷屏。
type DanmakuPending struct {
	VodID  int
	VodSid int
	VodNid int
	UserID int64
	Time   float64
	Type   int
	Color  string
	Text   string
}

// AddDanmakuPending 写入一条待审弹幕。
//
// 为什么不再直接可见：`/api.php/danmaku/send` 是对全网开放的兼容接口，
// 历史上没有鉴权，谁都能往任意剧集塞任意文字；写完即可见等于把弹幕区
// 交给脚本刷屏。改成待审后由后台弹幕列表（admin_catalog 的 danmaku_status
// 筛选）逐条放行，运营删掉的是垃圾而不是已经发出去的内容。
func (r *AdminOpsRepo) AddDanmakuPending(ctx context.Context, in DanmakuPending) error {
	color := in.Color
	if len(color) != 7 || color[0] != '#' {
		color = "#FFFFFF"
	}
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO danmaku
 (vod_id, vod_sid, vod_nid, user_id, danmaku_time, danmaku_type, danmaku_color, danmaku_text,
  danmaku_send_time, danmaku_status)
 VALUES (?,?,?,?,?,?,?,?,?,?)`,
		in.VodID, in.VodSid, in.VodNid, in.UserID, in.Time, in.Type, color, in.Text,
		time.Now().Unix(), DanmakuStatusPending); err != nil {
		return fmt.Errorf("mysql: 写弹幕失败: %w", err)
	}
	return nil
}
