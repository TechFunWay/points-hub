# 积分管家 v0.3.12 测试包产物验证与七维复查

> 日期：2026-12-19。本轮触发：用户「现在打包验证，对所有产物测试验证一遍，七步过一遍」；随后插入「先看下备份问题，备份目录原来是可以选择的，现在被你改没有了，先把这个改回来，飞牛安装包的话，备份目录从应用授权目录下选择」。
> 最终交付版本 **v0.3.12 测试包**，取代 v0.3.10 / v0.3.11 临时包。测试包：不写更新日志、不构建 Docker 镜像、默认不提交；改动留在 points-hub 与 fungo 工作区。

## 版本经过（如实记录）

- `release/v0.3.10` 初检：`/api/version` 的 `gitCommit=250c04f`，但 HEAD 已是 `3edf51c`（12:24:50 提交的正是本批功能），构建元数据与源码不一致；旧 SHA256SUMS 也只覆盖 5 个平台包、缺两枚 fpk。→ 从 HEAD 重打 v0.3.10，并在重打后把 fpk 纳入 SHA256SUMS，继续验证。
- 用户指出备份页没有备份目录可选 → 完成 REQ-QP-20261219-041（备份目录可选择，飞牛只从应用授权目录里选），版本顺延 v0.3.11，重打 5 包 + 2 fpk + 9 张海报。
- v0.3.11 装到双飞牛后，为让候选文案与「应用授权目录」口径一致，后端候选标签改字；同版本安装被飞牛应用中心拒绝（「已安装相同或更高版本」），于是顺延 **v0.3.12** 再次完整重打、重装、重验。最终证据全部是 v0.3.12。
- v0.3.12 的 `buildTime`：桌面 5 包 `2026-12-19T23:43:17`（macOS 解包 / Linux 容器实测）；两枚 fpk `2026-12-19T23:43:34`（151 / 30 实测）；`gitCommit=3edf51c`（HEAD + 本轮未提交工作区）。

## 产物逐项验证（release/v0.3.12）

| 产物 | 验证方式 | 结果 |
|---|---|---|
| linux-amd64.tar.gz | 解包检查 arch；Docker `--platform linux/amd64` 实际起服务（18917）：`/api/version`=0.3.12、buildTime 23:43:17、gitCommit 3edf51c；`/api/health` ok；首页 200 | 通过 |
| linux-arm64.tar.gz | 解包检查 arch；Docker `--platform linux/arm64` 实际起服务（18918）：同上；未带登录访问 backup-dir=401 | 通过 |
| macos-amd64.tar.gz | 解包；`arch -x86_64` Rosetta 实起 8915：version/buildTime/gitCommit 同上、首页 200、backup-dir API 正常 | 通过 |
| macos-arm64.tar.gz | 解包；实起 8915：version/buildTime/gitCommit 同上、首页 200；重跑备份目录浏览器验收 20/20 | 通过 |
| windows-amd64.zip | 解包：points-hub.exe=PE32+ x86-64、www/index.html 完整、启动.bat/setup.bat/停止.bat 齐全；无 .DS_Store（本机无 Windows，按规范至少完成包结构检查） | 结构通过 |
| techfunway-points-hub_v0.3.12_x86.fpk / _arm64.fpk | 实机升级安装：151 x86 / 30 ARM 网关登录，版本 0.3.12、buildTime 23:43:34；备份目录验收各 15/15。包内 20 个文件 SHA256 全对、证书摘要一致、app.tgz 同含 www 与 ui 两套 index.html | 通过 |
| 9 张商店海报 + README.txt | 三种尺寸各 3 张：1920×1080 / 750×1624 / 1600×1200；单张 14 万～17 万字节（<5MB）；README 写 v0.3.12；用 v0.3.12 真实界面重截重渲染 | 通过 |
| docker-compose.v0.3.12.yml / docker-compose.latest.yml | `docker compose config -q` 通过；钉版本文件 image tag = techfunways/points-hub:v0.3.12 | 通过 |
| SHA256SUMS | 5 个平台包 + 2 个 fpk 共 7 项 `shasum -a 256 -c` 全部 OK | 通过 |
| 元数据 | VERSION / app.json / fnpack/manifest / server/appmanifest.json 同为 0.3.12；`make check-meta` 通过 | 通过 |

