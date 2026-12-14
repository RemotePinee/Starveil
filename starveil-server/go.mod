module github.com/RemotePinee/starveil-server

go 1.26

// 标准库漏洞修复在 1.26.12（含 GO-2026-7037 等 5 项）；固定 toolchain，避免本机旧补丁直接产出线上二进制。
toolchain go1.26.12

require (
	github.com/gen2brain/webp v0.6.4
	github.com/go-sql-driver/mysql v1.10.0
	github.com/lionsoul2014/ip2region/binding/golang v0.0.0-20261112022628-200f4cc7a645
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/ebitengine/purego v0.10.1 // indirect
)
