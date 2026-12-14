# 积分管家 v0.1.0 打包产物回归测试与七步验收

- 验收版本：**v0.1.0**（首个可安装版本；代码与提交 `93b52cd` 相同，版本号由开发期迭代号 0.1.7 收回为 0.1.0）。
- 触发：用户要求删除旧打包产物、以 v0.1.0 作为初始版本打包、写好应用介绍、卸载飞牛 NAS 上的旧版并安装，对 v0.1.0 打包产物做回归测试与七步对照。
- 结论：**七步对照全部通过**。旧产物已删；v0.1.0 三平台 5 套包 + 两枚签名 fpk + 9 张海报已出；151 x86 与 30 ARM 卸载后全新安装 v0.1.0；本机解包二进制 21 项、两台飞牛各 28 项（网关 14 + 直连与隔离 11 + 跳板页 3）全部通过。

## 一、对需求

- **旧产物清理**：`release/` 只保留 `v0.1.0/`（v0.1.1–v0.1.7 已删除，`tmp/install` 旧 fpk 已清）。
- **版本号一致**：`VERSION` = `v0.1.0`、`app.json` = 0.1.0、`server/appmanifest.json` = 0.1.0、`fnpack/manifest` 的 `version` = 0.1.0、compose 文件名 `docker-compose.v0.1.0.yml`、`CHANGELOG.md` 首节 `## v0.1.0`；`make check-meta` 全部一致。
- **应用介绍**：`server/appmanifest.json` 的 `desc` 重写为「面向工厂班组与会员运营的通用积分与激励平台：成员档案与分组、积分奖惩与流水、扫码带出成员、礼品兑换审核、成员端积分商城与查询码轻入口。」；新增 `intro`（安装向导介绍段，写明三类场景、装完第一步做什么、端口与数据位置）；README 顶部重写为「它解决什么问题 / 基本信息 / 功能一览」，去掉「后端等 fungo 底座发版后接入」的过期状态。
- **应用中心实测**：卸载重装后飞牛应用中心详情页「应用介绍」显示新的 desc，当前版本显示 0.1.0（30 ARM 截图 `tmp/nas-arm/detail-010.png`）。
- **功能回归**：首用户注册成为管理员、成员端登录（A001）、成员商城、管理端 9 个页面（概览/成员/积分/批量录入/兑换审核/礼品/业务配置/系统配置/场景模板/备份）、登录验证码开关（默认开→关→恢复）、飞牛网关一键登录与绑定、跳板页、退出清 Cookie、两入口隔离，全部覆盖通过。
- **旧数据/旧入口**：v0.1.0 没有数据库结构变更（与 0.1.7 同一份代码），旧备份恢复与业务配置沿用既有逻辑；卸载时按「删除用户数据」做全新安装回归。

## 二、看边界

| 边界 | 证据 |
|---|---|
| 全新安装（无管理员/无数据） | 两台卸载并删除数据后安装：首个注册账号即管理员（`/api/auth/register` 200），成员种子数据（A001 张三）正常出现 |
| 登录验证码默认开启 | `public/template.login_captcha_required=true`（R03、W03） |
| 验证码非法值拒绝、`null` 不静默关开关 | `login_captcha_config_test.go` 6 例通过 |
| 网关域只靠 Cookie 调后台 | W06：不带任何应用令牌的 `fetch` 返回 200 |
| 成员令牌不能进后台 | S 用例 `TestMemberGuardRejectsAdminToken`；X11 直连登录页恢复验证码 |
| 网关 Cookie 到直连端口不生效 | X03：同域请求直连后台 401 |
| 直连不暴露飞牛路由/跳板页 | X05 `/fnos-entry.html` 404、X06 `/api/auth/fnos/login` 404、E01 404 |
| 未绑定飞牛账号不自动建号 | W04 先确认；绑定已有管理员；W05 进后台 |
| 退出幂等并清两条 Cookie | W12 退出后同一请求 401；单测 `TestLogoutClearsBothCookies` |
| 375 手机端无横向溢出 | R12 `scrollWidth=375=clientWidth` |
| 1440 桌面无横向溢出 | R11 `scrollWidth=1440=clientWidth` |
| 筛选/删除/备份等写操作 | `go test -race ./...` 全过（含兑换冻结、备份恢复、配置空值等既有用例） |

## 三、查安全

- `go vet ./...` 退出 0；`check-web-conventions.mjs web/src` 50 个文件无命中；前端构建无告警错误。
- 网关域请求不带 `Authorization`（W05/W06、X08 对照：直连请求带 Authorization，网关不带）。
- 会话 Cookie：HttpOnly + `Path=/app/techfunway-points-hub` + SameSite=Lax（单测 `TestAdminLoginIssuesGatewaySessionCookie`）；退出时两条 Cookie 均 Max-Age=0。
- 飞牛身份只在显式点「使用飞牛 NAS 登录」并确认后使用；未绑定只引导绑定已有管理员，不自动建号。
- 直连端口不注册 `/api/auth/fnos/*`、不暴露 `/fnos-entry.html`、剥离 `X-Trim-*`（X05/X06/E01 实测 404）。
- 管理 API 仍走 `requireAdmin`（role 或管理员档案），成员 API 走 `requireMember`（scope=member），两条作用域互认失败（单测）。
- 本轮未改认证代码，也未发现新增依赖；`govulncheck` / `npm audit` 未在本次打包验收中重跑（既有记录见需求清单）。

