#!/bin/sh
# 把 Go 侧的契约快照同步到 Kotlin 侧。
#
# 唯一来源是 starveil-server/internal/transport/dto/testdata/contract/*.json：
# 那些文件由 dto 包里的具名 struct 生成
# （go test ./internal/transport/dto -run TestContract -update）。
# core/network/src/test/resources/contract/ 只是消费者的副本——不要在这里手改，
# 手改会被 Go 侧的 TestContractFixturesInSync 判红。
#
# 用法：sh starveil-server/scripts/sync-contract.sh（在任意目录执行都可以）
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
server_dir=$(CDPATH= cd -- "$script_dir/.." && pwd)
repo_root=$(CDPATH= cd -- "$server_dir/.." && pwd)

src="$server_dir/internal/transport/dto/testdata/contract"
android_dst="$repo_root/core/network/src/test/resources/contract"
ios_dst="$repo_root/starveil-ios/Tests/ContractFixtures"

if [ ! -d "$src" ]; then
	echo "找不到 Go 侧快照目录：$src" >&2
	exit 1
fi

for dst in "$android_dst" "$ios_dst"; do
	mkdir -p "$dst"
	# 先清掉旧副本：Go 侧删掉的快照不能在客户端变成"没人管的孤儿文件"。
	rm -f "$dst"/*.json
	cp "$src"/*.json "$dst"/
	count=$(ls "$dst"/*.json | wc -l | tr -d ' ')
	echo "已同步 $count 份契约快照 -> $dst"
done
