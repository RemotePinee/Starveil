package handlers

import (
	"encoding/json"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/assistant/app"
)

func TestCardsForWirePlayTargetAndNull(t *testing.T) {
	out := cardsForWire([]app.Card{
		{VodID: 1, VodName: "有线路", HasPlay: true, PlaySID: 2, PlayEpisode: 5},
		{VodID: 2, VodName: "无线路"},
	})
	if len(out) != 2 {
		t.Fatalf("len = %d", len(out))
	}
	if out[0].PlayTarget == nil || out[0].PlayTarget.SID != 2 || out[0].PlayTarget.Episode != 5 {
		t.Fatalf("play target = %+v", out[0].PlayTarget)
	}
	if out[1].PlayTarget != nil {
		t.Fatalf("no play target expected, got %+v", out[1].PlayTarget)
	}
	b, _ := json.Marshal(out[1])
	if string(b) == "" {
		t.Fatal("marshal failed")
	}
	var got map[string]any
	_ = json.Unmarshal(b, &got)
	if v, ok := got["play_target"]; !ok || v != nil {
		t.Fatalf("play_target must be null, got %#v", got["play_target"])
	}
}
