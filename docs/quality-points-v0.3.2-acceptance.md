# 积分管家 v0.3.2 打包产物验证与七步对照

- 验收版本：**v0.3.2**（VERSION / app.json / server/appmanifest.json / fnpack/manifest 一致）。
- 构建：buildTime 17:00:03（macOS arm64 产物）/ 17:00:28（两枚 fpk），gitCommit 858ee25（今天新增功能在工作区未提交）。
- 触发：用户「今天做的功能，打包测试验证，七步对照过一遍」。
- 结论：**七步对照通过**，0.3.2 测试包本机 8915、151 x86、30 ARM 均验证通过。

## 一、对需求

今天新增/修改并随 v0.3.2 打包的功能（对应需求 REQ-QP-20261218-031/032/033）：

- 飞牛授权登录：首次必须创建超级管理员应用账号；之后可跳过建号直接用飞牛身份进成员端，后期在「我的 → 账号设置」补自己的账号。邮箱/手机号作为登录名（账号 → 邮箱 → 手机号），关闭注册时给 notice 不再 403。
- 手机端底部导航更醒目（选中项品牌渐变白字、未选中项深色）。
- 兑换凭证二维码：成员「我的兑换」待发放记录 →「出示兑换二维码」弹窗；管理端「兑换审核 → 扫码核销」（摄像头/上传图片/手动输入）→ 识别兑换信息 → 确认发放或驳回 → 二维码立即失效；`/r/:token` 链接与积分录入扫码也能转核销。
- 管理端「积分排行榜」页面（菜单）：展示净得分、当前积分、加分、扣分、兑换榜单；显示哪些榜、周期（本月/本年/全部）、每榜条数、是否排除兑换流水、最近动态条数/类型、自动刷新间隔均在「业务配置 → 排行榜」。
- 更新日志：CHANGELOG.md 增加 v0.3.2 小节；fnpack/manifest changelog 首行为 `v0.3.2 更新：`；make gen / check-meta 一致。

## 二、看边界

- 兑换二维码：未知令牌 404；已确认或已驳回后再扫 409「该兑换二维码已失效：已确认发放 / 已驳回」；同一兑换单并发处理沿用 approve/reject 的条件更新只成功一次；旧 pending 兑换单启动时幂等补令牌，已处理旧单不补。
- 排行榜：top_n 限 1-200；activity_limit 0=不显示；周期 month/year/all；停用成员不进榜；并列按编号；0 值不进加分/扣分/兑换榜；未启用/未选榜单时有明确提示。
- 配置：8 项排行榜配置可在业务配置中保存，改完接口返回跟着变（metrics / period / top_n / exclude / activity / refresh / enabled 逐项验证），恢复默认后一致。
- 移动端 375×667 无横向溢出；桌面 1440×900 无横向溢出、无 JS 错误。
- 数据升级：151 升级后 4 名成员中 3 名在职（含之前测试用停用成员）保留；30 成员数据保留。
- 直连隔离：`/api/auth/fnos/identity`、`/api/pointshub/member/fnos-login` 在直连端口仍 404。

## 三、查安全

- `GET /pointshub/admin/leaderboard` 挂 `requireAdmin(db, "member.view")`；未登录/无权限不可读。排行榜只返回姓名、编号、分组与分值等管理端可见信息，不返回令牌。
- 兑换扫码 `POST /pointshub/admin/redemptions/scan` 挂 `requireAdmin(db, "redemption.review")`；令牌 32 位随机、唯一索引；确认/驳回复用原来的原子条件更新（pending→approved/rejected），二维码随状态失效。
- 业务配置写接口仍走 `config.edit` 权限；配置值由 businessconfig normalize 校验。
- 新页面无 v-html、无原生弹窗。
- `go vet ./...` 通过；`go test -race -count=1 ./...` 通过（21.6s）；`check-web-conventions.mjs` 56 文件通过。

## 四、评性能

