package pointshub

import (
	"encoding/json"

	"github.com/TechFunWay/fungo/core/businessconfig"
)

// 业务配置：一条配置一行，参照租房管理（已抽成 kit/businessconfig）。
// 默认值 = 工厂质量模板行为（粉丝原始需求开箱即用）；其他场景只改值不改代码。
// 配置只影响新数据与展示，不追溯改写历史流水与兑换记录。
func init() {
	businessconfig.RegisterDefaults(
		defJSONFixed("terms", "术语与文案", "场景", 10,
			`{"member":"成员","group":"分组","points":"积分","reward":"礼品","subtitle":"成员积分与礼品兑换"}`,
			"控制成员、分组、积分、权益在各页面的显示名称",
			fieldT("member", "成员称谓", "成员"), fieldT("group", "分组称谓", "分组"), fieldT("points", "积分称谓", "积分"),
			fieldT("reward", "权益称谓", "礼品"), fieldT("subtitle", "页面副标题", "成员积分与礼品兑换")),
		defJSONDyn("member_fields", "成员字段方案", "场景", 20,
			`{"fields":[{"key":"code","label":"工号","type":"text","required":true},{"key":"name","label":"姓名","type":"text","required":true},{"key":"group_name","label":"部门","type":"text"}]}`,
			"新增/导入/列表/导出共用的字段方案；自定义字段加进 fields（值落 extra_json）"),
		defRadio("member_login_mode", "成员使用方式", "身份", 29, "account_password",
			"实际决定用户端登录页：查询码直接进入查询页，账号密码/工号密码显示对应表单",
			opt("query_code", "查询码"), opt("account_password", "账号密码"), opt("employee_password", "工号密码")),
		defRadio("credential_mode", "轻入口方式", "身份", 30, "query_code",
			"对外发放的轻入口：统一码+查询码、个人唯一码，或不发入口码；实际登录形态由「成员使用方式」决定",
			opt("query_code", "统一码+查询码"), opt("personal_qrcode", "个人唯一码"), opt("account_password", "不发入口码")),
		defNumber("credential_length", "查询码位数", "身份", 31, 6, 4, 12, "4-12 位，仅影响新生成或重置的码"),
		defSwitch("require_code_with_query", "查询码需同时输编号", "身份", 32, false,
			"开：编号+查询码双信息；关：只输查询码"),
		defNumber("password_min_length", "密码最小长度", "身份", 33, 8, 6, 32, "仅账号密码模式使用"),
		defSwitch("allow_member_set_password", "成员可自改密码", "身份", 34, false,
			"聊天记录口径「员工不能改、后台可设」；会员场景可开"),
		defRadio("credential_charset", "查询码字符集", "身份", 35, "digits",
			"纯数字（群聊原始口径）/纯大写字母/混合；只影响新生成的码",
			opt("digits", "纯数字 0-9"), opt("letters", "纯大写字母 A-Z"), opt("mixed", "混合 0-9+A-Z")),
		defSwitch("credential_exclude_ambiguous", "排除易混淆字符", "身份", 36, true,
			"剔除 0/O 与 1/I；字母统一大写、输入不区分大小写"),
		defSwitch("allow_negative", "允许负分", "积分", 40, true,
			"开：积分可为负（负分仍不能兑换）；关：余额不足时扣分被拒"),
		defJSONDyn("points_categories", "积分分类", "积分", 41, `{"items":[{"name":"奖励加分","color":"ok"},{"name":"处罚扣分","color":"bad"}]}`,
			"录入页分类下拉；color 取 ok/bad"),
		defJSONDyn("common_reasons", "常用事由", "积分", 42, `{"items":["首件合格","良品奖励","批量不良返工","质量事故"]}`,
			"录入页一键选择的快捷事由；仍可自由填写"),
		defMultiselect("reward_kinds", "权益类型", "兑换", 50, `["physical"]`,
			opt("physical", "实物"), opt("voucher", "券码"), opt("entitlement", "权益")),
		defSwitch("stock_enabled", "启用库存", "兑换", 51, true,
			"关：库存字段不显示、不校验不扣减（券码类场景）"),
		defSwitch("approval_enabled", "兑换需审核", "兑换", 52, true,
			"开：提交进待审核，管理员发放确认时扣减（工厂原始口径）；关：提交即直接扣减"),
		defRadio("approval_timing", "审核时点", "兑换", 53, "on_fulfill",
			"仅 approval_enabled=true 时生效：人工发放确认或提交即系统审核",
			opt("on_fulfill", "发放确认时（工厂原始口径）"), opt("on_submit", "提交即系统审核（会员直兑留痕）")),
		defRadio("insufficient_policy", "积分不足策略", "兑换", 54, "strict",
			"strict 拒绝确认不发实物；lenient 放行并写审计告警与待办红点",
			opt("strict", "strict 拒绝（推荐）"), opt("lenient", "lenient 超发并告警")),
		defSwitch("allow_multi_quantity", "允许多件兑换", "兑换", 55, true,
			"关：兑换数量固定为 1"),
		defSwitch("leaderboard_enabled", "启用积分排行榜", "排行榜", 70, true,
			"关：管理端不显示排行榜菜单与页面内容，接口也不返回排行数据"),
		defMultiselectWithDesc("leaderboard_metrics", "显示的榜单", "排行榜", 71,
			`["net","balance","plus","minus","redeem"]`,
			"页面上出现哪些榜单：净得分、当前积分、加分、扣分、兑换，可自由勾选",
			opt("net", "净得分榜（加分减扣分）"), opt("balance", "当前积分榜"), opt("plus", "加分榜"), opt("minus", "扣分榜"), opt("redeem", "兑换榜")),
		defRadio("leaderboard_period", "排行周期", "排行榜", 72, "month",
			"除当前积分榜（始终是累计余额）外，其余榜单按这个周期统计：月度=本月1日至今，年度=1月1日至今",
			opt("month", "本月"), opt("year", "本年"), opt("all", "全部")),
		defNumber("leaderboard_top_n", "每榜显示条数", "排行榜", 73, 30, 1, 200,
			"每个榜单取前 N 名，例如 10 / 30 / 100（1-200）"),
		defSwitch("leaderboard_exclude_redeem", "榜单不含兑换流水", "排行榜", 74, true,
			"开：净得分、加分、扣分榜都不计兑换扣减与驳回退回（净得分=加分-扣分）；关：按全部流水统计"),
		defNumber("leaderboard_activity_limit", "最近动态条数", "排行榜", 75, 30, 0, 200,
			"页面右侧「最近动态」显示多少条，0=不显示；可与「每榜显示条数」不同（例如榜单 50、动态 30）"),
		defMultiselectWithDesc("leaderboard_activity_types", "动态包含类型", "排行榜", 76,
			`["plus","minus","redeem"]`,
			"最近动态里展示哪些流水类型",
			opt("plus", "加分"), opt("minus", "扣分"), opt("redeem", "兑换")),
		defNumber("leaderboard_refresh_seconds", "自动刷新间隔（秒）", "排行榜", 77, 30, 0, 600,
			"排行榜页面自动重新拉取数据的间隔，0=不自动刷新（仍可手动刷新）"),
		defRadio("leaderboard_bigscreen_template", "大屏默认模板", "排行榜", 78, "classic",
			"大屏展示页面默认使用的模板；大屏页面顶部可随时切换，链接带 template 参数时以链接为准",
			opt("classic", "星蓝经典（三榜+两榜+右侧动态）"), opt("gold", "黑金荣耀（焦点大榜+四宫格）"),
			opt("aurora", "极光矩阵（双列矩阵+动态）"), opt("paper", "云白简报（浅色，左动态+右榜单）"),
			opt("wall", "数据墙（多列并排+紧凑行，适合数据多）")),
		defNumber("member_session_hours", "成员登录有效期", "安全", 60, 8, 1, 168, "成员端 JWT 令牌有效期（小时），不使用服务端会话"),
		defNumber("login_fail_threshold", "凭证失败锁定阈值", "安全", 61, 5, 3, 20, "IP+凭证维度连续失败达到即锁定"),
		defNumber("login_lock_minutes", "锁定时长", "安全", 62, 15, 1, 1440, "锁定时长（分钟），落库重启不失效"),
		defSwitch("allow_remember_credential", "允许记住凭证", "安全", 63, false,
			"成员端可记住查询码；公共设备场景保持关闭"),
	)
}

