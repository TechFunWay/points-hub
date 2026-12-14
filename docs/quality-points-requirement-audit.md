# 聊天需求符合性检查表

> 审计对象：[需求规格](quality-points-requirements.md)、[方案设计](quality-points-design.md)、[详细设计](quality-points-detail-design.md)、[业务配置模块](quality-points-business-config.md)、[模板手册](quality-points-templates.md)、[测试计划](quality-points-test-plan.md)、[执行计划](quality-points-execution-plan.md)、[原型与界面设计](quality-points-prototype-ui.md)、需求清单。
> 对照基准：科技智趣坊粉丝群 QQ 聊天记录（2026-12-11），原文保存在需求规格第一节。
> 审计时间：2026-12-11。

## 一、审计结论

1. 聊天记录中的 **34 条原始需求 + 14 条讨论共识，逐条均有设计落点**，无遗漏项。
2. 讨论中出现的方案分歧（个人码 / 统一码+查询码 / 账号密码）没有二选一丢掉，全部做成 `credential_mode` 配置，三种可切换。
3. 原始需求「工厂质量积分」作为 `factory-quality` 模板的默认配置，开箱即用；通用化能力不覆盖、不改写原始行为。
4. 审计中发现 **13 处缺口/不一致**（第三节），已全部修复。

## 二、逐条对照

### 2.1 原始需求（08:51:42）

| # | 聊天原文需求 | 设计落点 | 结论 |
|---:|---|---|---|
| 1 | 员工档案字段：工号、姓名、部门、状态（正常/离职停用） | `qp_members.code/name/group_name/status`；工厂模板显示名「工号/部门」 | 满足 |
| 2 | 单个新增 + Excel 批量导入 | `POST /api/admin/members` + `/import`，逐行校验返回失败原因 | 满足 |
| 3 | 每个员工自动生成唯一二维码，扫码识别身份 | 新增/导入时同时生成 `credential`（查询码）与 `personal_token`（个人码，32 位）；统一码与个人码并存 | 满足 |
| 4 | 员工不用注册账号，依靠二维码识别 | 默认 `query_code` 模式：扫码输查询码，无注册；`personal_qrcode` 模式扫即识别 | 满足 |
| 5 | 离职员工停用，不再参与积分操作 | `status=disabled` 后不能录积分、不能登录自助、不能兑换；历史保留 | 满足 |
| 6 | 积分类型：奖励加分、处罚扣分 | `points_categories` 默认「奖励加分/处罚扣分」，`qp_ledger.category` 持久化分类 | 满足 |
| 7 | 后台备注事由（首件合格、批量不良返工） | `qp_ledger.reason` + `common_reasons` 快捷事由 | 满足 |
| 8 | 管理员后台选中员工录入加分/扣分+原因 | `POST /api/admin/ledger` | 满足 |
| 9 | 管理员扫码员工二维码快速录入 | `POST /api/admin/ledger/scan`，两种入口：扫个人码带出、统一码+手输查询码 | 满足 |
| 10 | 每笔操作自动生成流水：时间、员工、类型、分值、事由 | `qp_ledger` 含 `occurred_at/member_id/category/delta/reason` | 满足 |
| 11 | 员工和管理员都可查看明细 | 成员端 `GET /api/member/ledger`；管理端 `/admin/ledger` 与 `/admin/members/{id}/ledger` | 满足 |
| 12 | 积分可以为负数 | 工厂模板 `allow_negative=true`，`delta` 允许负值，余额聚合可为负 | 满足 |
| 13 | 后台能看到负分员工 | 成员列表支持负分筛选与余额标记（审计补强） | 满足 |
| 14 | 兑换时校验积分不足不能提交兑换 | 申请时校验 `balance>=total_cost`；审核时再校验（`insufficient_policy=strict` 默认拒绝） | 满足 |
| 15 | 礼品库：名称、图片、所需积分、库存 | `qp_rewards.name/image_path/cost/stock`，图片走 `kit/upload` | 满足 |
| 16 | 员工端查看礼品列表、兑换门槛、剩余库存 | `GET /api/member/rewards` 带 `can_redeem`、cost、stock | 满足 |
| 17 | 员工提交兑换申请 | `POST /api/member/redemptions`，状态 pending | 满足 |
| 18 | 审核通过自动扣积分、扣库存、生成兑换记录 | 兑换记录在成员提交时即生成（status=pending）；审核单事务：校验→写 ledger→扣 stock→UPDATE redemption 为 approved 并记审核信息 | 满足 |
| 19 | 审核驳回积分库存不变 | 驳回只改 `status=rejected` + 备注，不动余额库存 | 满足 |
| 20 | 兑换记录永久保存、可导出 | 兑换记录无 DELETE 端点（审计补强）；`GET /api/admin/export/redemptions` | 满足 |
| 21 | 自助页面展示姓名、工号、当前可用积分 | `GET /api/member/me` 返回字段信息 + 余额 | 满足 |
| 22 | 积分明细含全部加扣分、事由、时间 | `GET /api/member/ledger` 分页倒序，按分类筛选 | 满足 |
| 23 | 礼品商城浏览、自己选择奖品兑换 | 自助端礼品商城 + 自选提交申请 | 满足 |
| 24 | 只看自己数据，不能查看他人积分 | 成员端所有接口从 JWT 强制注入 `member_id`，忽略前端传参 | 满足 |
| 25 | 后台员工管理：搜索、查看、停用、查看个人流水 | `GET/POST /admin/members`、`PATCH .../status`、`/{id}/ledger` | 满足 |
| 26 | 后台礼品管理：维护信息、库存 | `CRUD /api/admin/rewards` + `stock-adjust` + 图片上传 | 满足 |
| 27 | 积分流水查询、兑换订单管理、审核 | `GET /admin/ledger`、`/admin/redemptions`、`approve/reject` | 满足 |
| 28 | 全部报表导出 Excel | `GET /api/admin/export/{members|ledger|redemptions}`，CSV 带 BOM（Excel 可直接打开） | 满足 |
| 29 | 后台账号密码登录 | 底座 `kit/user` + `kit/auth` + `kit/authz` | 满足 |
| 30 | 普通员工没有后台权限 | 双轨 JWT：member scope 访问后台接口一律 403 | 满足 |
| 31 | 内网独立运行，飞牛 NAS，不需要公网 | 内网部署、局域网 IP:8915、无外网依赖；飞牛双入口 | 满足 |
| 32 | 定期自动数据备份 | `kit/backup` 快照 + 整目录 bundle（库+uploads+templates） | 满足 |
| 33 | 操作简单，行政/品质人员易上手 | 模板开箱即用，只显示该场景字段；高级项收进业务配置页 | 满足 |
| 34 | 设超管账号和管理员账号 | authz 逐格权限，超管全权限不可删、管理员按需勾选 | 满足 |

