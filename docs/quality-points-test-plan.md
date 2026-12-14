# 积分管家（points-hub）测试计划与用例

> 前置阅读：[需求规格](quality-points-requirements.md)、[方案设计](quality-points-design.md)、[详细设计](quality-points-detail-design.md)、[业务配置模块](quality-points-business-config.md)、[模板手册](quality-points-templates.md)、[需求符合性检查表](quality-points-requirement-audit.md)、[原型与界面设计](quality-points-prototype-ui.md)。
> 本文按软件工程流程定义测试策略、环境夹具、分层用例与发布门禁；用例编号 `TC-<模块>-<序号>`。
> 家族硬约束：本机 8915 真实点击 → 151 x86 / 30 ARM 双飞牛 → 本机 Docker → GitHub 发行版，顺序不可颠倒（见 `.agents/memory/test-order-local-then-nas.md`）。

## 一、测试目的与范围

验证三种扫码身份模式、积分奖惩流水、权益兑换审核、22 项业务配置、三套场景模板、权限隔离、备份恢复、飞牛双入口是否满足需求规格与详设。覆盖 FR-001~007 与 GEN-001~013 的全部 P0 项；P1 项随实现补充用例。

不在本轮范围：开放 API（首版不开放）、多场景单实例（首版单场景）、家庭家务模板（指向 familyhub）。

## 二、分层测试策略

| 层 | 测试对象 | 工具/方式 | 门禁 |
|---|---|---|---|
| 单元测试 UT | 余额 SUM 聚合、查询码字符集生成与冲突重试、模板 JSON schema 校验、业务配置 NormalizeInput/三层回落、状态机流转判定 | `go test` 表驱动 | CI 必跑 |
| 集成测试 IT | 各模块 API + 真实临时 SQLite 库 + httptest；审核事务、并发条件更新、导入逐行结果 | `go test -race` | CI 必跑，race 每夜 |
| 系统测试 ST | 完整业务链路：登录→录分→查流水→兑换→审核→报表导出；备份→下载→恢复→重启数据回来 | bash + curl（verify.sh 风格） | 发版前必绿 |
| 界面测试 UI | 桌面 1440×900 + 手机 375×667，无头浏览器真实点击三种登录表单、配置页、兑换审核 | Playwright + `connectOverCDP`（安全启动器） | 截图人工核对 |
| 兼容/产物 | 三平台安装包解包启动、飞牛 x86/arm fpk、Docker 多平台镜像 | 打包脚本 + 实机 | 发版前必过 |

## 三、环境与夹具

- 本机 8915：临时数据目录（不占 9915 日常实例），`-disable-stats`；无头浏览器按 `.agents/memory/ui-headless-verify.md` 的安全启动器启动（`--use-mock-keychain --password-store=basic`、独立 `--user-data-dir`、`HOME=<真实家目录>`、`connectOverCDP`）。
- 固定夹具：超管 admin；管理员 manager；成员 M1（factory 模板，工号 A001，查询码 123456）、M2（负分 -5）、M3（停用）；权益 R1（实物，库存 10，10 分）、R2（券码，stock=NULL，5 分）。
- 三套模板各起一个干净库：factory-quality / member-points / enterprise-welfare。
- 飞牛：151（x86）、30（ARM），凭据读 `credentials.md`，不向用户索要。

## 四、测试用例

### 4.1 身份与扫码模式（TC-ID）

