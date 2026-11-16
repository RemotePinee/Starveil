#!/bin/sh
# 用 .env 里的配置执行一个命令（本地开发用）。
#
# 为什么不把 export 塞进 Makefile 每一行：.env 的 DSN 含 & 与引号，
# 在 make recipe 里内联容易在不同 shell 下解析成两回事。集中到一个脚本，
# 只做「设环境变量 + exec」，出了问题只需要看这一处。
#
# 用法：
#   sh scripts/dev-run.sh go run ./cmd/api
#   sh scripts/dev-run.sh go run ./cmd/migrate
#   sh scripts/dev-run.sh go run ./tools/smoke
#
# .env 不存在时直接透传当前环境（CI 就是这样跑的）。

set -eu

cd "$(dirname "$0")/.."

if [ -f .env ]; then
	set -a
	# shellcheck disable=SC1091
	. ./.env
	set +a
fi

exec "$@"
