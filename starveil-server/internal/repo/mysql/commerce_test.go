package mysql

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/migrations"
)

// 卡密核销与建单链路上"改一行就静默错账"的纯函数与 SQL 形状。
//
// 这里不接数据库（与 payment_test.go / refund_test.go 同口径）：断言验的是换算口径与
// 语句槽位，它们出错的症状——口令按耗时被逐位试出来、卡密发的会员在订单表里查不到来源、
// 金额在元/分之间往返差一分、发放区间没落库导致退款回退不了——都不会让编译或联调报错。

// TestCardPasswordMatches 锁住恒定时间比较的行为：完全一致才放行。
//
// 换成普通 != 时行为一样，差别只在耗时上——所以这条用例只能保证"没改坏行为"，
// 真正挡住逐位爆破的是 cardPasswordMatches 里的 ConstantTimeCompare。
func TestCardPasswordMatches(t *testing.T) {
	cases := []struct {
		name          string
		stored, given string
		want          bool
	}{
		{"完全一致放行", "Ab3xY9", "Ab3xY9", true},
		{"等长但差一个字符", "Ab3xY9", "Ab3xY8", false},
		{"长度不同直接拒", "Ab3xY9", "Ab3xY99", false},
		{"库里的口令更长", "Ab3xY9Z", "Ab3xY9", false},
		// 空==空按原行为放行：空口令在 service 层就被 ErrWeakInput 挡掉了，
		// 这里额外加一条"空即拒"反而是另一种行为，不在本次改动范围内。
		{"两侧都为空按原行为", "", "", true},
	}
	for _, c := range cases {
		if got := cardPasswordMatches(c.stored, c.given); got != c.want {
			t.Fatalf("%s：cardPasswordMatches(%q, %q) = %v，期望 %v",
				c.name, c.stored, c.given, got, c.want)
		}
	}
}

// TestCardOrderSQLShape 锁住"卡密发的会员必须留下一条订单"。
//
// 少了 payment='card'：这张单看起来就是一笔 0 元现金单，日对账会把它当成"平台少给了钱"。
// 少了 grant_from/grant_to：退款只能按"总时长减天数"回退，多单叠加时多扣用户时间。
// 少了 plan_id=0：卡表上没有套餐字段，写任何非零值都是在编造"这张卡对应哪档套餐"。
func TestCardOrderSQLShape(t *testing.T) {
	for _, want := range []string{
		"VALUES (?,?,0,0,'card','paid','',0,",
		"granted_at",
		"grant_from, grant_to",
	} {
		if !strings.Contains(insertCardOrderSQL, want) {
			t.Fatalf("卡密订单插入缺少 %q\n%s", want, insertCardOrderSQL)
		}
	}
	// 列数与占位符必须对得上：错位会把天数写进 group_id、或把时间写进金额。
	if got, want := strings.Count(insertCardOrderSQL, "?"), 9; got != want {
		t.Fatalf("卡密订单插入应有 %d 个占位符，实际 %d\n%s", want, got, insertCardOrderSQL)
	}
}

// TestCardOrderNoFormat 锁住卡密单号与 service.NewOrderNo 同格式。
//
// 两份实现（repo 与 service）各自生成单号，格式一旦漂移，后台按单号前缀倒查
// "这条会员是卡密发的还是买的"就会漏单。
func TestCardOrderNoFormat(t *testing.T) {
	now := time.Unix(1763318400, 0)
	re := regexp.MustCompile(`^SF1763318400[0-9A-F]{6}$`)
	for i := 0; i < 8; i++ {
		if got := newCardOrderNo(now); !re.MatchString(got) {
			t.Fatalf("单号格式不符（应为 SF+秒级时间戳+6 位大写十六进制）: %q", got)
		}
	}
	if a, b := newCardOrderNo(now), newCardOrderNo(now); a == b {
		t.Fatalf("同一秒内两次生成的单号不能相同（否则撞 uk_order_no）: %q", a)
	}
}

// TestCentsToYuanIsOneWay 锁住"分 → 元"的单向换算。
//
// 反过来的 int64(amount*100+0.5) 才是危险的：29.90 在 float64 里不精确，
// 往返一次可能差一分，而回调比对金额用的是整数分——差一分就是"金额不符、拒绝结算"。
func TestCentsToYuanIsOneWay(t *testing.T) {
	cases := []struct {
		cents int64
		want  float64
	}{
		{2990, 29.90},
		{1, 0.01},
		{1990, 19.90},
		{10000000, 100000.00},
		{0, 0},
	}
	for _, c := range cases {
		if got := centsToYuan(c.cents); got != c.want {
			t.Fatalf("centsToYuan(%d) = %v，期望 %v", c.cents, got, c.want)
		}
	}
}

// TestOrderGrantWindowMigration 锁住 0055 的两列与可空语义。
//
// 不加这两列：结算拿不到区间，退款永远走旧口径（多单叠加多扣）。
// 设成 NOT NULL 且默认 0000-00-00：老订单会被当成"区间是 0 点"，退款把它回退到
// 1970 年，比多扣更糟；必须是 NULL。
func TestOrderGrantWindowMigration(t *testing.T) {
	body, err := migrations.FS.ReadFile("0055_order_grant_window.sql")
	if err != nil {
		t.Fatalf("读取发放区间迁移失败: %v", err)
	}
	text := string(body)
	for _, want := range []string{"ALTER TABLE `order`", "`grant_from`", "`grant_to`", "DATETIME(3) NULL"} {
		if !strings.Contains(text, want) {
			t.Fatalf("0055 迁移缺少 %q", want)
		}
	}
	if strings.Contains(text, "grant_from` DATETIME(3) NOT NULL") {
		t.Fatal("grant_from 必须可空：老订单没有区间，写 NOT NULL 会把它变成 0 点")
	}
}
