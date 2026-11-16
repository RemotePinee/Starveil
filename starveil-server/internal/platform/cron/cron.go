// Package cron 提供最小可用的 5 段 cron 表达式解析与匹配。
//
// 为什么自己写：只需要判断"这一分钟该不该跑"，标准库没有 cron，
// 引入第三方库会破坏零依赖约束；实现只覆盖业务实际会用到的写法：
//
//   - 任意
//     */n     每 n
//     a       固定值
//     a,b,c   枚举
//     a-b     区间
//     a-b/n   区间步长
//
// 不支持 @daily 这类别名与秒级（6 段）表达式，遇到就报错，不静默放过。
package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Spec 是一条解析后的表达式。
type Spec struct {
	minute, hour, dom, month, dow map[int]struct{}

	// domStar / dowStar 记录第 3、5 段是否以 `*` 开头。
	//
	// 为什么必须单独记住：Unix cron 的"日/周取或"只在两段**都受限**时成立。
	// `*` 在 parseField 里被展开成 1..31 / 0..6，展开后就看不出"这一段根本没被限制"，
	// 于是 `0 3 * * 1`（只周一的 03:00）会因为 dom 段 1..31 恒命中而每天都跑。
	domStar, dowStar bool
}

// Parse 解析 "分 时 日 月 周"。
func Parse(expr string) (Spec, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return Spec{}, fmt.Errorf("cron: 需要 5 段，得到 %d 段: %q", len(fields), expr)
	}
	minute, err := parseField(fields[0], 0, 59)
	if err != nil {
		return Spec{}, err
	}
	hour, err := parseField(fields[1], 0, 23)
	if err != nil {
		return Spec{}, err
	}
	dom, err := parseField(fields[2], 1, 31)
	if err != nil {
		return Spec{}, err
	}
	month, err := parseField(fields[3], 1, 12)
	if err != nil {
		return Spec{}, err
	}
	dow, err := parseField(fields[4], 0, 6)
	if err != nil {
		return Spec{}, err
	}
	// 只认裸 `*`：`*/2` 这类写法本身就在限制取值，不能算"这一段不作限制"，
	// 否则 `0 0 */2 * 1` 会退化成"每周一"，把隔天执行的意图吃掉。
	return Spec{
		minute: minute, hour: hour, dom: dom, month: month, dow: dow,
		domStar: fields[2] == "*",
		dowStar: fields[4] == "*",
	}, nil
}

// Match 判断给定时间（精确到分钟）是否命中。
func (s Spec) Match(t time.Time) bool {
	if _, ok := s.minute[t.Minute()]; !ok {
		return false
	}
	if _, ok := s.hour[t.Hour()]; !ok {
		return false
	}
	if _, ok := s.month[int(t.Month())]; !ok {
		return false
	}
	// 日与周是"或"关系，但只在两段都受限时取或（Vixie cron 语义）：
	// 某一段是 `*` 表示"这一段不作限制"，由另一段单独决定。两段都 `*` 就是天天命中。
	domHit := inSet(s.dom, t.Day())
	dowHit := inSet(s.dow, int(t.Weekday()))
	switch {
	case s.domStar && s.dowStar:
		return true
	case s.domStar:
		return dowHit
	case s.dowStar:
		return domHit
	default:
		return domHit || dowHit
	}
}

func inSet(set map[int]struct{}, v int) bool {
	_, ok := set[v]
	return ok
}

func parseField(field string, min, max int) (map[int]struct{}, error) {
	out := make(map[int]struct{}, max-min+1)
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("cron: 空段")
		}
		step := 1
		if i := strings.Index(part, "/"); i >= 0 {
			n, err := strconv.Atoi(part[i+1:])
			if err != nil || n <= 0 {
				return nil, fmt.Errorf("cron: 非法步长 %q", part)
			}
			step = n
			part = part[:i]
		}

		lo, hi, err := bounds(part, min, max)
		if err != nil {
			return nil, err
		}
		for v := lo; v <= hi; v += step {
			out[v] = struct{}{}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("cron: 段为空")
	}
	return out, nil
}

func bounds(part string, min, max int) (int, int, error) {
	if part == "*" {
		return min, max, nil
	}
	if strings.Contains(part, "-") {
		return parseRange(part, min, max)
	}
	return parseFixed(part, min, max)
}

// parseRange 解析 "a-b"。
func parseRange(part string, min, max int) (int, int, error) {
	se := strings.SplitN(part, "-", 2)
	lo, err1 := strconv.Atoi(se[0])
	hi, err2 := strconv.Atoi(se[1])
	if err1 != nil || err2 != nil || lo < min || hi > max || lo > hi {
		return 0, 0, fmt.Errorf("cron: 非法区间 %q", part)
	}
	return lo, hi, nil
}

// parseFixed 解析固定值。
func parseFixed(part string, min, max int) (int, int, error) {
	v, err := strconv.Atoi(part)
	if err != nil || v < min || v > max {
		return 0, 0, fmt.Errorf("cron: 非法取值 %q", part)
	}
	return v, v, nil
}