### 2.2 讨论中形成的共识与追加要求

| # | 聊天原文/用户要求 | 设计落点 | 结论 |
|---:|---|---|---|
| 35 | 群主质疑：员工A扫员工B的码冒用怎么办 | 弱认证只给查看+申请权限；扣积分以管理员发放确认为准（KD-002）；另提供个人码与账号密码两种更安全模式 | 满足 |
| 36 | 产品质量写在备注，不做产品管理关联 | KD-003，不做产品/工序模块，事由写入 `qp_ledger.reason` | 满足 |
| 37 | 内网使用，员工要连内网网络 | KD-004，局域网访问，页面文案提示需连车间/公司 WiFi | 满足 |
| 38 | 统一一个码，扫后输验证码识别是谁 | `query_code` 模式：统一入口码 + 6 位查询码 | 满足 |
| 39 | 每个人的验证码必须不一样 | `uk(credential)` 唯一索引 + 随机生成冲突重试；`personal_token`、`code` 同样唯一 | 满足 |
| 40 | 导入员工时系统自动生成 6 位数码 | 新增/导入时自动生成 `credential`，位数由 `credential_length` 控制（默认 6） | 满足 |
| 41 | 群主建议用员工号+密码（账号密码） | `account_password` 模式：编号 + bcrypt 密码，做成可切换配置 | 满足（做成配置） |
| 42 | 不能单独用一个验证码验证，不安全 | 三种模式可选；`query_code` 默认弱认证靠管理员发放确认兜底，失败锁定防枚举 | 满足 |
| 43 | 员工不能自己改验证码，管理后台可设/改 | `credential.editable_by_member=false`；`allow_member_set_password=false` 默认；管理员可重置 | 满足 |
| 44 | 验证码需要保密、自己保管好 | 自助端默认不记住凭证（`allow_remember_credential=false`）；个人码令牌不存原文 | 满足 |
| 45 | 实物领取后管理员点审核确认，自动扣积分 | KD-006 + `approval_timing=on_fulfill` + `insufficient_policy=strict`（审计确认） | 满足 |
| 46 | 员工可自己选择奖品兑换，但必须本人领取 | 自助商城自选提交；领取在管理端确认，非本人不发放 | 满足 |
| 47 | 6 位码可设纯数字/纯字母/混合 | `credential_charset`（digits/letters/mixed）+ `credential_exclude_ambiguous` | 满足 |
| 48 | 做成通用平台、可扩展通用模块化、业务配置参照租房管理 | 四层架构 + 场景模板 + `kit/businessconfig`（一条配置一行、六种类型） | 满足 |

