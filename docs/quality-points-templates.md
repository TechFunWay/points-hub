# 通用积分平台 场景模板配置手册

> 配套：[需求规格](quality-points-requirements.md)、[方案设计](quality-points-design.md)、[详细设计](quality-points-detail-design.md)、[业务配置模块](quality-points-business-config.md)、[测试计划](quality-points-test-plan.md)、[执行计划](quality-points-execution-plan.md)、[原型与界面设计](quality-points-prototype-ui.md)。
> 模板 JSON 的 schema 与校验规则见详设第二节；本文给出可直接套用的配置。

## 一、怎么用模板

1. 首次进入系统或从「系统设置 → 场景模板」选一个模板，先看预览（文案、字段、流程）。
2. 确认套用后，模板的默认值写入业务配置；**已手动改过的配置项不被覆盖**。
3. 进入「业务配置」按需微调（改值不改代码），保存后前端按新配置渲染。
4. 需要分享给其他实例时，从模板管理页导出 JSON，对方导入即可。

## 二、内置模板一：工厂质量奖惩（factory-quality）

来源：粉丝原始需求，逐条映射，开箱即用。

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
  "points": { "allow_negative": true, "categories": ["奖励加分", "处罚扣分"], "common_reasons": ["首件合格", "良品奖励", "批量不良返工", "质量事故"] },
  "reward": { "kinds": ["physical"], "stock_enabled": true },
  "redemption": { "approval_enabled": true, "approval_timing": "on_fulfill", "insufficient_policy": "strict" },
  "visibility": { "scan_entry": true, "credential_login": true, "member_phone": false }
}
```

对应原始需求：统一码+查询码（KD-001/002）、后台与扫码录分、负分可见、礼品兑换审核发放、报表导出、内网备份。**扫码录分已确认两种模式都支持**：员工个人码（挂工牌，扫码带出）与统一码+手输查询码。

## 三、内置模板二：会员积分（member-points）

来源：粉丝最初诉求「会员积分软件」，JEV 通用性评级最高（2.11）。

```json
{
  "id": "member-points", "version": 1, "name": "会员积分",
  "terms": { "member": "会员", "group": "门店", "points": "积分", "reward": "礼品/兑换券", "subtitle": "会员积分与权益兑换" },
  "member_fields": [
    { "key": "code", "label": "会员号", "type": "text", "required": true },
    { "key": "name", "label": "姓名", "type": "text", "required": true },
    { "key": "phone", "label": "手机号", "type": "text", "extra": true },
    { "key": "group_name", "label": "门店", "type": "text" }
  ],
  "credential": { "mode": "account_password", "password_min_length": 8, "editable_by_member": false },
  "points": { "allow_negative": false, "categories": ["消费奖励", "活动奖励", "积分调整"], "common_reasons": ["消费满额", "签到", "会员日活动"] },
  "reward": { "kinds": ["physical", "voucher"], "stock_enabled": true },
  "redemption": { "approval_enabled": true, "approval_timing": "on_submit", "insufficient_policy": "strict" },
  "visibility": { "scan_entry": true, "credential_login": true, "member_phone": true }
}
```

要点：会员号+密码（技术顾问在群里建议的账号密码式方案在此模板落地，对应 `credential_mode=account_password`）；允许负分关；券码类权益可不扣库存；提交即经系统审核（on_submit）直接扣减，不经人工待审队列（decided_by=system），兼顾「直接兑换」体验与留痕。

## 四、内置模板三：企业福利积分（enterprise-welfare）

来源：与工厂场景同构、面向白领组织，JEV 2.05。

```json
{
  "id": "enterprise-welfare", "version": 1, "name": "企业福利积分",
  "terms": { "member": "员工", "group": "部门", "points": "福利积分", "reward": "福利礼品", "subtitle": "员工激励与福利兑换" },
  "member_fields": [
    { "key": "code", "label": "工号", "type": "text", "required": true },
    { "key": "name", "label": "姓名", "type": "text", "required": true },
    { "key": "group_name", "label": "部门", "type": "text" }
  ],
  "credential": { "mode": "query_code", "length": 6, "charset": "digits", "exclude_ambiguous": true, "editable_by_member": false, "require_code_with_query": false },
  "points": { "allow_negative": false, "categories": ["绩效奖励", "文化活动", "提案奖励"], "common_reasons": ["月度优秀", "培训结业", "合理化建议采纳"] },
  "reward": { "kinds": ["physical", "voucher", "entitlement"], "stock_enabled": true },
  "redemption": { "approval_enabled": true, "approval_timing": "on_fulfill", "insufficient_policy": "strict" },
  "visibility": { "scan_entry": true, "credential_login": true, "member_phone": false }
}
```

## 五、模板包（随发版附送，按需导入）

| 模板包 | 关键差异 | JEV 评级 |
|---|---|---:|
| 班级德育 `class-morality` | 成员=学生、分组=班级、积分=德育分；分类=品德/学习/纪律；需老师+家长角色差异（P1） | 1.27 |
| 社群贡献 `community-contribution` | 成员=群友、分组=小组；分类=发言/活动/志愿；与会员积分高度相似，由会员模板派生 | 1.00 |

家庭家务积分**不提供**：与 familyhub 的 points 模块重合（JEV 0.20，KD-009），请直接使用家庭管家。

### 5.1 三种扫码身份模式怎么选

| 模板 | `credential.mode` | 成员扫码体验 |
|---|---|---|
| 工厂质量 | `query_code` | 扫统一码输 6 位查询码；管理员录分可扫个人码 |
| 会员积分 | `account_password` | 扫统一码输会员号 + 密码 |
| 企业福利 | `query_code` | 扫统一码输查询码；可开 `require_code_with_query` 要双信息 |

查询码字符集（`credential.charset`）三套模板都默认 `digits`（纯数字，对应群聊原始口径），可改 `letters`（纯大写字母 A-Z）或 `mixed`（数字+大写字母）；默认排除易混淆的 0/O 与 1/I（字母统一大写，不产生小写 l），输入不区分大小写。改配置只影响新生成或重置的码，已有码不变。

要用最初需求「每人唯一二维码」时：把模式改成 `personal_qrcode`，系统导入成员时生成 32 位 `personal_token` 并打印到工牌，扫码即识别、无需输码。注意个人码等同身份凭证——不可猜测、可重置，二维码图片默认不留存原文（底座 `kit/qrcode` 只存指纹）。

## 六、自定义一个新模板

1. 复制最接近的内置模板 JSON（如做读书会积分就复制会员模板）。
2. 改 `id`（唯一）、`name`、`terms` 文案与 `member_fields`（最多再改 `label`，核心 key 不变）。
3. 按场景改 `credential.mode`（`query_code` / `personal_qrcode` / `account_password` 三选一）、`points.allow_negative`、`reward.kinds`、`redemption` 三个开关。
4. 需要额外字段时，在 `member_fields` 里加 `extra: true` 的键，值自动进 `extra_json`。
5. 在「模板管理 → 导入」粘贴 JSON；系统按 schema 校验，通过后即可套用。

不要做的事：不要改核心表结构、不要写 `if 场景==xxx` 的代码、不要复制一套页面。做不到就说明核心引擎缺扩展点，应先补扩展点（见方案设计第六节）。

## 七、兼容与切换规则

- 配置只影响**新数据与展示**，不追溯改写历史流水、兑换记录与积分余额。
- 模板切换前若已有兑换记录，必须二次确认；切换后历史数据仍按旧文案导出时以记录内快照为准。
- 已手动改过的业务配置值在模板套用时保留，不被模板默认值覆盖。
- 自定义模板 JSON 版本号递增；导入低版本模板时提示可能缺少新字段。
