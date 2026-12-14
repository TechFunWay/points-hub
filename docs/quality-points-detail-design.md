# 通用积分平台 详细设计

> 前置阅读：[quality-points-requirements.md](quality-points-requirements.md)、[quality-points-design.md](quality-points-design.md)、[quality-points-templates.md](quality-points-templates.md)、[quality-points-business-config.md](quality-points-business-config.md)、[测试计划](quality-points-test-plan.md)、[执行计划](quality-points-execution-plan.md)、[原型与界面设计](quality-points-prototype-ui.md)。
> 表结构只列业务字段，底座公共列（id / created_at / updated_at）不再逐表重复。
> **通用性验收标准**：核心表与核心接口中不出现「员工 / 会员 / 学生 / 工号 / 部门」等场景词，统一为「成员 / 编号 / 分组」，场景词只存在于模板配置与文案层。

## 一、通用数据模型

表名统一 `qp_` 前缀。字段变更走版本化迁移，不用 AutoMigrate 隐式改列。各实体预留 `extra_json` 承载自定义字段，避免为每个场景加列。

### 1.1 成员 `qp_members`

| 字段 | 类型 | 约束 | 通用含义 |
|---|---|---|---|
| code | varchar(64) | unique, not null | 业务编号（工号/会员号/学号，由模板定义显示名） |
| name | varchar(64) | not null | 名称 |
| group_name | varchar(128) | | 分组（部门/班级/门店） |
| status | varchar(16) | not null, default active | active / disabled |
| credential | varchar(64) | unique, not null | 查询码（所有成员都生成，query_code 模式用作自助凭证，其它模式供管理员扫码录分） |
| personal_token | varchar(64) | unique, not null | 个人码令牌（32 位随机不可猜测）；**新增/导入成员时与查询码一并自动生成**，供管理员扫码录分；personal_qrcode 模式下兼作自助登录凭证 |
| password_hash | varchar(255) | nullable | 密码哈希（account_password 模式用，bcrypt） |
| extra_json | text | | 自定义字段值 |

索引：`uk(code)`、`uk(credential)`、`uk(personal_token)`、`idx(status)`、`idx(group_name)`。停用只改状态不物理删除。

**查询码生成规则**：按 `credential_charset` 选字符集（`digits`=0-9 / `letters`=A-Z / `mixed`=0-9+A-Z），按 `credential_length` 定位数；`credential_exclude_ambiguous=true` 时剔除 0/O 与 1/I（字母统一大写，不产生小写 l）；字母统一大写，输入时不区分大小写；随机生成后靠 `uk(credential)` 冲突重试。6 位空间（统一按排除易混淆字符后的口径）：纯数字 8⁶≈26 万、纯字母 24⁶≈1.91 亿、混合 32⁶≈10.7 亿；未排除时分别为 100 万 / 26⁶≈3.09 亿 / 36⁶≈21.7 亿。均远大于数百人规模。**配置只影响新生成的码**（导入/重置），已有码不变。个人码令牌同样在新增/导入成员时自动生成（不随扫码模式开关有无），保证原始需求「每个员工自动生成唯一二维码」与管理员扫码录分两种入口始终可用。

### 1.2 积分流水 `qp_ledger`

| 字段 | 类型 | 约束 | 通用含义 |
|---|---|---|---|
| member_id | uint | not null | 成员 ID（逻辑外键） |
| delta | int | not null | 正=加分，负=扣分/兑换扣减 |
| category | varchar(32) | not null | 分类（由模板定义，如 reward/penalty/redeem） |
| reason | varchar(255) | | 事由 |
| source | varchar(32) | not null | admin_manual / admin_scan / redeem / system / import |
| operator_id | uint | | 后台账号 ID，系统动作=0 |
| ref_uri | varchar(128) | | 来源实体引用（如 event:12），跨模块不写裸外键 |
| related_redemption_id | uint | nullable | 兑换扣减回指兑换单 |
| occurred_at | datetime | not null | 发生时间 |
| extra_json | text | | 自定义字段值 |

索引：`idx(member_id, created_at)`、`idx(category)`、`idx(operator_id)`、`idx(occurred_at)`。**append-only**，无 UPDATE/DELETE 端点。余额 = `SUM(delta)` 实时聚合，不存冗余。

### 1.3 权益 `qp_rewards`