| 编号 | 用例 | 步骤/预期 |
|---|---|---|
| TC-ID-001 | query_code 登录 | 扫统一码→输 6 位查询码→200 签发 scope=member JWT；错误码 401/429 分层 |
| TC-ID-002 | 查询码+编号双信息 | 开 `require_code_with_query` 后只输码→拒绝；输编号+码→通过 |
| TC-ID-003 | personal_qrcode 登录 | 扫个人码 URL 带 token→直接识别，无需输入；令牌错误→401 |
| TC-ID-004 | account_password 登录 | 扫统一码→输会员号+密码→通过；密码错误累计达阈值→锁定 15 分钟 |
| TC-ID-005 | 两码总是生成 | 三种模式下新增/导入成员，`credential` 与 `personal_token` 均非空且唯一 |
| TC-ID-006 | 字符集配置 | 分别设 digits/letters/mixed 生成 100 个码，全部符合字符集、无易混淆字符、无重复 |
| TC-ID-007 | 配置只影响新码 | 改字符集后老成员查询码不变，新导入成员按新字符集 |
| TC-ID-008 | 公开登录配置接口 | 未登录 `GET /api/public/template` 200 返回 credential_mode 与文案；不泄露积分数据 |
| TC-ID-009 | 停用成员登录 | disabled 成员凭任何凭证登录→401；历史流水保留 |

### 4.2 成员与积分（TC-MEM / TC-PT）

| 编号 | 用例 | 步骤/预期 |
|---|---|---|
| TC-MEM-001 | Excel 导入 | 含重复工号/缺姓名/合法行各一条→成功 1、失败 2 且失败原因逐行返回；不覆盖已有行 |
| TC-MEM-002 | 负分筛选 | M2（-5）在管理端列表有负分标记，可按负分筛选 |
| TC-MEM-003 | 成员改密 | 开 `allow_member_set_password` 后 `POST /api/member/password` 旧密码正确→改密成功；关闭时接口 403 |
| TC-PT-001 | 后台录分 | 选 M1 加 10 分→余额 10；流水含时间/分类/分值/事由/操作人 |
| TC-PT-002 | 扫码录分双模式 | 扫 M1 个人码带出成员录分；扫统一码手输查询码录分；两条流水 source=admin_scan |
| TC-PT-003 | 负分允许/禁止 | 工厂模板允许扣分至负；会员模板allow_negative=false 时扣分被拒 |
| TC-PT-004 | 流水只增不删 | 无 UPDATE/DELETE 端点；尝试删除返回 404/405 |
| TC-PT-005 | 余额一致性 | 余额 = SUM(delta) 实时聚合，与流水逐笔累加一致；无冗余字段漂移 |
| TC-PT-006 | 数据隔离 | M1 会话带 member_id=M1 查他人流水/兑换→只返回自己的；篡改前端传参无效 |

### 4.3 权益与兑换（TC-RD）

| 编号 | 用例 | 步骤/预期 |
|---|---|---|
| TC-RD-001 | 礼品库维护 | 增删改查、图片上传、库存调整、下架；有兑换记录的礼品不可物理删除 |
| TC-RD-002 | 余额不足申请 | 申请超过余额的权益→422 文案明确；无 pending 脏数据 |
| TC-RD-003 | 审核发放事务 | admin 点「通过并发放」→单事务：流水负项+库存扣减+状态 approved；失败全部回滚 |
| TC-RD-004 | 驳回不变 | 驳回→status=rejected，余额库存不变，驳回原因对成员可见 |
| TC-RD-005 | 并发审核同一单 | 两个管理员同时审核→只有一个成功，另一个返回「已处理」 |
| TC-RD-006 | 并发防超卖 | 库存 1，两成员同时兑换→仅一单成功，库存不为负 |
| TC-RD-007 | strict 不足拒绝 | 审核前余额被扣到不足→strict 拒绝确认、不发实物 |
| TC-RD-008 | lenient 超发告警 | lenient 放行→写审计告警日志 + 管理端红点 |
| TC-RD-009 | on_submit 直接兑换 | 会员模板提交即 system 审核通过、扣减、状态 approved，留 decided_by=system |
| TC-RD-010 | 无限库存权益 | R2（stock=NULL）兑换跳过库存校验与扣减 |
| TC-RD-011 | 多件兑换 | 数量 2→积分与库存按 2 倍扣；关 `allow_multi_quantity` 后数量固定 1 |
| TC-RD-012 | 兑换记录导出 | CSV 带 BOM，Excel 打开中文不乱码，字段含快照值 |

### 4.4 业务配置与模板（TC-CFG / TC-TPL）

