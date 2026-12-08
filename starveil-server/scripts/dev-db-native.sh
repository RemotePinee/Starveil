#!/bin/sh
# 本地开发数据服务：MySQL 8.4 + Redis 7，用原生二进制跑，不依赖 docker / 虚拟机。
#
# 什么时候用它：Intel Mac（OrbStack 只支持 Apple Silicon，Docker Desktop 在这类机器上
# 要么跑嵌套虚拟化、要么慢到没法用）。版本与线上容器一致：MySQL 8.4 / Redis 7。
#
# 二进制装在 $HOME/DevEnv（本机约定：开发环境相关的一律装这里，不碰 /usr/local）：
#   $DEV_ENV/mysql   MySQL 8.4（tarball 解压）
#   $DEV_ENV/redis   Redis 7（源码编译，PREFIX 安装）
# 数据目录：$DEV_ENV/mysql-data、$DEV_ENV/redis-data。
#
# 端口与 starveil-server/.env 对齐：MySQL 13307、Redis 16379（可用环境变量覆盖）。
#
# 用法：
#   sh scripts/dev-db-native.sh start     # 起（幂等）
#   sh scripts/dev-db-native.sh stop
#   sh scripts/dev-db-native.sh status
#   sh scripts/dev-db-native.sh logs

set -eu

DEV_ENV=${DEV_ENV:-$HOME/DevEnv}
MYSQL_HOME=${MYSQL_HOME:-$DEV_ENV/mysql}
MYSQL_DATA=${MYSQL_DATA:-$DEV_ENV/mysql-data}
REDIS_HOME=${REDIS_HOME:-$DEV_ENV/redis}
REDIS_DATA=${REDIS_DATA:-$DEV_ENV/redis-data}
MYSQL_PORT=${MYSQL_PORT:-13307}
REDIS_PORT=${REDIS_PORT:-16379}
MYSQL_PASSWORD=${MYSQL_PASSWORD:-starveil_dev}
MYSQL_DATABASE=${MYSQL_DATABASE:-starveil}

mysql_running() {
	"$MYSQL_HOME/bin/mysqladmin" --socket="$MYSQL_DATA/mysql.sock" -uroot -p"$MYSQL_PASSWORD" ping >/dev/null 2>&1
}

redis_running() {
	"$REDIS_HOME/bin/redis-cli" -p "$REDIS_PORT" ping >/dev/null 2>&1
}

start_mysql() {
	if mysql_running; then
		echo "MySQL  已在 127.0.0.1:$MYSQL_PORT"
		return 0
	fi
	mkdir -p "$MYSQL_DATA"
	nohup "$MYSQL_HOME/bin/mysqld" \
		--basedir="$MYSQL_HOME" \
		--datadir="$MYSQL_DATA" \
		--port="$MYSQL_PORT" \
		--bind-address=127.0.0.1 \
		--socket="$MYSQL_DATA/mysql.sock" \
		--pid-file="$MYSQL_DATA/mysqld.pid" \
		--log-error="$MYSQL_DATA/mysqld.log" \
		--mysqlx=OFF >/dev/null 2>&1 &
	i=0
	while [ "$i" -lt 30 ]; do
		mysql_running && break
		i=$((i + 1))
		sleep 1
	done
	mysql_running || {
		echo "MySQL 没起来，看 $MYSQL_DATA/mysqld.log" >&2
		return 1
	}
	echo "MySQL  已启动 127.0.0.1:$MYSQL_PORT"
}

start_redis() {
	if redis_running; then
		echo "Redis  已在 127.0.0.1:$REDIS_PORT"
		return 0
	fi
	mkdir -p "$REDIS_DATA"
	nohup "$REDIS_HOME/bin/redis-server" \
		--port "$REDIS_PORT" \
		--bind 127.0.0.1 \
		--dir "$REDIS_DATA" \
		--save "" \
		--appendonly no >"$REDIS_DATA/redis.log" 2>&1 &
	i=0
	while [ "$i" -lt 15 ]; do
		redis_running && break
		i=$((i + 1))
		sleep 1
	done
	redis_running || {
		echo "Redis 没起来，看 $REDIS_DATA/redis.log" >&2
		return 1
	}
	echo "Redis  已启动 127.0.0.1:$REDIS_PORT"
}

start() {
	start_mysql
	start_redis
	echo
	echo "与 starveil-server/.env 对齐的连接串："
	echo "  DB_DSN=\"root:${MYSQL_PASSWORD}@tcp(127.0.0.1:${MYSQL_PORT})/${MYSQL_DATABASE}?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4\""
	echo "  REDIS_ADDR=127.0.0.1:${REDIS_PORT}"
}

stop() {
	if mysql_running; then
		"$MYSQL_HOME/bin/mysqladmin" --socket="$MYSQL_DATA/mysql.sock" -uroot -p"$MYSQL_PASSWORD" shutdown >/dev/null 2>&1 || true
		echo "MySQL  已停止"
	fi
	if redis_running; then
		"$REDIS_HOME/bin/redis-cli" -p "$REDIS_PORT" shutdown nosave >/dev/null 2>&1 || true
		echo "Redis  已停止"
	fi
}

status() {
	mysql_running && echo "MySQL  running  127.0.0.1:$MYSQL_PORT" || echo "MySQL  stopped"
	redis_running && echo "Redis  running  127.0.0.1:$REDIS_PORT" || echo "Redis  stopped"
}

logs() {
	tail -n 20 "$MYSQL_DATA/mysqld.log" 2>/dev/null || true
	echo "---- redis ----"
	tail -n 20 "$REDIS_DATA/redis.log" 2>/dev/null || true
}

case "${1:-start}" in
start) start ;;
stop) stop ;;
status) status ;;
logs) logs ;;
*)
	echo "用法: $0 {start|stop|status|logs}" >&2
	exit 2
	;;
esac
