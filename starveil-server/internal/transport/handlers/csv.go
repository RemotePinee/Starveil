package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// csvFormulaPrefixes 是表格软件会当成公式的起始字符（纯 ASCII，可作常量）。
//
// 常量而不是切片变量：它是"用户输入会不会升级成公式"的判定依据，
// 运行时可改写等于把这条防线交给任意代码。
const csvFormulaPrefixes = "=+-@"

// csvSafe 给可能被当成公式的值加前缀单引号。
//
// 导出的字段（昵称、留言、实名、订单备注）全部可由用户填写：Excel/WPS 打开
// CSV 时，以 = + - @ 开头的内容会被当公式执行（DDE、外链取数），
// 运营在自己的机器上打开导出文件就等于替攻击者跑了一次。单引号是各家表格
// 软件公认的"按文本处理"写法，粘回表格后肉眼看不到它。
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune(csvFormulaPrefixes, rune(v[0])) {
		return "'" + v
	}
	return v
}

// safeRow 逐列转义，避免漏掉某一列。
func safeRow(row []string) []string {
	out := make([]string, len(row))
	for i, v := range row {
		out[i] = csvSafe(v)
	}
	return out
}

// writeCSV 统一导出格式：UTF-8 BOM + CRLF，Excel 打开中文不乱码。
//
// 表头由代码写死，不做转义；数据行一律过 csvSafe。
func writeCSV(w http.ResponseWriter, name string, header []string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=%s-%s.csv", name, time.Now().Format("20060102")))
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})

	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	for _, row := range rows {
		_ = cw.Write(safeRow(row))
	}
	cw.Flush()
}
