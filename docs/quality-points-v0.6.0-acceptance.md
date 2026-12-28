# 积分管家 v0.6.0 发版测试验收与七步对照

- 验收日期：2026-12-28
- 验收版本：**v0.6.0**（`server/appmanifest.json` 真源 → `make gen` 派生 `VERSION` / `app.json` / `fnpack/manifest` 一致；`make check-meta` 通过）
- 阶段：**正式发版**（按 `app-release` 执行：先完成全平台产物验证与七步对照，全部通过后再提交、打标签、建 GitHub/Gitee 发行版、推 Docker Hub）
- 更新日志基点：上一发布版 `v0.5.0`（tag `c0c777f`）
- 构建提交：`16d1551`
- 构建时间：解包 macOS arm64 产物 `2026-12-28T20:41:39`；双飞牛签名包 `2026-12-28T20:42:17`；Docker 镜像 `2026-12-28T20:42:52`
- 结论：**三平台 5 包、两枚签名 fpk、Docker 多架构归档、本机解包产物、双飞牛升级与网关入口、9 张商店海报验证通过；七步质量对照通过，无阻断/高风险残留。**

## 一、变更范围（v0.5.0..HEAD，13 条提交）

1. 手机端新增成员弹窗限高并支持内部滚动（`39e11d1`）。
2. 手机端礼品弹窗键盘弹起：修复底部留白/黑条、抽屉铺满到底部（`0929278`、`7f9ab62`）。
3. 全部分页列表异步局部刷新，消除翻页时列表抖动（`90c7e61`）。
4. 旧版微信内商城商品封面容器塌陷修复（`c8bdf9a`）。
5. 支持作者横幅仅在首页显示，并收紧管理端顶部间距与横幅样式（`a60336f`、`2f873bb`）。
6. 审计记录支持按需清理且仅超级管理员可清理；清理弹窗支持一键清空/按时间段，并适配暗色主题；保留天数与保留条数改为系统配置、系统自动清理（`0709f39`、`a45f37b`、`834ad3a`）。
7. 取消管理后台列表列间竖向分割线（`7eac64f`）。
8. 成员端兑换确认弹窗醒目显示当前库存，最终收敛为无底色首行、数量加粗突出（`a87abbd`、`16d1551`）。

## 二、对需求

- v0.5.0 以来 13 条提交全部纳入 v0.6.0，逐条对应用户反馈：顶部空白/横幅、审计记录清空与自动保留策略、列间竖线取消、兑换弹窗库存醒目、手机端弹窗键盘与列表异步刷新、旧微信封面兼容。
- 本机 8915 使用**解包 macOS arm64 v0.6.0 产物**实起，完整回归 **161/161 PASS**（全菜单/接口/双端路由/权限/改密/备份/审计/商城/大屏等），v0.6.0 专项冒烟 **17/17 PASS**。
- 版本号 4 处一致（`server/appmanifest.json` = 0.6.0；`VERSION` = v0.6.0；`app.json` = 0.6.0；`fnpack/manifest` version = 0.6.0），`make check-meta` 全部一致。
- 更新日志从 v0.5.0 起写，覆盖 v0.5.0..HEAD 全部 13 条提交，分【新增】【改进】【优化】【修复】四节；按飞牛更新长度要求收敛为 447 字符，首行带 `v0.6.0 更新：`，v0.5.0 整节归档到 `docs/CHANGELOG-history.md`；未写支持作者相关文案。
- README 当前版本更新为 v0.6.0，功能清单补充兑换弹窗库存提醒、审计清理与系统配置保留策略。

## 三、看边界

- 支持作者横幅：仅首页渲染，普通管理员/普通用户不显示且不占页面高度、不保留占位；超管首页显示，其它管理页不显示、无悬浮按钮；顶栏间距收紧（回归与专项冒烟均覆盖）。
- 审计清理：入口仅超管；清理弹窗仅保留「一键清空」「按时间段」两种临时方式，并提示到「系统配置 → 审计」设置自动清理；预览显示当前共/将删除/清理后剩余；暗色主题统计值深底浅字可读。
- 审计保留系统配置：`audit_retention_days`（0–36500，0=永久保留，默认 30）、`audit_retention_count`（0–100000000，0=不限制，默认 0）；同时设置时两项都生效；保存后立即清理一次；服务启动时及每日 03:15 自动执行；非法值（负数、小数、字符串等）被拒绝。
- 库存首行：兑换确认弹窗 `.stock-row` 为首行、位于「所需积分」之前、无底色无左边框，数量 16px/800 加粗突出；实测正常库存、库存紧张（红色）、不限量、暗色主题四种场景均正常；390/375 手机端无横向溢出。
- 列表：管理后台全部列表无列间竖向分割线；分页翻页异步局部刷新、保留旧数据与滚动位置。
- 手机端弹窗：新增成员 / 礼品弹窗在 390×844 与 375×667、键盘弹起场景下顶部与底部可达、内部可滚动、无黑条/透明块。
- 直连与网关双入口：直连 `:8915` 与飞牛网关 `/app/techfunway-points-hub/` 均可进入；双飞牛升级后版本与成员/礼品等数据保留。
- 升级兼容：v0.6.0 未变更数据库表结构；旧 `log_retention_days` 在未设置 `audit_retention_days` 时作为兼容回落值。

