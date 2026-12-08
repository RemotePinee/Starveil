#!/bin/sh
# 本地开发的数据服务：在 docker 里起 MySQL 与 Redis（macOS 用 OrbStack / Colima，Windows 用 WSL2，命令一样）。
#
# 为什么不用默认端口：本机可能已有别的 compose 栈占着 3306 / 6379，
# 换端口比停别人的容器安全。端口改了要同步 .env 的 DB_DSN 与 REDIS_ADDR。
# 端口可以用环境变量覆盖，避免各机器默认值不一致时来回改脚本：
#   MYSQL_PORT=13307 REDIS_PORT=16379 sh scripts/dev-db.sh start
#
# 用法：
#   sh scripts/dev-db.sh start     # 起容器（幂等）
#   sh scripts/dev-db.sh stop      # 停（保留数据）
#   sh scripts/dev-db.sh reset     # 删容器与数据卷，重建
#   sh scripts/dev-db.sh status
#
# Windows 走 `wsl -e bash scripts/dev-db.sh start`，WSL2 会把端口转发到 127.0.0.1。

set -eu

MYSQL_CONTAINER=starveil-dev-mysql
REDIS_CONTAINER=starveil-dev-redis
NETWORK=starveil-net
MYSQL_PORT=${MYSQL_PORT:-13306}
REDIS_PORT=${REDIS_PORT:-16379}
MYSQL_ROOT_PASSWORD=${MYSQL_ROOT_PASSWORD:-starveil_dev}
MYSQL_DATABASE=${MYSQL_DATABASE:-starveil}
MYSQL_IMAGE=${MYSQL_IMAGE:-mysql:8.4}
REDIS_IMAGE=${REDIS_IMAGE:-redis:7-alpine}

wait_mysql() {
	i=0
	while [ "$i" -lt 40 ]; do
		if docker exec "$MYSQL_CONTAINER" mysqladmin ping -uroot -p"$MYSQL_ROOT_PASSWORD" --silent >/dev/null 2>&1; then
			return 0
		fi
		i=$((i + 1))
		sleep 2
	done
	echo "MySQL 在 80 秒内没有就绪，检查 docker logs $MYSQL_CONTAINER" >&2
	return 1
}

start() {
	docker network inspect "$NETWORK" >/dev/null 2>&1 || docker network create "$NETWORK" >/dev/null

	if [ -z "$(docker ps -aq -f "name=^${MYSQL_CONTAINER}$")" ]; then
		docker run -d --name "$MYSQL_CONTAINER" --network "$NETWORK" \
			-p "${MYSQL_PORT}:3306" \
			-e MYSQL_ROOT_PASSWORD="$MYSQL_ROOT_PASSWORD" \
			-e MYSQL_DATABASE="$MYSQL_DATABASE" \
			"$MYSQL_IMAGE" \
			--character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci >/dev/null
		echo "已创建 $MYSQL_CONTAINER"
	else
		docker start "$MYSQL_CONTAINER" >/dev/null 2>&1 || true
	fi

	if [ -z "$(docker ps -aq -f "name=^${REDIS_CONTAINER}$")" ]; then
		docker run -d --name "$REDIS_CONTAINER" --network "$NETWORK" \
			-p "${REDIS_PORT}:6379" \
			"$REDIS_IMAGE" --appendonly no >/dev/null
		echo "已创建 $REDIS_CONTAINER"
	else
		docker start "$REDIS_CONTAINER" >/dev/null 2>&1 || true
	fi

	wait_mysql
	echo "MySQL  %s" "$(docker exec "$MYSQL_CONTAINER" mysql -uroot -p"$MYSQL_ROOT_PASSWORD" -N -e 'SELECT VERSION()' 2>/dev/null)"
	echo "Redis  %s" "$(docker exec "$REDIS_CONTAINER" redis-cli ping)"
	echo
	echo "在 Windows 侧这样连："
	echo "  DB_DSN=\"root:${MYSQL_ROOT_PASSWORD}@tcp(127.0.0.1:${MYSQL_PORT})/${MYSQL_DATABASE}?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4\""
	echo "  REDIS_ADDR=127.0.0.1:${REDIS_PORT}"
}

stop() {
	docker stop "$MYSQL_CONTAINER" "$REDIS_CONTAINER" >/dev/null 2>&1 || true
	echo "已停止（数据保留在容器里）"
}

reset() {
	docker rm -f "$MYSQL_CONTAINER" "$REDIS_CONTAINER" >/dev/null 2>&1 || true
	echo "已删除容器。下次 start 会重建空库，记得重跑 cmd/migrate"
}

status() {
	docker ps -a --filter "name=${MYSQL_CONTAINER}" --filter "name=${REDIS_CONTAINER}" \
		--format '{{.Names}}  {{.Status}}  {{.Ports}}'
}

case "${1:-start}" in
start) start ;;
stop) stop ;;
reset) reset ;;
status) status ;;
*)
	echo "用法: $0 {start|stop|reset|status}" >&2
	exit 2
	;;
esac
