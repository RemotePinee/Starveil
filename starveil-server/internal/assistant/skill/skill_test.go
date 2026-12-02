package skill

import (
	"context"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/assistant/kb"
)

func TestRegistryRunAndSchema(t *testing.T) {
	k, err := kb.Load()
	if err != nil {
		t.Fatalf("kb.Load: %v", err)
	}
	r := Default(k)
	if len(r.List()) == 0 {
		t.Fatal("默认技能集合为空")
	}

	out, err := r.Run(context.Background(), "search_handbook", map[string]string{"query": "采集源"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "采集源") {
		t.Fatalf("结果里没有命中「采集源」: %s", out)
	}

	if _, err := r.Run(context.Background(), "search_handbook", map[string]string{}); err == nil {
		t.Fatal("缺必填参数应报错")
	}
	if _, err := r.Run(context.Background(), "nope", nil); err == nil {
		t.Fatal("未注册技能应报错")
	}

	schema := r.Schema()
	if len(schema) != len(r.List()) {
		t.Fatalf("schema 数量与技能数不一致: %d vs %d", len(schema), len(r.List()))
	}
	fn := schema[0]["function"].(map[string]any)
	if fn["name"] == "" || fn["description"] == "" {
		t.Fatal("schema 缺少 name/description")
	}
}
