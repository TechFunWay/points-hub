# 积分管家 v0.6.1 发版测试验收与七步对照

- 验收日期：2026-12-30
- 验收版本：**v0.6.1**（`server/appmanifest.json` 真源 → `make gen` 派生 `VERSION` / `app.json` / `fnpack/manifest` 一致；`make check-meta` 通过）
- 阶段：**正式发版**（按 `app-release` 执行：先完成全平台产物验证与七步对照，全部通过后再提交、打标签、建 GitHub/Gitee 发行版、推 Docker Hub）
- 更新日志基点：上一发布版 `v0.6.0`（tag `v0.6.0` / `16d1551`）
- 代码提交：`7942e30`（优化微信端切页卡顿，缓存成员资料与管理端权限）
- 构建时间：解包 macOS arm64 产物 `2026-12-30T17:16:45`；双飞牛签名包 `2026-12-30T17:17:12`；Docker 镜像 `2026-12-30T17:34:43`
- 结论：**三平台 5 包、两枚签名 fpk、Docker 多架构归档、本机解包产物 161/161 全量回归、Docker 双架构实跑、双飞牛安装与网关登录、9 张商店海报验证通过；七项质量对照无阻断或高风险残留。**

## 一、需求范围（v0.6.0..HEAD，2 条提交）

1. `7942e30`：微信端切换页面卡顿优化——成员端缓存成员资料、系统模板与最近流水，管理端切页不再阻塞等待权限接口，外壳缓存待审核数与系统配置，更新检查节流，封面图片懒加载。
2. `52bcf85`：补记 v0.6.0 验收记录与交付结果（仅文档）。

用户反馈的唯一问题是 v0.6.0 微信端切页不如 v0.5.0 流畅。排查确认旧版本封面兼容只改了图片容器 CSS，不是全局卡顿原因；真正瓶颈是切页重复拉取 `/me`、`/public/template`、`/admin/profile` 与外壳数据。本轮只做加载链路优化，不改界面布局与业务规则。

## 二、对需求

- 版本号 4 处一致：`server/appmanifest.json` = 0.6.1、`VERSION` = v0.6.1、`app.json` = 0.6.1、`fnpack/manifest` version = 0.6.1；`make check-meta` 全部一致。
- 更新日志从 v0.6.0 起写，覆盖 v0.6.0..HEAD 全部提交，四节齐全，首行 `v0.6.1 更新：`，不写支持作者相关文案；v0.6.0 整节归档到 `docs/CHANGELOG-history.md`。
- README 当前版本更新为 v0.6.1，成员端功能说明补充微信内切页流畅与余额/权限自动刷新。
- 本机 8915 使用**正式构建解包 macOS arm64 产物**实起，`/api/version` 返回 0.6.1 / buildTime `2026-12-30T17:16:45` / gitCommit `7942e30`；全量回归 **161/161 PASS**（全菜单、接口、双端路由、权限、改密、备份、审计、商城、大屏等）。

## 三、看边界

- 成员端：`memberMe` 缓存绑定 token、30 秒 TTL；`loadTemplate` 5 分钟缓存；退出/换 token 通过 `resetMemberCache()` 或 token 检测失效；商城提交与账号保存后用 `loadMemberMe({ force: true })` 强制刷新余额。
- 管理端：路由守卫切页只读缓存，首次或超过 60 秒在后台刷新，不阻塞导航；待审核数与系统配置按 token 缓存 30 秒，退出登录清理；版本/更新检查 60 秒节流。
- 弱网/接口慢场景：强制延迟 `/me` 或 `/admin/profile` 1.5 秒时，“我的 / 首页 / 成员管理”仍可立即渲染；回归覆盖无 JS 报错。
- 旧版微信：封面容器保持固定比例与懒加载，商城封面和管理端图片预览正常显示。
- 升级兼容：未修改数据库表结构、未新增或变更对外接口约定；旧配置与旧数据继续可用；回滚到 v0.6.0 无迁移负担。
- 双入口：直连 `:8915` 与飞牛网关 `/app/techfunway-points-hub/` 均正常；双飞牛升级后版本与数据保留。

