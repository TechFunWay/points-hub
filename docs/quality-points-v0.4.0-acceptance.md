# 积分管家 v0.4.0 发版验收与七步对照

- 验收版本：**v0.4.0**（VERSION / app.json / server/appmanifest.json / fnpack/manifest 一致）。
- 更新日志基点：**v0.3.0**（v0.3.0..HEAD 全部变更并入 v0.4.0 一节；v0.3.1 / v0.3.2 是测试包，不入正式更新日志）。
- 触发：用户「打包 v0.4.0，更新日志从 v0.3.0 开始写，写好应用介绍，对打包产物进行测试验证，包括飞牛安装包和 docker，没有问题后就发版」。
- 构建：buildTime 2026-12-18T17:17:51（macOS arm64 解包产物）/ 17:18:13（两枚 fpk）/ 17:18:47（Docker 镜像）；gitCommit 858ee25。
- 结论：**七步对照通过，产物验证通过**。

> **2026-12-18 17:42 撤销**：用户告知「好像有点问题，先撤销发版」。已撤下 GitHub Release 487657201 与 tag v0.4.0、Gitee 发行版 1473753 与 tag、Gitea tag v0.4.0；Docker Hub 删除 v0.4.0 digest，`latest` 回退到 v0.3.0（digest sha256:d8e467…）；门户站 revert 96b22b0 → 9595a56，页面回到 v0.3.0；上述验收结果是撤版前的记录，问题待定位。

## 一、对需求

v0.4.0 覆盖 v0.3.0 以来全部用户可感知变更（逐提交核对）：

- 飞牛授权登录：首次安装必须先创建超级管理员；之后可跳过创建应用账号直接用飞牛身份进入成员端，后期在「我的 → 账号设置」里设置自己的账号（REQ-QP-20261218-031）。
- 邮箱 / 手机号登录：账号框输入账号 → 邮箱 → 手机号依次匹配；管理员后台与成员都能填/改邮箱手机号。关闭注册时飞牛登录不再 403，给提示（REQ-QP-20261218-031）。
- 飞牛审核反馈：已有账号 + 飞牛未绑定 + 注册关闭时的「无注册入口 / 无账号可绑定」修复；登录页补「创建管理员并登录」与注册入口（REQ-QP-20261218-030）。
- 兑换凭证二维码：成员提交兑换后「我的兑换」中有「出示兑换二维码」；管理端「兑换审核 → 扫码核销」识别兑换信息，确认发放或驳回后二维码失效（REQ-QP-20261218-032）。
- 管理端「积分排行榜」页面：净得分 / 当前积分 / 加分 / 扣分 / 兑换榜单，左侧榜单 + 右侧最近动态；显示榜单、周期、每榜条数、是否含兑换流水、动态条数 / 类型、自动刷新间隔都在业务配置「排行榜」分组（REQ-QP-20261218-033）。
- 手机端底部导航更醒目；手机端「版本与更新」弹窗更紧凑；系统配置页去掉应用底座信息。
- 应用介绍：server/appmanifest.json 的 desc / intro 补充兑换二维码核销、全员积分排行榜等能力；README 版本与功能说明同步 v0.4.0。

## 二、看边界

- 兑换二维码：未知令牌 404；已发放 / 已驳回后再扫 409「已失效：已确认发放 / 已驳回」；并发确认/驳回沿用条件更新只成功一次；旧 pending 兑换单幂等补令牌。
- 排行榜：top_n 1–200、activity_limit 0=关闭、周期 month/year/all、停用成员不进榜、0 值不进加分/扣分/兑换榜、并列按编号；未启用/未勾选榜单有提示。
- 配置：8 项排行榜配置改完 API 返回跟着变（metrics/period/top_n/exclude/activity/refresh/enabled），恢复默认一致。
- 双视口：375×667 与 1440×900 无横向溢出、无 JS 错误。
- 升级：151 升级后成员数据保留（4 名含 1 名停用测试成员，3 名在职）；30 成员数据保留。
- 直连隔离：/api/auth/fnos/identity 与 /api/pointshub/member/fnos-login 在直连端口 404。
- Docker：宿主端口 18915 被其它进程占用时换 18916 验证通过；容器内 setup-required=true 空库首装、注册后可访问 leaderboard。

## 三、查安全

