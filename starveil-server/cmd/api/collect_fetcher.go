package main

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

/*
 * 采集抓取器的构造：UA 与单次超时都从后台设置读。
 *
 * 这两项在设置页 → 采集 分组里（collect_user_agent / collect_timeout_seconds），
 * 与苹果CMS 的采集配置一一对应：
 *   - 采集 UA 留空时用 mac_curl_get 同款的 Chrome 45 UA，
 *     大量采集站在 nginx 层按 UA 拦机器人，用自己的标识会直接 403；
 *   - 单次超时默认 20 秒，慢源可以调大。
 *
 * 读设置失败就用默认值：采集是后台能力，一项设置读不到不该让 worker 起不来。
 * 注意这两个值在启动时读一次，改完设置要重启服务才生效——
 * 采集任务本身是分钟级的长事务，配置热加载的收益不足以抵消复杂度。
 */
func newCollectFetcher(ctx context.Context, db *mysql.DB) *collect.Fetcher {
	ua := ""
	timeout := 0
	settingsCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if pairs, err := mysql.NewAdminHomeRepo(db).ListSettings(settingsCtx); err == nil {
		for _, p := range pairs {
			switch p.Key {
			case "collect_user_agent":
				ua = strings.TrimSpace(p.Value)
			case "collect_timeout_seconds":
				if n, e := strconv.Atoi(strings.TrimSpace(p.Value)); e == nil && n > 0 {
					timeout = n
				}
			}
		}
	}
	return collect.NewFetcher(time.Duration(timeout)*time.Second, ua)
}

/*
 * collectSettingInt 读一个整数型采集设置，带下限/上限夹取。
 *
 * 配置项是运营手填的，可能为空、为 0、或填个 999 把源站打挂。
 * 越界时静默夹到边界而不是报错：采集是后台能力，一个设置填错不该阻断启动。
 */
func collectSettingInt(ctx context.Context, db *mysql.DB, key string, def, minVal, maxVal int) int {
	settingsCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	pairs, err := mysql.NewAdminHomeRepo(db).ListSettings(settingsCtx)
	if err != nil {
		return def
	}
	for _, p := range pairs {
		if p.Key != key {
			continue
		}
		n, e := strconv.Atoi(strings.TrimSpace(p.Value))
		if e != nil || n <= 0 {
			return def
		}
		if n < minVal {
			return minVal
		}
		if n > maxVal {
			return maxVal
		}
		return n
	}
	return def
}
