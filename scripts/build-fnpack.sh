#!/usr/bin/env bash
# 飞牛 fpk（x86_64 + arm64、签名），并同时带两套前端（2026-12-07 双入口定调）：
#   app/www —— 直连端口版：应用自身账号，Vite base 为 /
#   app/ui  —— 网关前缀版：飞牛注入身份，Vite base 为 /app/techfunway-points-hub/
# 用法: ./scripts/build-fnpack.sh [amd64|arm64|both]
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"
export GOCACHE="${GOCACHE:-$ROOT_DIR/tmp/gocache}"
mkdir -p "$GOCACHE"

fnpack_build() {
  if ! fnpack cert --help >/dev/null 2>&1; then fnpack build; return; fi
  if fnpack cert status 2>&1 | grep -qi "not configured"; then
    echo "⚠️  未导入飞牛开发者证书，改用 --nosign 打调试包（此包不能提交上架）" >&2
    fnpack build --nosign
  else
    fnpack build
  fi
}

TARGETS="${1:-both}"
if [ -z "${ZIG:-}" ]; then
  for cand in "$ROOT_DIR"/../tmp/tools/zig-*/zig "$HOME/tools/zig/zig" "$(command -v zig 2>/dev/null)"; do
    if [ -n "$cand" ] && [ -x "$cand" ]; then ZIG="$cand"; break; fi
  done
fi
[ -n "${ZIG:-}" ] && [ -x "$ZIG" ] || { echo "错误：未找到 zig（brew install zig，或设 ZIG=/path/to/zig）" >&2; exit 1; }
export ZIG_GLOBAL_CACHE_DIR="${ZIG_GLOBAL_CACHE_DIR:-$ROOT_DIR/tmp/zig-cache}"
export ZIG_LOCAL_CACHE_DIR="${ZIG_LOCAL_CACHE_DIR:-$ROOT_DIR/tmp/zig-cache-local}"
mkdir -p "$ZIG_GLOBAL_CACHE_DIR" "$ZIG_LOCAL_CACHE_DIR"

FNOS_PKG_NAME="techfunway-points-hub"
# VERSION 文件写的是 v0.1.1；这里必须剥掉前导 v，否则 release 目录会变成 vv0.1.1，
# 而且 -X version.Version 注入的是「v0.1.1」，与 build-all 与 docker 产物报的「0.1.1」对不上
# （2026-12-14 打包实测发现；与 rental 脚本同一口径：先剥 v，产物名再手动加 v）。
VERSION="$(sed "s/^v//" VERSION | tr -d "[:space:]")"
BUILD_TIME="$(date +%Y-%m-%dT%H:%M:%S)"
GIT_COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
LDFLAGS="-X github.com/TechFunWay/fungo/core/version.Version=${VERSION} -X github.com/TechFunWay/fungo/core/version.BuildTime=${BUILD_TIME} -X github.com/TechFunWay/fungo/core/version.GitCommit=${GIT_COMMIT} -X github.com/TechFunWay/fungo/core/version.AppName=${FNOS_PKG_NAME}"

[ -d web ] || { echo "错误：飞牛包必须同时带 www/ 与 ui/ 两套前端，先建 web/ 再打包。" >&2; exit 1; }
for icon in fnpack/ICON.PNG fnpack/ICON_256.PNG; do
  [ -f "$icon" ] || { echo "错误：缺 $icon，先按技能 icon-design 渲染图标。" >&2; exit 1; }
done

echo "==> 构建两套前端…"
rm -rf tmp/fnos-direct-web tmp/fnos-gateway-web
mkdir -p tmp/fnos-direct-web tmp/fnos-gateway-web
npm --prefix web ci --no-audit --no-fund >/dev/null
VITE_FNOS_APP=false npm --prefix web run build >/dev/null
cp -R web/dist/. tmp/fnos-direct-web/
VITE_FNOS_APP=true VITE_BASE_PATH="/app/techfunway-points-hub/" npm --prefix web run build >/dev/null
cp -R web/dist/. tmp/fnos-gateway-web/

BUILD_DIR="release/v${VERSION}"
mkdir -p "$BUILD_DIR"

