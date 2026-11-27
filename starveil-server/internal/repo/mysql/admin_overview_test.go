package mysql

import (
	"strings"
	"testing"
)

func TestBuildAdminTrendQuery(t *testing.T) {
	q14 := buildAdminTrendQuery(0)
	// 一条 GROUP BY 覆盖全窗口：不再按天拆子查询
	if got := strings.Count(q14, "FROM vod"); got != 1 {
		t.Fatalf("应只有一条 FROM vod，实际 %d: %s", got, q14)
	}
	if strings.Contains(q14, "vod_episode") {
		t.Fatalf("趋势不应再查 vod_episode（1100 万行上单周区间 6.5s）: %s", q14)
	}
	if !strings.Contains(q14, "DATE_SUB(CURDATE(), INTERVAL 13 DAY)") || !strings.Contains(q14, "GROUP BY day") {
		t.Fatalf("窗口或分组拼装不对: %s", q14)
	}

	q30 := buildAdminTrendQuery(30)
	if !strings.Contains(q30, "INTERVAL 29 DAY") {
		t.Fatalf("30 天参数被截断或忽略: %s", q30)
	}
}

func TestAssembleTrendPoints(t *testing.T) {
	// 跨年边界验证：2026-01-02 往前推 3 天应为 12-31, 01-01, 01-02
	pts, err := assembleTrendPoints("2026-01-02", 3, []int{5, 0, 12}, []int{100, 0, 240})
	if err != nil {
		t.Fatalf("组装趋势点失败: %v", err)
	}
	want := []TrendPoint{
		{Day: "12-31", Vods: 5, Episodes: 100},
		{Day: "01-01", Vods: 0, Episodes: 0},
		{Day: "01-02", Vods: 12, Episodes: 240},
	}
	if len(pts) != len(want) {
		t.Fatalf("长度不对: %+v", pts)
	}
	for i := range want {
		if pts[i] != want[i] {
			t.Fatalf("第 %d 项不匹配: got %+v want %+v", i, pts[i], want[i])
		}
	}
}