- 排行榜 GET 挂 requireAdmin(member.view)；扫码核销 POST 挂 requireAdmin(redemption.review)；业务配置写需 config.edit。
- 兑换令牌 32 位随机、唯一索引；状态变更后二维码失效。
- 新页面无 v-html、无原生弹窗。
- scan-public.py：扫描未发现必须处理的泄露（软命中均为测试/文档示例，人工确认）。
- go vet ./...、go test -race -count=1 ./... 通过；check-web-conventions 56 文件通过。

## 四、评性能

- 排行榜：1 次 ledger GROUP BY 聚合 + 成员查询；无 N+1，默认 30 条；仅页面打开时按 refresh_seconds 轮询（默认 30s），无后台常驻任务。
- 无新表、无新依赖（jsQR 原有）；Docker 镜像含 amd64+arm64 双架构。
- 产物：linux amd64/arm64 15M/13M、macos amd64/arm64 12M/12M、windows 12M、fpk x86 24M / arm64 22M、docker OCI 56M。

## 五、审可维护性

- 版本号一致：VERSION / app.json / server/appmanifest.json / fnpack manifest = 0.4.0；make check-meta 通过；compose 文件名与内容 v0.4.0。
- CHANGELOG 的 v0.4.0 覆盖 v0.3.0 以来全部变更，manifest changelog 首行 `v0.4.0 更新：`。
- 排行榜配置在 configs.go「排行榜」分组（8 项），实现 leaderboard.go，页面 Leaderboard.vue；二维码逻辑集中在 redemptions.go。
- 新增测试 leaderboard_test.go / redemption_qr_test.go。

## 六、看测试

- go test ./...、go vet ./...、go test -race -count=1 ./...（21.6s）通过。
- API E2E：兑换二维码 15/15，排行榜配置联动 9/9，浏览器 E2E：兑换二维码 13/13、排行榜 12/12。
- 0.4.0 解包产物（macos-arm64）起 8915：10/10（version 0.4.0、buildTime 17:17:51、health、首页、登录、leaderboard 5 榜、8 配置、scan 路由、排行榜页、兑换审核扫码核销按钮）。
- 151 x86：网页应用中心升级 0.4.0 / buildTime 17:18:13 / gitCommit 858ee25；health、首页、登录、成员保留、leaderboard、配置、scan 路由、直连 404，10/10。
- 30 ARM：网页应用中心升级 0.4.0 / 17:18:13；网关飞牛登录成功，排行榜 5 榜有数据，6/6。
- Docker：docker load 成功（v0.4.0 + latest，amd64 + arm64 双架构）；容器 /api/version 0.4.0 / buildTime 17:18:47 / gitCommit 858ee25、首页 200、health ok、setup-required true；注册管理员后 leaderboard 返回 200（activity enabled、5 boards）。
- 商店海报：release/v0.4.0/store-screenshots 9 张（1920×1080 ×3、750×1624 ×3、1600×1200 ×3）+ README；SHA256SUMS 8 个产物全 OK。
- 两 compose：docker compose config -q 通过（docker-compose.v0.4.0.yml / docker-compose.latest.yml）。

## 七、看监控 / 回滚

- /api/health 与 /api/version 核对一致；排行榜返回 generated_at 时间戳、页面显示最新数据时间；扫描/核销走原有审计与状态码。
- 无新常驻后台任务；排行榜轮询随页面卸载清定时器。
- 回滚：旧版 release 目录与 Docker 镜像保留；本轮只新增可空 qr_token 字段与业务配置默认值，旧数据可继续用；补令牌幂等；selfupdate 失败回滚沿用。
- 发版记录：见下节。

## 发版记录（2026-12-18）