## 四、查安全

- 优化仅涉及前端缓存与请求节流，不绕过登录、权限或路由守卫；缓存按 token 隔离，退出或 token 变化即失效，不跨账号复用数据。
- 飞牛门禁：`check-fnos-audit.py` 中 points-hub 项 PASS（`os_min_version=1.1.3100`、`wizard_host=ok`、监听 IPv4-only）；`check-fpk-artifacts.py points-hub 0.6.1` 解包两枚成品 fpk **2/2 PASS**。（审计输出中唯一 FAIL 是仓库内其他应用 `clan-system` 的历史项，与 points-hub 无关。）
- 三平台 5 包与两枚 fpk 结构检查：桌面包 21 项、Windows zip 19 项、fpk 27 项，全部 PASS；必需脚本与 `www/index.html` 齐全，未检出本机路径、内网 IP、口令等敏感信息（`ARCHIVE_LEAK_TOTAL=0`）。
- 前端门禁：`check-web-conventions.mjs` 扫描 70 个文件无命中。
- 外网发布前对 GitHub 发版库执行 `scan-public.py` 脱敏扫描（结果见交付记录）。

## 五、评性能

- 本轮目标即性能与流畅度：成员端切回首页渲染耗时基准 519ms→35ms、切页请求 57→23；管理端切页 124–160ms→34–46ms、请求 102→27（手机微信 UA、CPU 4x、80ms 网络延迟模拟）。
- 弱网下不再整页等待资料/权限接口返回，首屏可立即渲染；商城/礼品封面懒加载减少首屏图片开销。
- 无新增数据库迁移、无新增第三方依赖；Docker 双架构容器启动约 3 秒内通过健康检查。
- 产物大小：linux amd64 15M、linux arm64 14M、macos amd64 12M、macos arm64 11M、windows amd64 12M；fpk x86 25M、arm64 23M；Docker OCI 57M；商店海报 9 张约 1.2M。

## 六、审可维护性

- 版本单一真源：`server/appmanifest.json` → `make gen` 派生其余元数据；`make check-meta` PASS。
- 缓存逻辑集中在 `web/src/stores/member.js`（成员资料/模板/最近流水）、`web/src/stores/adminProfile.js`（带时间戳与 stale 判断）与 `web/src/utils/adminShellCache.js`（token 绑定外壳缓存）；强制刷新入口统一。
- Dockerfile 增加可选 `GOPROXY` 构建参数（默认官方地址不变），`build-docker-multi.sh` 支持透传 `GOPROXY` 与 `APK_MIRROR`，本机网络受限时可用 `goproxy.cn` 与国内 Alpine 镜像构建。
- 归档命名统一为 `techfunway-points-hub-v0.6.1-<platform>-<arch>`（Linux/macOS `.tar.gz`、Windows `.zip`），fpk 带 `techfunway-` 前缀，Docker 归档带 `docker-` 标识；`RELEASE-README.txt` 说明产物用途。
- `SHA256SUMS` 共 10 项（5 平台归档 + 2 枚 fpk + Docker OCI + 2 个 compose），`shasum -a 256 -c` 全部 OK。

## 七、看测试与监控 / 回滚

### 静态与单元测试

- `make check-meta`：PASS；`make vet`：PASS；`make web-check`：70 个文件无命中（`tmp/v061-static-checks.log`）。
- `make test`：`points-hub/server/pointshub` ok（8.562s，`tmp/v061-test.log`）。
- `make test-race`：`points-hub/server/pointshub` ok（84.305s，`tmp/v061-test-race.log`）。
- `docker compose config -q`：两份 compose 均通过。

### 打包产物逐项验证

