# 多阶段：Node 构建前端 → Go 构建后端（CGO + SQLite）→ Alpine 运行。
# 只有构建镜像才用 Docker；日常编译走本机工具链（scripts/build-all.sh）。
ARG VERSION=dev
ARG APK_MIRROR=
ARG BUILD_TIME=unknown
ARG GIT_COMMIT=unknown
# 基础镜像可用构建参数换成加速地址（2026-12-14：本机直连 registry-1.docker.io 不通，
# 换 docker.1ms.run 才拉得动；默认仍是官方镜像，不发版不需要改）。
ARG NODE_IMAGE=node:22-alpine
ARG GO_IMAGE=golang:1.26-alpine
ARG RUNTIME_IMAGE=alpine:3.20
# Go 模块代理：默认官方；本机直连 proxy.golang.org 不通时可传 https://goproxy.cn,direct
ARG GOPROXY=https://proxy.golang.org,direct

FROM ${NODE_IMAGE} AS frontend
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
ENV VITE_FNOS_APP=false
RUN npm run build

FROM ${GO_IMAGE} AS backend
ARG VERSION
ARG APK_MIRROR=
ARG BUILD_TIME
ARG GIT_COMMIT
ARG GOPROXY
# apk 源按实际 Alpine 版本重写（不同基础镜像的仓库域名与版本号不同：3.20 是 dl-cdn，3.25 是 cdn）
RUN if [ -n "$APK_MIRROR" ]; then \
      V="$(cut -d. -f1,2 /etc/alpine-release)"; \
      printf '%s/v%s/main\n%s/v%s/community\n' "$APK_MIRROR" "$V" "$APK_MIRROR" "$V" > /etc/apk/repositories; \
    fi \
    && apk add --no-cache gcc musl-dev
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
# server/go.mod 用 replace 指向同级仓库 fungo（开发态）；Docker 构建上下文只有 points-hub，
# 所以由 build-docker-multi.sh 以命名上下文 fungo=../fungo 带进来，这里放到 /fungo
# （对应 replace 的 ../../fungo，从 /src/server 解析就是 /fungo）。
COPY --from=fungo / /fungo
RUN GOPROXY=${GOPROXY} go mod download
COPY server/ ./
RUN CGO_ENABLED=1 go build \
    -ldflags "-s -w -X github.com/TechFunWay/fungo/core/version.Version=${VERSION} -X github.com/TechFunWay/fungo/core/version.AppName=techfunway-points-hub -X github.com/TechFunWay/fungo/core/version.BuildTime=${BUILD_TIME} -X github.com/TechFunWay/fungo/core/version.GitCommit=${GIT_COMMIT}" \
    -o /out/points-hub .

FROM ${RUNTIME_IMAGE}
ARG APK_MIRROR=
ENV TZ=Asia/Shanghai
RUN if [ -n "$APK_MIRROR" ]; then \
      V="$(cut -d. -f1,2 /etc/alpine-release)"; \
      printf '%s/v%s/main\n%s/v%s/community\n' "$APK_MIRROR" "$V" "$APK_MIRROR" "$V" > /etc/apk/repositories; \
    fi \
    && apk add --no-cache ca-certificates tzdata wget \
    && adduser -D -u 1000 appuser
WORKDIR /app
COPY --from=backend /out/points-hub ./points-hub
COPY --from=frontend /src/web/dist ./www
RUN mkdir -p /app/data && chown -R appuser:appuser /app
USER appuser
EXPOSE 8915
VOLUME ["/app/data"]
ENTRYPOINT ["/app/points-hub"]
CMD ["-port", "8915", "-data-dir", "/app/data", "-web-dir", "/app/www", "-device-type", "docker"]