- **Gitea 开发库**：发版提交 `3e930b5`（发版(积分管家)：v0.4.0），annotated tag `v0.4.0`，已推 origin/main 与 origin/v0.4.0。
- **GitHub 发版库**：发版提交 `a553a8f`，annotated tag `v0.4.0`（3d0d3a10），已推送；发版前 scan-public.py 未发现必须处理的泄露（14 项软命中为测试/文档示例，人工确认）。
- **GitHub Release**：https://github.com/TechFunWay/points-hub/releases/tag/v0.4.0 （release id 487657201，标题「积分管家 v0.4.0」，非草稿）；10 个附件全部 uploaded，大小与本地一致：5 个平台包、2 枚 fpk、Docker OCI、2 个 compose。
- **Gitee**：从 GitHub 本地仓库经 SSH 推 main 与 tag v0.4.0；文本发行版 id 1473753（无上传安装包，下载链接指向 GitHub Release）。
- **Docker Hub**：`techfunways/points-hub:v0.4.0` 与 `:latest` 推送成功，digest `sha256:da391dd76d55c667b24bd1deeb4ea605ffe20743bc66dd68287f9af0afa8fb1a`，raw manifest 架构 amd64 + arm64 均在；本地删除两个 tag 后从 Docker Hub 拉回起容器：/api/version 0.4.0 / buildTime 17:18:47 / gitCommit 858ee25，首页 200；hub tag 列表含 latest、v0.4.0。
- **门户站**：techfunway-web 提交 `96b22b0`（更新(门户站点)：积分管家同步 v0.4.0 兑换二维码核销与积分排行榜）：版本徽章 v0.4.0、更新日志 v0.4.0、安装示例与下载链接、9 张 v0.4.0 截图（含排行榜）、功能卡片。
- **项目记录**：REQ-QP-20261218-034 与应用档案已回填。


---

## v0.4.0 重新发版验证（2026-12-20）

> 上半部分为 2026-12-18 首次发版的记录（同日 17:42 已撤销），仅留作追溯。
> **本节是 2026-12-20 重新发版的有效记录。** 触发：用户「发版v0.4.0；更新日志从v0.3.0开始写；先对打包产物进行测试验证，七部对照，没有问题后再提交，再发版」。
> 结论：**全部产物验证通过，七维质量复查通过，按顺序提交并发布**。

### 版本与更新日志

- `server/appmanifest.json` 为真源，版本 0.4.0；`make gen` 派生 `VERSION` / `app.json` / `fnpack/manifest` / `fnpack/wizard/install` 一致；`make check-meta` 通过。
- 更新日志基点 **v0.3.0**：逐提交核对 `git log v0.3.0..HEAD`（23 条），覆盖从 v0.3.0 到 HEAD 的全部用户可感知变更：统一登录与飞牛授权、兑换二维码/扫码核销、全员积分排行榜、外观偏好云端化、三组安全问题与找回密码、备份目录可选择、操作列间距、原生链接等。
- `CHANGELOG.md` 新增 v0.4.0 一节，删去 v0.3.1–v0.3.5 测试包小节；`fnpack/manifest` 的 changelog 按此派生，首行 `v0.4.0 更新：`、【新增】【改进】【优化】【修复】四类齐全。
- `README.md` 版本与功能条目、`appmanifest` 的 desc/intro 同步 v0.4.0 新能力。
- 构建常量：桌面 5 包 buildTime `2026-12-20T00:07:23`；两枚 fpk `2026-12-20T00:07:48`；Docker 镜像 `2026-12-20T00:09:50`；三者 gitCommit 均 `d81c055`（发版提交前的代码 HEAD）。

### 全部产物逐项验证

| 产物 | 验证方式 | 结果 |
|---|---|---|
| 三平台 5 包（linux-amd64/arm64、macos-amd64/arm64、windows-amd64） | 解包结构/架构/脚本/`www/index.html`/新界面标记；Linux 两架构 Docker 实测；macOS arm64 实起 8915 并跑浏览器 E2E 21/21 + 9/9；macos-amd64 Rosetta 实起 /api/version + 首页 200 | 通过 |
| 两枚签名 fpk（x86 / arm64） | 151、30 网页应用中心升级安装；包内 20 个文件 SHA256 全对、证书摘要一致；app.tgz 同时含 www 与 ui 两套 index.html；151/30 各 15/15 | 通过 |
| Docker 多架构 OCI | 56MB，本机 `docker load` 后 `docker image ls --tree` 见 amd64+arm64 两个平台与 v0.4.0/latest 两 tag；`docker save --platform linux/amd64,linux/arm64` 补 `manifest.json` 再重载一次；两架构容器 `/api/version=0.4.0`、health ok、首页 200、template code=0、backup-dir 未登录 401 | 通过 |
| 两份 compose | `docker compose config -q` 通过；`docker-compose.v0.4.0.yml` 镜像 tag = techfunways/points-hub:v0.4.0 | 通过 |
| 9 张商店海报 + README.txt | 1920×1080 / 750×1624 / 1600×1200 各 3 张（真实 v0.4.0 界面重截重渲染），README 写 v0.4.0 | 通过 |
| SHA256SUMS | 5 平台包 + 2 fpk + Docker OCI 共 8 项 `shasum -a 256 -c` 全 OK | 通过 |
| 元数据 | VERSION / app.json / fnpack/manifest / server/appmanifest.json / wizard install 一致，`make check-meta` 通过 | 通过 |

