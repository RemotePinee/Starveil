package mysql

import (
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// TestMergeSourceLines 锁住同源重复标签的收敛规则：
// 不合并会撞 uk_source_from，直接丢整条线；合并错（取少的那组）会丢集。
func TestMergeSourceLines(t *testing.T) {
	ep := func(no int, url string) vod.Episode { return vod.Episode{Number: no, URL: url} }
	src := func(from string, eps ...vod.Episode) vod.Source { return vod.Source{From: from, Episodes: eps} }

	cases := []struct {
		name string
		in   []vod.Source
		want []sourceLine
	}{
		{
			name: "同标签取集数多的主组并按集号并集",
			in: []vod.Source{
				src("heem", ep(1, "a1"), ep(2, "a2")),
				src("heem", ep(1, "b1"), ep(2, "b2"), ep(3, "b3")),
			},
			want: []sourceLine{{from: "heem", episodes: []vod.Episode{ep(1, "b1"), ep(2, "b2"), ep(3, "b3")}}},
		},
		{
			name: "标签大小写视为同一线路",
			in: []vod.Source{
				src("Heem", ep(1, "a1")),
				src("heem", ep(1, "b1"), ep(2, "b2")),
			},
			want: []sourceLine{{from: "Heem", episodes: []vod.Episode{ep(1, "b1"), ep(2, "b2")}}},
		},
		{
			name: "等长时保留先出现组的冲突集地址",
			in: []vod.Source{
				src("heem", ep(1, "a1")),
				src("heem", ep(1, "b1")),
			},
			want: []sourceLine{{from: "heem", episodes: []vod.Episode{ep(1, "a1")}}},
		},
		{
			name: "空标签线路各自成线，不按标签合并",
			in: []vod.Source{
				src("", ep(1, "a1")),
				src("", ep(1, "b1")),
			},
			want: []sourceLine{
				{from: "", episodes: []vod.Episode{ep(1, "a1")}},
				{from: "", episodes: []vod.Episode{ep(1, "b1")}},
			},
		},
		{
			name: "0 集的组直接跳过",
			in: []vod.Source{
				src("heem"),
				src("heem", ep(1, "a1")),
			},
			want: []sourceLine{{from: "heem", episodes: []vod.Episode{ep(1, "a1")}}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := mergeSourceLines(c.in)
			if len(got) != len(c.want) {
				t.Fatalf("线路数=%d 期望 %d", len(got), len(c.want))
			}
			for i := range got {
				if got[i].from != c.want[i].from {
					t.Fatalf("第 %d 条 from=%q 期望 %q", i, got[i].from, c.want[i].from)
				}
				if len(got[i].episodes) != len(c.want[i].episodes) {
					t.Fatalf("第 %d 条集数=%d 期望 %d", i, len(got[i].episodes), len(c.want[i].episodes))
				}
				for j := range got[i].episodes {
					if got[i].episodes[j].Number != c.want[i].episodes[j].Number ||
						got[i].episodes[j].URL != c.want[i].episodes[j].URL {
						t.Fatalf("第 %d 条第 %d 集=%+v 期望 %+v",
							i, j, got[i].episodes[j], c.want[i].episodes[j])
					}
				}
			}
		})
	}
}
