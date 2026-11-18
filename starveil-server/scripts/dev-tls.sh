#!/bin/sh
# 本机联调用的 TLS 终止：mkcert 出证书 + 生成 Caddyfile，两者都落在 <repo>/starveil-server/.dev-tls/。
#
# 为什么要真证书而不是放行明文：联调要验的正是 HTTPS 下才成立的东西——
# cookie 的 Secure 标记（服务端按 X-Forwarded-Proto 判定）、CSRF 双提交、
# 以及"客户端只信任系统 CA"这条安全基线。放行明文能连上，但那些链路就测不到了，
# 而且 verifySecurityBaseline 会把 cleartextTrafficPermitted="true" 判红。
#
# 用法：
#   sh scripts/dev-tls.sh                 # 自动取本机局域网 IP，生成证书与 Caddyfile
#   sh scripts/dev-tls.sh 192.168.1.188   # 指定主机名/IP（手机就用这个地址连）
#   sh scripts/dev-tls.sh run             # 前台起 caddy（Ctrl+C 停）
#   sh scripts/dev-tls.sh clean           # 删掉 .dev-tls/（证书与配置）
#
# 依赖（Windows 侧，winget 装一次）：
#   winget install FiloSottile.mkcert CaddyServer.Caddy
#
# 手机要信任这份 CA，否则 App 握手失败：
#   mkcert -CAROOT   → 把目录里的 rootCA.pem 装成「CA 证书」
#   （debug 包的 network_security_config 带 debug-overrides，信任用户 CA；release 不信任）

set -eu

cd "$(dirname "$0")/.."
OUT=.dev-tls
PORT=8443

usage() {
	echo "用法: $0 [<主机名或IP>|run|clean]" >&2
	exit 2
}

# 本机局域网 IP：优先 192.168.x（家用/办公网段），避免误取 Docker/WSL 的虚拟网卡。
detect_host() {
	ipconfig 2>/dev/null \
		| tr -d '\r' \
		| grep -oE '\b(192\.168\.[0-9]{1,3}\.[0-9]{1,3}|10\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}|172\.(1[6-9]|2[0-9]|3[01])\.[0-9]{1,3}\.[0-9]{1,3})\b' \
		| head -n 1
}

# 解析已安装的工具路径。
#
# 不能只靠 `command -v`：winget 装到 %LOCALAPPDATA%\Microsoft\WinGet\Links\ 之后，
# 已经打开的 shell（比如打包脚本所在的这个）PATH 里还没有它，裸名字找不到。
# 所以先查 PATH，再直接落到 WinGet 的 Links 目录。
TOOL=
tool() {
	if [ -n "$TOOL" ]; then
		return 0
	fi
	if p=$(command -v "$1" 2>/dev/null); then
		TOOL=$p
		return 0
	fi
	p="$LOCALAPPDATA/Microsoft/WinGet/Links/$1.exe"
	if [ -e "$p" ]; then
		TOOL=$p
		return 0
	fi
	echo "找不到 $1。先装：winget install FiloSottile.mkcert CaddyServer.Caddy" >&2
	exit 1
}

case "${1:-}" in
run)
	[ -f "$OUT/Caddyfile" ] || { echo "还没有 $OUT/Caddyfile，先跑一次 $0" >&2; exit 1; }
	tool caddy
	# 在 .dev-tls/ 里起：Caddyfile 里的证书路径是相对路径，caddy 按**当前工作目录**解析
	cd "$OUT"
	exec "$TOOL" run --config Caddyfile
	;;
clean)
	rm -rf "$OUT"
	echo "已删除 $OUT（手机上的 CA 不受影响，要撤销请用 mkcert -uninstall）"
	exit 0
	;;
-*|"")
	;;
*)
	;;
esac

HOST=${1:-}
if [ -z "$HOST" ]; then
	HOST=$(detect_host)
fi
if [ -z "$HOST" ]; then
	echo "取不到本机局域网 IP，请显式传一个：$0 192.168.1.188" >&2
	exit 1
fi

tool mkcert
MKCERT=$TOOL
mkdir -p "$OUT"

# 这里**不**调用 `mkcert -install`：Windows 装根证书会弹系统的确认框
# （"你要安装来自某个认证机构的证书吗"），无人值守的脚本会一直卡在那里等点击。
# 证书本身不需要系统信任也能用：手机装 rootCA.pem 即可，PC 自检用 curl --cacert。
# 想让 Windows 自己也信任（浏览器里不报警），手动跑一次并在弹框点「是」：
#   "$MKCERT" -install
# 证书带 SAN：手机用 https://<HOST>:8443 访问，主机名必须与证书一致
"$MKCERT" -cert-file "$OUT/$HOST.pem" -key-file "$OUT/$HOST-key.pem" "$HOST" >/dev/null

cat >"$OUT/Caddyfile" <<EOF
# 由 scripts/dev-tls.sh 生成，不要手改（改了请连脚本一起改）。
# 只监听局域网单端口，反代到本机 8080；X-Forwarded-Proto 由 caddy 自动补成 https，
# 服务端据此给会话 cookie 打 Secure。
#
# auto_https 的自动 HTTP->HTTPS 跳转要额外占 80 端口：联调只要 8443，
# 别为了一条跳转去抢 80（本机常有别的服务在用）。
{
	auto_https disable_redirects
}

https://$HOST:$PORT {
	tls $HOST.pem $HOST-key.pem
	reverse_proxy 127.0.0.1:8080
}
EOF

ca_root=$("$MKCERT" -CAROOT | tr -d '\r')
cat <<EOF
已生成：
  $OUT/$HOST.pem
  $OUT/$HOST-key.pem
  $OUT/Caddyfile

接下来三步：
1) 起 TLS 终止（前台，Ctrl+C 停）：
     sh scripts/dev-tls.sh run
2) 首次放行入站端口（管理员 PowerShell，一次即可）：
     netsh advfirewall firewall add rule name="starveil-dev-$PORT" dir=in action=allow protocol=TCP localport=$PORT
3) 客户端指向它，然后重新出 debug 包（resValue 是编译期注入）：
     local.properties: starveil.apiHost=https://$HOST:$PORT
     ./gradlew :app:assembleDebug

手机侧：把 CA 根证书装成「CA 证书」（设置 → 安全 → 加密与凭据 → 安装证书 → CA 证书）：
  $ca_root/rootCA.pem
自检：PC 上 curl --cacert "$ca_root/rootCA.pem" https://$HOST:$PORT/readyz
EOF
