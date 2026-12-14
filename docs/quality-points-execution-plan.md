# 积分管家（points-hub）项目执行计划

> 前置阅读：[需求规格](quality-points-requirements.md)、[方案设计](quality-points-design.md)、[详细设计](quality-points-detail-design.md)、[测试计划](quality-points-test-plan.md)。
> 本文按软件工程项目管理视角定义里程碑、任务分解（WBS）、依赖关系、风险对策与产出物；节奏按「任务」推进，每阶段有硬验收门禁。
> 前置条件：appforge 2026-12-11 的一批改动（飞牛双入口、`kit/daemon`、`kit/businessconfig`、整目录备份、脚手架发行工具链）仍在 main 未打 tag——本计划第一步即等基座就绪，用本地 `replace` 先行开发。

## 一、里程碑

| 里程碑 | 内容 | 验收门禁 | 依赖 |
|---|---|---|---|
| M0 基座就绪 | 等 appforge 打 tag（拟 v0.0.7）；本地用 `replace` 验证新能力 | `go get @vX` 实测通过；脚手架生成 points-hub 骨架编译通过 | 无 |
| M1 核心可用（MVP） | 建仓 + 脚手架 + 三套模板 + 核心域五模块 + 成员自助端 + 管理后台 + 业务配置页 | 测试用例 TC-ID/PT/RD/CFG/TPL 的 P0 全绿；本机 8915 真实点击；三平台安装包 + 飞牛双包 | M0 |
| M2 质量与验收 | 备份恢复闭环、双入口隔离、性能与安全测试、UI 双视口、模板包附送 | [测试计划](quality-points-test-plan.md) 全部门禁通过；151/30/Docker 通过 | M1 |
| M3 发版与开源 | README 零基础章节、CHANGELOG、三平台+fpk+Docker Hub、商店海报、GitHub/Gitee | scan-public 退出码 0；正式 Release；Gitee 文本发行版（按家族口径由 agent 镜像） | M2 |
| M4 后续（按需） | 班级/社群模板转正、开放 API、多场景单实例、通知渠道 | 单独评估，不阻塞首版 | M3 |

## 二、任务分解（WBS）

### M0 基座就绪

| # | 任务 | 产出 | 验收 |
|---|---|---|---|
| 0.1 | 跟踪 appforge main 的未发版能力，待打 tag 后同步 LIB_VERSION | 基座版本可用 | 公网 `go get` 实测通过 |
| 0.2 | 本地 `replace github.com/TechFunWay/appforge => ../appforge` 先行开发（replace 行不提交） | 可编译的本地环境 | 骨架 `go build ./...` 绿 |

### M1 核心可用（MVP）

| # | 任务 | 产出 | 验收 |
|---|---|---|---|
| 1.1 | Gitea + GitHub 建仓 `points-hub`；父仓库补 `.gitignore` 应用行、应用档案、README 入口 | 仓库与元数据 | 双远端通；端口 8915 无冲突 |
| 1.2 | 脚手架起仓（`new-app.sh points-hub "积分管家" 8915`）、CI 门禁、前端骨架 | 可跑空应用 | 元数据门禁绿；元数据一致性检查通过 |
| 1.3 | 数据层：按详设第一节建 5 张表 + 版本化迁移 + 索引 | 数据模型 | TC-MEM/PT/RD 建表相关用例绿 |
| 1.4 | identity 模块：三种扫码模式 + 字符集 + 失败锁定 + 两码生成 | 认证链路 | TC-ID-001~009 绿 |
| 1.5 | member + ledger 模块：档案/导入/负分筛选、录分/扫码录分/流水 | 积分核心 | TC-MEM/PT 全绿 |
| 1.6 | reward + redemption 模块：权益库、兑换单事务、strict/lenient/on_submit | 兑换核心 | TC-RD-001~012 绿 |
| 1.7 | 业务配置模块：注册 22 项 Def、四步接线、复制 rental 前端页面 | 配置能力与页面 | TC-CFG-001~008 绿 |
| 1.8 | 场景模板：三套内置 JSON、套用/导入导出/展开映射、field_defs | 模板能力 | TC-TPL-001~006 绿 |
| 1.9 | 成员自助端（手机优先）+ 管理后台（宽屏铺满）+ 登录页三表单 | 前端页面 | TC-UI-001~006 绿 |
| 1.10 | 交互式 setup 与后台守护（kit/daemon） | start/stop/status | setup 向导与后台启动可用 |

