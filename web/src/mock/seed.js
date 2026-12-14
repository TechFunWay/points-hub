// Mock 种子数据：字段与 Go 端 pointshub 的视图保持一致，接口契约不变。
// 仅在前端 mock 模式下使用；真实后端就绪后删除 src/mock 即可，页面无需改动。

// 演示口令集中一处，避免散落在种子与接口层；仅 mock 模式使用。
export const DEMO_PASS = '12345678';

const TERMS = { member: '成员', group: '分组', points: '积分', reward: '礼品', subtitle: '成员积分与礼品兑换' };

// 23 项业务配置，与 server/pointshub/configs.go 一一对应。
export const CONFIG_DEFS = [
  { key: 'terms', name: '术语与文案', type: 'json', group: '场景', sort: 10, description: '控制成员、分组、积分、权益在各页面的显示名称', default: TERMS, options: { mode: 'fixed', fields: [
    { key: 'member', label: '成员称谓', type: 'text', default: '成员' },
    { key: 'group', label: '分组称谓', type: 'text', default: '分组' },
    { key: 'points', label: '积分称谓', type: 'text', default: '积分' },
    { key: 'reward', label: '权益称谓', type: 'text', default: '礼品' },
    { key: 'subtitle', label: '页面副标题', type: 'text', default: '成员积分与礼品兑换' },
  ] } },
  { key: 'member_fields', name: '成员字段方案', type: 'json', group: '场景', sort: 20, description: '新增/导入/列表/导出共用的字段方案；自定义字段加进 fields（值落 extra_json）', default: { fields: [
    { key: 'code', label: '工号', type: 'text', required: true },
    { key: 'name', label: '姓名', type: 'text', required: true },
    { key: 'group_name', label: '部门', type: 'text' },
  ] }, options: { mode: 'dynamic' } },
  { key: 'member_login_mode', name: '成员使用方式', type: 'radio', group: '身份', sort: 29, description: '实际决定用户端登录页：查询码直接进入查询页，账号密码/工号密码显示对应表单', default: 'account_password', options: { options: [
    { value: 'query_code', label: '查询码' }, { value: 'account_password', label: '账号密码' }, { value: 'employee_password', label: '工号密码' },
  ] } },
  { key: 'credential_mode', name: '轻入口方式', type: 'radio', group: '身份', sort: 30, description: '对外发放的轻入口：统一码+查询码、个人唯一码，或不发入口码；实际登录形态由「成员使用方式」决定', default: 'query_code', options: { options: [
    { value: 'query_code', label: '统一码+查询码' }, { value: 'personal_qrcode', label: '个人唯一码' }, { value: 'account_password', label: '不发入口码' },
  ] } },
  { key: 'credential_length', name: '查询码位数', type: 'number', group: '身份', sort: 31, description: '4-12 位，仅影响新生成或重置的码', default: 6, options: { min: 4, max: 12, precision: 0 } },
  { key: 'require_code_with_query', name: '查询码需同时输编号', type: 'switch', group: '身份', sort: 32, description: '开：编号+查询码双信息；关：只输查询码', default: false },
  { key: 'password_min_length', name: '密码最小长度', type: 'number', group: '身份', sort: 33, description: '账号密码 / 工号密码模式使用', default: 8, options: { min: 6, max: 32, precision: 0 } },
  { key: 'allow_member_set_password', name: '成员可自改密码', type: 'switch', group: '身份', sort: 34, description: '聊天记录口径「员工不能改、后台可设」；会员场景可开', default: false },
  { key: 'credential_charset', name: '查询码字符集', type: 'radio', group: '身份', sort: 35, description: '纯数字（群聊原始口径）/纯大写字母/混合；只影响新生成的码', default: 'digits', options: { options: [
    { value: 'digits', label: '纯数字 0-9' }, { value: 'letters', label: '纯大写字母 A-Z' }, { value: 'mixed', label: '混合 0-9+A-Z' },
  ] } },
  { key: 'credential_exclude_ambiguous', name: '排除易混淆字符', type: 'switch', group: '身份', sort: 36, description: '剔除 0/O 与 1/I；字母统一大写、输入不区分大小写', default: true },
  { key: 'allow_negative', name: '允许负分', type: 'switch', group: '积分', sort: 40, description: '开：积分可为负（负分仍不能兑换）；关：余额不足时扣分被拒', default: true },
  { key: 'points_categories', name: '积分分类', type: 'json', group: '积分', sort: 41, description: '录入页分类下拉；color 取 ok/bad', default: { items: [
    { name: '奖励加分', color: 'ok' }, { name: '处罚扣分', color: 'bad' },
  ] }, options: { mode: 'dynamic' } },
  { key: 'common_reasons', name: '常用事由', type: 'json', group: '积分', sort: 42, description: '录入页一键选择的快捷事由；仍可自由填写', default: { items: ['首件合格', '良品奖励', '批量不良返工', '质量事故'] }, options: { mode: 'dynamic' } },
  { key: 'reward_kinds', name: '权益类型', type: 'multiselect', group: '兑换', sort: 50, description: '可勾选的权益类型；模板按需收窄', default: ['physical'], options: { options: [
    { value: 'physical', label: '实物礼品' }, { value: 'voucher', label: '券码' }, { value: 'entitlement', label: '资格权益' },
  ] } },
  { key: 'stock_enabled', name: '启用库存', type: 'switch', group: '兑换', sort: 51, description: '关：库存字段不显示、不校验不扣减（券码类场景）', default: true },
  { key: 'approval_enabled', name: '兑换需审核', type: 'switch', group: '兑换', sort: 52, description: '开：提交进待审核，管理员发放确认时扣减（工厂原始口径）；关：提交即直接扣减', default: true },
  { key: 'approval_timing', name: '审核时点', type: 'radio', group: '兑换', sort: 53, description: '仅 approval_enabled=true 时生效：人工发放确认或提交即系统审核', default: 'on_fulfill', options: { options: [
    { value: 'on_fulfill', label: '发放确认时（工厂原始口径）' }, { value: 'on_submit', label: '提交即系统审核（会员直兑留痕）' },
  ] } },
  { key: 'insufficient_policy', name: '积分不足策略', type: 'radio', group: '兑换', sort: 54, description: 'strict 拒绝确认不发实物；lenient 放行并写审计告警与待办红点', default: 'strict', options: { options: [
    { value: 'strict', label: 'strict 拒绝（推荐）' }, { value: 'lenient', label: 'lenient 超发并告警' },
  ] } },
  { key: 'allow_multi_quantity', name: '允许多件兑换', type: 'switch', group: '兑换', sort: 55, description: '关：兑换数量固定为 1', default: true },
  { key: 'member_session_hours', name: '成员登录有效期', type: 'number', group: '安全', sort: 60, description: '成员端 JWT 令牌有效期（小时），不使用服务端会话', default: 8, options: { min: 1, max: 168, precision: 0 } },
  { key: 'login_fail_threshold', name: '凭证失败锁定阈值', type: 'number', group: '安全', sort: 61, description: 'IP+凭证维度连续失败达到即锁定', default: 5, options: { min: 3, max: 20, precision: 0 } },
  { key: 'login_lock_minutes', name: '锁定时长', type: 'number', group: '安全', sort: 62, description: '锁定时长（分钟），落库重启不失效', default: 15, options: { min: 1, max: 1440, precision: 0 } },
  { key: 'allow_remember_credential', name: '允许记住凭证', type: 'switch', group: '安全', sort: 63, description: '成员端可记住查询码；公共设备场景保持关闭', default: false },
];

