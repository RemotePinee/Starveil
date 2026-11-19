// 后台分类页四维筛选词（地区 / 年份 / 题材 / 语言）的校验。
//
// 单独成文件而不是继续塞进 admin_catalog.go：那个文件已经贴着 tools/gate 的
// 450 行单文件上限，再往里加校验会把增删改查挤到看不清（同 admin_catalog_validate.go 的拆法）。
package service

import (
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 单维候选值的条数与单值长度上限，与 domain 包 vod 的 extendMaxValues /
// extendMaxValueLen 对齐。
//
// 那边在编码时是静默丢弃：运营填 25 个，界面回「保存成功」，库里只剩 20 个，
// 第二天才发现筛选少了几项。所以后台必须在保存这一步就拦下来。
const (
	extendMaxValues   = 20
	extendMaxValueLen = 32
)

// validateCategoryExtend 校验四维候选值，超限的错误指名是哪一维。
//
// handler 把这条文案原样回给后台表单，运营能直接看到是哪一维超了，所以不包
// `service:` 前缀（那个前缀会被后台的 errorText 当成技术噪声换成「保存失败，请重试」）。
func validateCategoryExtend(c mysql.CategoryRow) error {
	for _, d := range [][2]string{
		{"地区", c.ExtendArea}, {"年份", c.ExtendYear},
		{"题材", c.ExtendClass}, {"语言", c.ExtendLang},
	} {
		if err := validateExtendValues(d[0], d[1]); err != nil {
			return err
		}
	}
	return nil
}

// validateExtendValues 校验一维：最多 20 个候选值，单个值最多 32 个字。
//
// 长度按 rune 计——中文一个字是 3 个 byte，按 byte 算会把 11 个字判成超长。
// 计数口径跟着落库时的清洗走（去空白、去空项、重复只算一个），分隔符也与
// mysql 的 splitExtend 同一套：两边不一致，报出来的「当前 N 个」会和运营
// 在输入框里数出来的对不上。
func validateExtendValues(label, raw string) error {
	seen := make(map[string]struct{}, extendMaxValues)
	for _, item := range strings.FieldsFunc(raw, isExtendSep) {
		v := strings.TrimSpace(item)
		if v == "" {
			continue
		}
		if n := len([]rune(v)); n > extendMaxValueLen {
			return fmt.Errorf("分类保存失败：%s的「%s」有 %d 个字，单个最多 %d 个", label, v, n, extendMaxValueLen)
		}
		seen[v] = struct{}{}
	}
	if n := len(seen); n > extendMaxValues {
		return fmt.Errorf("分类保存失败：%s最多 %d 个，当前 %d 个", label, extendMaxValues, n)
	}
	return nil
}

// isExtendSep 是候选值之间的分隔符，与 mysql 包 splitExtend 同一集合：
// 旧 macCMS 的数据里中英文逗号、分号、竖线都出现过。
func isExtendSep(r rune) bool {
	return strings.ContainsRune(",，;；|", r)
}
