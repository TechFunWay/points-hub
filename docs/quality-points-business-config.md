# 业务配置模块详细设计（参照租房管理）

> 参照实现：租房管理 `rental/server/rental/business_config.go` 与 `rental/web/src/views/AdminBusinessConfigView.vue`。
> 底座能力：`github.com/TechFunWay/appforge/core/businessconfig`（AppForge main 分支，尚未打 tag；本地用 `replace` 验证，发版换正式版本）。
> 配套：[需求规格](quality-points-requirements.md)、[方案设计](quality-points-design.md)、[详细设计](quality-points-detail-design.md)、[模板手册](quality-points-templates.md)、[测试计划](quality-points-test-plan.md)、[执行计划](quality-points-execution-plan.md)、[原型与界面设计](quality-points-prototype-ui.md)。

## 一、结论：参照租房，但不抄代码

租房管理的业务配置模块（约 1007 行后端 + 一个前端页面）已经把「差异化用配置控制」跑通，并**抽成了底座 `kit/businessconfig`**。本模块的做法是：

- **后端不复制**：直接用底座四步接线（`RegisterDefaults` → `Migrate` → `RegisterRoutes` → helper 取值），业务代码只写「本应用有哪些配置项」。
- **前端照页面复制**：把 rental 的 `AdminBusinessConfigView.vue` 复制进本应用，按本应用的配置项调整文案与分组；控件渲染逻辑保持与底座 schema 一致。
- **配置项清单是本模块的核心交付**：新增一条差异需求 = 加一个 `Def` 或改一个值，不改业务代码、不发版。

## 二、与 kit/sysconfig 的边界（先判对地方）

按底座 `doc.go` 的判定口诀，别把配置放错模块：

| 判定 | 放哪里 | 本应用例子 |
|---|---|---|
| 部署/运维/底座自身 | `kit/sysconfig` | 自动备份频率、日志保留、JWT 密钥、站点标题 |
| 本应用业务行为开关/阈值 | `kit/businessconfig` | 负分开关、审核开关、凭证方式、术语文案 |
| 每个登录账号自己的偏好 | `kit/sysconfig` 的 user scope | 主题模式（由底座负责） |
| 一条配置里塞多个字段 | `kit/businessconfig` 的 json 模式 | 术语组合、成员字段方案 |

**注意**：`backup_interval_hours` 属于部署运维，走底座已有的备份配置，**不放**业务配置；成员凭证会话时长与失败锁定属于本应用业务安全策略，放业务配置。

## 三、底座能力速查（四步接线）

1. `init()` 调 `businessconfig.RegisterModels()` 与 `RegisterDefaults(Def{...})`；默认值必须保持现有行为（工厂模板口径）。
2. `apps.Register` 挂 `Migrate: businessconfig.Migrate`：建表 `<短名>_business_configs` + 幂等回填（库里已有的 key 不覆盖值）。
3. `SetupAuth`/`SetupAdmin` 挂 `businessconfig.RegisterRoutes(auth, admin, db)`：`GET /api/business-configs`（登录可读）、`PUT /api/business-configs`（管理员批量改值）。
4. 业务代码用 `businessconfig.Bool/Number/Int/String/Choices/...` 一行取值，内部做「DB 启用行 → Def 默认 → 类型零值」三层回落并记 WARN。

关键语义（与租房一致）：

- 表字段：`id/name/key/type/value/options/description/group/system/enabled/sort`；键名正则 `^[a-z][a-z0-9_]*$`。
- 六种类型：`text / switch / number / radio / multiselect / json`。
- JSON 三种模式：`fixed`（字段必须齐且不许多）、`hybrid`（声明字段齐 + 合法动态键）、`dynamic`（仅要求合法对象）；字段类型限 `text/number/switch/radio`，支持 `readonly/unit/min/max`。
- `PUT` 只收 `{items:[{key,value}]}`，多带任何字段（name/key/type/enabled/options…）直接 400；逐项校验，一次事务全成或全败；逐项写审计 `business_config.update`。
- `GET` 返回 schema + 当前值 + 默认值，管理页据此自动渲染；已注册未落库的项按默认值显示；历史下线项保留且 `enabled=false`。

