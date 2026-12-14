GO ?= go
APP := points-hub
LDFLAGS := -s -w -X github.com/TechFunWay/fungo/core/version.Version=$(shell cat VERSION) -X github.com/TechFunWay/fungo/core/version.AppName=techfunway-points-hub

# FUNGO_DIR：底座仓库的本地位置，用来调前端门禁脚本；换机器时改这里或传变量。
FUNGO_DIR ?= ../fungo

.PHONY: build build-web build-linux build-all build-docker build-docker-multi fnpack run setup start stop restart status test test-race web-check vet tidy gen check-meta
# gen：从 server/appmanifest.json（+ CHANGELOG.md）派生 VERSION / app.json / fnpack/manifest
gen:
	cd server && $(GO) run github.com/TechFunWay/fungo/cmd/gen-manifest -dir .. -write
# check-meta：构建期一致性门禁（产物与真源漂移就失败，CI 必跑）
check-meta:
	cd server && $(GO) run github.com/TechFunWay/fungo/cmd/gen-manifest -dir .. -check
build: check-meta
	cd server && CGO_ENABLED=1 $(GO) build -ldflags "$(LDFLAGS)" -o ../tmp/$(APP) .
# build-web：只构建直连版前端（桌面与 Docker 的静态资源都来自这里）
build-web:
	VITE_FNOS_APP=false npm --prefix web ci --no-audit --no-fund
	VITE_FNOS_APP=false npm --prefix web run build
	rm -rf server/static/dist
	mkdir -p server/static/dist
	cp -R web/dist/. server/static/dist/
# build-linux：本机架构 Linux 二进制，快速验证迁移与 CGO；正式产物走 build-all
build-linux:
	cd server && CGO_ENABLED=1 GOOS=linux GOARCH=amd64 $(GO) build -ldflags "$(LDFLAGS)" -o ../tmp/$(APP)-linux-amd64 .
# build-all：Windows / Linux / macOS 三平台产物（2026-12-09 硬要求，测试包也不豁免）
build-all: check-meta
	bash scripts/build-all.sh
# 只有构建镜像才用 Docker；编译 Go 一律本机工具链（2026-12-06 定调）
build-docker:
	docker build -t techfunways/points-hub:$(shell sed 's/^v//' VERSION) -t techfunways/points-hub:latest .
build-docker-multi:
	bash scripts/build-docker-multi.sh
# fnpack：飞牛 x86_64 + arm64 签名包，带 www/ 与 ui/ 两套前端（2026-12-07 双入口）
fnpack: check-meta
	bash scripts/build-fnpack.sh both
run: build
	./tmp/$(APP) -port 8915 -data-dir ./data -web-dir ./web/dist -log-console
# setup：交互式配置向导（监听地址、端口、数据目录、前端目录、上传目录、日志模式…），
# 实现全在底座 kit/daemon 里，本仓库不写守护代码（技能 app-setup）。
setup: build
	./tmp/$(APP) setup
start: build
	./tmp/$(APP) start --open
stop:
	./tmp/$(APP) stop
restart:
	./tmp/$(APP) restart
status:
	./tmp/$(APP) status
test:
	cd server && $(GO) test ./...
# test-race：并发件（实时、调度、备份、通知）必须过竞态
test-race:
	cd server && $(GO) test -race -count=1 ./...
# web-check：跑家族前端硬约束门禁（禁原生弹窗、登录回车提交、输入框字号、图标热区）。
# 命中就按报告逐条改，不要关掉门禁。
web-check:
	node $(FUNGO_DIR)/scripts/check-web-conventions.mjs web/src
vet:
	cd server && $(GO) vet ./...
tidy:
	cd server && $(GO) mod tidy