| 产物 | 验证方式 | 结果 |
|---|---|---|
| 三平台 5 包 | 包结构与必需文件检查；macOS arm64 正式产物解包在 8915 实起并跑全量回归 161/161 | 通过 |
| 两枚签名 fpk | `check-fpk-artifacts.py points-hub 0.6.1` 2/2 PASS；151 x86 与 30 ARM 网页应用中心升级 v0.6.1（代码构建 `14:23:57`、提交 `7942e30`）后直连与网关登录通过；最终重打包仅更新 manifest 更新日志/构建时间（代码提交一致，构建时间 `17:17:12`），复核 2/2 PASS | 通过 |
| 151 x86 飞牛 | 应用中心升级 0.6.1；直连 `/api/version` 版本 0.6.1 / gitCommit `7942e30`；health/version 200、首页 200；浏览器登录 NAS 并授权后进入管理后台「数据概览」，版本文本 v0.6.1，无 JS 报错 | 通过 |
| 30 ARM 飞牛 | 应用中心升级 0.6.1；直连与 151 一致；浏览器登录 NAS 并授权后进入管理后台「数据概览」，版本文本 v0.6.1，无 JS 报错 | 通过 |
| Docker 多架构归档 | `docker load` 导入 `techfunways/points-hub:v0.6.1` 与 `:latest`；arm64 与 `linux/amd64` 两容器均验证 `/api/health`、`/api/version` 0.6.1 / buildTime `2026-12-30T17:34:43` / gitCommit `7942e30`、首页 200 | 通过 |
| 两份 compose | `docker compose config -q` 均通过；镜像 tag 指向 `techfunways/points-hub:v0.6.1` / `:latest` | 通过 |
| 9 张商店海报 + README | 1920×1080 ×3、750×1624 ×3、1600×1200 ×3，由正式产物真实界面截图生成，单张 119K–170K <5MB，已脱敏并核对版本 v0.6.1 | 通过 |
| SHA256SUMS | 10 项逐一校验全部 OK | 通过 |

### 证据文件

- 全量回归：`tmp/v061-regression.mjs`、`tmp/v061-release-regression.log`（SUMMARY total=161 failed=0）
- 双飞牛安装：`tmp/v061-nas-151-install.log`、`tmp/v061-nas-30-install.log`；直连核验 `tmp/v061-nas-direct.log`；网关登录：`tmp/v061-nas-151-gateway.log`、`tmp/v061-nas-30-gateway.log`，截图 `tmp/v061-gateway-151.png`、`tmp/v061-gateway-30.png`（均 PASS）
- Docker 实测：`tmp/v061-docker-verify.log`
- 包结构：`tmp/v061-package-checks.log`（7 个归档均 PASS，ARCHIVE_LEAK_TOTAL=0）
- 构建与门禁：`tmp/v061-fnos-audit.log`、`tmp/v061-build-all.log`、`tmp/v061-build-fnpack.log`、`tmp/v061-fpk-artifacts.log`、`tmp/v061-build-docker.log`
- 海报：`tmp/v061-poster-capture.log`、`tmp/v061-release-poster-render.log`、`release/v0.6.1/store-screenshots/`
- 静态检查：`tmp/v061-static-checks.log`、`tmp/v061-test.log`、`tmp/v061-test-race.log`

### 监控 / 回滚

- `/api/health` 与 `/api/version` 在本机 8915、151、30、Docker 双架构容器均返回 0.6.1。
- 本轮未新增后台任务、定时器或数据写入逻辑；缓存失效由前端 token 与 TTL 控制，不影响服务端监控指标。
- 回滚：v0.6.0 发布目录、旧 fpk 与 Docker 旧 tag 保留；本轮无 schema 变更，版本号回退即可运行旧版。

### 未覆盖 / 说明

- 飞牛应用中心同版本重复上传不会再次触发升级流程；151/30 当前运行的是 v0.6.1 代码提交 `7942e30`（构建 `14:23:57`），最终重打包仅更新飞牛更新文案与构建时间，代码提交一致，已通过 `check-fpk-artifacts.py` 2/2 与包结构检查。
- Windows 无本机运行环境，按规范完成包结构、启动脚本与 UTF-8 文件名检查；Linux 两架构完成包结构检查，并通过 Docker amd64 容器运行验证。
- 本机 8915 使用正式构建解包 macOS arm64 产物（数据目录 `tmp/v061-release-smoke-data`）。