### 3.1 存储形态：一条配置一行

业务配置表 `<短名>_business_configs` 中**每行就是一个配置项**：新增一种差异需求 = 插入一行，不改表结构、不改代码。示例行（省略公共列）：

| key | name | type | value（规范化后落库） | options | group | sort |
|---|---|---|---|---|---|---:|
| `terms` | 术语与文案 | `json` | `{"member":"员工","group":"部门",...}` | `{"mode":"fixed","fields":[...]}` | 场景 | 10 |
| `credential_mode` | 扫码身份模式 | `radio` | `query_code` | `{"options":[{"label":"统一码+查询码","value":"query_code"},{"label":"个人唯一码","value":"personal_qrcode"},{"label":"统一码+账号密码","value":"account_password"}]}` | 身份 | 30 |
| `allow_negative` | 允许负分 | `switch` | `true` | 空 | 积分 | 40 |
| `common_reasons` | 常用事由 | `json` | `{"items":["首件合格",...]}` | `{"mode":"dynamic","fields":[]}` | 积分 | 42 |
| `reward_kinds` | 权益类型 | `multiselect` | `["physical"]` | `{"options":[{"label":"实物","value":"physical"},...]}` | 兑换 | 50 |
| `credential_length` | 查询码位数 | `number` | `6` | `{"min":4,"max":12,"precision":0}` | 身份 | 31 |
| `credential_charset` | 查询码字符集 | `radio` | `digits` | `{"options":[{"label":"纯数字 0-9","value":"digits"},{"label":"纯大写字母 A-Z","value":"letters"},{"label":"混合 0-9+A-Z","value":"mixed"}]}` | 身份 | 35 |
| `credential_exclude_ambiguous` | 排除易混淆字符 | `switch` | `true` | 排除 0/O、1/I（字母统一大写，不产生小写 l）；输入不区分大小写 | 身份 | 36 |

**类型对照**（你说的几类全部支持）：文本=`text`、开关=`switch`、单选=`radio`、多选=`multiselect`、JSON=`json`；另外还有 `number`（数值，带最小值/最大值/小数位约束）。六类统一由底座做校验与规范化，管理页按 `type` 自动渲染对应控件，业务代码用 helper 一行取值。

一条配置一行带来的好处：增删配置项只动数据行；管理员只改 `value` 列，改不了 `key/type/options`；批量 PUT 一次事务原子；历史值不因版本升级被覆盖。

### 3.2 三种扫码身份模式与配套字段

`credential_mode` 三选一，切换即改变成员自助入口，接口 URL 不变：

| 模式 | 扫码后动作 | 成员表字段 | 二维码 | 适用 |
|---|---|---|---|---|
| `query_code`（默认） | 输 6 位查询码（可开关同时输编号） | `credential` | 统一码张贴；个人码可选 | 聊天记录最终方案（工厂） |
| `personal_qrcode` | 扫即识别，无需输入 | `personal_token`（32 位随机） | 个人码挂工牌 | 最初需求「每人唯一码」；个人码令牌在所有模式都生成，此模式下兼作自助登录凭证 |
| `account_password` | 输编号 + 密码 | `password_hash`（bcrypt） | 统一码张贴 | 会员场景、群主建议的账号密码 |

安全要点：个人码令牌必须 32 位随机、不可猜测（**不能用 6 位查询码代替**），管理员可随时重置；密码哈希存储、失败锁定复用 `qp_credential_attempts`；`query_code` 模式沿用「弱认证 + 管理员发放确认」的业务兜底。

## 四、本应用配置项定义清单