const BASE_CONFIGS = Object.fromEntries(CONFIG_DEFS.map((d) => [d.key, structuredClone(d.default)]));

export const BUILTIN_TEMPLATES = [
  { id: 'factory-quality', name: '工厂质量奖惩', desc: '车间质量奖惩与礼品兑换（原始需求口径，默认模板）', builtin: true,
    terms: { member: '员工', group: '部门', points: '质量积分', reward: '礼品', subtitle: '车间质量奖惩与礼品兑换' },
    configs: { member_login_mode: 'query_code', credential_mode: 'query_code', credential_length: 6, credential_charset: 'digits', credential_exclude_ambiguous: true, require_code_with_query: false, password_min_length: 8, allow_member_set_password: false, allow_negative: true, stock_enabled: true, approval_enabled: true, approval_timing: 'on_fulfill', insufficient_policy: 'strict', allow_multi_quantity: true, reward_kinds: ['physical'], member_session_hours: 8, login_fail_threshold: 5, login_lock_minutes: 15, allow_remember_credential: false } },
  { id: 'member-points', name: '会员积分', desc: '门店会员积分与权益兑换（会员号+密码登录，提交即直兑）', builtin: true,
    terms: { member: '会员', group: '门店', points: '积分', reward: '礼品/兑换券', subtitle: '会员积分与权益兑换' },
    configs: { member_login_mode: 'account_password', credential_mode: 'account_password', credential_length: 6, credential_charset: 'digits', credential_exclude_ambiguous: true, require_code_with_query: false, password_min_length: 8, allow_member_set_password: false, allow_negative: false, stock_enabled: true, approval_enabled: true, approval_timing: 'on_submit', insufficient_policy: 'strict', allow_multi_quantity: true, reward_kinds: ['physical', 'voucher'], member_session_hours: 8, login_fail_threshold: 5, login_lock_minutes: 15, allow_remember_credential: false } },
  { id: 'enterprise-welfare', name: '企业福利积分', desc: '员工激励与福利兑换（保留人工发放确认，权益可含资格类）', builtin: true,
    terms: { member: '员工', group: '部门', points: '福利积分', reward: '福利礼品', subtitle: '员工激励与福利兑换' },
    configs: { member_login_mode: 'employee_password', credential_mode: 'query_code', credential_length: 6, credential_charset: 'digits', credential_exclude_ambiguous: true, require_code_with_query: false, password_min_length: 8, allow_member_set_password: false, allow_negative: false, stock_enabled: true, approval_enabled: true, approval_timing: 'on_fulfill', insufficient_policy: 'strict', allow_multi_quantity: true, reward_kinds: ['physical', 'voucher', 'entitlement'], member_session_hours: 8, login_fail_threshold: 5, login_lock_minutes: 15, allow_remember_credential: false } },
];