func opt(v, label string) businessconfig.Option { return businessconfig.Option{Value: v, Label: label} }

func fieldT(key, label, def string) businessconfig.JSONField {
	return businessconfig.JSONField{Key: key, Label: label, Type: businessconfig.TypeText, Default: json.RawMessage(`"` + def + `"`)}
}

func defJSONFixed(key, name, group string, sort int, def, desc string, fields ...businessconfig.JSONField) businessconfig.Def {
	return businessconfig.Def{Key: key, Name: name, Type: businessconfig.TypeJSON, Group: group, Sort: sort, System: true, Enabled: true, Description: desc, Default: def,
		Options: businessconfig.Options{Mode: businessconfig.JSONModeFixed, Fields: fields}}
}

func defJSONDyn(key, name, group string, sort int, def, desc string) businessconfig.Def {
	return businessconfig.Def{Key: key, Name: name, Type: businessconfig.TypeJSON, Group: group, Sort: sort, System: true, Enabled: true, Description: desc, Default: def,
		Options: businessconfig.Options{Mode: businessconfig.JSONModeDynamic}}
}

func defRadio(key, name, group string, sort int, def, desc string, opts ...businessconfig.Option) businessconfig.Def {
	return businessconfig.Def{Key: key, Name: name, Type: businessconfig.TypeRadio, Group: group, Sort: sort, System: true, Enabled: true, Description: desc, Default: def,
		Options: businessconfig.Options{Options: opts}}
}

func defMultiselectWithDesc(key, name, group string, sort int, def, desc string, opts ...businessconfig.Option) businessconfig.Def {
	return businessconfig.Def{Key: key, Name: name, Type: businessconfig.TypeMultiselect, Group: group, Sort: sort, System: true, Enabled: true, Description: desc, Default: def,
		Options: businessconfig.Options{Options: opts}}
}

func defMultiselect(key, name, group string, sort int, def string, opts ...businessconfig.Option) businessconfig.Def {
	return businessconfig.Def{Key: key, Name: name, Type: businessconfig.TypeMultiselect, Group: group, Sort: sort, System: true, Enabled: true, Description: "可勾选的权益类型；模板按需收窄", Default: def,
		Options: businessconfig.Options{Options: opts}}
}

func defNumber(key, name, group string, sort int, def int, min, max float64, desc string) businessconfig.Def {
	zero := 0
	mn, mx := min, max
	return businessconfig.Def{Key: key, Name: name, Type: businessconfig.TypeNumber, Group: group, Sort: sort, System: true, Enabled: true, Description: desc, Default: itoa(def),
		Options: businessconfig.Options{Min: &mn, Max: &mx, Precision: &zero}}
}

func defSwitch(key, name, group string, sort int, def bool, desc string) businessconfig.Def {
	d := "false"
	if def {
		d = "true"
	}
	return businessconfig.Def{Key: key, Name: name, Type: businessconfig.TypeSwitch, Group: group, Sort: sort, System: true, Enabled: true, Description: desc, Default: d}
}
