package mysql

import "testing"

// TestTrySeeGlobalKeysOrder 钉住全局试看的读取顺序。
//
// 顺序一交换，trySeeGlobalMinutes 就会把 cdn_trysee_minutes 当成主值交出去，
// 而 ResolveTrySeeSeconds 里的优先级看起来毫无变化——这正是历史上出现过的那类
// 静默错位（`ORDER BY key_name` 让字母序把 cdn 排在 trysee 前面）。
func TestTrySeeGlobalKeysOrder(t *testing.T) {
	if trySeeGlobalKeys[0] != "trysee_minutes" || trySeeGlobalKeys[1] != "cdn_trysee_minutes" {
		t.Fatalf("全局试看读取顺序被改了: %v", trySeeGlobalKeys)
	}
}

// TestResolveTrySeeSeconds 是 checkVodTrySee 与详情签名窗口共用的唯一口径：
// 三种来源都返回**秒**，影片级优先。
func TestResolveTrySeeSeconds(t *testing.T) {
	cases := []struct {
		name              string
		film, trysee, cdn int
		want              int
	}{
		{"影片级秒数原样返回", 90, 6, 3, 90},
		{"全局 trysee 分钟换算成秒", 0, 6, 3, 360},
		{"只有 cdn 值", 0, 0, 3, 180},
		{"都没配", 0, 0, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ResolveTrySeeSeconds(c.film, c.trysee, c.cdn); got != c.want {
				t.Fatalf("ResolveTrySeeSeconds(%d,%d,%d) = %d 秒，期望 %d",
					c.film, c.trysee, c.cdn, got, c.want)
			}
		})
	}
}