| 字段 | 类型 | 约束 | 通用含义 |
|---|---|---|---|
| name | varchar(128) | not null | 权益名称（礼品/券/资格） |
| kind | varchar(32) | not null | physical / voucher / entitlement（由模板定义可见项） |
| image_path | varchar(255) | | 图片，走 kit/upload |
| cost | int | not null, >0 | 所需积分 |
| stock | int | nullable | 库存；NULL 表示不限（券码/资格类） |
| active | bool | default true | 上下架 |
| extra_json | text | | 自定义字段值 |

索引：`idx(active, cost)`。有兑换记录的权益不允许物理删除，只能下架。

### 1.4 兑换 `qp_redemptions`

| 字段 | 类型 | 约束 | 通用含义 |
|---|---|---|---|
| member_id / reward_id | uint | not null | 申请人与权益 |
| reward_name_snapshot | varchar(128) | not null | 名称快照，防改名失真 |
| cost_snapshot / quantity / total_cost | int | not null | 单价、数量、总分 |
| status | varchar(16) | not null | pending / approved / rejected |
| applicant_remark / decision_remark | varchar(255) | | 申请备注、审核备注 |
| decided_by / decided_at / fulfilled_at | | nullable | 审核人、审核时间、发放时间 |
| extra_json | text | | 自定义字段值 |

索引：`idx(member_id, created_at)`、`idx(status, created_at)`、`idx(reward_id)`。状态机单向 pending→approved|rejected；`approval_enabled=false` 时提交后直接置 approved（直接兑换）。兑换记录只增不删（可改状态，无 DELETE 端点），符合原始需求「兑换记录永久保存」。

### 1.5 凭证失败计数 `qp_credential_attempts`

`scope_key`（IP|凭证，唯一）、`fail_count`、`locked_until`。落库防重启绕过，scheduler 定期清理。

### 1.6 模板 `qp_templates` 与字段定义 `qp_field_defs`

| 表 | 字段 | 说明 |
|---|---|---|
| qp_templates | template_id(unique), name, version, config_json, built_in, active | 内置模板由代码注册；自定义模板从 JSON 导入落库 |
| qp_field_defs | entity(member/ledger/reward), field_key, label, type, options_json, required, sort | 套用模板时写入，驱动表单与导出列 |

业务配置本身存 `kit/businessconfig` 派生的 `<短名>_business_configs`，不在此重复建表。

## 二、模板 JSON 结构

```json
{
  "id": "factory-quality", "version": 1, "name": "工厂质量奖惩",
  "terms": { "member": "员工", "group": "部门", "points": "质量积分", "reward": "礼品", "subtitle": "车间质量奖惩与礼品兑换" },
  "member_fields": [
    { "key": "code", "label": "工号", "type": "text", "required": true },
    { "key": "name", "label": "姓名", "type": "text", "required": true },
    { "key": "group_name", "label": "部门", "type": "text" }
  ],
  "credential": { "mode": "query_code", "length": 6, "charset": "digits", "exclude_ambiguous": true, "editable_by_member": false, "require_code_with_query": false },
  "points": { "allow_negative": true, "categories": ["奖励加分", "处罚扣分"], "common_reasons": ["首件合格", "批量不良返工"] },
  "reward": { "kinds": ["physical"], "stock_enabled": true },
  "redemption": { "approval_enabled": true, "approval_timing": "on_fulfill", "insufficient_policy": "strict" },
  "visibility": { "scan_entry": true, "credential_login": true, "member_phone": false }
}
```

校验：id/version 必填；字段 key 只能取核心字段或 `extra_json` 中已声明的自定义键；枚举值必须在允许集合内；非法模板拒绝导入并给出具体错误。

## 三、API 设计

统一响应 `{code,message,data}`；业务码从 2001 起；分页参数 page/size；写操作经 kit/audit 留痕。

### 3.0 公开面（无需登录）

| 方法与路径 | 说明 |
|---|---|
| `GET /api/public/template` | 当前激活模板的登录相关配置（credential_mode、文案、visibility），供登录页未登录时渲染表单 |
| `GET /api/pointshub/captcha` | 下发图形验证码：`{id, image(PNG base64), expires_in}`，服务端一次性消费 |
| `GET/PUT /api/pointshub/admin/system-configs` | 系统配置读写：`login_captcha_required` 等项只接布尔（或 `\"true\"`/`\"false\"`），非法值 400 且不落库 |

### 3.1 成员端（scope=member JWT）