## 测试命令与结果（v0.3.12）

- `cd server && go vet ./...` → exit 0（`tmp/v0312-verify/final-vet.log`）
- `cd server && go test -count=1 ./...` → ok 5.426s（`final-test.log`）
- `cd server && go test -race -count=1 ./...` → ok 52.574s（`final-test-race.log`）
- `node ../fungo/scripts/check-web-conventions.mjs web/src` → 扫描 59 个文件，无命中（`final-web-check.log`）
- `cd fungo && go vet ./core/backup && go test -count=1 ./core/backup` → ok（`final-fungo-backup-test.log`，含新增 2 个 backup_dir 用例；change 后曾 `-race` 亦 ok）
- 本机 8915 源码：`backupdir-local-check.mjs` 20/20；`v0310-spacing-smoke.mjs` 回归 14/14；自定义目录备份 restore → 服务退出重启 → 目录仍为自定义 → 恢复默认成功。
- 解包 macOS arm64：同上备份目录 20/20。
- 151 x86 / 30 ARM：各 15/15；30 SSH 实见 `/vol1/@appshare/techfunway-points-hub/backup_20261219_235302.db`，owner techfunway-points-hub。
- 日志、脚本、截图、状态文件均在 `points-hub/tmp/v0312-verify/`（tmp 不入库）。

## 七维复查（七步对照）

### 1. 对需求
- 用户「备份目录原来是可以选择的，现在没有了」：备份恢复页已恢复「备份目录」面板（当前目录 badge、下拉、自定义绝对路径、保存、恢复默认）；桌面/ Docker 可选默认、用户主目录 backups 或自定义绝对路径。
- 用户「飞牛安装包，备份目录从应用授权目录下选择」：飞牛包只列出 `TRIM_DATA_SHARE_PATHS`（应用文件共享，应用设置→可访问文件里默认两条读写授权）和 `TRIM_DATA_ACCESSIBLE_PATHS`（用户在 可访问文件→添加 的文件夹）；飞牛不显示自定义输入，API 对不在候选内的路径 400。提示引导到 应用中心 → 积分管家 → 应用设置 → 可访问文件 → 添加。
- 旧行为保持：默认仍 `<data-dir>/backups`；不清空旧备份、不动数据库结构；空配置/脏相对值回落默认。
- 本轮总体覆盖 REQ-QP-20261219-037（外观偏好云端化）、038（三组安全问题/找回/边距）、039（原生链接）、040（操作列间距）、041（备份目录）。

### 2. 看边界
- 目录校验：缺 path / null → 400；相对路径、根目录、文件、db 目录与 db 子目录 → 400；不存在但可创建的绝对路径自动 mkdir + 写探针确认可写；飞牛候选外路径 → 400 且不创建目录。
- 切目录幂等/不搬家：旧目录里的备份原样保留；切回默认列表回到默认；切回自定义又看到原备份；恢复默认后 `is_custom=false`。
- 恢复/重启：从自定义目录的备份 restore 成功后服务退出，重启后 `backup_dir` 仍保留、列表正常，再恢复默认成功。
- 已回归旧修复的边界（外观偏好继承/清空、三组安全问题全对才重置/旧单组兼容、二维码链接无网关前缀、操作列单按钮/手机 gap 5px）。

### 3. 查安全
- 新接口挂在 `requireAdmin(db, "backup.manage")` 组内；无登录访问 `/api/pointshub/admin/backup-dir` → 401（Docker 容器实测）。
- 飞牛仅允许候选内的绝对路径，不接受任意路径/相对路径/根目录；非飞牛自定义也校验绝对、目录、可写，拒绝 db 目录。路径经 filepath.Clean，不拼接 shell；探针文件创建后即删。
- 审计：保存/恢复默认写 `audit.Log(db,c,"backup_dir_update","backup",0,...)`；沿用原有备份审计。
- 没有新增依赖（npm 包/Go 依赖）；没有把配置写入日志或返回体以外的位置；候选列表只来自 env 与默认数据目录，不暴露隐藏文件。