## 四、查安全

- 审计清理接口 `POST /api/pointshub/admin/audit-logs/cleanup` 仅超级管理员可调用；被授予「查看审计记录」的普通管理员可查看/导出但不能清理（回归 161 与单元测试覆盖）。
- 审计默认仅超管可见；普通管理员需在「管理员权限」勾选「查看审计记录」后才显示菜单并可访问，直达无权限路径仍被拦截。
- 飞牛包门禁：`check-fnos-audit.py` **20/20 PASS**；`check-fpk-artifacts.py points-hub 0.6.0` 解包两枚成品 fpk **2/2 PASS**（version=0.6.0、os_min_version=1.1.3100、wizard_host=ok、IPv4-only 审计通过）。
- 三平台 5 包与两枚 fpk 结构扫描：顶层目录/文件名/启动脚本/`www` 齐全，未出现内部协作目录、说明文件或数据库文件等不应包含项；Windows zip 中文脚本名 `启动.bat` / `停止.bat` UTF-8 flag 正常，`setup.bat` 存在。
- 前端门禁：`check-web-conventions.mjs` 扫描 69 个文件无命中（含禁止原生弹窗、输入框字号、图标热区等）。
- 外网发布前对 GitHub 发版库执行 `scan-public.py` 脱敏扫描（发版记录中补结果）。

## 五、评性能

- 分页列表改为异步局部刷新，加载期间保留旧数据与滚动位置，不在已有数据时插入占位撑高列表，消除翻页抖动。
- 审计保留清理在单事务内按时间/条数删除，无 N+1；自动清理由底座现有调度器按日执行（03:15 + 启动时跑一次），不新增外部服务或依赖。
- 构建产物大小：linux amd64 14M、linux arm64 13M、macos amd64 12M、macos arm64 11M、windows amd64 12M；fpk x86 25M、arm64 23M；Docker OCI 57M；商店海报 9 张约 1.2M。
- 本轮无新增数据库 schema 迁移、无新增第三方依赖；Docker 实测容器启动约 3 秒内通过健康检查。

## 六、审可维护性

- 版本单一真源：`server/appmanifest.json` → `make gen` 派生其余元数据；`make check-meta` PASS。
- 审计清理逻辑集中在 `server/pointshub/auditlogs.go`（权限、参数校验、预览/执行、事务），自动保留配置在 `server/pointshub/sysconfigs.go`；底座 `fungo/core/audit` 统一执行日清理与配置兼容。
- 新增/更新回归测试文件：`audit_cleanup_test.go`、`audit_retention_config_test.go`、`usePagedList.js` 等，覆盖权限、边界、幂等与配置联动。
- 归档命名统一为 `techfunway-points-hub-v0.6.0-<platform>-<arch>`（Linux/macOS `.tar.gz`、Windows `.zip`），fpk 带 `techfunway-` 前缀，Docker 归档带 `docker-` 标识；`release/v0.6.0/RELEASE-README.txt` 说明产物用途。
- `SHA256SUMS` 已补全 10 项（5 平台归档 + 2 枚 fpk + Docker OCI + 2 个 compose），`shasum -a 256 -c` 全部 OK。

## 七、看测试与监控 / 回滚

### 静态与单元测试（`tmp/v060-static-checks.log`）

- `make check-meta`：PASS
- `make vet`：PASS
- `make test`：`points-hub/server/pointshub` ok
- `make test-race`：`points-hub/server/pointshub` ok（82.793s）
- `make web-check`：69 个文件无命中
- `docker compose -f release/v0.6.0/docker-compose.v0.6.0.yml config -q`：OK
- `docker compose -f release/v0.6.0/docker-compose.latest.yml config -q`：OK

### 打包产物逐项验证