| 编号 | 用例 | 步骤/预期 |
|---|---|---|
| TC-CFG-001 | 默认值 | 新库 22 项值与清单一致；工厂行为开箱即用 |
| TC-CFG-002 | 六种类型控件 | text/switch/number/radio/multiselect/json 在管理页按 schema 自动渲染，手机端紧凑 |
| TC-CFG-003 | PUT 只改值 | 带 name/type/key/enabled 等多余字段→400；只带 `{key,value}`→200 |
| TC-CFG-004 | 批量原子 | 一次 PUT 混一个非法值→整批不写入 |
| TC-CFG-005 | fixed 校验 | terms 缺 subtitle/多字段→400 并指明 key |
| TC-CFG-006 | 非法回落 | 手工写非法 value→业务用默认值不崩，日志 WARN |
| TC-CFG-007 | 权限 | 管理员可改；成员 PUT→403；成员 GET→200（底座登录可读） |
| TC-CFG-008 | 审计 | 每次改值写 business_config.update，detail 含 before/after |
| TC-TPL-001 | 模板套用 | 三套内置模板分别套用→文案/字段/扫码模式/流程随模板变化，核心接口不变 |
| TC-TPL-002 | 展开映射 | 模板 JSON 按映射展开为 PUT items，校验失败给具体键名（重点：subtitle、require_code_with_query、数组→对象） |
| TC-TPL-003 | 已改值不覆盖 | 套用模板时保留管理员已改的配置值 |
| TC-TPL-004 | 切换二次确认 | 已有兑换记录时切换模板→要求确认；历史数据不变 |
| TC-TPL-005 | 模板导入导出 | 导出 JSON 再导入→字段齐全、版本号校验、非法模板被拒 |
| TC-TPL-006 | 自定义字段 | 加一条 field_def→表单/详情/导出列同步出现，不改表结构 |

### 4.5 权限、备份与双入口（TC-AUTH / TC-BK / TC-GW）