### 4. 评性能
- `backup.Dir()` 每次读一条 `system_configs`（主键/唯一键查询），无 N+1、无新表、无迁移；备份列表 / 创建 / 上传 / 恢复 / 自动备份 / 整目录数据包都走同一入口；操作仍是本地文件读写。
- 每次页面打开只多一次 `GET /api/pointshub/admin/backup-dir` 轻请求；E2E 无新增 JS 错误、无横向溢出。

### 5. 审可维护性
- fungo `core/backup` 只增加通用机制：`backup_dir` 系统配置 + `resolveDir()` + BeforeMigrate 前接上运行时依赖；不改任何应用专属判断，默认行为维持；新增 `backup_dir_config_test.go` 锁住「迁移前快照也落所设目录」。
- pointshub 全部新增在 `server/pointshub/backupdir.go`；路由避开 `/backups/:name` 通配层；前端 `Backup.vue` 复用 `sched-row/sched-body` 样式，mock 同步；候选标签/提示集中在后端。
- 删除重复实现：所有备份路径都走 `backup.Dir()`；旧 `dir` 仍由 `/backups` 返回，前端新面板用独立视图。

### 6. 补测试
- 新增 `server/pointshub/backupdir_test.go`：飞牛候选与限制、桌面绝对路径校验、fungo 备份操作跟随。新增 `fungo/core/backup/backup_dir_config_test.go`：系统配置驱动 Dir/Create/List、脏值回落、BeforeMigrate 快照落自定义目录。
- 全量 go test / -race / vet / web-check；本机源码 20/20 + 间距回归 14/14；解包 macOS arm64 20/20；151 与 30 各 15/15；Docker 两个 Linux 架构实际起服务。

### 7. 做监控（监控回滚）
- 目录修改写审计 `backup_dir_update`；服务日志记录备份创建/恢复。
- 回滚：把 `backup_dir` 清空（点「恢复默认」）即回到旧行为 `<data-dir>/backups`；旧备份原地未动；无数据库结构变更，无迁移风险；产品回滚只需退回旧二进制（会忽略新配置）。
- 版本号、包名、manifest 版本（0.3.12）、构建时间（23:43:17 / 23:43:34）与验证报告一致；SHA256SUMS 7 项一致。

## 发现的问题与处理

1. 已修：v0.3.10 产物 `gitCommit` staleness（250c04f vs HEAD 3edf51c）→ 从 HEAD 重打。
2. 已修：备份目录无法选择（用户指出）→ REQ-QP-20261219-041。
3. 已修：v0.3.11 同版本不能覆盖重装 → 顺延 v0.3.12 重打并重装双飞牛。
4. 已修（开发中）：Backup.vue 初次误写了 `/pointshub/admin/backups/dir` 路径，本机 E2E 捕获 404 → 改为 `/pointshub/admin/backup-dir` 后 20/20。
5. 已补：SHA256SUMS 初版缺 fpk → 重生成含 7 项并校验 OK（build-all 脚本本身仍只产生 5 包清单，本轮手动补 fpk，后续可考虑改脚本）。

## 残留与说明

- 无阻断/高风险残留。
- 低风险：飞牛「可访问文件 → 添加」新目录后需保存并重启应用，服务的 `TRIM_DATA_ACCESSIBLE_PATHS` 才会更新（env 只在进程启动时读取）；页面的提示已写明。
- 低风险：切换目录不会自动搬旧备份；页面 hint 明确提示需下载后再上传恢复（沿用 collect 约定）。
- 测试包按规范未写 CHANGELOG、未构建 Docker 镜像、未提交任何 git 仓库；改动留在 points-hub / fungo 工作区，待用户说「提交」再提交。

## 结论

**v0.3.12 测试包：所有产物验证通过，七维质量复查通过。**