| 方法与路径 | 说明 |
|---|---|
| `POST /api/member/login` | 按 `member_login_mode` 分支：query_code 传 `query_code`(+`code`)、扫码令牌传 `token`、账号/工号密码传 `code`+`password`；失败锁定、签发 JWT（不使用服务端会话） |
| `GET /api/member/me` | 我的信息（按模板字段渲染）与余额 |
| `POST /api/member/password` | 成员自助改密（旧密码+新密码，受 `password_min_length` 约束，仅 `allow_member_set_password=true` 时开放） |
| `GET /api/member/ledger` | 我的流水，按分类筛选、分页 |
| `GET /api/member/rewards` | 权益列表，带 `can_redeem` |
| `POST /api/member/redemptions` | 提交兑换申请；按配置决定是否直接通过 |
| `GET /api/member/redemptions` | 我的申请与驳回原因 |

所有接口从 JWT 取 member_id，忽略任何前端传入的身份参数。

### 3.2 管理端（scope=admin JWT + authz）

| 方法与路径 | 权限格 | 说明 |
|---|---|---|
| `GET/POST /api/admin/members` | member:read/write | 列表（按编号/姓名/分组搜索，**负分筛选与余额标记**，满足「后台能看到负分员工」）、新增（字段按模板校验） |
| `POST /api/admin/members/import` | member:write | 模板化 Excel 导入 |
| `PATCH /api/admin/members/{id}` / `reset-credential` | member:write | 改资料、停用；`reset-credential` 只重置查询码与个人码令牌，密码走独立端点 |
| `POST /api/admin/members/{id}/password` | member:write | 管理员设置/重置密码（account_password 模式，成员不自改） |
| `GET /api/admin/members/{id}/ledger` | ledger:read | 指定成员流水 |
| `POST /api/admin/ledger` / `/scan` | ledger:write | 录入积分；扫码录入支持两种模式：扫员工个人码自动带出、扫统一码+输查询码 |
| `GET /api/admin/ledger` | ledger:read | 多维筛选流水 |
| `CRUD /api/admin/rewards` / `image` / `stock-adjust` | reward:write | 权益管理 |
| `GET /api/admin/redemptions` / `approve` / `reject` | redemption:approve | 兑换管理 |
| `GET /api/admin/export/{members|ledger|redemptions}` | export:export | 模板化 CSV 导出 |
| `GET /api/admin/templates` / `apply` / `import` / `export` | template:manage | 模板管理 |
| `GET/PUT /api/admin/field-defs` | template:manage | 自定义字段定义 |

底座端点复用：`/api/auth/*`、`/api/business-configs`、备份恢复、审计。

## 四、核心流程

### 4.1 成员自助登录

按 `member_login_mode` 分三种分支，统一从 `POST /api/member/login` 进入（签发 JWT，无服务端会话）：

- `query_code`：扫统一码 → 输查询码（开 `require_code_with_query` 时还要输编号）→ 按 credential 查成员。
- `personal_qrcode`：扫个人码（URL 带 `personal_token`）→ 按令牌直接识别成员，无需再输任何信息。
- `account_password`：扫统一码 → 输编号 + 密码 → 按 code 查成员并校验 bcrypt 哈希。

三支均做格式校验、失败计数（IP+凭证）、status=active 校验，成功后签发 scope=member JWT；失败计数+1，达阈值写 locked_until。

**凭证生命周期**：查询码与个人码令牌在成员新增/导入时自动生成，管理员可通过 `reset-credential` 分别重置；`account_password` 模式下密码由管理员通过 `POST /api/admin/members/{id}/password` 设置/重置（聊天记录口径「员工不能改、后台可设」），初始密码由管理员告知成员，`allow_member_set_password=true` 时成员可自助改；忘记密码由管理员重置，内网无公网找回渠道。密码用加盐单向哈希存储；查询码与个人码令牌作为随机凭证按值存储（需按值查询，依赖唯一索引与失败锁定防枚举），**二维码图片不留存原文**。三类凭证均不向其他成员暴露。

### 4.2 积分录入（模板无关）

选成员（搜索/扫个人码/输编号）→ 选分类（模板定义）→ 填正整数分值 → 选快捷事由或自由填 → `POST /api/admin/ledger` → 校验成员 active → 追加 qp_ledger（source/category/operator_id/occurred_at）。分类与文案由模板提供，核心逻辑不变。

### 4.3 兑换申请与审核（核心事务）

