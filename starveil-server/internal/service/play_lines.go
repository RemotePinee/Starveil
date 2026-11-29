package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// ErrEpisodeBroken 表示该集在所有线路上都不可播（线路下线、缺集或源坏）。
var ErrEpisodeBroken = errors.New("service: 该集暂不可播")

// PlayLine 是同一集的一条备选线路。
//
// status：ready=可播；broken=线路在但该集坏/缺；retired=线路已下线；missing=没有该集记录。
// url 只在可播且能下发时给（解锁/免费或还在试看窗口内），否则为空但不影响展示线路名。
type PlayLine struct {
	SID     int    `json:"sid"`
	From    string `json:"from"`
	URL     string `json:"url"`
	Status  string `json:"status"`
	Current bool   `json:"current"`
}

// PlayURL 按集取播放地址；付费墙开启且未解锁时按试看规则处理。
//
// 线路选择是「优先请求的 sid，缺集/不可播时自动落到下一条可播线路」：
// 一条线路缺第 5 集时不应让用户自己退回列表再换线路（对齐业内逻辑链接的做法）。
func (s *AccountService) PlayURL(ctx context.Context, accountID int64, vodID, sid, nid int) (PlayInfo, error) {
	if vodID <= 0 || nid <= 0 {
		return PlayInfo{}, ErrWeakInput
	}
	lines, err := s.repo.EpisodeLines(ctx, vodID, nid)
	if err != nil {
		return PlayInfo{}, fmt.Errorf("service: 读取播放地址失败: %w", err)
	}
	pick := pickEpisodeLine(lines, sid)
	if pick == nil {
		if len(lines) == 0 {
			return PlayInfo{}, ErrOrderNotFound
		}
		return PlayInfo{}, ErrEpisodeBroken
	}

	// 签名配置一次读齐：解不解锁、试看窗口、签名有效期三处共用同一份，
	// 两次读之间改配置会让"下发的秒数"和"签出的有效期"对不上。
	cdn := s.loadCDNConfig(ctx)
	info := PlayInfo{Episode: nid, Sid: pick.SID, From: pick.From}
	open, err := s.canPlay(ctx, accountID, vodID, nid)
	if err != nil {
		return PlayInfo{}, err
	}
	if open {
		// 已解锁/免费：按常规 6 小时签发
		info.URL = cdn.sign(pick.URL, 0)
		info.AlreadyOpen = true
	} else {
		// 未解锁：先定试看窗口，再按窗口长度签地址——
		// CDN 到点直接 403，等于服务端替客户端兜底，抓包也拿不到更长的片子。
		info = s.withTrySee(ctx, info)
		if info.TrySeeSecs > 0 {
			info.URL = cdn.sign(pick.URL, info.TrySeeSecs)
		}
	}
	info.Lines = buildPlayLines(lines, pick.SID, cdn, open, info.TrySeeSecs)
	return info, nil
}

// pickEpisodeLine 选本次下发的线路：请求的 sid 可播就用它，否则第一条可播的。
//
// 输入已按「可播优先、sid 升序」排好；没有可播线路时返回 nil（上层回 4413/404 口径）。
func pickEpisodeLine(lines []mysql.EpisodeLine, preferSID int) *mysql.EpisodeLine {
	for i := range lines {
		if lines[i].SID == preferSID && episodeLinePlayable(lines[i]) {
			return &lines[i]
		}
	}
	for i := range lines {
		if episodeLinePlayable(lines[i]) {
			return &lines[i]
		}
	}
	return nil
}

func episodeLinePlayable(l mysql.EpisodeLine) bool {
	return l.LineReady && l.EpReady && l.URL != ""
}

// buildPlayLines 生成线路清单：可播线路按同一套 CDN/试看规则签名，界面能直接展示与切换。
func buildPlayLines(lines []mysql.EpisodeLine, currentSID int, cdn cdnConfig, open bool, trySee int) []PlayLine {
	out := make([]PlayLine, 0, len(lines))
	for _, l := range lines {
		pl := PlayLine{SID: l.SID, From: l.From, Status: playLineStatus(l), Current: l.SID == currentSID}
		if episodeLinePlayable(l) {
			switch {
			case open:
				pl.URL = cdn.sign(l.URL, 0)
			case trySee > 0:
				pl.URL = cdn.sign(l.URL, trySee)
			}
		}
		out = append(out, pl)
	}
	return out
}

// playLineStatus 给客户端一个稳定口径：线路下线 / 该集坏 / 没有该集 / 可播。
func playLineStatus(l mysql.EpisodeLine) string {
	switch {
	case !l.LineReady:
		return "retired"
	case l.URL == "":
		return "missing"
	case !l.EpReady:
		return "broken"
	default:
		return "ready"
	}
}