| 编号 | 用例 | 步骤/预期 |
|---|---|---|
| TC-AUTH-001 | 双轨 JWT | member scope 访问 /api/admin/*→403；admin 访问 /api/member/* 不越权 |
| TC-AUTH-002 | 超管不可削 | 尝试降级/删除最后一名超管→422 明确文案 |
| TC-AUTH-003 | 管理员按需授权 | 只授 member:read 的管理员访问兑换审核→403 |
| TC-BK-001 | 备份恢复闭环 | 录分+兑换+改配置→备份→下载→上传恢复→重启→数据配置全回来 |
| TC-BK-002 | 整目录 bundle | 备份包含库+uploads+templates；恢复校验必备表含 businessconfig 表 |
| TC-BK-003 | 恢复前快照 | 恢复失败→自动快照回滚，数据不变 |
| TC-GW-001 | 直连入口 | IP:8915 应用账号登录、核心业务 200；/api/auth/fnos/* 与 /fnos-entry.html 404 |
| TC-GW-002 | 网关入口 | /app/techfunway-points-hub/api/* 飞牛身份可用；两侧未知 API 404 不回落 SPA |
| TC-GW-003 | X-Trim 剥离 | 直连伪造 X-Trim-* 头不被采信 |

### 4.6 界面与交互（TC-UI）

| 编号 | 用例 | 步骤/预期 |
|---|---|---|
| TC-UI-001 | 三种登录表单 | 桌面+手机分别按 credential_mode 渲染对应表单；原生 form 回车可提交 |
| TC-UI-002 | 手机端紧凑 | 375×667 逐页截图：卡片 p-2.5、按钮 32~36px、输入框 ≥16px、无横向溢出 |
| TC-UI-003 | 禁原生弹窗 | 全站无 alert/confirm/prompt；确认用 Modal/Toast |
| TC-UI-004 | 宽屏铺满 | 1280 桌面内容区占满侧栏外宽度，不窄栏居中 |
| TC-UI-005 | 无 JS 报错 | 核心链路点击后控制台无异常；连续跑 2~3 轮稳定 |
| TC-UI-006 | 导出内容 | 浏览器触发 CSV 下载，内容与接口数据一致 |

### 4.7 产物与兼容（TC-PKG）

| 编号 | 用例 | 步骤/预期 |
|---|---|---|
| TC-PKG-001 | 三平台安装包 | Windows/Linux/macOS 产物解包结构完整，macOS 命名 macos-<架构> |
| TC-PKG-002 | 产物二进制启动 | 解包后用产物内二进制起服务，`/api/version` 版本与构建时间为本次，首页 200 |
| TC-PKG-003 | 飞牛 x86 | 151 装 fpk：版本接口、首页、登录、核心业务接口通过；旧版先网页卸载保留数据 |
| TC-PKG-004 | 飞牛 ARM | 30 ARM 装 arm fpk：同上核对 |
| TC-PKG-005 | Docker 回拉 | 从 Docker Hub 拉 v<版本> 与 latest 起容器，版本/首页 200 |
| TC-PKG-006 | 商店海报 | 桌面 1920×1080 / 手机 750×1624 / 平板 1600×1200 各 3–8 张，单张 ≤5MB，截图无内网信息 |

## 五、性能与容量验证

- 1 万条流水分页查询 P95 ≤200ms；余额聚合走 `idx(member_id, created_at)`，EXPLAIN 不扫全表。
- 500 成员 × 100 次兑换审核并发压测：无超卖、无重复扣减、库存最终一致。
- 30 并发会话持续读写 10 分钟：`-race` 无数据竞争，内存稳定，无 goroutine 泄漏。
- 流水超十万级评估余额缓存作为预留优化项，不阻塞首版。

## 六、安全测试点

- 凭证穷举：连续错误达阈值锁定，锁定期间正确码也拒绝；锁定落库重启不失效。
- 越权：成员猜测他人 member_id 篡改请求→数据隔离生效；改业务配置→403。
- 注入：Excel 导入公式注入（以 = + - @ 开头单元格）被防护；CSV 导出公式注入防护。
- 敏感信息：个人码令牌不落日志、二维码图片不留存原文；外网仓库脱敏 `scan-public.py` 退出码 0。
- 双入口隔离：直连不认飞牛身份头、网关身份不参与成员凭证会话。

## 七、缺陷管理与通过标准

- 严重级别：高（核心阻断/数据错误/越权/升级后不可用）、中（部分功能异常有回退）、低（文案样式）。
- 状态：待复现 → 已定位 → 修复中 → 待验收 → 已关闭；无法复现/暂缓需说明原因。
- 通过标准：P0 用例 100% 通过；高风险缺陷 0；中风险有明确回退且用户接受；低风险记录残留。
- 回归：每次修复后重跑受影响模块 + 相邻入口；本机 8915 真实点击后再进入飞牛验证。

## 八、发布门禁（按软件工程顺序）

1. gofmt / go vet / go test -race 全绿；前端门禁 `check-web-conventions.mjs` 通过。
2. UT/IT/ST 全绿；TC-CFG/TPL/ID/PT/RD 核心用例全通过。
3. UI 双视口截图人工核对；无横向溢出、无原生弹窗。
4. 本机 8915 真实点击全绿 → 打三平台安装包 + 飞牛双包 + Docker 镜像。
5. 产物二进制解包启动核对版本；151 x86 + 30 ARM 飞牛实机通过；本机 Docker 回拉通过。
6. 商店三尺寸海报齐全且脱敏；`scan-public.py` 退出码 0；全部满足才同步 GitHub 创建发行版。

## 九、测试产出物

- `test-results/`：UT/IT/ST 报告、桌面/手机截图、导出的 CSV 样本。
- `tmp/`（应用仓库）：一次性 e2e 脚本与临时数据，不入库。
- 长期结论回填到 父仓库需求清单（`.agents/requirements/apps/quality-points.md`）的验收证据栏与 [符合性检查表](quality-points-requirement-audit.md)。
- 家族坑位按 `.agents/memory/pitfall-logging.md` 记录：现象、触发条件、根因、正确做法、怎么验。

