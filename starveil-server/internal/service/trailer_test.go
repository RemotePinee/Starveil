package service

import (
	"context"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeTrailerCutoutStore struct {
	byType map[int]string
	byID   map[int]string
	picked []int
}

func (f *fakeTrailerCutoutStore) List(_ context.Context, ids []int) (map[int]string, error) {
	out := make(map[int]string, len(ids))
	for _, id := range ids {
		if u, ok := f.byID[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}

func (f *fakeTrailerCutoutStore) ListByTypeIDs(_ context.Context, _ []int) (map[int]string, error) {
	out := make(map[int]string, len(f.byType))
	for k, v := range f.byType {
		out[k] = v
	}
	return out, nil
}

func (f *fakeTrailerCutoutStore) ListBound(context.Context, int) ([]mysql.BoundAsset, error) {
	return nil, nil
}

func (f *fakeTrailerCutoutStore) PickedIDs(context.Context) ([]int, error) {
	return append([]int(nil), f.picked...), nil
}

func (f *fakeTrailerCutoutStore) Save(context.Context, mysql.Cutout) error { return nil }
func (f *fakeTrailerCutoutStore) Delete(context.Context, int) error        { return nil }
func (f *fakeTrailerCutoutStore) SetPicked(context.Context, int, bool) error {
	return nil
}
func (f *fakeTrailerCutoutStore) ReorderPicked(context.Context, []int) error { return nil }

type fakeTrailerSettings struct {
	values map[string]string
}

func (f *fakeTrailerSettings) ListSettings(context.Context) ([]mysql.SettingPair, error) {
	out := make([]mysql.SettingPair, 0, len(f.values))
	for k, v := range f.values {
		out = append(out, mysql.SettingPair{Key: k, Value: v})
	}
	return out, nil
}

func (f *fakeTrailerSettings) SaveSettings(_ context.Context, pairs map[string]string) error {
	if f.values == nil {
		f.values = make(map[string]string)
	}
	for k, v := range pairs {
		f.values[k] = v
	}
	return nil
}

type fakeTrailerVods struct {
	items map[int]vod.Item
}

func (f *fakeTrailerVods) List(context.Context, vod.Filter) ([]vod.Item, int, error) {
	return nil, 0, nil
}

func (f *fakeTrailerVods) ByIDs(_ context.Context, ids []int) ([]vod.Item, error) {
	out := make([]vod.Item, 0, len(ids))
	for _, id := range ids {
		if it, ok := f.items[id]; ok {
			out = append(out, it)
		}
	}
	return out, nil
}

func TestTrailerServiceCutoutsIncludesPickedOutsideFilterType(t *testing.T) {
	store := &fakeTrailerCutoutStore{
		byType: map[int]string{10: "/uploads/202611/in-type.png"},
		byID:   map[int]string{99: "/uploads/202611/outside-type.png"},
		picked: []int{99},
	}
	settings := &fakeTrailerSettings{values: map[string]string{
		keyTrailerTypeIDs: "5",
		keyTrailerMode:    "matting",
	}}
	svc := NewTrailerService(store, settings, &fakeTrailerVods{})

	got, err := svc.Cutouts(context.Background())
	if err != nil {
		t.Fatalf("Cutouts failed: %v", err)
	}
	if got[10] != "/uploads/202611/in-type.png" {
		t.Fatalf("expected filter_type cutout, got %q", got[10])
	}
	if got[99] != "/uploads/202611/outside-type.png" {
		t.Fatalf("expected picked cutout outside filter_type, got %q", got[99])
	}
}

func TestTrailerServicePickedItemsPreservesPickOrder(t *testing.T) {
	store := &fakeTrailerCutoutStore{picked: []int{30, 10, 20}}
	vods := &fakeTrailerVods{items: map[int]vod.Item{
		10: {ID: 10, Name: "A"},
		20: {ID: 20, Name: "B"},
		30: {ID: 30, Name: "C"},
	}}
	svc := NewTrailerService(store, &fakeTrailerSettings{}, vods)

	items, err := svc.PickedItems(context.Background())
	if err != nil {
		t.Fatalf("PickedItems failed: %v", err)
	}
	if len(items) != 3 || items[0].ID != 30 || items[1].ID != 10 || items[2].ID != 20 {
		t.Fatalf("unexpected pick order: %#v", items)
	}
}

func TestTrailerServiceSaveConfigKeepsSecretWhenBlank(t *testing.T) {
	settings := &fakeTrailerSettings{values: map[string]string{
		keyTrailerSecret: "keep-existing",
	}}
	svc := NewTrailerService(&fakeTrailerCutoutStore{}, settings, &fakeTrailerVods{})

	if err := svc.SaveConfig(context.Background(), map[string]string{
		keyTrailerMode:   "MATTING",
		keyTrailerSecret: "   ",
	}); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	if settings.values[keyTrailerMode] != "matting" {
		t.Fatalf("expected normalized mode matting, got %q", settings.values[keyTrailerMode])
	}
	if settings.values[keyTrailerSecret] != "keep-existing" {
		t.Fatalf("blank secret should not overwrite existing secret, got %q", settings.values[keyTrailerSecret])
	}
}