1.3→1.4→1.5→1.6 为依赖链；1.7~1.10 在核心域可用后并行。

### M2 质量与验收

| # | 任务 | 产出 | 验收 |
|---|---|---|---|
| 2.1 | 备份恢复闭环 + 整目录 bundle（库+uploads+templates）+ 必备表纳入 businessconfig | 备份能力 | TC-BK-001~003 绿 |
| 2.2 | 飞牛双入口：直连剥离 X-Trim + 网关身份隔离 | 双入口 | TC-GW-001~003 绿 |
| 2.3 | 性能、安全、并发压测 | 测试报告 | 第五节性能点达标 |
| 2.4 | 端到端 verify 脚本 + 双视口截图人工核对 | 测试脚本与截图 | 测试计划门禁全绿 |
| 2.5 | 三平台安装包 + 飞牛双包 + Docker 镜像构建 | 产物 | 产物解包启动核对版本 |

### M3 发版与开源

| # | 任务 | 产出 | 验收 |
|---|---|---|---|
| 3.1 | README 零基础安装教程（九节齐全）、CHANGELOG、更新日志口径 | 文档 | 按 readme-install-guide 技能自检 |
| 3.2 | 商店三尺寸海报各 3–8 张（当前版本界面、脱敏） | 海报 | 数量/尺寸/大小达标 |
| 3.3 | scan-public 脱敏扫描 + 截图人工核对 | 干净仓库 | 退出码 0 |
| 3.4 | 推 GitHub 分支+tag 创建 Release；同仓库推 Gitee 分支+tag；Gitee 文本发行版 | 发版 | 按 Gitee 镜像口径核对 |

## 三、风险与对策

| 风险 | 影响 | 对策 |
|---|---|---|
| 基座未打 tag 时间不确定 | M0 拖延 | 本地 replace 先行开发，能力接口按 kit 现有 API 设计；tag 后只改引用不返工 |
| 三种扫码模式 + 22 项配置使首版范围偏大 | M1 延期 | 严格按 MVP 收敛：三套模板共用一套核心；P1 项（开放 API、多场景）明确后置 |
| 业务配置与模板展开规则复杂易错 | 套用模板失败 | 按详设展开映射表实现并对齐 schema；TC-TPL-002 重点验形状转换 |
| 弱认证导致冒用 | 数据被他人查看 | 业务闭环兜底（管理员发放确认）；另提供个人码与账号密码模式；失败锁定 |
| CGO 交叉编译与飞牛装包 | 产物不可用 | 沿用家族 cross-build 与双入口口径；本机→151→30→Docker 顺序门禁 |
| 单人带宽 | 阶段拖延 | 模块天然可分期；先出 MVP 再迭代模板与 P1 项 |
| 外网脱敏遗漏 | 信息泄露 | scan-public 硬门禁 + 截图人工看 |

## 四、交付物清单

- 应用仓库：Go 后端 + Vue 3 前端 + 三套内置模板 JSON + 22 项业务配置 Def + 测试脚本。
- 产物：Windows/Linux/macOS 三平台安装包、飞牛 x86/arm fpk、Docker 多平台镜像（推 Docker Hub v<版本> 与 latest）。
- 文档：本套件随建仓迁入应用仓 `docs/`，父仓库保留索引与记忆指引。
- 元数据：父仓库应用档案、需求清单、端口表（8915）、`.gitignore` 应用行。

## 五、文档套件总览

| 阶段 | 文档 | 状态 |
|---|---|---|
| 需求 | [需求规格](quality-points-requirements.md) + [符合性检查表](quality-points-requirement-audit.md) + 父仓库需求清单（`.agents/requirements/apps/quality-points.md`） | 完成 |
| 设计 | [方案设计](quality-points-design.md) + [详细设计](quality-points-detail-design.md) + [业务配置模块](quality-points-business-config.md) + [模板手册](quality-points-templates.md) + [原型与界面设计](quality-points-prototype-ui.md) | 完成 |
| 测试 | [测试计划](quality-points-test-plan.md) | 完成 |
| 执行 | 本文（执行计划） | 完成 |

至此软件工程流程的「需求 → 概要设计 → 详细设计 → 原型与界面设计 → 测试计划 → 执行计划」文档套件齐备，下一步为编码实现（M1）。本套件的流程已固化为父仓库的家族通用规范《AI 驱动开发流程》（`docs/ai-development-workflow.md`）与同名技能（`.agents/skills/ai-dev-workflow/`），供后续新应用与新模块复用。