默认值 = 工厂质量模板行为（粉丝原始需求开箱即用）。`System=true` 表示系统预设，前端提示「系统项，仅改值」。

| key | 名称 | 类型 | 默认值 | Options 要点 | 分组 | 排序 |
|---|---|---|---|---|---|---:|
| `terms` | 术语与文案 | json(fixed) | 员工/部门/质量积分/礼品/车间质量奖惩与礼品兑换 | fields：member,group,points,reward,subtitle（均 text） | 场景 | 10 |
| `member_fields` | 成员字段方案 | json(dynamic) | 工号/姓名/部门三项 | 值形如 `{"fields":[{"key":"code","label":"工号","type":"text"}]}` | 场景 | 20 |
| `credential_mode` | 扫码身份模式 | radio | `query_code` | query_code=统一码+查询码（工厂最终方案）；personal_qrcode=个人唯一码扫即识别；account_password=统一码+账号密码（群主建议方案） | 身份 | 30 |
| `credential_length` | 查询码位数 | number | 6 | min=4 max=12 precision=0 | 身份 | 31 |
| `credential_charset` | 查询码字符集 | radio | `digits` | digits=纯数字 0-9（群聊原始口径）；letters=纯大写字母 A-Z；mixed=数字+大写字母 | 身份 | 35 |
| `credential_exclude_ambiguous` | 排除易混淆字符 | switch | true | 排除 0/O 与 1/I（字母统一大写，不产生小写 l）、输入不区分大小写 | 身份 | 36 |
| `require_code_with_query` | 查询码模式需同时输编号 | switch | false | 开：编号+查询码双信息；关：只输查询码 | 身份 | 32 |
| `password_min_length` | 密码最小长度 | number | 8 | min=6 max=32 precision=0；仅账号密码模式用 | 身份 | 33 |
| `allow_member_set_password` | 成员可自改密码 | switch | false | 聊天记录口径「员工不能改、后台可设」；会员场景可开 | 身份 | 34 |
| `allow_negative` | 允许负分 | switch | true | 关：余额不足不能提交；开：允许负分但不能兑换 | 积分 | 40 |
| `points_categories` | 积分分类 | json(dynamic) | `{"items":["奖励加分","处罚扣分"]}` | 业务侧解析 items，界面按此渲染分类下拉 | 积分 | 41 |
| `common_reasons` | 常用事由 | json(dynamic) | 首件合格/良品奖励/批量不良返工/质量事故 | 值形如 `{"items":[...]}`；录入页一键选择 | 积分 | 42 |
| `reward_kinds` | 权益类型 | multiselect | `[physical]` | physical=实物；voucher=券码；entitlement=资格 | 兑换 | 50 |
| `stock_enabled` | 启用库存 | switch | true | 关：库存字段不显示，券码/资格类不扣库存 | 兑换 | 51 |
| `approval_enabled` | 兑换需审核 | switch | true | 关：提交即通过并扣减，无待审核列表 | 兑换 | 52 |
| `approval_timing` | 审核时点 | radio | `on_fulfill` | on_fulfill=发放确认时；on_submit=申请时 | 兑换 | 53 |
| `insufficient_policy` | 积分不足策略 | radio | `strict` | strict=拒绝提交/确认；lenient=允许并告警 | 兑换 | 54 |
| `allow_multi_quantity` | 允许多件兑换 | switch | true | 关：数量固定为 1 | 兑换 | 55 |
| `member_session_hours` | 成员会话时长 | number | 8 | min=1 max=168 precision=0；单位小时 | 安全 | 60 |
| `login_fail_threshold` | 凭证失败锁定阈值 | number | 5 | min=3 max=20 precision=0 | 安全 | 61 |
| `login_lock_minutes` | 锁定时长 | number | 15 | min=1 max=1440 precision=0 | 安全 | 62 |
| `allow_remember_credential` | 允许记住凭证 | switch | false | 公共设备默认不勾 | 安全 | 63 |

