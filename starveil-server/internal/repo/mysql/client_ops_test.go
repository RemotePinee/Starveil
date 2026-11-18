package mysql

import "testing"

// TestResolveTrySeeSeconds 是 checkVodTrySee、详情签名窗口、单集接口共用的唯一口径：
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