- 排行榜一次请求 1 次 ledger GROUP BY 聚合 + 1 次成员查询 + 1 次动态成员查询，无 N+1；默认 30 条；页面按配置间隔（默认 30s）轮询，后台无新常驻任务。
- 新增 ledger 聚合走现有 occurred_at/member_id 索引；无新表、无新字段索引负担（兑换令牌唯一索引）。
- 前端依赖未新增（jsQR 原已在积分录入使用）。
- 产物大小：linux amd64/arm64 14M/13M、macos amd64/arm64 12M/11M、windows 12M、fpk x86 24M / arm64 22M。

## 五、审可维护性

- 版本号 4 处一致（VERSION / app.json / appmanifest / fnpack manifest），`make check-meta` 通过。
- 排行榜配置集中在 configs.go「排行榜」分组（sort 70-77），实现集中在 server/pointshub/leaderboard.go；页面在 web/src/views/admin/Leaderboard.vue，Shell 菜单 perm member.view，路由 /a/leaderboard。
- 二维码令牌生成/归一化/扫码处理集中在 redemptions.go；redemptionView 统一带 qr_token/qr_valid。
- 新增测试：leaderboard_test.go（指标口径 + 配置联动）、redemption_qr_test.go（扫码/确认/驳回/失效/补令牌）。
- 沿用现有 Go/Vue 结构，无新依赖、无新表。

## 六、看测试

- 单元测试：`go test ./...` 全绿（含 leaderboard_test.go、redemption_qr_test.go 等）。
- API E2E（本机 8915，fresh data）：兑换二维码 15/15；排行榜配置联动 9/9。
- 浏览器 E2E：兑换二维码 UI 13/13（成员弹窗、扫码确认、重扫失效、上传图片识别、驳回失效、/r 链接）；排行榜 UI 12/12（菜单、5 榜单 chips、切榜、双视口无溢出无 JS 错误、业务配置出现排行榜分组）；积分录入扫码转核销通过。
- 0.3.2 解包产物冒烟（8915，macos-arm64 tar）：10/10 —— version 0.3.2 / buildTime 17:00:03 / health / 首页 / admin 登录 / leaderboard 5 榜 / 8 个配置项 / scan 路由 / 排行榜页 / 兑换审核扫码核销按钮。
- 151 x86：应用中心升级成功 → 0.3.2 / buildTime 17:00:28 / gitCommit 858ee25；health、首页、admin 登录、成员数据、leaderboard、配置项、scan 路由、直连 404，10/10。
- 30 ARM：应用中心升级成功 → 0.3.2 / buildTime 17:00:28 / gitCommit 858ee25；网关飞牛登录成功，排行榜页正常渲染 5 榜有数据（6/6）。
- 商店海报：release/v0.3.2/store-screenshots 9 张（1920×1080 ×3、750×1624 ×3、1600×1200 ×3）+ README；SHA256SUMS 7 个产物全 OK。

## 七、看监控 / 回滚

- /api/health 版本 0.3.2；排行榜返回 generated_at（数据新鲜度），页面显示"最新数据"时间；扫描/核销/配置改动走原有审计日志与状态码（409/404 可辨）。
- 无新后台任务；排行榜自动刷新只在页面打开时轮询，离开即清定时器。
- 回滚：沿用现有升级/回退（selfupdate 失败回滚）；本轮无不可逆数据迁移（只新增可空字段 qr_token 与业务配置默认值，旧数据可继续用）；旧 pending 兑换单补令牌是幂等可重复。
- 未构建 Docker（打包测试阶段不做）；未提交 git（打包测试默认不提交）。

## 附：本版产物（release/v0.3.2）

- 5 个平台包（linux amd64/arm64、macos amd64/arm64、windows amd64 zip）
- 2 枚签名 fpk（x86 / arm64）
- store-screenshots/ 9 张 + README.txt
- CHANGELOG.md、RELEASE-README.txt、SHA256SUMS、docker-compose.latest.yml、docker-compose.v0.3.2.yml