其中 `terms` 用 json(fixed) 保证字段齐全、类型安全；`member_fields`/`points_categories`/`common_reasons` 用 json(dynamic)，因为底座 JSONField 不支持数组与自定义 required，由业务侧按约定结构解析并校验。

`approval_enabled=false` 时跳过审核，`approval_timing` 不生效；只有开启审核时 timing 才决定审核发生在申请时还是发放确认时（会员模板两者都设了，以 `approval_enabled` 优先）。

**本节 22 项为暂定清单**：用户已确认「先不定，实现时再补」，后续发现新差异按需新增 Def 即可，不改架构与表结构。

## 五、后端接线骨架（可照抄）

```go
func init() {
    businessconfig.RegisterModels()
    businessconfig.RegisterDefaults(
        businessconfig.Def{
            Key: "terms", Name: "术语与文案", Type: businessconfig.TypeJSON,
            Group: "场景", Sort: 10, System: true, Enabled: true,
            Description: "控制成员、分组、积分、权益在界面上的显示名称",
            Default: `{"member":"员工","group":"部门","points":"质量积分","reward":"礼品","subtitle":"车间质量奖惩与礼品兑换"}`,
            Options: businessconfig.Options{
                Mode: businessconfig.JSONModeFixed,
                Fields: []businessconfig.JSONField{
                    {Key: "member", Label: "成员称谓", Type: businessconfig.TypeText, Default: json.RawMessage(`"员工"`)},
                    {Key: "group", Label: "分组称谓", Type: businessconfig.TypeText, Default: json.RawMessage(`"部门"`)},
                    {Key: "points", Label: "积分称谓", Type: businessconfig.TypeText, Default: json.RawMessage(`"质量积分"`)},
                    {Key: "reward", Label: "权益称谓", Type: businessconfig.TypeText, Default: json.RawMessage(`"礼品"`)},
                    {Key: "subtitle", Label: "页面副标题", Type: businessconfig.TypeText, Default: json.RawMessage(`"车间质量奖惩与礼品兑换"`)},
                },
            },
        },
        businessconfig.Def{
            Key: "allow_negative", Name: "允许负分", Type: businessconfig.TypeSwitch,
            Group: "积分", Sort: 40, System: true, Enabled: true,
            Description: "开启后积分可为负；关闭后余额不足不能提交扣分。历史数据不变。",
            Default: "true",
        },
        businessconfig.Def{
            Key: "credential_mode", Name: "扫码身份模式", Type: businessconfig.TypeRadio,
            Group: "身份", Sort: 30, System: true, Enabled: true,
            Description: "三种扫码身份模式：统一码+查询码（工厂最终方案）、个人唯一码扫即识别、统一码+账号密码（会员场景）",
            Default: "query_code",
            Options: businessconfig.Options{Options: []businessconfig.Option{
                {Label: "统一码+查询码（聊天记录最终方案）", Value: "query_code"},
                {Label: "个人唯一码（扫即识别，挂工牌）", Value: "personal_qrcode"},
                {Label: "统一码+账号密码（编号+密码）", Value: "account_password"},
            }},
        },
        businessconfig.Def{
            Key: "credential_charset", Name: "查询码字符集", Type: businessconfig.TypeRadio,
            Group: "身份", Sort: 35, System: true, Enabled: true,
            Description: "纯数字（群聊原始口径）/纯大写字母/混合；只影响新生成的码",
            Default: "digits",
            Options: businessconfig.Options{Options: []businessconfig.Option{
                {Label: "纯数字 0-9", Value: "digits"},
                {Label: "纯大写字母 A-Z", Value: "letters"},
                {Label: "混合 0-9+A-Z", Value: "mixed"},
            }},
        },
        // …其余配置项同理，完整清单见第四节
    )
}

apps.Register(apps.App{
    Name: "points", DisplayName: "积分管家",
    Migrate: businessconfig.Migrate,   // 建表 + 幂等回填，已有值不覆盖
    SetupAuth: func(g *gin.RouterGroup, db *gorm.DB) { businessconfig.RegisterAuthRoutes(g, db) },
    SetupAdmin: func(g *gin.RouterGroup, db *gorm.DB) { businessconfig.RegisterAdminRoutes(g, db) },
})

// 业务侧一行取值（三层回落由底座处理）
allowNegative := businessconfig.Bool(db, "allow_negative")
mode := businessconfig.String(db, "credential_mode")
```

