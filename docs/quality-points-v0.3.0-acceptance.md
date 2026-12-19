# 积分管家 v0.3.0 打包产物回归测试与七步验收

- 验收版本：**v0.3.0**（`VERSION`、`app.json`、`server/appmanifest.json`、`fnpack/manifest` 一致；构建提交 `2497a80`）。
- 更新日志基点：**v0.2.0**（`v0.2.0..HEAD` 共 11 个提交全部核对；`v0.2.1` 是测试包、未正式发版；支持作者类改动按既定口径不写对外日志）。
- 触发：用户要求对昨晚到今天的改动全部测试验证、七步对照，然后打包 v0.3.0、对打包产物回归测试并正式发版。
- 结论：**七步对照通过，产物回归通过**。三平台 5 个包 + 两枚签名 fpk + Docker 多平台 OCI、两套注释完整的 compose、9 张新版商店海报 + README、CHANGELOG/RELEASE-README/SHA256SUMS 齐备。

## 一、对需求

本轮新增日志覆盖自 v0.2.0 以来全部用户可感知改动（11 个提交逐条对照，详细条目见 `CHANGELOG.md` 的 `## v0.3.0`）：

- 成员端兑换后侧栏余额自动刷新（`e2a9b83`）。
- 飞牛安装向导监听地址选项 `wizard_host`：留空=本机+局域网 IPv4，`0.0.0.0`=全部地址含 IPv6（`46f29a4`）。
- 成员管理打印工牌、统一入口码海报二维码正常显示（`bebcdff`）。
- 「礼品商城」统一更名「兑换商城」、新增成员弹窗居中与防误关、权益类型标签 `实物 / 券码 / 权益`（`6f823dd`、`5915ad9`）；回归中发现成员端 `Shop.vue` 仍残留「电子券」两处，已一并改为「券码」并重打全部产物。
- 管理员扫码识别成员、界面字号标准/较大/大、扫码弹窗防误关（`5915ad9`）；管理员微信扫码自动识别不跳成员登录（`d448843`）；HTTP 自动调起系统相机拍照识别 + jsQR 图片兜底（`2497a80`）。
- 成员手机端底栏切换滚动位置修复（`5235387`）。
- 版本号显示、自动检测更新、更新日志/发行版下载链接、仅超级管理员可点的一键更新（`eb04009`）。
- 支持作者类提交（`e5d7b04` 等）按口径不写入对外更新日志；d97455f 的测试包版本号变更并入本版。
- 版本/日志一致性：`make gen` 生成 `VERSION=v0.3.0`、`app.json=0.3.0`、manifest `version=0.3.0` 与以 `v0.3.0 更新：` 开头的 changelog；`make check-meta` 一致。

## 二、看边界

- 375×667 与 1440×900 双视口：10 组 post-bump 真实点击回归 **151 条断言通过 + 字号 1.2 全页无横向溢出**（`tmp/v030-regress-logs-v2/`）。
- 扫码边界：管理员登录/未登录/过期令牌/无 ledger.write 权限/无效个人码；验证码无关；HTTP 非安全上下文无 camera API 时自动走 `input capture=environment` 的拍照识别；无 BarcodeDetector 时上传 PNG 由 jsQR 识别。
- 数据边界：成员余额刷新测试 `changed=true, sidebar_synced=true`；兑换申请冻结积分、侧栏同步、375 无横向溢出（`tmp/v030-regress-logs/check-member-balance-refresh.log`）。
- 版本升级/回滚边界：升级/替换流程沿用 selfupdate，下载失败不改当前版本；发布包里的数据目录与配置在双机原地升级后保留（151 管理员登录后 overview 仍 3 成员；30 admin overview 仍 3 成员）。
- 旧标签边界：全量 `grep` `电子券|资格权益|礼品商城` 源码无残留（除旧测试数据 DB 二进制）；海报截图 UI 中「券码」已验证。

## 三、查安全

- `web/src/utils/adminScan.js` 只把 `/s/:token` 的管理员识别结果一次性传给 `/a/points`，不写成员令牌；管理员识别接口走 `requireAdmin(ledger.write)`；无权限管理员看到 403 提示不跳成员登录（`admin-scan-check` 14/14）。
- 版本更新仅超管可执行：`can_apply` 由后端按 `role` 返回，普通管理员 POST apply 403；普通成员管理端更新接口 401（`updatecenter-check` 23/23）。
- 所有公共页面文本无新增 `v-html`；更新日志按纯文本行解析。
- 发版前 `scan-public.py` 对 GitHub 发版库扫描通过（见发布记录）。
- `go vet ./...`、`go test -race -count=1 ./...` 通过（pointshub 包 14.07s）；前端 `check-web-conventions.mjs web/src` 53 文件通过。

## 四、评性能