// 固定种子随机，保证每次刷新数据形态一致（改数据请改 localStorage 或点「重置演示数据」）。
function rng(seed) {
  let s = seed;
  return () => { s = (s * 1103515245 + 12345) % 2147483648; return s / 2147483648; };
}

const NAMES = [
  ['陈志强', '冲压车间'], ['刘美玲', '冲压车间'], ['王建国', '冲压车间'], ['李秀英', '冲压车间'],
  ['张伟', '注塑车间'], ['赵敏', '注塑车间'], ['孙立军', '注塑车间'], ['周雅琴', '注塑车间'],
  ['吴海涛', '装配车间'], ['郑晓雪', '装配车间'], ['冯国庆', '装配车间'], ['蒋丽华', '装配车间'],
  ['韩明', '质检部'], ['杨帆', '质检部'], ['朱慧敏', '质检部'], ['徐文斌', '质检部'],
  ['何静', '仓储物流'], ['高鹏', '仓储物流'], ['林小雨', '仓储物流'], ['罗剑', '仓储物流'],
  ['马丽', '设备科'], ['胡兵', '设备科'], ['郭婷', '设备科'], ['梁超', '设备科'],
];

const REASONS_IN = ['首件合格', '良品奖励', '零缺陷批次', '工序自检到位', '主动上报隐患'];
const REASONS_OUT = ['批量不良返工', '质量事故', '首件超差', '漏检', '未按工艺卡执行'];