集成提醒：`kit/backup` 的必备表清单要并入 `businessconfig.RequiredTables()`，否则上传备份缺这张表会被拒或恢复后配置丢失；表名在运行时按应用身份派生，不要写死。

## 六、前端实现要点（照租房页面复制）

从 rental `AdminBusinessConfigView.vue` 复制进本应用 `web/src/views/AdminBusinessConfigView.vue`，保留以下要点，只改标题与分组文案：

1. 页面头 `PageHeader title="业务配置" description="系统配置，仅支持修改配置值"`，顶部提示条强调「只能改值、不能改键/类型」。
2. 列表：桌面 `xl:block` 表格（名称/键/类型/值摘要/说明/状态/操作），手机 `xl:hidden` 卡片化；按 Sort 排序，状态徽标区分启用/停用；行内只有「编辑」按钮。
3. 编辑用底座 `web/vue/` 的 `Modal` 组件（**禁用原生 `prompt/confirm`**），表单 `@submit.prevent`，按钮 `type="submit"`。
4. 按 `type` 自动渲染控件：`text` 输入框、`switch` 开关、`radio` 单选项、`multiselect` 复选项、`json` 按 `mode` 分支：
   - `fixed`：按 `options.fields` 逐字段渲染（text/number/switch/radio），`readonly` 字段只读展示；
   - `dynamic`：textarea 编辑 JSON，实时解析错误提示；
   - `hybrid`：固定字段 + 可增删的动态键值行，动态键校验小写蛇形。
5. 右侧实时预览当前编辑值的 JSON；保存时只提交 `{key, value}` 数组，服务端严格解码会拒绝多余字段。
6. 错误中文提示带 `key`，前端定位到具体配置行；修改成功后直接刷新返回列表（底座 PUT 已返回最新列表，不必再 GET）。
7. 手机端紧凑：卡片 `p-2.5`、按钮 `px-3 py-2 text-[13px]`、输入框字号 ≥16px、纯图标按钮热区 ≥40px；375×667 逐页验证 `scrollWidth ≤ clientWidth`。

## 七、模板与业务配置的关系

| 对象 | 存什么 | 谁改 |
|---|---|---|
| `qp_templates` | 模板定义 JSON（工厂/会员/企业福利/自定义） | 管理员套用/导入导出 |
| `kit/businessconfig` 表 | 当前生效的配置值 | 管理员在业务配置页改值 |

