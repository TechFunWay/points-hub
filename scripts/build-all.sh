#!/usr/bin/env bash
# 全平台编译打包：Windows / Linux / macOS 三平台产物 + 部署文件，输出 release/v<版本>/。
# 顺序：先本脚本，再 scripts/build-fnpack.sh 与 scripts/build-docker-multi.sh。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

# CI / DSH 环境可能把 HOME 指到不可写目录，编译缓存显式落到仓库内。
export GOCACHE="${GOCACHE:-$ROOT_DIR/tmp/gocache}"
mkdir -p "$GOCACHE"

APP_NAME="points-hub"
PKG_PREFIX="techfunway-points-hub"
VERSION="$(sed "s/^v//" VERSION | tr -d "[:space:]")"
BUILD_TIME="$(date +%Y-%m-%dT%H:%M:%S)"
GIT_COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
# -s -w 去符号表与 DWARF：家族口径（2026-12-12），实测减约 37% 体积
LDFLAGS="-s -w -X github.com/TechFunWay/fungo/core/version.Version=${VERSION} -X github.com/TechFunWay/fungo/core/version.BuildTime=${BUILD_TIME} -X github.com/TechFunWay/fungo/core/version.GitCommit=${GIT_COMMIT} -X github.com/TechFunWay/fungo/core/version.AppName=${PKG_PREFIX}"

find_zig() {
  [ -n "${ZIG:-}" ] && return 0
  for cand in "$ROOT_DIR"/../tmp/tools/zig-*/zig "$HOME/tools/zig/zig" "$(command -v zig 2>/dev/null)"; do
    if [ -n "$cand" ] && [ -x "$cand" ]; then ZIG="$cand"; return 0; fi
  done
  return 1
}

# 二进制按路线 B 从同目录读前端，前端必须先构建。
if [ -d web ]; then
  echo "==> 构建前端（直连版）…"
  VITE_FNOS_APP=false npm --prefix web ci --no-audit --no-fund
  VITE_FNOS_APP=false npm --prefix web run build
  rm -rf server/static/dist
  mkdir -p server/static/dist
  cp -R web/dist/. server/static/dist/
else
  echo "!! 没有 web/ 目录：本次只出后端二进制；前端建好后重跑。" >&2
fi

BUILD_DIR="release/v${VERSION}"
rm -rf "$BUILD_DIR"
mkdir -p "$BUILD_DIR"

for PLATFORM in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
  GOOS="${PLATFORM%%/*}"
  GOARCH="${PLATFORM##*/}"
  # 用户只认 macos，不认 Go 的 darwin 叫法；编译仍必须 GOOS=darwin。
  LABEL="${GOOS/darwin/macos}"
  OUTPUT_NAME="${PKG_PREFIX}-v${VERSION}-${LABEL}-${GOARCH}"
  echo "==> ${OUTPUT_NAME}"

  if [ "$GOOS" = "linux" ]; then
    find_zig || { echo "错误：未找到 zig（brew install zig，或设 ZIG=/path/to/zig）" >&2; exit 1; }
    export ZIG_GLOBAL_CACHE_DIR="${ZIG_GLOBAL_CACHE_DIR:-$ROOT_DIR/tmp/zig-cache}"
    export ZIG_LOCAL_CACHE_DIR="${ZIG_LOCAL_CACHE_DIR:-$ROOT_DIR/tmp/zig-cache-local}"
    mkdir -p "$ZIG_GLOBAL_CACHE_DIR" "$ZIG_LOCAL_CACHE_DIR"
    if [ "$GOARCH" = "amd64" ]; then ZIG_TARGET="x86_64-linux-musl"; else ZIG_TARGET="aarch64-linux-musl"; fi
    ( cd server && CGO_ENABLED=1 GOOS=linux GOARCH="$GOARCH" CC="$ZIG cc -target $ZIG_TARGET" \
        go build -ldflags "${LDFLAGS} -linkmode external -extldflags -static" -o "../tmp/${OUTPUT_NAME}" . )
  elif [ "$GOOS" = "windows" ]; then
    command -v x86_64-w64-mingw32-gcc >/dev/null || { echo "错误：先 brew install mingw-w64" >&2; exit 1; }
    ( cd server && CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc \
        go build -ldflags "${LDFLAGS} -extldflags -static" -o "../tmp/${OUTPUT_NAME}.exe" . )
  else
    ( cd server && CGO_ENABLED=1 GOOS=darwin GOARCH="$GOARCH" go build -ldflags "$LDFLAGS" -o "../tmp/${OUTPUT_NAME}" . )
  fi

  STAGE="${BUILD_DIR}/${OUTPUT_NAME}"
  mkdir -p "$STAGE"
  if [ "$GOOS" = "windows" ]; then
    cp "tmp/${OUTPUT_NAME}.exe" "${STAGE}/${APP_NAME}.exe"
    rm -f "tmp/${OUTPUT_NAME}.exe"
  else
    cp "tmp/${OUTPUT_NAME}" "${STAGE}/${APP_NAME}"
    rm -f "tmp/${OUTPUT_NAME}"
  fi
  if [ -d server/static/dist ]; then
    cp -R server/static/dist "${STAGE}/www"
  fi
  # 平台入口脚本与二进制同目录：Windows 双击「启动.bat」才成立（技能 app-setup）。
  # 按平台分开放（2026-12-14 修）：此前 scripts/platform/* 全量塞进每个包，
  # mac/Linux 包里躺着 .bat、Windows 包里躺着 .sh，用户看着像装错了包。
  case "$GOOS" in
    windows)
      if [ -d scripts/platform/windows ]; then cp scripts/platform/windows/* "${STAGE}/"; fi
      ;;
    *)
      if [ -d scripts/platform/unix ]; then
        cp scripts/platform/unix/*.sh "${STAGE}/"
        chmod +x "${STAGE}"/*.sh
      fi
      ;;
  esac
  find "$STAGE" -name ".DS_Store" -delete

  cd "$BUILD_DIR"
  if [ "$GOOS" = "windows" ]; then
    # Info-ZIP 不为中文文件名置 UTF-8 标志位，Windows 资源管理器解压会乱码；
    # 统一走 Python zipfile（与家族其他应用一致）。
    ( cd "$ROOT_DIR" && python3 scripts/mkzip.py "$BUILD_DIR" "${OUTPUT_NAME}" )
  else
    COPYFILE_DISABLE=1 tar czf "${OUTPUT_NAME}.tar.gz" "${OUTPUT_NAME}"
  fi
  cd "$ROOT_DIR"
  rm -rf "$STAGE"
done

if [ -f deploy/docker-compose.yml ]; then
  sed "s|techfunways/points-hub:latest|techfunways/points-hub:v${VERSION}|g" deploy/docker-compose.yml > "${BUILD_DIR}/docker-compose.v${VERSION}.yml"
  cp deploy/docker-compose.yml "${BUILD_DIR}/docker-compose.latest.yml"
fi
cp CHANGELOG.md "${BUILD_DIR}/CHANGELOG.md"
if [ -f scripts/RELEASE-README.txt ]; then
  cp scripts/RELEASE-README.txt "${BUILD_DIR}/"
fi
( cd "$BUILD_DIR" && shasum -a 256 *.tar.gz *.zip *.fpk > SHA256SUMS 2>/dev/null || true )

echo "==> 三平台产物完成：${BUILD_DIR}/"
ls -lh "$BUILD_DIR"