function pad(n) { return String(n).padStart(2, '0'); }
function iso(d) { return d.toISOString(); }
function daysAgo(n, hour, minute) {
  const d = new Date();
  d.setHours(hour, minute, 0, 0);
  d.setDate(d.getDate() - n);
  return d;
}

export function buildSeed() {
  const rand = rng(20261211);
  const members = NAMES.map(([name, group], i) => ({
    id: i + 1,
    code: 'W' + pad(i + 1).padStart(4, '0'),
    name,
    group_name: group,
    status: i === 22 ? 'disabled' : 'active',
    credential: String(120000 + i * 137).slice(0, 6),
    personal_token: 'PT' + String(100000 + i).split('').reverse().join('') + 'ABCD' + pad(i + 1),
    password: DEMO_PASS,
    created_at: iso(daysAgo(30 - i, 9, 0)),
  }));

  const ledger = [];
  let lid = 1;
  members.forEach((m, mi) => {
    const count = m.status === 'disabled' ? 4 : 3 + Math.floor(rand() * 7);
    for (let j = 0; j < count; j++) {
      const positive = rand() > 0.36;
      const delta = (positive ? 1 : -1) * (2 + Math.floor(rand() * 18));
      const day = Math.floor(rand() * 12);
      ledger.push({
        id: lid++, member_id: m.id, delta,
        category: positive ? '奖励加分' : '处罚扣分',
        reason: positive ? REASONS_IN[Math.floor(rand() * REASONS_IN.length)] : REASONS_OUT[Math.floor(rand() * REASONS_OUT.length)],
        source: 'admin_manual', operator_id: 1, operator_name: '王主管', ref_uri: '',
        occurred_at: iso(daysAgo(day, 8 + Math.floor(rand() * 9), Math.floor(rand() * 59))),
        created_at: iso(daysAgo(day, 8, 0)),
      });
    }
    // 两个典型负分成员：用于演示后台负分筛选与不可兑换
    if (mi === 5 || mi === 15) {
      ledger.push({ id: lid++, member_id: m.id, delta: -42, category: '处罚扣分', reason: '质量事故（批次召回）', source: 'admin_manual', operator_id: 1, operator_name: '王主管', ref_uri: '', occurred_at: iso(daysAgo(2, 10, 30)), created_at: iso(daysAgo(2, 10, 30)) });
    }
  });

  const rewards = [
    { id: 1, name: '保温杯 500ml', kind: 'physical', image: '', cost: 80, stock: 24, active: true, created_at: iso(daysAgo(20, 9, 0)) },
    { id: 2, name: '劳保手套（10 双）', kind: 'physical', image: '', cost: 30, stock: 60, active: true, created_at: iso(daysAgo(19, 9, 0)) },
    { id: 3, name: '超市购物卡 100 元', kind: 'voucher', image: '', cost: 120, stock: 8, active: true, created_at: iso(daysAgo(18, 9, 0)) },
    { id: 4, name: '带薪调休半天', kind: 'entitlement', image: '', cost: 200, stock: null, active: true, created_at: iso(daysAgo(17, 9, 0)) },
    { id: 5, name: '蓝牙耳机', kind: 'physical', image: '', cost: 260, stock: 3, active: true, created_at: iso(daysAgo(12, 9, 0)) },
    { id: 6, name: '班组团建基金 300 元', kind: 'voucher', image: '', cost: 300, stock: 5, active: true, created_at: iso(daysAgo(10, 9, 0)) },
    { id: 7, name: '定制工装外套', kind: 'physical', image: '', cost: 150, stock: 0, active: true, created_at: iso(daysAgo(9, 9, 0)) },
    { id: 8, name: '年度优秀员工评选资格', kind: 'entitlement', image: '', cost: 500, stock: null, active: false, created_at: iso(daysAgo(8, 9, 0)) },
  ];

  const redemptions = [
    { id: 1, member_id: 1, member_name: '陈志强', member_code: 'W0001', member_balance: 96, reward_id: 1, reward_name: '保温杯 500ml', cost_snapshot: 80, quantity: 1, total_cost: 80, status: 'pending', applicant_remark: '周五下班前领取', decided_by: 0, decided_by_name: '', decided_at: null, fulfilled_at: null, decision_remark: '', created_at: iso(daysAgo(1, 15, 12)) },
    { id: 2, member_id: 5, member_name: '张伟', member_code: 'W0005', member_balance: 74, reward_id: 2, reward_name: '劳保手套（10 双）', cost_snapshot: 30, quantity: 2, total_cost: 60, status: 'pending', applicant_remark: '', decided_by: 0, decided_by_name: '', decided_at: null, fulfilled_at: null, decision_remark: '', created_at: iso(daysAgo(1, 11, 40)) },
    { id: 3, member_id: 9, member_name: '吴海涛', member_code: 'W0009', member_balance: 132, reward_id: 3, reward_name: '超市购物卡 100 元', cost_snapshot: 120, quantity: 1, total_cost: 120, status: 'pending', applicant_remark: '代领人：吴海涛妻子', decided_by: 0, decided_by_name: '', decided_at: null, fulfilled_at: null, decision_remark: '', created_at: iso(daysAgo(0, 9, 20)) },
    { id: 4, member_id: 13, member_name: '韩明', member_code: 'W0013', member_balance: 88, reward_id: 1, reward_name: '保温杯 500ml', cost_snapshot: 80, quantity: 1, total_cost: 80, status: 'pending', applicant_remark: '', decided_by: 0, decided_by_name: '', decided_at: null, fulfilled_at: null, decision_remark: '', created_at: iso(daysAgo(0, 10, 5)) },
    { id: 5, member_id: 3, member_name: '王建国', member_code: 'W0003', member_balance: 210, reward_id: 4, reward_name: '带薪调休半天', cost_snapshot: 200, quantity: 1, total_cost: 200, status: 'approved', applicant_remark: '下周三使用', decided_by: 1, decided_by_name: 'admin', decided_at: iso(daysAgo(3, 16, 20)), fulfilled_at: iso(daysAgo(3, 16, 20)), decision_remark: '', created_at: iso(daysAgo(4, 9, 30)) },
    { id: 6, member_id: 7, member_name: '孙立军', member_code: 'W0007', member_balance: 46, reward_id: 2, reward_name: '劳保手套（10 双）', cost_snapshot: 30, quantity: 1, total_cost: 30, status: 'approved', applicant_remark: '', decided_by: 1, decided_by_name: 'admin', decided_at: iso(daysAgo(5, 14, 10)), fulfilled_at: iso(daysAgo(5, 14, 10)), decision_remark: '', created_at: iso(daysAgo(6, 8, 50)) },
    { id: 7, member_id: 11, member_name: '冯国庆', member_code: 'W0011', member_balance: 18, reward_id: 3, reward_name: '超市购物卡 100 元', cost_snapshot: 120, quantity: 1, total_cost: 120, status: 'rejected', applicant_remark: '', decided_by: 1, decided_by_name: 'admin', decided_at: iso(daysAgo(2, 9, 15)), fulfilled_at: null, decision_remark: '积分不足 120，请先累积或改选 30 分档礼品', created_at: iso(daysAgo(2, 8, 40)) },
    { id: 8, member_id: 6, member_name: '赵敏', member_code: 'W0006', member_balance: 8, reward_id: 1, reward_name: '保温杯 500ml', cost_snapshot: 80, quantity: 1, total_cost: 80, status: 'rejected', applicant_remark: '', decided_by: 1, decided_by_name: 'admin', decided_at: iso(daysAgo(4, 10, 0)), fulfilled_at: null, decision_remark: '本人未到场领取，请到办公室核实', created_at: iso(daysAgo(4, 9, 10)) },
  ];

  // 已通过的兑换补上流水，保证余额=流水聚合自洽。
  redemptions.filter((r) => r.status === 'approved').forEach((r) => {
    ledger.push({
      id: lid++, member_id: r.member_id, delta: -r.total_cost, category: 'redeem',
      reason: '兑换 ' + r.reward_name + ' ×' + r.quantity, source: 'redeem', operator_id: 1,
      operator_name: 'admin', redemption_id: r.id, occurred_at: r.decided_at, created_at: r.decided_at,
    });
  });

  // 期初积分：把每位成员余额校准到设计值，让兑换单快照、余额与流水三者自洽；
  // 只保留 3 位负分成员用于演示负分筛选与「负分不可兑换」。
  const TARGETS = [96, 72, 210, 58, 74, 8, 46, 64, 132, 58, 18, 64, 88, 44, 126, 52, -7, 34, 26, -12, 44, 118, -25, 30];
  members.forEach((m, mi) => {
    const sum = ledger.filter((l) => l.member_id === m.id).reduce((s, l) => s + l.delta, 0);
    const diff = (TARGETS[mi] || 0) - sum;
    if (!diff) return;
    ledger.push({
      id: lid++, member_id: m.id, delta: diff,
      category: diff > 0 ? '奖励加分' : '处罚扣分',
      reason: '期初积分导入', source: 'admin_manual', operator_id: 1, operator_name: 'admin',
      occurred_at: iso(daysAgo(21, 9, 0)), created_at: iso(daysAgo(21, 9, 0)),
    });
  });

  const users = [
    { id: 1, username: 'admin', name: '王主管', role: 'super', perms: ['*'], status: 'active', password: DEMO_PASS, security_question: '', security_answer: '', last_login_at: iso(daysAgo(0, 8, 42)), created_at: iso(daysAgo(40, 9, 0)) },
    { id: 2, username: 'zhangyun', name: '张云（行政）', role: 'admin', perms: ['member.view', 'member.edit', 'ledger.write', 'redemption.review', 'reward.manage'], status: 'active', password: DEMO_PASS, security_question: '', security_answer: '', last_login_at: iso(daysAgo(1, 17, 25)), created_at: iso(daysAgo(26, 9, 0)) },
    { id: 3, username: 'liuqiang', name: '刘强（品质）', role: 'admin', perms: ['member.view', 'ledger.write', 'redemption.review'], status: 'disabled', password: DEMO_PASS, security_question: '', security_answer: '', last_login_at: iso(daysAgo(12, 10, 8)), created_at: iso(daysAgo(25, 9, 0)) },
  ];

  const backups = [
    { name: 'pointshub-2026-12-13-0300.zip', size: 2_412_880, created_at: iso(daysAgo(0, 3, 0)) },
    { name: 'pointshub-2026-12-12-0300.zip', size: 2_286_104, created_at: iso(daysAgo(1, 3, 0)) },
    { name: 'pointshub-2026-12-11-0300.zip', size: 2_105_336, created_at: iso(daysAgo(2, 3, 0)) },
  ];

  // 按发生时间重排并重编 id：最近流水才会是真实最近发生的事（期初导入排到最早）。
  ledger.sort((a, b) => new Date(a.occurred_at) - new Date(b.occurred_at));
  ledger.forEach((l, i) => { l.id = i + 1; });
  lid = ledger.length + 1;

  return {
    members, ledger, rewards, redemptions, users, backups,
    configs: structuredClone(BASE_CONFIGS),
    customTemplates: [],
    settings: { auto_backup: true, backup_interval_hours: 24, backup_dir: 'data/backups' },
    systemConfigs: {
      site_name: '积分管家', admin_session_hours: 12, admin_password_min_length: 10, log_level: 'info',
      lang_preset: 'general', terms: structuredClone(TERMS),
    },
    seq: { member: members.length + 1, ledger: lid, reward: 9, redemption: 9, user: 4 },
  };
}

export function balanceOf(db, memberId) {
  return db.ledger.filter((l) => l.member_id === memberId).reduce((s, l) => s + l.delta, 0);
}

export function memberView(db, m) {
  return { id: m.id, code: m.code, name: m.name, group_name: m.group_name, status: m.status, balance: balanceOf(db, m.id), created_at: m.created_at };
}
