package mysql

import "testing"

// TestResolveTrySeeSeconds 是 checkVodTrySee、详情签名窗口、单集接口共用的唯一口径：
// 两个全局配置都是分钟，返回值是**秒**，`trysee_minutes` 优先于 `cdn_trysee_minutes`。
func TestResolveTrySeeSeconds(t *testing.T) {
	cases := []struct {
		name        string
		trysee, cdn int
		want        int
	}{
		{"trysee 分钟换算成秒", 6, 3, 360},
		{"只有 cdn 值", 0, 3, 180},
		{"都没配", 0, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ResolveTrySeeSeconds(c.trysee, c.cdn); got != c.want {
				t.Fatalf("ResolveTrySeeSeconds(%d,%d) = %d 秒，期望 %d",
					c.trysee, c.cdn, got, c.want)
			}
		})
	}
}
