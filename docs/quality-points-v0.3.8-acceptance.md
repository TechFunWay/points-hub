# 积分管家 v0.3.8 测试包验收记录（含 v0.3.7 外观偏好云端化）

> 日期：2026-12-19。v0.3.7 / v0.3.8 都是测试包，未写更新日志、未构建 Docker、未提交。

## 本轮范围

| 需求 | 版本 | 结果 |
|---|---|---|
| REQ-QP-20261219-037 外观偏好（显示模式 / 界面字号 / 品牌主题色）系统默认入库 + 账号个人偏好 | v0.3.7 | 完成 |
| REQ-QP-20261219-038 管理员个人中心外观偏好区补边距 | v0.3.8 | 完成 |
| REQ-QP-20261219-038 三组自设安全问题 + 找回密码三组都要用 | v0.3.8 | 完成 |

## 验证证据

- 后端：go vet ./... 与 go test ./... -count=1 通过；新增 security_questions_test.go 3 个用例（三组全对才重置 / 旧单组兼容 / 失败锁定）。
- 本机 8915（0.3.8 源码构建）：v037-local-smoke 47/47 回归 + v038-security-smoke 25/25。
- 0.3.7：解包 macos-arm64 产物 47/47；151 x86 21/21；30 ARM 22/22。
- 0.3.8：151 x86 22/22；30 ARM 22/22（网关登录后 .ap 到 pane 间隙 18px、三组设置、错一组/只答两组被拒、全对改密、旧令牌 401、清理临时管理员、验证码开关恢复）。
- 产物：release/v0.3.7 与 release/v0.3.8 各有 Windows / Linux / macOS 三平台 5 包 + 双架构签名 fpk + 9 张当前版本商店海报 + README。
- 截图（tmp/）：v038-admin-profile-1440.png、v038-admin-profile-375.png、v038-forgot-1440-step1.png、v038-forgot-1440-step2.png、v038-forgot-375.png、v038-admin-profile-security-set-1440.png、v038-admin-profile-security-edit-1440.png、v038-admin-profile-security-edit-375.png、v038-nas-151-profile.png、v038-nas-30-profile.png。

## 七维复查

1. **对需求**：① 外观三项已由 localStorage 改为入库，系统配置为系统默认、个人偏好可设可继承、换浏览器保持、启动/登录/退出服务端解析（v0.3.7）；② 管理员个人中心外观偏好区有内边距（1440 18px / 375 12px）；③ 安全问题三组、问题与答案都自填、找回密码三组全对才可重置。
2. **边界**：旧单组账号仍可按 1 组找回并在个人中心提示「1/3 组」补全；重复问题 / 空问题 / 空答案 / 短答案 / 只答 2 组 / 错 1 组 / 未设问题账号 / 账号不存在 都验证；修改后原 3 组不变；清空个人偏好回落系统默认。
3. **安全**：答案 bcrypt（小写）哈希存储、接口不回传答案；未知账号与未设置问题同形 has_questions=false，不泄露；连续错误走 CredentialAttempt 锁定（429）；重置走 userResetPassword 递增 auth_version，旧令牌立即 401；/account/prefs 只认自己的登录身份，管理员与成员互不串。
4. **性能**：三组答案最多 3 次 bcrypt；按 user_id 唯一索引；外观偏好一次轻读。
5. **可维护性**：AppearancePrefs 一套组件两处复用；security_questions.go 单文件；theme.js 单点解析。
6. **测试**：Go 3 个新用例 + 原有全量 go test；本机 47+25 与双 NAS 22+22 真实点击；四张 1440/375 截图自审。
7. **监控 / 回滚**：不改登录主链路（未设置安全问题不影响登录）；回退只删新增接口/页面/字段即可；新旧字段（security_question / has_security_question）保留向后兼容。

## 已知限制

- 0.3.7 / 0.3.8 均为测试包：CHANGELOG 未改，未构建 Docker，未提交 git，未推送。
- 旧单组账号不会自动补成三组（需登录后去个人中心补全）。
- 普通管理员（非超管）的找回流程在本机用临时账号覆盖；超级管理员验证走 NAS 网关登录。
