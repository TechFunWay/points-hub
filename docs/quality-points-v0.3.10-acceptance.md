# 积分管家 v0.3.10 测试包验收记录（操作列按钮间距）

> 日期：2026-12-19。v0.3.10 是测试包，未写更新日志、未构建 Docker、未提交。
> **2026-12-19 晚补充**：本版产物已因构建元数据落后 HEAD 且缺「备份目录可选择」而被 v0.3.12 取代；本轮全量验证与七维复查见 `docs/quality-points-v0.3.12-acceptance.md`。

## 需求 REQ-QP-20261219-040

用户截图（成员管理「操作」列：编辑 / 流水 / 二维码 / 停用 / 重置凭证 紧贴）「所有操作列按钮的地方，都需要间距」。

## 改动

web/src/style-admin.css：在 .dl-table td.dl-act{white-space:nowrap} 后新增

    .dl-table td.dl-act>*+*{margin-left:6px}

全站 7 个操作列页面共用 DataList 的 td.dl-act，因此一条全局规则即可覆盖：成员管理、礼品管理、备份恢复、业务配置、兑换审核、管理员权限、系统配置。手机端 .dl-actions 原有 gap:5px 不变。

## 验证证据

- 本机 8915（0.3.10）：成员管理 5 行×5 按钮 minGap=6px；礼品管理 3 行×4 按钮 6px；备份恢复 2 行×3 按钮 6px；管理员权限 1 行×4 按钮 6px；业务配置 30 行 / 系统配置 14 行单按钮不变；1440 无溢出；375 手机 dl-actions gap 5px 无溢出；无 JS pageerror（v0310-spacing-smoke 14/14）。
- 151 x86 / 30 ARM 升 0.3.10 后各 10/10：成员管理、礼品管理、管理员权限 minGap=6px，375 gap 5px，无溢出，无 JS pageerror。
- 截图：tmp/v0310-members-1440.png、tmp/v0310-gifts-1440.png、tmp/v0310-users-1440.png、tmp/v0310-backup-1440.png、tmp/v0310-members-375.png、tmp/v0310-nas-151-members-1440.png、tmp/v0310-nas-30-members-1440.png。
- 产物：release/v0.3.10 三平台 5 包 + 双签名 fpk + 9 张 0.3.10 海报 + README。

## 七维复查

1. 对需求：全部 7 个操作列页面桌面按钮有 6px 间距。
2. 边界：单按钮列无多余边距；手机卡片操作列 gap 5px 不变；1440/375 无横向溢出。
3. 安全：纯 CSS，无接口变化。
4. 性能：无新增请求。
5. 可维护性：DataList 一处全局 CSS，覆盖全部页面。
6. 测试：本机 + 双 NAS 实测 + 截图；原有安全、二维码冒烟无需重跑（CSS 改动）。
7. 监控 / 回滚：删该 CSS 行即可回退。
