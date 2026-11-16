#!/usr/bin/env bash
# 下载 ip2region 地区库到 data/ip2region.xdb。
#
# 为什么不入库：11MB 二进制进 git 会让 clone 变慢，且它只是运行期数据，
# 换库版本时也不需要留下一串历史 blob。仓库只留这个脚本，本地与部署机按需拉。
#
# 用法：
#   ./scripts/fetch-geoip.sh          已存在就跳过
#   ./scripts/fetch-geoip.sh --force  重新下载（库过期时用）
#
# 下载完成后重启 api：GEOIP_XDB 默认就是 data/ip2region.xdb。
# 没有这个文件服务照常启动，只是 account.region 一直为空（后台分布页会空着）。
set -euo pipefail

URL="https://cdn.jsdelivr.net/gh/lionsoul2014/ip2region@v2.11.0/data/ip2region.xdb"
# 完整库约 11MB。小于 10MB 一定是被 CDN 截断或拿到了错误页，
# 带进服务会在 Open 时读头失败——宁可在下载这一步就报错。
MIN_BYTES=$((10 * 1024 * 1024))
FORCE=0

for arg in "$@"; do
  case "$arg" in
    --force) FORCE=1 ;;
    -h | --help)
      sed -n '2,15p' "$0"
      exit 0
      ;;
    *)
      echo "未知参数：$arg（只支持 --force）" >&2
      exit 2
      ;;
  esac
done

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/data/ip2region.xdb"
TMP="$OUT.part"

mkdir -p "$(dirname "$OUT")"

if [ -s "$OUT" ] && [ "$FORCE" -ne 1 ]; then
  echo "==> 已存在，跳过：$OUT（要更新加 --force）"
  exit 0
fi

cleanup() { rm -f "$TMP"; }
trap cleanup EXIT

echo "==> 下载 $URL"
if ! curl -fSL --retry 3 --connect-timeout 15 -o "$TMP" "$URL"; then
  echo "下载失败：$URL 不可达。" >&2
  echo "可手动下载后放到 $OUT；在无法直连 CDN 的机器上，从其它机器拷这个文件也可以。" >&2
  exit 1
fi

SIZE=$(wc -c <"$TMP" | tr -d ' ')
if [ "$SIZE" -lt "$MIN_BYTES" ]; then
  echo "文件不完整：$SIZE 字节，期望至少 $MIN_BYTES 字节。" >&2
  echo "多半是 CDN 返回了错误页或被截断，请重试或手动下载。" >&2
  exit 1
fi

mv -f "$TMP" "$OUT"
echo "==> 完成：$OUT（$SIZE 字节）"
echo "    重启 api 生效；可用 GEOIP_XDB 指定其它路径。"
