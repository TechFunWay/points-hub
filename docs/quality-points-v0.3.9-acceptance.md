# 积分管家 v0.3.9 测试包验收记录（二维码 / 链接改应用原生 IP:端口）

> 日期：2026-12-19。v0.3.9 是测试包，未写更新日志、未构建 Docker、未提交。

## 需求 REQ-QP-20261219-039

用户截图反馈：成员管理 → 二维码弹窗里的链接是 `http://172.18.99.151/app/techfunway-points-hub/#/s/<token>`（飞牛网关地址），
要求「生成的二维码，链接等，不要用网关的地址，用应用原生的IP端口」。

## 改动

- `server/pointshub/extras.go` 的 `publicBaseURL`：网关请求（路径带 GatewayPrefix）改为 `http://<Host 主机名>:<config.C.Port>`，
  不带 `/app/<包名>`，Host 带网关端口 5643/13080 时先剥端口，忽略 X-Forwarded-Proto 用 http 原生直连端口；直连请求仍 scheme+Host。
- `server/pointshub/members.go` `handlePublicTemplate` 增加 `public_base_url`。
- 新增 `web/src/appBase.js`（publicBaseUrl / appPublicBase）；`security.js` 的 applyLoginSecurity 存下 public_base_url；
  `Members.vue` 的 personalUrl、`Redemptions.vue` 的 qrPayload 改用 appPublicBase()。
- 成员二维码接口 /pointshub/admin/members/:id/qrcode、我的二维码 /pointshub/me/code、入口码 /pointshub/admin/entry-code 都走 publicBaseURL 自动生效。

## 验证证据

- `server/pointshub/public_url_test.go` 2 个用例 + go test ./... 全绿（网关 host 无端口 / 带 5643 / 带 13080+X-Forwarded-Proto=https / X-Forwarded-Host / 直连不变 / 模板含 public_base_url）。
- 本机 0.3.9：v037 回归 47/47 + v038 安全 25/25。
- 151 x86、30 ARM 升 0.3.9 后各 11/11：网关模板 public_base_url=http://<NAS>:8915；成员二维码弹窗链接 http://<NAS>:8915/#/s/…；入口码 http://<NAS>:8915/#/q；无 /app/前缀、无 5643/13080 端口；0.3.8 旧 22/22 回归通过。
- 截图：tmp/v039-nas-151-qr-modal.png、tmp/v039-nas-30-qr-modal.png。
- 产物：release/v0.3.9 三平台 5 包 + 双签名 fpk + 9 张 0.3.9 海报 + README。

## 七维复查

1. 对需求：成员二维码弹窗/接口、入口码、个人码链接均为应用原生 IP:端口；不再含网关地址。
2. 边界：Host 有无端口、http/https 网关、X-Forwarded-Host、直连访问均断言；直连行为不变。
3. 安全：链接只含个人令牌未知值，不改鉴权；public_base_url 是公开信息。
4. 性能：无新增查询。
5. 可维护性：publicBaseURL 单点 + appBase.js 共享。
6. 测试：Go 单测 + 双 NAS 网关真实点击 + 截图。
7. 监控 / 回滚：只改字符串前缀，可一处回退。