### 测试命令与结果（2026-12-20）

- `cd server && go vet ./...` → 0；`go test -count=1 ./...` → ok（10.247s）；`go test -race -count=1 ./...` → ok（68.445s）；`node ../fungo/scripts/check-web-conventions.mjs web/src` → 59 文件无命中；`cd ../fungo && go test -count=1 ./core/backup` → ok。
- 本机 8915 源码（v0.4.0）：备份目录完整浏览器测试 21/21；14 个管理页 1440 全部有内容无横向溢出、5 个主要页 375 无溢出、核心管理 API 均 code=0、公开模板含 `public_base_url`、找回密码页可开、无 JS pageerror → 9/9；操作列间距回归 14/14。
- 解包 macOS arm64 产物实起 8915：版本 0.4.0、buildTime 00:07:23、gitCommit d81c055；备份目录 21/21 + 页面/API 9/9。
- macOS amd64 Rosetta：版本 0.4.0 / buildTime 00:07:23 / gitCommit d81c055，首页 200，health ok。
- Docker 双架构容器：arm64（18917）与 amd64（18918）均 `/api/version` 0.4.0 / buildTime 00:09:50 / gitCommit d81c055、health ok、首页 200、公开模板 code=0、`/api/pointshub/admin/backup-dir` 未登录 401。
- 151 x86：应用中心升级 0.4.0 / buildTime 00:07:48 / gitCommit d81c055；网关飞牛授权登录成功；备份目录验收 15/15；候选里实见 `TRIM_DATA_ACCESSIBLE_PATHS` 的 `/vol5/1000/test`（应用授权目录 · 已添加访问权限）与两条共享目录。验证后已把 151 的备份目录恢复为测试前原有的 `/vol5/1000/test`。
- 30 ARM：应用中心升级 0.4.0 / buildTime 00:07:48 / gitCommit d81c055；网关登录成功；备份目录验收 15/15（fnos 候选、保存、立即备份进新目录、未授权 400、1440/375 无溢出、恢复默认）。
- 证据目录：`points-hub/tmp/v040-verify/`（日志、截图、build 日志）。

### 七维质量复查

1. **对需求**：v0.3.0→HEAD 23 条提交全部核对并写进 v0.4.0 更新日志；用户要求「更新日志从 v0.3.0 开始写」已按基点覆盖，包含旧测试包内容。统一登录/飞牛授权、兑换二维码核销、积分排行榜、外观偏好云端化与三组安全问题/找回密码、备份目录可选、操作列间距、原生链接等全部在范围内。
2. **边界**：登录/权限边界（未绑定、注册关闭、无后台权限→等待授权、唯一超管、密码最小 6 位、邮箱手机号登录）；备份目录边界（缺 path/null、相对、根、文件、db 目录 → 400；飞牛候选外 400；切目录不搬旧备份；空/脏配置回落）；外观偏好继承/清空、旧单组安全问答兼容等此前的边界用例保持。
3. **安全**：新接口都在 `backup.manage` 等既有权限组内；未登录访问 backup-dir 401（Docker 实测）；飞牛只允许候选授权目录；超级管理员唯一槽位；无新增依赖；外网发布前跑 `scan-public.py`（下节记录）。
4. **性能**：`go test -race` 通过；本轮无新增数据库表或迁移，backup_dir 每条备份操作多一次单条 system_configs 读取；Docker 镜像大小 56MB OCI（约 137MB 展开），页面无新增资源；无 N+1。
5. **可维护性**：appmanifest 单一真源 → make gen → VERSION/app.json/manifest 一致，check-meta 通过；CHANGELOG 从 v0.3.0 覆盖完整；fugo core/backup 的 backup_dir 解析默认不变；新增测试文件 `backupdir_test.go`、`backup_dir_config_test.go` 留下回归锁。
6. **测试**：30 个 Go 测试函数 / 10 个测试文件全跑（含 -race）；前端门禁通过；本机、解包 macOS、Docker 双架构、151、30 全部实测；证书/哈希/尺寸/结构静态审计全通过。
7. **监控 / 回滚**：健康检查 `/api/health`、`/api/version` 均一致；备份目录修改有 `backup_dir_update` 审计；无数据库结构变更；可把 `backup_dir` 恢复默认或回退旧版本；旧 release / 镜像保留。