```
成员端提交：校验成员 active、权益 active、库存满足、余额满足
  → 写 qp_redemptions(status=pending)
  → 若 approval_enabled=false：同事务直接置 approved 并扣减（直接兑换）

管理端审核（approval_enabled=true）：
  待审核列表（显示当前余额）→ 线下发放 → 点「通过并发放」
  → 单事务 BEGIN：
       1) 重查 redemption WHERE status=pending（并发只有一个成功）
       2) 重查成员 active、权益 active
       3) 重算余额与库存；insufficient_policy=strict 时不足则回滚返回 422
       4) 追加 ledger(delta=-total_cost, category=redeem, related_redemption_id)
       5) 有库存的权益：UPDATE stock=stock-qty WHERE stock>=qty
       6) UPDATE redemption SET status=approved, decided_by, decided_at, fulfilled_at
     COMMIT
  驳回：仅改 status=rejected + decision_remark，余额库存不变

`approval_timing=on_submit`（会员模板用）：简化路径——提交时即视为发放确认，同事务校验并扣减，状态直接置 approved，不经 pending 队列；与 `approval_enabled=false` 的差别仅在是否留下审核记录（decided_by=system）。会员模板两者都设时以 `approval_enabled=false` 优先（连审核记录也不留）。
```

### 4.4 模板套用与切换

```
选模板 → 预览文案/字段 → 确认
  → 校验：已有兑换记录时要求二次确认（避免改变历史语义）
  → 写 businessconfig：只在键未配置时写入模板默认值（幂等，不覆盖用户已改值）
  → 写 qp_field_defs（按模板字段方案）
  → 前端刷新：按 terms 渲染文案、按 field_defs 渲染表单与列表列
  → 核心接口 URL 与表结构完全不变
```

## 五、扩展机制

### 5.1 自定义字段

成员/流水/权益表的 `extra_json` 存 `{field_key: value}`；`qp_field_defs` 定义键、显示名、类型、选项、必填与排序。表单、详情、CSV 导出统一按字段定义渲染与校验；未定义的键不展示、不导出。新增自定义字段 = 加一条定义 + 填值，不改表结构。

### 5.2 领域事件钩子

| 事件 | 触发点 | 载荷 |
|---|---|---|
| `ledger.added` | 积分流水追加 | member_id, delta, category, ref_uri |
| `redemption.approved` | 审核通过 | member_id, reward_id, total_cost |
| `member.disabled` | 成员停用 | member_id, group_name |

进程内同步分发 + panic recover；耗时订阅者自行起 goroutine。首版订阅方只做审计与统计，通知渠道留给未来适配器。

### 5.3 开放 API 预留

路由分组 `/api/open/*` 先留空；只读契约（成员余额、流水、权益列表）写入文档，不暴露写接口。将来若 familyhub 或第三方系统集成，按契约开放并加 API Key。

## 六、权限与安全

- 后台：底座 users + authz，模块名 member/ledger/reward/redemption/template/export/system，动作 read/write/approve/manage/export；超管全权限不可削减，管理员按需勾选。
- 成员：scope=member 短期 JWT，只能访问 `/api/member/*`（另有公开只读 `/api/public/template` 供登录页渲染，不在此限）；后台接口对该 scope 一律 403。
- 凭证：唯一、随机生成，字符集/位数/易混淆排除由配置控制；字母统一大写、输入不区分大小写；仅管理员可见/可改；停用或重置后立即失效；失败锁定落库防枚举。
- 登录验证码：图形验证码默认要求（120×45 PNG、只存盐与哈希、一次性消费、最多 5 次尝试、5 分钟过期），
  可由系统配置 `login_captcha_required`（落 `system_configs`、`user_id=0`，默认 true）整体关闭：关闭时
  `verifyCaptcha` 直接放行，登录页经公开面 `/pointshub/public/template` 读到 false 后不再渲染输入框；
  开关只作用于验证码这一层，失败锁定、锁定时长与公开面限流照旧，个人码令牌入口本就免验证码。
