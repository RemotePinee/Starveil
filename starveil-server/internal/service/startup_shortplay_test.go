package service

import (
	"context"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
)

// startupRepo 只实现启动配置用到的两项：settings 与分类树。
type startupRepo struct {
	HomeReader
	settings map[string]string
	cats     []home.CategoryNode
}

func (r *startupRepo) Settings(context.Context) (map[string]string, error) {
	out := make(map[string]string, len(r.settings))
	for k, v := range r.settings {
		out[k] = v
	}
	return out, nil
}

func (r *startupRepo) HomeCategories(context.Context) ([]home.CategoryNode, error) {
	return r.cats, nil
}

func (r *startupRepo) PayChannels(context.Context) ([]map[string]string, error) {
	return nil, nil
}

// TestShortplayTreeFollowsConfigOnly 钉住"短剧分类树只按后台配置来"。
//
// 曾经的实现无条件返回全站一级分类：没配短剧时，短剧分类页会列出电影/剧集/动漫…，
// 点进去全是竖屏播放器——运营看到的就是"所有分类都归到短剧页"，而服务端没有任何提示。
// 没配就该是空树，让客户端显示"后台还没配短剧分类"。
func TestShortplayTreeFollowsConfigOnly(t *testing.T) {
	cats := []home.CategoryNode{
		{ID: 4, Name: "电影"},
		{ID: 14, Name: "动作", ParentID: 4},
		{ID: 13, Name: "河马短剧"},
		{ID: 40, Name: "逆袭", ParentID: 13},
	}

	t.Run("没配时三份数据都是空", func(t *testing.T) {
		svc := NewHomeService(&startupRepo{settings: map[string]string{}, cats: cats})
		payload, err := svc.StartupPayload(context.Background())
		if err != nil {
			t.Fatalf("StartupPayload 出错: %v", err)
		}
		if got := payload["shortplay_categories"].([]map[string]any); len(got) != 0 {
			t.Fatalf("没配短剧分类时分类树应为空，实际 %+v", got)
		}
		if got := payload["shortplay_types"].([]map[string]any); len(got) != 0 {
			t.Fatalf("没配时短剧分类列表应为空，实际 %+v", got)
		}
	})

	t.Run("配了只出配置的分类与其子级", func(t *testing.T) {
		svc := NewHomeService(&startupRepo{
			settings: map[string]string{"shortplay_type_id": "13"},
			cats:     cats,
		})
		payload, err := svc.StartupPayload(context.Background())
		if err != nil {
			t.Fatalf("StartupPayload 出错: %v", err)
		}
		tree := payload["shortplay_categories"].([]map[string]any)
		if len(tree) != 1 || tree[0]["id"] != 13 {
			t.Fatalf("分类树应只含 13（河马短剧），实际 %+v", tree)
		}
		kids, _ := tree[0]["children"].([]map[string]any)
		if len(kids) != 1 || kids[0]["id"] != 40 {
			t.Fatalf("子级应只含 40（逆袭），实际 %+v", kids)
		}
		// 电影（4）没被配置，不该出现在这一页
		types := payload["shortplay_types"].([]map[string]any)
		if len(types) != 1 || types[0]["type_id"] != 13 {
			t.Fatalf("shortplay_types 应只含 13，实际 %+v", types)
		}
	})
}
