package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// fakePlayerAdminRepo 只实现播放器保存与会员组删除这两个方法。
//
// 嵌入接口而不是实现整套后台仓库：多用到一个方法就会因 nil 接口 panic 而当场暴露——
// 正好用来说清"校验没通过时根本没走到仓库"。
type fakePlayerAdminRepo struct {
	AdminCatalogRepo
	saved     []mysql.PlayerAdminRow
	deleteErr error
}

func (f *fakePlayerAdminRepo) AdminSavePlayer(
	_ context.Context, p mysql.PlayerAdminRow,
) (int, error) {
	f.saved = append(f.saved, p)
	return 7, nil
}

func (f *fakePlayerAdminRepo) AdminDeleteGroup(_ context.Context, _ int) error {
	return f.deleteErr
}

// parsePlayerRow 是一条「需要解析」的线路配置，地址由用例替换。
func parsePlayerRow(parseURL string) mysql.PlayerAdminRow {
	return mysql.PlayerAdminRow{
		Code: "bfzy", ShowName: "暴风资源", NeedParse: 1, ParseURL: parseURL, Status: "published",
	}
}

// TestSavePlayerRejectsDangerousScheme：解析地址会被客户端拼进 WebView，
// file: 读本机文件、javascript: 执行脚本、data: 载入内联 HTML，
// 任何一种都等于把设备交给一个后台表单，必须在保存时就拦住。
func TestSavePlayerRejectsDangerousScheme(t *testing.T) {
	cases := []string{
		"file:///etc/passwd",
		"javascript:alert(document.cookie)",
		"data:text/html,<script>alert(1)</script>",
	}
	for _, raw := range cases {
		repo := &fakePlayerAdminRepo{}
		svc := NewAdminCatalogService(repo)
		if _, err := svc.SavePlayer(context.Background(), parsePlayerRow(raw)); err == nil {
			t.Fatalf("%q 应当被拒绝", raw)
		}
		// 拒绝之后不能落库：存下来就等于下一次播放直接用它
		if len(repo.saved) != 0 {
			t.Fatalf("%q 被拒绝后不该落库", raw)
		}
	}
}

// TestSavePlayerRejectsEmptyHost：scheme 对了但没有主机名，拼进 WebView 打不开，
// 而且这种"看起来像地址"的串最难排查。
func TestSavePlayerRejectsEmptyHost(t *testing.T) {
	cases := []string{
		"https://",
		"http:///parse?url=",
		// 漏写 scheme：url.Parse 不报错，只给空 scheme，必须由我们拒绝
		"parse.example.com/?url=",
	}
	for _, raw := range cases {
		repo := &fakePlayerAdminRepo{}
		svc := NewAdminCatalogService(repo)
		if _, err := svc.SavePlayer(context.Background(), parsePlayerRow(raw)); err == nil {
			t.Fatalf("%q 没有主机名，应当被拒绝", raw)
		}
		if len(repo.saved) != 0 {
			t.Fatalf("%q 被拒绝后不该落库", raw)
		}
	}
}

// TestSavePlayerAcceptsHTTPS 是正面用例：正常解析地址照旧能存，
// 且首尾空格在落库前就被去掉（否则拼进 WebView 会带进一个空格）。
func TestSavePlayerAcceptsHTTPS(t *testing.T) {
	repo := &fakePlayerAdminRepo{}
	svc := NewAdminCatalogService(repo)
	id, err := svc.SavePlayer(context.Background(), parsePlayerRow("  https://jx.example.com/?url=  "))
	if err != nil {
		t.Fatalf("正常的 https 解析地址不该被拒: %v", err)
	}
	if id != 7 || len(repo.saved) != 1 {
		t.Fatalf("应当落库一次，实际 id=%d 条数=%d", id, len(repo.saved))
	}
	if got := repo.saved[0].ParseURL; got != "https://jx.example.com/?url=" {
		t.Fatalf("落库地址应当去掉首尾空格，实际 %q", got)
	}
}

// TestSavePlayerNeedsURLOnlyWhenParsing：不需要解析的线路可以不填地址；
// 一旦选了「需要解析」就必须填，而且填了就要过 URL 校验。
func TestSavePlayerNeedsURLOnlyWhenParsing(t *testing.T) {
	repo := &fakePlayerAdminRepo{}
	svc := NewAdminCatalogService(repo)

	plain := parsePlayerRow("")
	plain.NeedParse = 0
	if _, err := svc.SavePlayer(context.Background(), plain); err != nil {
		t.Fatalf("不需要解析时允许不填地址: %v", err)
	}

	plan := parsePlayerRow("")
	plan.NeedParse = 1
	if _, err := svc.SavePlayer(context.Background(), plan); err == nil {
		t.Fatal("选了需要解析却没填地址，应当被拒绝")
	}
}

// TestDeleteGroupKeepsHasPlansMessage：组下还挂着套餐时，仓库那句
// "去价目表下架或改组"必须原样给运营看，不能被折成「删除失败，请重试」。
func TestDeleteGroupKeepsHasPlansMessage(t *testing.T) {
	want := fmt.Errorf("%w（当前 2 个）", mysql.ErrGroupHasPlans)
	svc := NewAdminCatalogService(&fakePlayerAdminRepo{deleteErr: want})

	err := svc.DeleteGroup(context.Background(), 5)
	if !errors.Is(err, mysql.ErrGroupHasPlans) {
		t.Fatalf("应当保留 ErrGroupHasPlans 哨兵，实际 %v", err)
	}
	if err.Error() != want.Error() {
		t.Fatalf("文案应当原样透传，实际 %q", err.Error())
	}
	if strings.Contains(err.Error(), "删除会员组失败") {
		t.Fatal("业务规则错误不该包 service: 前缀，后台会把它折成通用提示")
	}
}