### 本轮发现的问题与处理

- Docker 首次构建时直连 `registry-1.docker.io` TLS 握手超时 → 用项目既有 `NODE_IMAGE/GO_IMAGE/RUNTIME_IMAGE=docker.1ms.run/library/...` + `APK_MIRROR=https://mirrors.cloud.tencent.com/alpine` 重试成功。
- `build-docker-multi.sh` 的 buildx OCI 导出没有 docker-save 的 `manifest.json` → 按既有约定 `docker load` 后 `docker save --platform linux/amd64,linux/arm64` 回写并重载验证；重生成 SHA256SUMS 后 8 项 OK。
- 151 上原有「可访问文件」授权目录 `/vol5/1000/test`（本轮验证前就是自定义备份目录）→ 只用于验证候选，验证结束时已恢复该设置，不留下改动用户配置的结果。
- 上一次（2026-12-18）发版被撤销时只记录了「好像有点问题」，没有具体缺陷条目可对；本轮回溯 23 条提交并做全量重验，未复现阻断问题。
- 无阻断/高风险残留；低风险提示：切换备份目录不自动搬旧备份（页面有提示）；飞牛新增授权目录后要保存并重启应用让环境变量生效；Windows 只按规范做包结构检查（本机无 Windows 运行环境）。

### 发版记录（2026-12-20）

- **Gitea 开发库**：发版提交 `6a481ce31417293a0cf30c25b2e1f41de4344ba4`（发版(积分管家)：v0.4.0（统一登录、外观偏好、备份目录）），annotated tag `v0.4.0`（tag 对象 `9fbe1905615beb1d356acf7b921c5b6075d9a59e`）；main 与 tag 已推 origin 并核对一致。
- **GitHub 发版库**：从 Gitea HEAD `6a481ce` 同步成树哈希相同的单条提交 `7091c79cb7697138f0de6e5ef4a3b346dea81c3e`（发版：积分管家 v0.4.0（统一登录、外观偏好、备份目录）），annotated tag `v0.4.0`（`e75c0f4570426b3f540b375061897d600cbcf921`）已推；推送前 `scan-public.py` exit 0（29 处软命中均为测试/文档示例，人工确认非真实泄露）。
- **GitHub Release**：id `489245666`，https://github.com/TechFunWay/points-hub/releases/tag/v0.4.0 ，标题「积分管家 v0.4.0」，非草稿非预发行；10 个附件 uploaded 且大小与本地逐一一致（5 平台包、2 fpk、Docker OCI、`docker-compose.v0.4.0.yml`、`docker-compose.latest.yml`）。
- **Gitee**：从 GitHub 本地仓库经 SSH 推 main `7091c79` 与 tag `v0.4.0`（SHA 与 GitHub 相同）；Gitee 发行版 id `1481061`，标题「积分管家 v0.4.0」，正文 3109 字符含 10 个 GitHub 下载链接，assets 仅平台自动源码 zip/tar.gz 2 个，无上传附件。
- **Docker Hub**：`techfunways/points-hub:v0.4.0` 与 `:latest` 均为 digest `sha256:a231fb46244c44d48b65399a02ff468e1bdd5e4d0988206cfbaf6f36f942d8b5`；raw manifest 架构 amd64 + arm64；Hub tags API 有 v0.4.0 与 latest；删除本地标签后从 Hub 拉回两 tag 并分别起 arm64/amd64 容器：`/api/version` 0.4.0 / buildTime `2026-12-20T00:09:50` / gitCommit `d81c055`、首页 200、health ok。
- **门户站**：techfunway-web 提交 `6ea32acba01817242398ee68689867b3042ae822`（更新(门户站点)：积分管家同步 v0.4.0 统一登录、外观偏好与备份目录），已推 Gitee master；页面版本徽章/下载/镜像 tag/更新日志 v0.4.0，9 张界面截图更新并新增 leaderboard 截图。
- **发版过程中补记**：先写 GitHub/Gitee Release 说明时正文暂时只有导语（漏了逐条更新文案），随即 PATCH 补全（GitHub 1449 字符、Gitee 3109 字符）；附件不受影响。
- **项目记录**：需求清单新增 REQ-QP-20261220-042 并回填本轮发版记录；应用档案同步（提交哈希见项目提交记录）。

