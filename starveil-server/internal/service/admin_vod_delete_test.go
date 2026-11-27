package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// fakeVodDeleteRepo 只实现片库写路径用到的方法（嵌入接口，漏实现会 nil panic 当场暴露）。
type fakeVodDeleteRepo struct {
	AdminManageRepo
	got       []int
	deleted   int
	deleteErr error
	updateErr error
}

func (f *fakeVodDeleteRepo) AdminDeleteVods(_ context.Context, ids []int) (int, error) {
	f.got = append([]int(nil), ids...)
	return f.deleted, f.deleteErr
}

func (f *fakeVodDeleteRepo) AdminUpdateVod(_ context.Context, _, _ int, _, _, _ string) error {
	return f.updateErr
}

func newVodDeleteService(repo *fakeVodDeleteRepo) (*AdminManageService, *int) {
	svc := NewAdminManageService(repo)
	calls := new(int)
	svc.SetOnVodChange(func() { *calls++ })
	return svc, calls
}

// TestDeleteVodsFiltersBadIDs 坏 id 不该让整批失败，也不能进 SQL。
func TestDeleteVodsFiltersBadIDs(t *testing.T) {
	repo := &fakeVodDeleteRepo{deleted: 2}
	svc, calls := newVodDeleteService(repo)

	n, err := svc.DeleteVods(context.Background(), []int{0, -3, 7, 9})
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if n != 2 || len(repo.got) != 2 || repo.got[0] != 7 || repo.got[1] != 9 {
		t.Fatalf("应只把 {7,9} 交给仓库，实际 n=%d ids=%v", n, repo.got)
	}
	if *calls != 1 {
		t.Fatalf("删除成功后必须让前台缓存失效，回调次数=%d", *calls)
	}
}

// TestDeleteVodsRejectsEmptyAndOversize 空列表与超上限都必须是可直接展示的参数错误。
func TestDeleteVodsRejectsEmptyAndOversize(t *testing.T) {
	for _, c := range []struct {
		name string
		ids  []int
	}{
		{"全是坏 id", []int{0, -1}},
		{"空列表", nil},
		{"超过单次上限", func() []int {
			ids := make([]int, maxVodDeleteBatch+1)
			for i := range ids {
				ids[i] = i + 1
			}
			return ids
		}()},
	} {
		repo := &fakeVodDeleteRepo{}
		svc, calls := newVodDeleteService(repo)
		_, err := svc.DeleteVods(context.Background(), c.ids)
		var bad InvalidInput
		if !errors.As(err, &bad) {
			t.Fatalf("%s：必须是 InvalidInput，实际 %T %v", c.name, err, err)
		}
		if len(repo.got) != 0 {
			t.Fatalf("%s：校验没过就不该打到仓库，实际 %v", c.name, repo.got)
		}
		if *calls != 0 {
			t.Fatalf("%s：没删成功不该清缓存", c.name)
		}
	}
}

// TestDeleteVodsKeepsCacheOnFailure 库错误不能被当成"删了 0 条"，且不能清缓存。
func TestDeleteVodsKeepsCacheOnFailure(t *testing.T) {
	repo := &fakeVodDeleteRepo{deleteErr: errors.New("lock wait timeout")}
	svc, calls := newVodDeleteService(repo)

	_, err := svc.DeleteVods(context.Background(), []int{5})
	if err == nil {
		t.Fatal("仓库报错时必须上抛")
	}
	var bad InvalidInput
	if errors.As(err, &bad) {
		t.Fatal("库错误不是参数错误：handler 不该把它当 400 回显")
	}
	if *calls != 0 {
		t.Fatal("删除失败不能清缓存")
	}
}

// TestDeleteVodsNoRowsDoesNotInvalidate 重复点删除（行已不存在）不该触发一次全量缓存失效。
func TestDeleteVodsNoRowsDoesNotInvalidate(t *testing.T) {
	repo := &fakeVodDeleteRepo{deleted: 0}
	svc, calls := newVodDeleteService(repo)

	n, err := svc.DeleteVods(context.Background(), []int{404})
	if err != nil || n != 0 {
		t.Fatalf("删 0 行应正常返回，实际 n=%d err=%v", n, err)
	}
	if *calls != 0 {
		t.Fatalf("没删到行不必清缓存，回调次数=%d", *calls)
	}
}

// TestUpdateVodInvalidatesViews 上下架/换分类后前台列表必须立刻失效。
func TestUpdateVodInvalidatesViews(t *testing.T) {
	repo := &fakeVodDeleteRepo{}
	svc, calls := newVodDeleteService(repo)

	if err := svc.UpdateVod(context.Background(), 12, 3, "offline", "", ""); err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if *calls != 1 {
		t.Fatalf("更新成功后要清缓存，回调次数=%d", *calls)
	}

	repo.updateErr = fmt.Errorf("db down")
	if err := svc.UpdateVod(context.Background(), 12, 3, "offline", "", ""); err == nil {
		t.Fatal("仓库报错时必须上抛")
	}
	if *calls != 1 {
		t.Fatalf("更新失败不该再清一次缓存，回调次数=%d", *calls)
	}
}