## 三、审计发现并已修复的 13 处问题

| # | 问题 | 影响 | 修复 |
|---:|---|---|---|
| 1 | `personal_token` 原标注「仅 personal_qrcode 模式生成」，与原始需求「每个员工自动生成唯一二维码」及管理员扫个人码录分冲突 | 实现时可能漏生成个人码，扫码录分双入口失效 | 改为新增/导入时与查询码一并生成、not null；个人码在其它模式供管理员扫码，在 personal_qrcode 模式兼作登录凭证 |
| 2 | 管理端成员列表没写负分筛选 | 原始需求「后台能看到负分员工」落点不明确 | API 表补「负分筛选与余额标记」 |
| 3 | `backup_interval_hours` 同时出现在方案设计配置清单和业务配置的「不放 businessconfig」说明里 | 配置归属矛盾 | 从方案设计业务配置清单移除，注明走 `kit/sysconfig` |
| 4 | GEN-005 还是旧口径「查询码/编号+查询码」，与 GEN-013 三种模式重复 | 需求条目自相矛盾 | GEN-005 改为「三类凭证字段，按扫码模式生成」，以 GEN-013 为准 |
| 5 | 详设七维复查写「GEN-001~012」「Q1~Q13 待确认」 | 编号过期、状态过期 | 改为 GEN-001~013，标注已确认项 |
| 6 | 需求文档引用「上一版文档」里的 FR-001~027 细分需求 | 上一版已被覆盖，死链且违反历史不抹除 | 改为指向第一节聊天原文与本检查表 |
| 7 | 需求文档开头仍写「工作代号 quality-points，建议改 points-hub」 | 命名已确认却仍写建议 | 改为「仓库名 points-hub（已确认）」 |
| 8 | 方案设计模板对照里会员身份凭证写「会员号+查询码」 | 会员模板已改账号密码，示例过期 | 改为「统一码+账号密码（会员号+密码）」 |
| 9 | 方案设计扩展点「凭证适配器：现实现查询码与编号+查询码」 | 漏了个人码模式 | 改为三种扫码模式 |
| 10 | 模板手册会员模板要点写「会员号+查询码双信息」 | 与该模板 JSON 的 `account_password` 矛盾 | 改为「会员号+密码，对应 account_password」 |
| 11 | 多处写「17 项配置」，实际清单 22 项 | 测试断言与文档数量不符 | 统一改为暂定 22 项 |
| 12 | 方案设计配置清单缺新增的字符集/密码长度/多件兑换等键 | 两处清单不一致 | 注明以业务配置模块第四节 22 项清单为准 |
| 13 | 详设未写明兑换记录「不删除」 | 原始需求「兑换记录永久保存」落点不足 | 补「兑换记录只增不删、无 DELETE 端点」 |

另修正一处笔误：详设 4.2「滑块与文案由模板提供」→「分类与文案由模板提供」。

## 四、剩余待确认（不阻塞设计）

- Q3~Q10 等细节已有合理默认值（部门自由文本、6 位随机码、支持多件、负分不能兑换、超管全权限、驳回原因可见等），未逐条签字确认，实现前可随时改配置。
- 业务配置清单为暂定 22 项，用户已确认「先不定，实现时再补」，后续差异按需新增 Def。
- 开放 API、多场景单实例首版明确不做（已确认）；家庭家务积分指向 familyhub。