## 2026-12-21 飞牛应用中心审核驳回修复：os_min_version

- **驳回原文**（用户截图）：x86、ARM 提交包使用统一网关，但原始 manifest 的 os_min_version 均为 1.0.0，低于统一网关要求的 1.1.3100，可能允许不支持该入口的旧系统安装。请将两架构最低系统版本声明提高至 1.1.3100 或更高后重新提交。
- **根因**：`server/appmanifest.json` 没有 `osMinVersion`，fungo manifest 默认回落 1.0.0；此前发版验收只覆盖网关运行、签名/包结构与功能，没有把「飞牛审核的版本门槛」列进硬件门禁，是我的遗漏。
- **修复**：appmanifest 增加 `"osMinVersion": "1.1.3100"`；`make gen` 后 `app.json` 的 `fnos.os_min_version`、`fnpack/manifest`（两架构渲染）均为 1.1.3100；`scripts/build-fnpack.sh` 在 manifest 生成后加 awk 硬门禁：低于 1.1.3100 直接构建失败，并提示审核会驳回。
- **重打验证**：重打两枚签名 fpk 并解包核对：`version=0.4.0`、`os_min_version=1.1.3100`、platform x86/arm 正确；两包 checksum_files=20 全对、证书摘要 68835a1c… 一致、app.tgz 同含 www 与 ui。新哈希：x86 `d0f3a52238362f9c1ba4fd4bbf526d981f131140216c94aa7070e17c660584f6`（25386228 字节）、arm64 `3a677e2f0b9794cf6748dc2fd7bd7ddc4b43842d7542014d25255e5200c45466`（23575547 字节）。SHA256SUMS 已重生成 8 项全 OK。
- **影响范围**：只改 appmanifest 元数据与 fpk 构建门禁，不改运行时代码；本机 8915、解包 macOS、151 x86、30 ARM、Docker 双架构在 v0.4.0 已通过的功能验证仍然有效；审核时用重打的 fpk 替换预览版本即可（版本号仍 0.4.0）。

## 2026-12-21 全新安装不再预置演示数据

- **用户反馈**：新安装飞牛安装包，第一次注册后库里已有成员、礼品、积分流水等数据。
- **根因**：`server/pointshub/app.go` 的 Migrate 无条件调用 `seedDemoData(db)`（`server/pointshub/seed.go`）：空库首次启动时自动种 3 个演示成员（A001 张三 / A002 李梅 / A003 王强，口令 12345678）、3 个演示礼品和 8 条近 7 天流水。它在首次注册**之前**就写进库，和注册无关——所以注册完就看到了。
- **修复**：移除 Migrate 的 `seedDemoData(db)` 调用并删除 `seed.go`；新增 `server/pointshub/fresh_install_test.go`：新库跑完 `database.AutoMigrate` + `apps.MigrateAll` 后 members / rewards / ledgers / reward_stock_logs / redemptions / users 全部为 0。
- **验证**：`go test -count=1 ./...` 通过（含新测试）；本机 8915 用全新数据目录起服务，`/api/auth/setup-required` → true，`POST /api/auth/register` 建首个超管成功，登录后 `admin/members`、`admin/rewards`、`admin/ledger` 的 total 与 items 全为 0。
- **重新打包**：CHANGELOG v0.4.0 增加「【修复】全新安装首次注册后不再预置演示成员（张三等）、演示礼品和演示积分流水，空白实例从零开始。」→ make gen 更新 manifest changelog → 重打两枚 fpk（os_min_version 仍 1.1.3100）：x86 `0b6f0f2cb03412fcfae2f11ca4eef4cd27e45d8c4c59de0ee7422e357d4f43d6`（25383088 字节）、arm64 `12fdee4fc00e959448b73d6ea9b18c00b19cdfb3e1565cb1b4fe29cbec215032`（23572743 字节）；内部 20 个 checksum 全对，SHA256SUMS 已重生成。
- **说明**：已经跑过旧包的库，演示数据不会被自动删除（无法与真实数据可靠区分）；要得到干净实例，用新包重新初始化，或管理员在后台手动删除那 3 个成员（连同流水）、3 个礼品与相关流水。

