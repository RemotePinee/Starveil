// Package migrations 内嵌迁移脚本。
//
// 与仓库其它 SQL 一样，迁移只前向：已合并的文件不允许再改（改了校验和会对不上，
// 迁移器会直接拒绝启动）。需要修正就再加一个文件。
package migrations

import "embed"

// FS 是全部迁移脚本，文件名即版本号（0001_xxx.sql）。
//
//go:embed *.sql
var FS embed.FS