## 四、评性能

- 前端构建产物：`index-*.js` 335 KB（gzip 约 114 KB）、`index-*.css` 86 KB（gzip 约 15.7 KB），与上一版无变化。
- 本机解包二进制接口响应：`/api/version`、`/api/pointshub/public/template` 均在 1 ms 内返回（`tmp/pkg-010/server.log` 逐请求日志可见 0.1–1.3 ms）。
- 网关会话通道只在登录成功时多写一条 Cookie、读取令牌时不做额外查询；验证码开关每次登录多一条 `system_configs` 单行查询（索引键 `user_id+key`）。
- 列表分页与筛选为既有实现，无新增 N+1 或全表扫描；本轮未新增表结构。

## 五、审可维护性

- 版本号、更新日志、产物文件名、海报目录、应用介绍五处一致（v0.1.0）。
- `CHANGELOG.md` 首行 `v0.1.0 更新：`，四条【新增】+【改进】+【修复】+【优化】齐全，445 字；manifest 的 `changelog` 由 `make gen` 同步。
- 应用介绍集中在 `server/appmanifest.json`（`desc` 进应用中心、`intro` 进安装向导、`make gen` 派生 README/清单之外的元数据），改一处即可。
- 打包脚本：`scripts/build-all.sh` 三平台 5 套、`scripts/build-fnpack.sh both` 两枚签名 fpk（x86/arm64）与 `store-screenshots/` 海报；`platform/unix`、`platform/windows` 按平台分发。
- 文档与记忆同步：应用档案、需求清单（015/016）、`fungo-fnos-dual-entry.md`、`docker-image-build-pitfalls.md`、`local-app-instances.md`。
- 旧版本号提及已清理（源码与文档内 `0.1.1–0.1.7` 只剩 web/package* 的 0.1.0 无关项）。

## 六、补测试

- `go test -race -count=1 ./...`（points-hub server）：全过（14.6 s）。
- `go vet ./...`、`check-web-conventions.mjs`：通过。
- 本机解包发行包（macos-arm64 压缩包里的 `points-hub` 二进制 + `www/`）在默认 `8915` 端口验收：21 项全绿（版本 0.1.0、首页 200、验证码默认开、管理员登录接口、成员端登录/商城、管理端 9 页、1440/375 无横向溢出、无 JS 异常）；`tmp/regress-local-010.mjs`。
- 151 x86 与 30 ARM 卸旧装新：各 28 项全绿（网关 14 + 直连与隔离 11 + 跳板页 3），`tmp/accept-010.log`（共 56 PASS / 0 FAIL）。
- 包结构：macOS/Linux 含 `points-hub` + 5 个可执行 `.sh` + `www/`；Windows 含 `points-hub.exe` + 3 个 `.bat` + `www/`；fpk 含 `manifest`（0.1.0）、`ICON_256.PNG`、`app.tgz`（www + ui + `fnos-entry.html`）。
- 海报 `release/v0.1.0/store-screenshots/`：桌面/手机/平板各 3 张（尺寸 1920×1080 / 750×1624 / 1600×1200，单张 117–170 KB）+ `README.txt`。

## 七、做监控

- 两台设备 `/api/version`：`0.1.0`、`buildTime=2026-12-14T22:11:47`、`gitCommit=93b52cd`（与本次产物一致）；`/api/health` OK。
- 服务日志按请求落盘（`tmp/pkg-010/server.log` 每请求一条 200 记录）；飞牛安装后端口立即可达，安装流程完成。
- 管理写操作仍走底座审计（管理员权限、系统配置、成员/积分/礼品变更）。
- 回滚方案：v0.1.0 相对 0.1.7 无数据库结构变化，卸载重装任一包即可；备份恢复入口保留。
- 验收截图带当前版本号（系统配置页可见 0.1.0；应用中心详情页当前版本 0.1.0）。

## 产物清单（release/v0.1.0/）

- `techfunway-points-hub-v0.1.0-{windows-amd64.zip, macos-amd64.tar.gz, macos-arm64.tar.gz, linux-amd64.tar.gz, linux-arm64.tar.gz}`
- `techfunway-points-hub_v0.1.0_x86.fpk`、`techfunway-points-hub_v0.1.0_arm64.fpk`（已签名）
- `docker-compose.v0.1.0.yml`、`docker-compose.latest.yml`、`CHANGELOG.md`、`RELEASE-README.txt`、`SHA256SUMS`
- `store-screenshots/`（9 张海报 + README.txt，只留本机）

## 残留说明

- 本次改动（版本 0.1.0、应用介绍、README、本报告）随本次提交入库。
- 旧迭代产物（v0.1.1–v0.1.7）已删除，不再可下载；两台上已卸载旧版并换装 v0.1.0。
- Docker Hub 推送仍等待 Docker Hub 凭据（上一轮遗留，与本次打包无关）。
