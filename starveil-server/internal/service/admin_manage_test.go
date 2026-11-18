package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeUserAdminRepo 只实现改用户这条路径用到的方法。
//
// 嵌入接口而不是实现整套后台仓库：UpdateUser 一旦多调了别的方法（例如顺手查一次
// 用户详情），会因 nil 接口 panic 而当场暴露，而不是静默多打一次库。
type fakeUserAdminRepo struct {
	AdminManageRepo
	published map[int]bool // 组 id → 是否上架；缺省即"不存在或多已下架"
	groupErr  error        // 查组状态时的库错误
	checked   []int        // AdminGroupIsPublished 被问到的组 id
	updated   []int        // AdminUpdateUser 真正写库的组 id
}

func (f *fakeUserAdminRepo) AdminGroupIsPublished(_ context.Context, groupID int) (bool, error) {
	f.checked = append(f.checked, groupID)
	if f.groupErr != nil {
		return false, f.groupErr
	}
	return f.published[groupID], nil
}

func (f *fakeUserAdminRepo) AdminUpdateUser(
	_ context.Context, _ int64, groupID int, _ string, _ time.Time,
) error {
	f.updated = append(f.updated, groupID)
	return nil
}

// TestUpdateUserRejectsUnpublishedGroup 组不存在/已下架必须挡在写库之前。
//
// 这是 N2 的回归点：旧实现把 group_id 原样拼进 UPDATE account，后台可以把用户
// 改到一个刚删掉或已下线的组上——到期时间写进去了、权限位一条不生效，而接口
// 回的是「已更新」。运营只能从用户投诉里发现，且下一次改别的字段时看起来一切正常。
func TestUpdateUserRejectsUnpublishedGroup(t *testing.T) {
	for _, c := range []struct {
		name      string
		published map[int]bool
	}{
		{"组不存在", map[int]bool{}},
		{"组已下架", map[int]bool{9: false}},
	} {
		repo := &fakeUserAdminRepo{published: c.published}
		svc := NewAdminManageService(repo)
		err := svc.UpdateUser(context.Background(), 42, 9, "active")
		if err == nil {
			t.Fatalf("%s：应当拒绝", c.name)
		}
		var bad InvalidInput
		if !errors.As(err, &bad) {
			t.Fatalf("%s：必须是 InvalidInput（handler 靠它回 400 与可读提示），实际 %T %v", c.name, err, err)
		}
		if bad.Msg != "该会员组已下架或不存在，请先在会员组里上架" {
			t.Fatalf("%s：提示文案要能指导运营，实际 %q", c.name, bad.Msg)
		}
		if len(repo.updated) != 0 {
			t.Fatalf("%s：拒绝时不能写库，实际写了组 %v", c.name, repo.updated)
		}
	}
}

// TestUpdateUserAcceptsPublishedGroup 上架组照常放行，且校验确实问过仓库。
func TestUpdateUserAcceptsPublishedGroup(t *testing.T) {
	repo := &fakeUserAdminRepo{published: map[int]bool{9: true}}
	svc := NewAdminManageService(repo)
	if err := svc.UpdateUser(context.Background(), 42, 9, "active"); err != nil {
		t.Fatalf("上架组应放行，实际 %v", err)
	}
	if len(repo.checked) != 1 || repo.checked[0] != 9 {
		t.Fatalf("应先查组状态，实际问过 %v", repo.checked)
	}
	if len(repo.updated) != 1 || repo.updated[0] != 9 {
		t.Fatalf("应写库一次，实际 %v", repo.updated)
	}
}

// TestUpdateUserAcceptsZeroGroup 组 id 为 0 是"降级成普通用户"，不该拦也不该多查一次库。
//
// 多查一次不只是浪费：没有任何一行 account_group 是 0，按"必须上架"的规则判会把
// 这个唯一的降级入口一起封掉，用户再也回不到普通用户。
func TestUpdateUserAcceptsZeroGroup(t *testing.T) {
	repo := &fakeUserAdminRepo{}
	svc := NewAdminManageService(repo)
	if err := svc.UpdateUser(context.Background(), 42, 0, "active"); err != nil {
		t.Fatalf("0 应放行，实际 %v", err)
	}
	if len(repo.checked) != 0 {
		t.Fatalf("0 不该去查组状态，实际问过 %v", repo.checked)
	}
	if len(repo.updated) != 1 || repo.updated[0] != 0 {
		t.Fatalf("应把 group_id=0 写库，实际 %v", repo.updated)
	}
}

// TestUpdateUserSurfacesGroupLookupError 查组失败是设施故障，不能伪装成"组已下架"。
//
// 伪装成 InvalidInput 会被 handler 回 400 + 那句"请先在会员组里上架"，
// 运营会去会员组页面反复找一个人站上架着的组，而真正坏的是数据库连接。
func TestUpdateUserSurfacesGroupLookupError(t *testing.T) {
	repo := &fakeUserAdminRepo{groupErr: errors.New("dial tcp 127.0.0.1:3306: connect: connection refused")}
	svc := NewAdminManageService(repo)
	err := svc.UpdateUser(context.Background(), 42, 9, "active")
	if err == nil {
		t.Fatal("查组失败必须回错误")
	}
	var bad InvalidInput
	if errors.As(err, &bad) {
		t.Fatalf("库错误不能被当参数错误，实际 %v", err)
	}
	if len(repo.updated) != 0 {
		t.Fatalf("查组失败时不能继续写库，实际写了 %v", repo.updated)
	}
}