## 2026-12-21 22:00 v0.4.0 发行版安装包全套重打并重新上传（最终）

- **触发**：用户「发行版的安装包也重新打了上传」。把 v0.4.0 的整个发行版安装包按 `os_min_version=1.1.3100` 与「首装不预置演示数据」两处修复重打，并替换 GitHub Release 附件、同步发行说明与 Docker Hub。
- **三平台 5 包**：从 HEAD `8d67207` 跑 `scripts/build-all.sh` 重打；解包二进制逐个核对 `gitCommit=8d67207`、`buildTime=2026-12-21T21:54:40`。
- **双 fpk**：`build-fnpack.sh both` 重打；解包两架构 manifest 均 `version=0.4.0`、`os_min_version=1.1.3100`、changelog 含「全新安装首次注册后不再预置演示成员」；20 个内部 checksum 全对。
- **Docker**：`build-docker-multi.sh` 重打（Go 模块下载直连 proxy.golang.org 超时，临时用 `GOPROXY=https://goproxy.cn,direct` 后成功，Dockerfile 已还原）；docker load/save 写回 manifest.json，final index `sha256:e43a0e8ae5c73d6cbc5939966a42c5131c63e2f9f9c56fd434386859277e0a2b`，amd64 + arm64；运行 `/api/version` 为 `buildTime 2026-12-21T22:00:15`、`gitCommit 8d67207`，fresh 注册后 members/rewards/ledger 均 0。
- **SHA256SUMS（8 项全 OK，最终）**：
```
1c937f15df7d5274aa79bc2282bc372b2aff2765a8898ea71c073a4d2b2fe854  techfunway-points-hub-v0.4.0-linux-amd64.tar.gz
0d0103e8acc045a4761fded147e9edff0afb5b7819aae0c29dd10277dbf11fd8  techfunway-points-hub-v0.4.0-linux-arm64.tar.gz
29a1f71988916bed6028b55f43dda3362d92ff11b36f80050f23b12ec83fba04  techfunway-points-hub-v0.4.0-macos-amd64.tar.gz
f133d9d6989f7e9be35b749db1dffdaacbc1ca76f364bc29dffa05c60b7a8bfe  techfunway-points-hub-v0.4.0-macos-arm64.tar.gz
4fb19b5b741fa42df32900c758850dfb6696e19f5844296b7f6ea79487423944  techfunway-points-hub-v0.4.0-windows-amd64.zip
1d4556d47a46fe22ced3ed23a2d52b861a2997e9baf2bb4aa769fa4e7430d80f  techfunway-points-hub_v0.4.0_arm64.fpk
9c165b9eed0003c13ce6cce4f532c85ed9695b6cd7ea40a73aad6c3e7aec8dbd  techfunway-points-hub_v0.4.0_x86.fpk
a98f254dd1b376f55c5228d7ace4fd9d4f848f4c5febe43db0d85467adaa4206  techfunway-points-hub-v0.4.0-docker-multiarch.oci.tar
```
- **GitHub Release 489245666**：删除旧附件后重新上传 5 包 + 2 fpk + OCI 共 8 个，2 个 compose 保留 → 10 个附件；API 返回的 size 与 sha256 digest 与本地 8 个文件逐一一致；正文 PATCH 为 1501 字符，含本轮新增的「全新安装…不再预置演示成员」条目。此前旧哈希已被本节最终哈希取代。
- **Gitee 1481061**：正文 PATCH 为 3161 字符（仍零上传附件、10 个下载链接指向 GitHub）。
- **Docker Hub**：本机到 Docker Hub 不通（DNS/直连 timeout，7897 代理已不在听），临时用 GitHub Actions run 50819230247 推两 tag 成功；随后 run 50819971915 用 Hub tags API 核对 `v0.4.0` 与 `latest` 均 digest e43a0e8…（images amd64+arm64），并从 Hub pull 两架构、起 amd64 容器验证 `/api/version` 0.4.0 / 22:00:15 / 8d67207、fresh 注册后三表 0。临时分支已删、Action secrets 已删、残留 workflow 记录已禁用。
