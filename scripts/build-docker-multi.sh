#!/usr/bin/env bash
# 多平台镜像（linux/amd64 + linux/arm64）导出单一 OCI 归档，不推远端。
# 产物名带 docker- 前缀：有人把它当飞牛包导入过，报「格式错误」（2026-12-02 实测）。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

IMAGE="techfunways/points-hub"
BUILDER="techfunway-points-hub-multiarch"
VERSION="$(sed "s/^v//" VERSION | tr -d "[:space:]")"
BUILD_TIME="$(date +%Y-%m-%dT%H:%M:%S)"
GIT_COMMIT="$(git -C "$ROOT_DIR" rev-parse --short HEAD 2>/dev/null || echo unknown)"
OUTPUT_DIR="release/v${VERSION}"
OUTPUT_FILE="${OUTPUT_DIR}/techfunway-points-hub-v${VERSION}-docker-multiarch.oci.tar"

command -v docker >/dev/null || { echo "错误：构建镜像需要 Docker（编译 Go 不用 Docker）" >&2; exit 1; }
mkdir -p "$OUTPUT_DIR"
rm -f "$OUTPUT_FILE"

# 合并 manifest 的单一 OCI 归档必须用 docker-container 驱动。
docker buildx inspect "$BUILDER" >/dev/null 2>&1 || docker buildx create --name "$BUILDER" --driver docker-container --use >/dev/null

# 基础镜像可以走加速地址（本机直连 registry-1.docker.io 不通时）：默认官方镜像，
# 例如 NODE_IMAGE=docker.1ms.run/library/node:22-alpine GO_IMAGE=... RUNTIME_IMAGE=... bash scripts/build-docker-multi.sh
EXTRA_ARGS=()
[ -n "${NODE_IMAGE:-}" ] && EXTRA_ARGS+=(--build-arg "NODE_IMAGE=${NODE_IMAGE}")
[ -n "${GO_IMAGE:-}" ] && EXTRA_ARGS+=(--build-arg "GO_IMAGE=${GO_IMAGE}")
[ -n "${RUNTIME_IMAGE:-}" ] && EXTRA_ARGS+=(--build-arg "RUNTIME_IMAGE=${RUNTIME_IMAGE}")
[ -n "${GOPROXY:-}" ] && EXTRA_ARGS+=(--build-arg "GOPROXY=${GOPROXY}")
[ -n "${APK_MIRROR:-}" ] && EXTRA_ARGS+=(--build-arg "APK_MIRROR=${APK_MIRROR}")
if [ -n "${HTTPS_PROXY:-}" ]; then EXTRA_ARGS+=(--build-arg "HTTPS_PROXY=${HTTPS_PROXY}" --build-arg "HTTP_PROXY=${HTTP_PROXY:-${HTTPS_PROXY}}"); fi

# 本地 replace 指向同级的 fungo 底座：用命名上下文把它带进构建，Dockerfile 里 COPY --from=fungo
FUNGO_DIR="${FUNGO_DIR:-$ROOT_DIR/../fungo}"
[ -f "$FUNGO_DIR/go.mod" ] || { echo "错误：找不到 fungo 底座（$FUNGO_DIR），可用 FUNGO_DIR 指定" >&2; exit 1; }

docker buildx build \
  --builder "$BUILDER" \
  --platform linux/amd64,linux/arm64 \
  --build-context "fungo=${FUNGO_DIR}" \
  --build-arg "VERSION=${VERSION}" \
  --build-arg "BUILD_TIME=${BUILD_TIME}" \
  --build-arg "GIT_COMMIT=${GIT_COMMIT}" \
  --build-arg "APK_MIRROR=${APK_MIRROR:-}" \
  ${EXTRA_ARGS[@]+"${EXTRA_ARGS[@]}"} \
  -t "${IMAGE}:v${VERSION}" -t "${IMAGE}:latest" \
  --output "type=oci,dest=${OUTPUT_FILE}" \
  .

echo "==> 镜像归档：${OUTPUT_FILE}"
echo "推 Docker Hub：请使用 push-dockerhub.sh points-hub ${VERSION} ${OUTPUT_FILE}"