build_one() {
  ARCH="$1"; FILE_ARCH="$2"; ZTARGET="$3"; FNOS_PLATFORM="$4"
  echo "==> 编译 linux/${ARCH}（zig cc）…"
  ( cd server && CGO_ENABLED=1 GOOS=linux GOARCH="${ARCH}" CC="${ZIG} cc -target ${ZTARGET}" \
      go build -ldflags "${LDFLAGS} -linkmode external -extldflags -static" -o "../tmp/points-hub-linux-${ARCH}" . )

  PACK="${BUILD_DIR}/points-hub_${ARCH}"
  rm -rf "${PACK}"
  mkdir -p "${PACK}/app"
  cp -r fnpack/cmd fnpack/config fnpack/wizard "${PACK}/"
  cp -r fnpack/app/ui "${PACK}/app/"
  cp fnpack/ICON.PNG fnpack/ICON_256.PNG "${PACK}/"
  cp "tmp/points-hub-linux-${ARCH}" "${PACK}/app/points-hub"
  chmod +x "${PACK}/app/points-hub"
  cp -R tmp/fnos-direct-web/. "${PACK}/app/www/"
  cp -R tmp/fnos-gateway-web/. "${PACK}/app/ui/"
  sed "s|^platform.*|platform                   = ${FNOS_PLATFORM}|" fnpack/manifest > "${PACK}/manifest"
  if ! sed -i "" "s|^version.*|version                    = ${VERSION}|" "${PACK}/manifest" 2>/dev/null; then
    sed -i "s|^version.*|version                    = ${VERSION}|" "${PACK}/manifest"
  fi
  # 飞牛上架审核 2026-12-21 驳回：统一网关入口要求 os_min_version >= 1.1.3100。
  # 真源是 server/appmanifest.json 的 osMinVersion；这里做构建期硬门禁，防止再被打回。
  local osmin
  osmin=$(awk '$1=="os_min_version"{print $3}' "${PACK}/manifest")
  if ! awk -v v="${osmin}" 'BEGIN{n=split(v,a,"."); if(n<3) exit 1; exit !(a[1]+0>1 || (a[1]+0==1 && a[2]+0>1) || (a[1]+0==1 && a[2]+0==1 && a[3]+0>=3100))}'; then
    echo "错误：os_min_version=${osmin} 低于统一网关要求的 1.1.3100，飞牛上架会被审核驳回" >&2
    return 1
  fi
  find "${PACK}" -name ".DS_Store" -delete

  ( cd "${PACK}" && fnpack_build )
  if [ -f "${PACK}/${FNOS_PKG_NAME}.fpk" ]; then
    mv "${PACK}/${FNOS_PKG_NAME}.fpk" "${BUILD_DIR}/${FNOS_PKG_NAME}_v${VERSION}_${FILE_ARCH}.fpk"
  elif [ -f "${BUILD_DIR}/${FNOS_PKG_NAME}.fpk" ]; then
    mv "${BUILD_DIR}/${FNOS_PKG_NAME}.fpk" "${BUILD_DIR}/${FNOS_PKG_NAME}_v${VERSION}_${FILE_ARCH}.fpk"
  else
    echo "错误：没找到打出来的 fpk" >&2
    return 1
  fi
  rm -rf "${PACK}" "tmp/points-hub-linux-${ARCH}"
  echo "完成 ${FNOS_PKG_NAME}_v${VERSION}_${FILE_ARCH}.fpk"
}

case "${TARGETS}" in
  amd64|x86) build_one amd64 x86 x86_64-linux-musl x86 ;;
  arm64)     build_one arm64 arm64 aarch64-linux-musl arm ;;
  both)      build_one amd64 x86 x86_64-linux-musl x86 && build_one arm64 arm64 aarch64-linux-musl arm ;;
  *) echo "用法: $0 [amd64|arm64|both]" >&2; exit 1 ;;
esac

rm -rf tmp/fnos-direct-web tmp/fnos-gateway-web
echo "==> 飞牛包完成：" && ls -lh "${BUILD_DIR}"/*.fpk