- 前端构建：`index-DTIbt0W7.js` 497.36 KB（gzip 171.98 KB）、`index-C1YFecXY.css` 106.86 KB（gzip 17.78 KB）；jsQR 为二维码兜底依赖，原生 BarcodeDetector 可用时不走它，视频帧最长边缩到 720。
- 更新状态 24h 缓存；自动检查按管理端 Shell 挂载/30 分钟；无新表结构、无新后台常驻任务。
- 平台产物大小：linux amd64/arm64 14M/13M、macos amd64/arm64 12M/11M、windows zip 12M、fpk 24M/22M、docker OCI 56M。

## 五、审可维护性

- 版本号：`VERSION` / `app.json` / `server/appmanifest.json` / `fnpack/manifest` / compose 文件名 / CHANGELOG 首节均 v0.3.0；`make check-meta` 通过。
- `CHANGELOG.md` 的 v0.3.0 覆盖 v0.2.0..2497a80 的用户可感知变更，全部来自提交；manifest changelog 由 `make gen` 派生。
- `deploy/docker-compose.yml` 和 `docker-compose.latest.yml` 补齐了逐字段中文注释、零基础步骤与常见问题（2026-12-16 硬约束）；两个 release compose 已用 `docker compose config -q` 验证。
- `scripts/build-docker-multi.sh` 修复 macOS bash 3.2 空数组展开问题（改 `${EXTRA_ARGS[@]+...}`），否则 release 构建必失败。
- Docker 归档经 `docker load` → `docker save --platform linux/amd64,linux/arm64` 加了 `manifest.json`，兼容 Docker Desktop 导入（同时保留 OCI index）。
- 文档：`docs/quality-points-v0.3.0-acceptance.md`（本文件）、父仓库需求 027、应用档案版本与记录；`CHANGELOG.md` 写清楚「支持作者」不对外。

## 六、补测试

**版本号/日志门禁后（v0.3.0）源码 8915 回归（全绿）：**

| 脚本 | 结果 |
|---|---|
| `qrprint-check.mjs` | 11/11（打印工牌二维码） |
| `qrprint-member-check.mjs` | 7/7（成员端打印工牌） |
| `fourfix-check.mjs` | 28/28（兑换商城/弹窗/支持/权益标签/扫码弹窗） |
| `amountscan-check.mjs` | 27/27（支持金额、防误关、扫码、字号） |
| `font-scale-mobile-check.mjs` | `bad=[] pageErrors=[]`（字号 1.2 全页无溢出） |
| `mobilejump-check.mjs` | 16/16（手机端底栏切换滚动位置） |
| `updatecenter-check.mjs` | 23/23（版本号/更新提示/超管更新/权限） |
| `support-mobile-check.mjs` | 15/15（管理员手机端入口） |
| `admin-scan-check.mjs` | 14/14（管理员微信扫码自动带出成员） |
| `admin-scan-http-photo-check.mjs` | 10/10（HTTP 自动系统相机/拍照识别） |

- `check-member-balance-refresh.mjs`：兑换后侧栏/商城余额同步 `changed=true, sidebar_synced=true`，375 无溢出。
- 无 BarcodeDetector 上传真实二维码 PNG → jsQR → 张三（A001）通过。
- `go test -race -count=1 ./...`、`go vet ./...`、`make check-meta`、`check-web-conventions.mjs` 全通过。
- 早期 `v0.2.1` 源码上已跑过同一套（并在 bump 前修复过 4 处旧测试断言：two file inputs、mask close 已改防误关、支持金额入口、support prompt），版号 bump 后再跑一遍 10 组确认全绿。

**打包产物回归（v0.3.0）：**

- macos-arm64 解包起 8924：`v030-artifact-check.mjs` 11/11——`/api/health` `version=0.3.0`、`/api/version` buildTime `2026-12-17T12:33:18` + gitCommit `2497a80`、首页 200、公共模板 200、管理端登录、顶栏 v0.3.0、扫码入口存在、update status current=0.3.0、成员端兑换商城「券码」且 375 无溢出。
- 151 x86：网页应用中心原地升级（保留数据；升级向导 100%）→ `/api/version` version 0.3.0 / buildTime 2026-12-17T12:33:41 / gitCommit 2497a80；`/login`、`/a/login` 200；weiyi 管理员登录成功；admin overview 3 成员。
- 30 ARM：网页应用中心原地升级 → `/api/version` version 0.3.0 / buildTime 2026-12-17T12:33:41 / gitCommit 2497a80；`/login`、`/a/login` 200；应用数据保留（admin overview 3 成员，原管理员 `nastest` 保留）。
- Docker：`docker load -i` 成功加载 v0.3.0 与 latest 两 tag；`docker image ls --tree` 有 linux/amd64 与 linux/arm64；容器 `/api/health` OK、`/api/version` version 0.3.0 / buildTime 2026-12-17T12:33:59 / gitCommit 2497a80、首页 200、公共模板 200；archive 有 `manifest.json` 1 个，Docker Desktop 可导入。
- 包结构：5 个平台包里 `points-hub` 可执行（Windows exe）+ `www` + 对应平台 `.sh`/`.bat` 启动脚本齐全；两枚 fpk tar 内含 `version=0.3.0`、`platform=x86/arm`、`v0.3.0 更新` changelog、`META-INF` 签名；release 目录 13 项目齐备，`SHA256SUMS` 8 个文件全 OK。
- 海报：`release/v0.3.0/store-screenshots/` 桌面 1920×1080、手机 750×1624、平板 1600×1200 各 3 张（含 README）共 9 张，均 <5MB，截图来自 v0.3.0 解包实例，已确认排除赞赏入口并显示新文案「兑换商城 / 券码」。