- **套用模板**：读模板 JSON → 展开成 `PUT /api/business-configs` 的 items → 一次事务写入；前端先展示「哪些键从 A 变成 B」的差异预览，已有兑换记录时要求二次确认。
- **展开映射**（模板嵌套键 → 业务配置扁平键，含值形状转换）：`terms`→`terms`（若模板用了旧名 `app_subtitle` 则先转成 `subtitle`，且必须含 member/group/points/reward/subtitle 五个 fixed 字段，否则 json(fixed) 校验失败；三套内置模板已统一为 `subtitle`）；`member_fields`→`member_fields`（模板数组包成 `{"fields":[...]}`）；`credential.mode`→`credential_mode`、`credential.length`→`credential_length`、`credential.charset`→`credential_charset`、`credential.exclude_ambiguous`→`credential_exclude_ambiguous`、`credential.require_code_with_query`→`require_code_with_query`、`credential.editable_by_member`→`allow_member_set_password`；`password_min_length`→`password_min_length`；`points.allow_negative`→`allow_negative`、`points.categories`→`points_categories`（数组包成 `{"items":[...]}`）、`points.common_reasons`→`common_reasons`（数组包成 `{"items":[...]}`）；`reward.kinds`→`reward_kinds`（数组原样，multiselect）、`reward.stock_enabled`→`stock_enabled`；`redemption.approval_enabled`→`approval_enabled`、`redemption.approval_timing`→`approval_timing`、`redemption.insufficient_policy`→`insufficient_policy`。`visibility` 不进业务配置，随当前模板由公开只读的 `GET /api/public/template` 下发（登录页未登录时也能拿到 credential_mode 与文案）。模板 JSON 中 `member_fields`/`points.categories`/`common_reasons`/`reward.kinds` 保持人类可读的数组写法，由展开逻辑按上述规则转成业务配置要求的对象形状；套用前用同一套 schema 预校验，校验失败给出具体键名。
- **改配置**：管理员直接改值，模板定义不变；已改过的键在后续套用模板时默认保留（与底座 Migrate「已有值不覆盖」一致），除非用户显式选择覆盖。
- **导出为模板**：`GET /api/business-configs` 的当前值 + 术语/字段方案 → 生成模板 JSON，供其他实例导入。

这样模板负责「一键换场景」，业务配置负责「微调差异」，两者共用同一套底层机制，不会出现两套逻辑。

## 八、不同人群不同需求：落地示例

| 使用者 | 诉求 | 怎么改（无需改代码/发版） |
|---|---|---|
| 粉丝（工厂） | 原始需求：员工、质量积分、可负分、需审核发放 | 默认工厂模板，什么都不用改 |
| 会员门店 | 会员号+密码登录、不允许负分、提交即兑换、券码类 | 改 `terms`、`credential_mode=account_password`、`allow_negative=false`、`approval_enabled=true`+`approval_timing=on_submit`、`reward_kinds` 加 `voucher`、`stock_enabled` 按需关 |
| 班主任 | 学生德育分、班级分组、不同事由 | 导入班级模板 JSON（只改 `terms`/`member_fields`/`points_categories` 的显示值） |
| 另一粉丝 | 「积分不够也想兑换」 | `insufficient_policy` 改 `lenient`（或按需开 `allow_negative`），历史记录不变 |
| 公益社群 | 不想让成员记住凭证 | `allow_remember_credential=false`（默认已是） |

这正是「通过配置控制满足不同人群不同需求」的落点：**新需求进来先问能不能加一条 Def 或改一个值**，只有核心引擎真缺能力时才动代码。

## 九、测试与验收要点

| 项 | 断言 |
|---|---|
| 默认值 | 新建库后 22 项配置值与第四节表格一致，工厂行为开箱即用（清单暂定，后续按需新增 Def） |
| 改值生效 | 改 `allow_negative=false` 后扣分被拒；改 `approval_enabled=false` 后提交直接通过 |
| 非法回落 | 手工写入非法 value，业务走默认值且不崩，日志有 WARN |
| fixed 校验 | `terms` 缺字段/多字段/改 readonly 均 400 并指明 key |
| 批量原子 | 一次 PUT 里混一个非法值，整批不写入 |
| 只改值 | PUT 带 `name`/`type`/`enabled` 等多余字段直接 400 |
| 权限 | 底座 GET 登录可读（含成员），PUT 仅管理员；非管理员改 403；业务页面按 enabled 过滤展示 |
| 审计 | 每次改值写 `business_config.update`，含 before/after |
| 备份恢复 | 必备表含 `<短名>_business_configs`，恢复后配置值与改前一致 |
| 前端 | 375×667 无横向溢出、无原生弹窗、输入框 ≥16px、实时预览正确 |

按家族规范，本机 8915 真实点击走一遍配置页（含手机视口）后才允许打飞牛包；飞牛 151/30 与 Docker 各复核一次。