| 产物 | 验证方式 | 结果 |
|---|---|---|
| 三平台 5 包 | 包结构/顶层目录/启动脚本/`www` 核对；macOS arm64 解包实起 8915 跑 161/161 全量回归 + 17/17 专项冒烟 | 通过 |
| macOS 解包产物脚本 | 隔离副本验证交互 `setup` 保存配置；`status` / `start`（内部 `start --open` 捕获打开 URL）/ `stop` / `restart`；过期 PID 文件提示并允许重新启动 | 通过 |
| 两枚签名 fpk | `check-fpk-artifacts.py points-hub 0.6.0` 2/2 PASS；151 x86 与 30 ARM 网页应用中心实机升级 | 通过 |
| 151 x86 飞牛 | 应用中心升级 0.6.0；直连 `/api/version` = 0.6.0 / buildTime `2026-12-28T20:42:17` / gitCommit `16d1551`；health 200、首页 200；浏览器登录 NAS 并授权后进入管理后台「数据概览」，版本文本 v0.6.0、无 JS 报错 | 通过 |
| 30 ARM 飞牛 | 应用中心升级 0.6.0；直连版本/health/首页一致；浏览器 NAS 授权登录进入管理后台「数据概览」，版本 v0.6.0、无 JS 报错 | 通过 |
| Docker 多架构归档 | OCI 索引含 amd64 + arm64；`docker load` 导入 `techfunways/points-hub:v0.6.0` 与 `:latest`；arm64 容器与 `--platform linux/amd64`（`uname=x86_64`）容器均验证 `/api/health`、`/api/version` 0.6.0 / buildTime `2026-12-28T20:42:52` / gitCommit `16d1551`、首页 200、首次注册超级管理员与登录成功 | 通过 |
| 两份 compose | `docker compose config -q` 均通过；镜像 tag 指向 `techfunways/points-hub:v0.6.0` / `:latest` | 通过 |
| 9 张商店海报 + README | 1920×1080 ×3、750×1624 ×3、1600×1200 ×3，使用解包 v0.6.0 产物真实界面生成，单张 104K–166K <5MB，已脱敏 | 通过 |
| SHA256SUMS | 10 项逐一校验全部 OK | 通过 |

### 证据文件

- 全量回归：`tmp/v060-regression-full.mjs`、`tmp/v060-regression-full.log`（SUMMARY total=161 failed=0）
- 专项冒烟：`tmp/v060-artifact-smoke.mjs`、`tmp/v060-artifact-smoke.log`（SUMMARY total=17 failed=0）
- 双飞牛安装：`tmp/v060-nas-151-install.log`、`tmp/v060-nas-30-install.log`；直连核验 `tmp/v060-nas-direct.log`；网关登录：`tmp/v060-nas-151-gateway.log`、`tmp/v060-nas-30-gateway.log`，截图 `tmp/v060-gateway-151.png`、`tmp/v060-gateway-30.png`（均 RESULT PASS）
- Docker 实测：`tmp/v060-docker-verify.log`（arm64）、`tmp/v060-docker-amd64.log`（amd64）
- 包结构：`tmp/v060-package-checks.log`（7 个归档均 PASS，ARCHIVE_LEAK_TOTAL=0）
- 构建与门禁：`tmp/v060-fnos-audit.log`、`tmp/v060-build-all.log`、`tmp/v060-build-fnpack.log`、`tmp/v060-fpk-artifacts.log`、`tmp/v060-build-docker.log`
- 海报：`tmp/v060-poster-capture.log`、`tmp/v060-poster-render.log`、`release/v0.6.0/store-screenshots/`（9 张 JPG + README.txt）
- 静态检查：`tmp/v060-static-checks.log`

### 监控 / 回滚

- `/api/health` 与 `/api/version` 在本机 8915、151、30、Docker 容器均返回 0.6.0；双飞牛网关页面 `v0.6.0` 文案正常。
- 审计清理为显式管理动作，产生对应审计记录；系统自动保留清理按每日 03:15 + 启动执行，配置修改保存即时收敛一次。
- 回滚：v0.5.0 发布目录、旧 fpk 与 Docker 旧 tag 保留；本轮无 schema 破坏性变更，版本号回退即可运行旧版；审计清理不可恢复但仅超管主动触发且有预览确认。

### 未覆盖 / 说明

- Windows 无本机运行环境，按规范完成包结构、启动脚本与 UTF-8 文件名检查，未做 Windows 实机启动；Linux 两架构完成包结构检查，并通过 Docker amd64 模拟容器运行验证。
- 本机 8915 当前运行的是解包 macOS arm64 v0.6.0 产物（数据目录 `points-hub/data`，测试数据与夹具已保留）。