## 七、做监控

- 所有运行中实例 `/api/version` 均显示 v0.3.0，`gitCommit=2497a80`；151/30 buildTime 一致 `2026-12-17T12:33:41`，8924 `12:33:18`，Docker `12:33:59`（同一源码构建，时间来自各自构建步骤）。
- `/api/health` 200；日志继续按请求落盘（`tmp/v030-artifact-macos/server-8924.log`、`tmp/v030-regress-8915.log`、`tmp/v030-nas151-install.log`、`tmp/v030-nas30-install.log`）。
- 发布后核对 GitHub/Gitee 分支与 tag、GitHub Release 附件、Docker Hub 两 tag、门户站与父仓库版本（见 2026-12-17 发布记录）。
- 回滚：保留旧版 release 目录与 Docker 镜像 v0.2.0；飞牛升级保留数据，自更新校验失败不改当前版本；数据库迁移兼容旧库。

## 发现并修复的问题（打包期七维对照）

1. **成员端兑换商城仍显示旧「电子券」标签**：`Shop.vue` 的两处静态文案漏改（`kinds` 与卡片占位）。由新海报视觉检查发现，修改为「券码」后重跑海报、重打 build-all / fnpack / docker，版本 0.3.0 全量重验通过。
2. **Docker 构建脚本在 macOS bash 3.2 上 `set -u` 空数组报错**：`EXTRA_ARGS[@]` → `${EXTRA_ARGS[@]+...}`。用镜像国内加速与 Alpine 源重跑构建成功。
3. **Docker OCI 产物缺 Docker Desktop 导入所需 `manifest.json`**：`docker load` 后用 `docker save --platform linux/amd64,linux/arm64` 重写归档，`manifest.json`=1、双架构保留；SHA256SUMS 重算。
4. **两个 deploy compose 缺 2026-12-16 要求的中文逐项注释**：补文件头零基础步骤/常见问题与逐字段注释，保留 `./data` 相对绑定；原 build-all 的钉版本 sed 生成已确认保留 v0.3.0 注释完整。

## 发版记录

- **Gitea 开发库**：发版提交 `78b88dd`，annotated tag `v0.3.0`，已推送 `origin/main` 与 `origin/v0.3.0`。
- **GitHub 发版库**：发版提交 `f75398e`、annotated tag `v0.3.0`，已推送；发版前 `scan-public.py` 退出 0（4 项软命中均为测试/文档既有占位，人工确认）。
- **GitHub Release**：https://github.com/TechFunWay/points-hub/releases/tag/v0.3.0（标题「积分管家 v0.3.0」，非草稿）；10 个附件全部 uploaded 且大小与本地一致：5 个平台包、2 枚 fpk、Docker OCI 归档、`docker-compose.v0.3.0.yml`、`docker-compose.latest.yml`。
- **Gitee**：从 GitHub 本地仓库经 SSH 推 `main` 与 tag `v0.3.0`（同一 commit SHA f75398e），已建文本发行版（id 1466315，name「积分管家 v0.3.0」，10 个 GitHub 下载链接，无上传安装包附件；仅 Gitee 自动源码 zip/tar.gz）。
- **Docker Hub**：`techfunways/points-hub:v0.3.0` 与 `:latest` 推送成功，manifest digest `sha256:d8e467a4ecec79bbaadd543f7ce838a02dd69e2ed916738b3f1133c976a0b384`，amd64+arm64 均在；本地删除两 tag 后从 Hub `docker pull v0.3.0` 重新拉回，起容器 `/api/version` 为 0.3.0 / buildTime 2026-12-17T12:33:59 / gitCommit 2497a80，首页 200。
- **门户站**：techfunway-web 提交 `bf242bf` 已推送（版本徽章 v0.3.0、更新日志、快速开始文件名/镜像 tag/compose、8 张 v0.3.0 新截图与类别文案）。
- **父仓库**：REQ-QP-20261217-027、应用档案与 INDEX 更新（随后提交）。