- 弱认证兜底：凭证只授予查看与提交申请，扣减以管理员发放确认为准（KD-002）。
- 数据隔离：成员端所有查询强制注入 token 中的 member_id。
- 输入校验：分值正整数、数量≥1、凭证格式；模板导入做 schema 校验；Excel 做公式注入防护。
- 双入口隔离：直连不注册飞牛认证路由、剥离 X-Trim-*；网关身份不参与成员凭证会话。
- 网关域会话通道：飞牛接入层会把请求里的 `Authorization` 当成它自己的会话凭证（应用 JWT 回 `invalid token`），
  网关域前端改带 `X-App-Token`，登录态由 HttpOnly 会话 Cookie（Path=网关前缀）维持；
  服务端取令牌顺序 `Authorization → X-App-Token → Cookie`（底座 `core/middleware` 同口径）。
  管理员会话 Cookie 名 `token`（与底座同名，飞牛一键登录种的也是它），成员会话单独 `ph_member`，作用域互不认；
  退出登录在两个入口都清这两条 Cookie。飞牛一键登录只在网关域的管理登录页出现，点按钮并确认才走 `/auth/fnos/*`；
  未绑定的飞牛账号引导绑定已有管理员（不自动建号）。

## 七、前端页面（模板驱动）

- 成员端：凭证输入 → 我的积分 → 流水明细 → 权益商城 → 兑换申请 → 我的申请。所有文案取 `terms`，所有字段取 `field_defs`，按 `visibility` 显隐入口。登录页按 `credential_mode` 渲染三种表单：`query_code` 为查询码输入框（可加编号）、`personal_qrcode` 为扫码落地页无输入（token 自动带入）、`account_password` 为编号+密码输入框；均用原生 form 支持回车提交、手机端紧凑居中。
- 管理端：登录、概览、成员管理、积分录入、流水、权益管理、兑换审核、兑换记录、报表、模板管理、业务配置、备份恢复、管理员。
- 模板管理页：内置模板预览/套用、自定义模板导入导出、字段定义编辑。
- 硬约束沿用家族规范：禁原生弹窗；手机端控件紧凑（输入框≥16px、热区≥40px、底栏≥44px）；登录原生 form 回车提交；宽屏内容区铺满；网关前缀用 `appHref()`；响应统一解包。

## 八、非功能、边界与错误处理

| 场景 | 处理 |
|---|---|
| 允许负分关（会员模板） | 余额不足不能提交；流水仍可扣分但余额不为负（由 points.allow_negative 控制） |
| 允许负分开（工厂模板） | 允许负分；后台可筛选；仍不能兑换 |
| 成员停用 | 不能录积分、不能登录；历史保留 |
| 库存不限（券码/资格） | stock 为 NULL，跳过库存校验与扣减 |
| 关闭审核 | 提交即通过并扣减，无待审核列表 |
| 审核时余额不足 | strict 拒绝；lenient 放行并写审计告警日志 + 管理端待办红点（明确落点，不悬空） |
| 模板切换有历史数据 | 二次确认；只影响新数据与展示，不追溯 |
| 非法模板导入 | schema 校验拒绝，给出具体错误字段 |
| 并发审核同一单 | 状态条件更新，仅一个成功 |

性能：分页强制、索引覆盖；余额聚合在规模假设内足够。并发：审核条件更新、凭证唯一重试。容错：导入逐行返回、审核事务回滚、日志审计可查。备份：整目录 bundle 含库、uploads 与 templates。

## 九、设计阶段七维复查（预演）

| 维度 | 设计结论 | 预留风险 |
|---|---|---|
| 对需求 | FR 与 GEN-001~013 均有落点；三套内置模板覆盖原始诉求与通用场景；逐条核对见需求符合性检查表 | Q1/Q11 及扫码/字符集等已确认，其余有默认值 |
| 看边界 | 负分开关、停用、不限库存、关审核、模板切换、并发审核均已定义 | lenient 超发已定义审计日志+管理端红点，复盘时确认是否首版开放 |
| 查安全 | 双轨会话、身份强制注入、失败锁定、弱认证业务兜底、双入口隔离 | 开放 API 开放前的鉴权设计待做 |
| 评性能 | 分页、索引、聚合口径；自定义字段用 JSON 列不加列 | 流水超十万级时评估余额缓存 |
| 审可维护性 | 核心域模板无关、模块边界清晰、差异配置化、流水 append-only | 前端公共件为复制型，升级需同步 |
| 补测试 | 待实现：三套模板各走一遍、模板导入导出、自定义字段、审核并发、双入口 | 需补模板切换与历史数据兼容用例 |
| 做监控 | 写操作审计、失败计数落库、备份校验、健康门禁 | 备份恢复演练纳入验收 |

通用性的可验证标准：核心代码与核心表中搜不到「员工/会员/学生/工号/部门」等场景词；新增一个场景只需新增模板 JSON 与配置，不改核心代码。
