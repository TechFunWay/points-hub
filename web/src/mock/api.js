// Mock 接口层：按真实后端的路径、入参与返回结构模拟，前端页面不需要为演示改代码。
// 真实后端就绪后删除本目录，并把 src/api.js 的 USE_MOCK 分支去掉即可。
import { loadDb, saveDb } from './db.js';
import { balanceOf, memberView, CONFIG_DEFS, BUILTIN_TEMPLATES, DEMO_PASS } from './seed.js';

const ADMIN_PREFIX = 'mock.admin.';
const MEMBER_PREFIX = 'mock.member.';

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const ok = (data) => ({ status: 200, body: { code: 0, data } });
const fail = (status, message) => ({ status, body: { code: status, message } });

// ---------- 图形验证码（mock 内存实现，真实后端应落缓存并一次性消费） ----------
const CAPTCHAS = new Map();
const CAPTCHA_CHARS = '23456789ABCDEFGHJKLMNPQRSTUVWXYZ';

function captchaImage(code) {
  const cols = ['#312e81', '#4f46e5', '#0f766e', '#b45309'];
  const chars = code.split('').map((c, i) => {
    const x = 16 + i * 25;
    const rot = -16 + Math.floor(Math.random() * 32);
    return `<text x="${x}" y="31" font-family="ui-monospace,Menlo,monospace" font-size="24" font-weight="800" fill="${cols[i % cols.length]}" transform="rotate(${rot} ${x} 24)">${c}</text>`;
  }).join('');
  let noise = '';
  for (let i = 0; i < 5; i++) {
    noise += `<path d="M${Math.random() * 120} ${Math.random() * 44} Q${Math.random() * 120} ${Math.random() * 44} ${Math.random() * 120} ${Math.random() * 44}" stroke="${cols[i % cols.length]}" stroke-opacity=".28" stroke-width="1.1" fill="none"/>`;
  }
  for (let i = 0; i < 26; i++) {
    noise += `<circle cx="${Math.random() * 120}" cy="${Math.random() * 44}" r="${Math.random() * 1.3}" fill="${cols[i % cols.length]}" opacity=".35"/>`;
  }
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="44" viewBox="0 0 120 44"><rect width="120" height="44" rx="10" fill="#eef2ff"/>${noise}${chars}</svg>`;
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);
}

function issueCaptcha() {
  const id = 'cap_' + Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
  let code = '';
  for (let i = 0; i < 4; i++) code += CAPTCHA_CHARS[Math.floor(Math.random() * CAPTCHA_CHARS.length)];
  CAPTCHAS.set(id, { code, exp: Date.now() + 5 * 60 * 1000 });
  if (CAPTCHAS.size > 200) {
    for (const [k, v] of CAPTCHAS) if (v.exp < Date.now()) CAPTCHAS.delete(k);
  }
  if (typeof window !== 'undefined') window.__phCaptchaAnswer = code; // 仅 mock：供自动化验收读取
  return { id, image: captchaImage(code) };
}

function checkCaptcha(id, code) {
  const rec = CAPTCHAS.get(String(id || ''));
  if (rec) CAPTCHAS.delete(String(id || '')); // 一次性，错误也作废
  if (!rec || rec.exp < Date.now()) return '验证码已过期，请换一张';
  if (!code || String(code).trim().toUpperCase() !== rec.code) return '验证码不正确';
  return '';
}

// 图形验证码开关（系统配置 login_captcha_required）：与真实后端同一口径，
// 关掉后所有表单登录入口都不再校验验证码；默认开启，读不到配置也按开启处理。
function captchaEnabled(db) {
  const sc = (db && db.systemConfigs) || {};
  return sc.login_captcha_required !== false && sc.login_captcha_required !== 'false';
}

const PERM_DEFS = [
  { key: 'member.view', name: '查看成员与流水' },
  { key: 'member.edit', name: '新增/停用/导入成员' },
  { key: 'ledger.write', name: '录入奖惩积分' },
  { key: 'redemption.review', name: '审核与发放兑换' },
  { key: 'reward.manage', name: '维护权益与库存' },
  { key: 'config.edit', name: '修改业务配置与模板' },
  { key: 'system.manage', name: '管理员与数据库迁移' },
];

function tokenOf(key) {
  try { return localStorage.getItem(key) || ''; } catch (e) { return ''; }
}

function adminOf() {
  const t = tokenOf('ph.admin.token');
  if (!t.startsWith(ADMIN_PREFIX)) return null;
  const username = t.slice(ADMIN_PREFIX.length);
  const db = loadDb();
  return db.users.find((u) => u.username === username && u.status === 'active') || null;
}

function memberOf() {
  const t = tokenOf('ph.member.token');
  if (!t.startsWith(MEMBER_PREFIX)) return null;
  const id = Number(t.slice(MEMBER_PREFIX.length));
  const db = loadDb();
  const m = db.members.find((x) => x.id === id && x.status === 'active');
  return m || null;
}

function pageOf(items, q, defSize = 20) {
  const page = Math.max(1, Number(q.get('page') || 1));
  const size = Math.max(1, Number(q.get('size') || defSize));
  return { items: items.slice((page - 1) * size, page * size), total: items.length, page, size };
}

function nowISO() { return new Date().toISOString(); }
// mock 层可能直接拿到 Vue 的响应式代理，structuredClone 会失败，用 JSON 深拷贝。
function clonePlain(v) { return JSON.parse(JSON.stringify(v)); }

function newCredential(db) {
  const len = Number(db.configs.credential_length) || 6;
  const charset = db.configs.credential_charset || 'digits';
  const pool = charset === 'letters' ? 'ABCDEFGHJKLMNPQRSTUVWXYZ' : charset === 'mixed' ? 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789' : '23456789';
  const exists = new Set(db.members.map((m) => m.credential));
  for (let i = 0; i < 200; i++) {
    let s = '';
    for (let j = 0; j < len; j++) s += pool[Math.floor(Math.random() * pool.length)];
    if (!exists.has(s)) return s;
  }
  return String(Date.now()).slice(-len);
}

function newToken() {
  return 'PT' + Math.random().toString(36).slice(2, 10).toUpperCase() + Math.random().toString(36).slice(2, 10).toUpperCase();
}

function configView(db) {
  return CONFIG_DEFS.map((d) => ({
    key: d.key, name: d.name, type: d.type, group: d.group, sort: d.sort,
    description: d.description, options: d.options, value: db.configs[d.key],
  })).sort((a, b) => a.sort - b.sort);
}

// 管理员对外视图：绝不带密码与安全答案。
function userView(u) {
  return {
    id: u.id, username: u.username, name: u.name, role: u.role, perms: u.perms, status: u.status,
    last_login_at: u.last_login_at, created_at: u.created_at,
    has_security_question: !!(u.security_question && u.security_answer),
    security_question: u.security_question || '',
    security_questions: Array.isArray(u.security_questions) ? u.security_questions.map((x) => x.question) : (u.security_question ? [u.security_question] : []),
    security_question_count: Array.isArray(u.security_questions) ? u.security_questions.length : (u.security_question ? 1 : 0),
  };
}

function templateView(db) {
  const mode = db.configs.credential_mode;
  const loginMode = db.configs.member_login_mode || 'account_password';
  const curMember = (db.configs.terms || {}).member;
  const curPoints = (db.configs.terms || {}).points;
  return [...BUILTIN_TEMPLATES, ...db.customTemplates].map((t) => ({
    id: t.id, name: t.name, desc: t.desc, terms: t.terms, configs: t.configs, builtin: !!t.builtin,
    active: t.configs.credential_mode === mode && (t.configs.member_login_mode || 'account_password') === loginMode && t.terms.member === curMember && t.terms.points === curPoints,
  }));
}

function tableCounts(db) {
  return [
    { name: 'pointshub_members', owner: '应用', rows: db.members.length, action: '复制表结构与数据', blocker: '' },
    { name: 'pointshub_ledger', owner: '应用', rows: db.ledger.length, action: '复制表结构与数据', blocker: '' },
    { name: 'pointshub_rewards', owner: '应用', rows: db.rewards.length, action: '复制表结构与数据', blocker: '' },
    { name: 'pointshub_redemptions', owner: '应用', rows: db.redemptions.length, action: '复制表结构与数据', blocker: '' },
    { name: 'business_configs', owner: '底座', rows: CONFIG_DEFS.length, action: '复制表结构与数据', blocker: '' },
    { name: 'users', owner: '底座', rows: db.users.length, action: '复制表结构与数据', blocker: '' },
    { name: 'system_configs', owner: '底座', rows: 6, action: '复制表结构与数据', blocker: '' },
  ];
}

function applyRedemption(db, r, actor) {
  if (r.status !== 'pending') return { error: '该兑换单已处理，请刷新查看' };
  const m = db.members.find((x) => x.id === r.member_id);
  if (!m || m.status !== 'active') return { error: '成员已停用或不存在' };
  const rw = db.rewards.find((x) => x.id === r.reward_id);
  if (!rw || !rw.active) return { error: '权益已下架或不存在' };
  const strict = db.configs.insufficient_policy === 'strict';
  // 提交时已冻结的订单不再重复扣分，通过即把冻结流水转正。
  const freeze = db.ledger.find((l) => l.redemption_id === r.id && l.source === 'redeem_freeze');
  if (strict && !freeze && balanceOf(db, m.id) < r.total_cost) return { error: '成员当前积分不足，先别发实物' };
  if (strict && rw.stock != null && rw.stock < r.quantity) return { error: '库存不足' };
  r.status = 'approved';
  r.member_balance = balanceOf(db, m.id);
  r.decided_by = actor.id;
  r.decided_by_name = actor.username;
  r.decided_at = nowISO();
  r.fulfilled_at = r.decided_at;
  if (freeze) {
    freeze.source = 'redeem';
    freeze.reason = '兑换 ' + r.reward_name + ' ×' + r.quantity;
    freeze.operator_id = actor.id;
    freeze.operator_name = actor.username;
  } else {
    db.ledger.push({
      id: db.seq.ledger++, member_id: m.id, delta: -r.total_cost, category: 'redeem',
      reason: '兑换 ' + r.reward_name + ' ×' + r.quantity, source: 'redeem',
      operator_id: actor.id, operator_name: actor.username, redemption_id: r.id,
      occurred_at: r.decided_at, created_at: r.decided_at,
    });
  }
  if (rw.stock != null) rw.stock = Math.max(0, rw.stock - r.quantity);
  return { ok: true };
}

function parseCSV(text) {
  const rows = [];
  text.replace(/^\uFEFF/, '').split(/\r?\n/).forEach((line, i) => {
    if (!line.trim()) return;
    const cells = line.split(',').map((c) => c.trim().replace(/^"|"$/g, ''));
    rows.push({ line: i + 1, cells });
  });
  return rows;
}

async function fileToDataURL(file) {
  return new Promise((resolve) => {
    const fr = new FileReader();
    fr.onload = () => resolve(String(fr.result || ''));
    fr.onerror = () => resolve('');
    fr.readAsDataURL(file);
  });
}

export async function mockRequest(path, { method = 'GET', body, admin = false, member = false, form } = {}) {
  await sleep(80 + Math.random() * 120);
  const db = loadDb();
  const [rawPath, search] = String(path).split('?');
  // 备份恢复页走应用管理代理路径；mock 内部仍用底座同款 /backups 契约。
  const p = rawPath.startsWith('/pointshub/admin/backups') ? rawPath.replace('/pointshub/admin/backups', '/backups') : rawPath;
  // 备份与恢复仅超级管理员可用（mock 与真实后端同一口径）。
  const backupOnlySuper = () => {
    const a = adminOf();
    return !!a && a.role === 'super';
  };
  // 备份目录设置（mock）：真实后端是 /pointshub/admin/backup-dir。
  if (rawPath === '/pointshub/admin/backup-dir') {
    if (!backupOnlySuper()) return fail(403, '只有超级管理员可以使用备份与恢复功能');
    const cur = () => db.settings.backup_dir || 'data/backups';
    const view = () => ({ dir: cur(), default_dir: 'data/backups', is_custom: cur() !== 'data/backups', fnos: false, candidates: [{ path: 'data/backups', label: '默认目录（数据目录下的 backups/）', kind: 'default' }], hint: '演示环境：切换仅影响显示。' });
    if (method === 'GET') return ok(view());
    if (method === 'PUT') {
      const v = String((body || {}).path || '').trim();
      db.settings.backup_dir = v || 'data/backups';
      saveDb();
      return ok(view());
    }
    return fail(405, '不支持的请求');
  }
  const url = new URLSearchParams(search || '');
  const me = member ? memberOf() : null;
  const actor = admin ? adminOf() : null;
  if (rawPath.startsWith('/pointshub/admin/backups') && !backupOnlySuper()) return fail(403, '只有超级管理员可以使用备份与恢复功能');
  if (member && !me) return fail(401, '请先查询身份');
  if (admin && !actor) return fail(401, '请先登录后台');

  // ---------- 验证码 ----------
  if (p === '/pointshub/captcha' && method === 'GET') return ok(issueCaptcha());

  // ---------- 登录 ----------
  if (p === '/pointshub/auth/login' && method === 'POST') {
    if (captchaEnabled(db)) {
      const bad = checkCaptcha((body || {}).captcha_id, (body || {}).captcha_code);
      if (bad) return fail(422, bad);
    }
    const account = String((body || {}).account || '').trim();
    const password = String((body || {}).password || '');
    const user = db.users.find((u) => u.username === account);
    if (user) {
      if (user.status !== 'active') return fail(403, '账号已停用，请联系超管');
      if (password !== (user.password || DEMO_PASS)) return fail(401, '账号或密码错误');
      user.last_login_at = nowISO(); saveDb();
      return ok({ kind: 'admin', token: ADMIN_PREFIX + user.username, name: user.name, role: user.role, redirect: '/a/overview' });
    }
    const m = db.members.find((x) => x.code === account && x.status === 'active');
    if (m && (password === m.password || password === m.credential)) {
      if ((db.configs.member_login_mode || 'account_password') === 'query_code') return fail(403, '当前使用查询码登录，请从查询页进入');
      return ok({ kind: 'member', token: MEMBER_PREFIX + m.id, name: m.name, role: 'member', redirect: '/m' });
    }
    return fail(401, '账号或密码错误');
  }
  if (p === '/auth/login' && method === 'POST') {
    if (captchaEnabled(db)) {
      const bad = checkCaptcha((body || {}).captcha_id, (body || {}).captcha_code);
      if (bad) return fail(422, bad);
    }
    const username = String((body || {}).username || '').trim();
    const password = String((body || {}).password || '');
    const user = db.users.find((u) => u.username === username);
    if (!user || user.status !== 'active' || password !== (user.password || DEMO_PASS)) return fail(401, '账号或密码错误');
    user.last_login_at = nowISO(); saveDb();
    return ok({ token: ADMIN_PREFIX + user.username, name: user.name, role: user.role });
  }
  if (p === '/pointshub/member/login' && method === 'POST') {
    const b = body || {};
    // 扫码令牌是持有凭证，不要求图形验证码（与真实后端同一口径）。
    if (!b.token && captchaEnabled(db)) {
      const bad = checkCaptcha(b.captcha_id, b.captcha_code);
      if (bad) return fail(422, bad);
    }
    const loginMode = db.configs.member_login_mode || 'account_password';
    const credMode = db.configs.credential_mode || 'query_code';
    let m = null;
    if (b.token) {
      // 个人码扫即识别只在「个人唯一码」入口方式下生效（与真实后端同一口径）。
      if (credMode !== 'personal_qrcode') return fail(403, '当前未启用个人码直接进入，请使用查询码或账号登录');
      m = db.members.find((x) => x.personal_token === String(b.token).trim().toUpperCase() && x.status === 'active');
    } else if (b.query_code) {
      if (loginMode !== 'query_code') return fail(403, '当前未启用查询码登录，请使用管理员配置的登录方式');
      m = db.members.find((x) => x.credential === String(b.query_code).trim().toUpperCase() && x.status === 'active');
    } else if (b.code && b.password) {
      if (loginMode === 'query_code') return fail(403, '当前使用查询码登录，请从查询页进入');
      m = db.members.find((x) => x.code === String(b.code).trim() && x.status === 'active' && b.password === x.password);
    }
    if (!m) return fail(401, '查询码无效或成员已停用');
    return ok({ token: MEMBER_PREFIX + m.id, member: memberView(db, m) });
  }

  // ---------- 公开 ----------
  if (p === '/pointshub/public/template') {
    return ok({
      member_login_mode: db.configs.member_login_mode || 'account_password',
      credential_mode: db.configs.credential_mode,
      credential_length: db.configs.credential_length,
      require_code_with_query: !!db.configs.require_code_with_query,
      terms: (db.systemConfigs && db.systemConfigs.terms) || db.configs.terms,
      remember_enabled: !!db.configs.allow_remember_credential,
      login_captcha_required: captchaEnabled(db),
    });
  }

  // ---------- 成员端 ----------
  if (p === '/pointshub/me') return ok(memberView(db, me));
  if (p === '/pointshub/me/ledger') {
    let rows = db.ledger.filter((l) => l.member_id === me.id);
    const type = url.get('type');
    if (type === 'reward') rows = rows.filter((l) => l.delta > 0);
    if (type === 'penalty') rows = rows.filter((l) => l.delta < 0 && l.category !== 'redeem');
    if (type === 'redeem') rows = rows.filter((l) => l.category === 'redeem');
    rows.sort((a, b) => b.id - a.id);
    return ok(pageOf(rows, url, 20));
  }
  if (p === '/pointshub/me/rewards') {
    const balance = balanceOf(db, me.id);
    const items = db.rewards.filter((r) => r.active).sort((a, b) => a.cost - b.cost || b.id - a.id).map((r) => ({
      id: r.id, name: r.name, kind: r.kind, image: r.image, cost: r.cost, stock: r.stock,
      can_redeem: balance >= r.cost && (r.stock == null || r.stock > 0),
    }));
    return ok({ items, balance });
  }
  if (p === '/pointshub/me/redemptions' && method === 'GET') {
    const rows = db.redemptions.filter((r) => r.member_id === me.id).sort((a, b) => b.id - a.id);
    return ok({ items: rows, total: rows.length, allowed_kinds: db.configs.reward_kinds || ['physical'] });
  }
  if (p === '/pointshub/me/redemptions' && method === 'POST') {
    const b = body || {};
    const rw = db.rewards.find((r) => r.id === Number(b.reward_id));
    if (!rw || !rw.active) return fail(400, '权益不存在或已下架');
    const qty = Math.max(1, Number(b.quantity) || 1);
    if (qty > 1 && !db.configs.allow_multi_quantity) return fail(400, '当前配置不允许一次兑换多件');
    const total = rw.cost * qty;
    const balance = balanceOf(db, me.id);
    if (balance < total && db.configs.insufficient_policy === 'strict') return fail(422, '可用积分不足，不能提交兑换');
    if (rw.stock != null && rw.stock < qty) return fail(422, '库存不足');
    const row = {
      id: db.seq.redemption++, member_id: me.id, member_name: me.name, member_code: me.code, member_balance: balance,
      reward_id: rw.id, reward_name: rw.name, cost_snapshot: rw.cost, quantity: qty, total_cost: total,
      status: 'pending', applicant_remark: String(b.remark || '').trim(), decided_by: 0, decided_by_name: '',
      decided_at: null, fulfilled_at: null, decision_remark: '', created_at: nowISO(),
    };
    db.redemptions.push(row);
    const direct = !db.configs.approval_enabled || db.configs.approval_timing === 'on_submit';
    if (direct) {
      applyRedemption(db, row, { id: 0, username: '系统审核' });
    } else {
      // 待审场景提交即冻结积分，避免余额不变反复兑换。
      db.ledger.push({
        id: db.seq.ledger++, member_id: me.id, delta: -total, category: 'redeem',
        reason: '兑换 ' + rw.name + ' ×' + qty, source: 'redeem_freeze',
        operator_id: 0, operator_name: '成员提交', redemption_id: row.id,
        occurred_at: nowISO(), created_at: nowISO(),
      });
    }
    saveDb();
    return ok(row);
  }
  if (p === '/pointshub/me/code') {
    const origin = window.location.origin + window.location.pathname;
    return ok({ credential: me.credential, url: origin + '#/s/' + me.personal_token, mode: db.configs.credential_mode });
  }

  // ---------- 管理端：成员 ----------
  if (p === '/pointshub/admin/members' && method === 'GET') {
    let rows = [...db.members];
    const kw = String(url.get('q') || '').trim();
    if (kw) rows = rows.filter((m) => m.code.includes(kw) || m.name.includes(kw) || (m.group_name || '').includes(kw));
    if (url.get('status') === 'active' || url.get('status') === 'disabled') rows = rows.filter((m) => m.status === url.get('status'));
    if (url.get('negative') === '1') rows = rows.filter((m) => balanceOf(db, m.id) < 0);
    rows.sort((a, b) => b.id - a.id);
    const pg = pageOf(rows, url, 20);
    return ok({ ...pg, items: pg.items.map((m) => memberView(db, m)) });
  }
  if (p === '/pointshub/admin/members' && method === 'POST') {
    const b = body || {};
    const code = String(b.code || '').trim();
    const name = String(b.name || '').trim();
    if (!code || !name) return fail(400, '编号与姓名不能为空');
    if (db.members.some((m) => m.code === code)) return fail(400, '编号已存在，不会覆盖');
    const m = { id: db.seq.member++, code, name, group_name: String(b.group_name || '').trim(), status: 'active', credential: newCredential(db), personal_token: newToken(), password: DEMO_PASS, created_at: nowISO() };
    db.members.push(m); saveDb();
    return ok({ ...memberView(db, m), credential: m.credential, personal_token: m.personal_token });
  }
  if (p === '/pointshub/admin/members/import' && method === 'POST') {
    const file = form && form.get('file');
    if (!file) return fail(400, '请上传 CSV 文件（列：编号,姓名,部门）');
    const text = await file.text();
    const rows = parseCSV(text);
    if (!rows.length) return fail(400, '文件没有有效数据行');
    const header = rows[0].cells.map((c) => c.replace(/\s/g, ''));
    const idx = { code: -1, name: -1, group: -1 };
    header.forEach((h, i) => {
      if (['编号', '工号', 'code', '员工编号'].includes(h)) idx.code = i;
      if (['姓名', '名字', 'name'].includes(h)) idx.name = i;
      if (['部门', '分组', 'group', 'group_name'].includes(h)) idx.group = i;
    });
    const plain = idx.code < 0 && idx.name < 0;
    if (plain) { idx.code = 0; idx.name = 1; idx.group = 2; }
    const errors = [];
    let success = 0;
    rows.slice(1).forEach((row) => {
      const code = (row.cells[idx.code] || '').trim();
      const name = (row.cells[idx.name] || '').trim();
      if (!code || !name) { errors.push({ line: row.line, message: '编号或姓名为空' }); return; }
      if (db.members.some((m) => m.code === code)) { errors.push({ line: row.line, message: '编号 ' + code + ' 已存在，已跳过' }); return; }
      db.members.push({ id: db.seq.member++, code, name, group_name: (row.cells[idx.group] || '').trim(), status: 'active', credential: newCredential(db), personal_token: newToken(), password: DEMO_PASS, created_at: nowISO() });
      success++;
    });
    saveDb();
    return ok({ success, failed: errors.length, errors: errors.slice(0, 50) });
  }
  let mt = p.match(/^\/pointshub\/admin\/members\/(\d+)$/);
  if (mt && method === 'PATCH') {
    const m = db.members.find((x) => x.id === Number(mt[1]));
    if (!m) return fail(404, '成员不存在');
    const b = body || {};
    if (b.name) m.name = String(b.name).trim();
    if (b.group_name != null) m.group_name = String(b.group_name).trim();
    if (b.status === 'active' || b.status === 'disabled') m.status = b.status;
    saveDb();
    return ok(memberView(db, m));
  }
  mt = p.match(/^\/pointshub\/admin\/members\/(\d+)\/reset-credential$/);
  if (mt && method === 'POST') {
    const m = db.members.find((x) => x.id === Number(mt[1]));
    if (!m) return fail(404, '成员不存在');
    m.credential = newCredential(db); m.personal_token = newToken(); saveDb();
    return ok({ credential: m.credential, personal_token: m.personal_token });
  }
  mt = p.match(/^\/pointshub\/admin\/members\/(\d+)\/password$/);
  if (mt && method === 'POST') {
    const m = db.members.find((x) => x.id === Number(mt[1]));
    if (!m) return fail(404, '成员不存在');
    const pw = String((body || {}).password || '');
    const min = Math.max(6, Number(db.configs.password_min_length) || 8);
    if (pw.length < min) return fail(400, '密码至少 ' + min + ' 位');
    m.password = pw; saveDb();
    return ok({ ok: true });
  }
  mt = p.match(/^\/pointshub\/admin\/members\/(\d+)\/ledger$/);
  if (mt && method === 'GET') {
    const id = Number(mt[1]);
    const rows = db.ledger.filter((l) => l.member_id === id).sort((a, b) => b.id - a.id);
    return ok(pageOf(rows, url, 50));
  }
  mt = p.match(/^\/pointshub\/admin\/members\/(\d+)\/qrcode$/);
  if (mt) {
    const m = db.members.find((x) => x.id === Number(mt[1]));
    if (!m) return fail(404, '成员不存在');
    const origin = window.location.origin + window.location.pathname;
    return ok({ id: m.id, code: m.code, name: m.name, group_name: m.group_name, status: m.status, credential: m.credential, url: origin + '#/s/' + m.personal_token });
  }
  // ---------- 系统配置（只管系统本身，业务规则在业务配置） ----------
  if (p === '/pointshub/admin/system-configs') {
    db.systemConfigs = db.systemConfigs || { site_name: '积分管家', admin_session_hours: 12, admin_password_min_length: 6, log_level: 'info', login_captcha_required: true };
    if (!db.systemConfigs.terms) db.systemConfigs.terms = clonePlain(db.configs.terms);
    if (method === 'GET') return ok({ ...db.systemConfigs });
    if (method === 'PUT') {
      const items = (body && body.items) || [];
      items.forEach((it) => {
        if (!it || !it.key) return;
        if (it.key === 'terms') {
          // 语言包是唯一展示来源：系统配置写一份，业务配置同步镜像，成员端与模板都读同一份。
          const t = it.value || {};
          db.systemConfigs.terms = {
            member: String(t.member || '').trim() || '成员',
            group: String(t.group || '').trim() || '分组',
            points: String(t.points || '').trim() || '积分',
            reward: String(t.reward || '').trim() || '礼品',
            subtitle: String(t.subtitle || '').trim() || '成员积分与礼品兑换',
          };
          db.configs.terms = clonePlain(db.systemConfigs.terms);
          return;
        }
        db.systemConfigs[it.key] = it.value;
      });
      saveDb();
      return ok({ ...db.systemConfigs });
    }
  }
  if (p === '/pointshub/admin/entry-code') {
    if ((db.configs.credential_mode || 'query_code') !== 'query_code') {
      return fail(403, '当前「轻入口方式」不是统一码+查询码，未发放统一入口码');
    }
    return ok({ url: window.location.origin + window.location.pathname + '#/q', mode: db.configs.credential_mode, terms: db.systemConfigs.terms || db.configs.terms });
  }

  // ---------- 管理端：积分 ----------
  if (p === '/pointshub/admin/ledger' && method === 'POST') {
    const b = body || {};
    const m = db.members.find((x) => x.id === Number(b.member_id));
    if (!m) return fail(404, '成员不存在');
    if (m.status !== 'active') return fail(403, '成员已停用，不能录入积分');
    const amount = Number(b.amount);
    if (!amount || amount < 1 || amount > 100000) return fail(400, '请选择成员并填入 1-100000 的分值');
    const delta = b.reward ? amount : -amount;
    if (delta < 0 && !db.configs.allow_negative && balanceOf(db, m.id) + delta < 0) {
      return fail(422, '该成员余额不足，且当前配置不允许扣成负分');
    }
    const row = {
      id: db.seq.ledger++, member_id: m.id, delta,
      category: String(b.category || '').trim() || (b.reward ? '奖励加分' : '处罚扣分'),
      reason: String(b.reason || '').trim(), source: 'admin_manual',
      operator_id: actor.id, operator_name: actor.username, occurred_at: nowISO(), created_at: nowISO(),
    };
    db.ledger.push(row); saveDb();
    return ok({ row, balance: balanceOf(db, m.id) });
  }
  if (p === '/pointshub/admin/ledger/scan' && method === 'POST') {
    const b = body || {};
    let m = null;
    if (b.token) m = db.members.find((x) => x.personal_token === String(b.token).toUpperCase() && x.status === 'active');
    else if (b.query_code) m = db.members.find((x) => x.credential === String(b.query_code).toUpperCase() && x.status === 'active');
    if (!m) return fail(404, '未找到对应成员或已停用');
    return ok(memberView(db, m));
  }
  if (p === '/pointshub/admin/ledger' && method === 'GET') {
    let rows = db.ledger.map((l) => {
      const blocked = l.redemption_id != null || String(l.source || '').toLowerCase().startsWith('redeem');
      const allowed = !blocked && ['admin_manual', 'admin_scan', 'import'].includes(l.source || '');
      return { ...l, can_undo: allowed, undo_reason: blocked ? '该记录来自礼品兑换，关系到兑换单和礼品库存，不能直接撤销；请到「兑换审核」里处理对应兑换单' : (allowed ? '' : '该记录来源不支持直接撤销') };
    });
    if (url.get('member_id')) rows = rows.filter((l) => l.member_id === Number(url.get('member_id')));
    if (url.get('category')) rows = rows.filter((l) => l.category === url.get('category'));
    if (url.get('negative_members') === '1') rows = rows.filter((l) => balanceOf(db, l.member_id) < 0);
    const kw = String(url.get('q') || '').trim();
    if (kw) rows = rows.filter((l) => (l.reason || '').includes(kw) || (db.members.find((m) => m.id === l.member_id) || {}).name?.includes(kw));
    rows.sort((a, b) => b.id - a.id);
    return ok(pageOf(rows, url, 20));
  }
  mt = p.match(/^\/pointshub\/admin\/ledger\/(\d+)$/);
  if (mt && method === 'DELETE') {
    const id = Number(mt[1]);
    const idx = db.ledger.findIndex((l) => l.id === id);
    if (idx < 0) return fail(404, '该记录不存在或已撤销，请刷新列表');
    const l = db.ledger[idx];
    const blocked = l.redemption_id != null || String(l.source || '').toLowerCase().startsWith('redeem');
    if (blocked) return fail(422, '该记录来自礼品兑换，关系到兑换单和礼品库存，不能直接撤销；请到「兑换审核」里处理对应兑换单');
    if (!['admin_manual', 'admin_scan', 'import'].includes(l.source || '')) return fail(422, '该记录来源不支持直接撤销');
    const after = balanceOf(db, l.member_id) - l.delta;
    if (after < 0 && !db.configs.allow_negative) return fail(422, `撤销后该成员余额会变成 ${after} 分；这笔积分已被使用，且当前配置不允许负分，请先处理相关兑换或到「业务配置」开启允许负分`);
    const m = db.members.find((x) => x.id === l.member_id);
    db.ledger.splice(idx, 1); saveDb();
    return ok({ id: l.id, member_id: l.member_id, member_name: m ? m.name : '', delta: l.delta, balance: after });
  }

  // ---------- 管理端：权益 ----------
  if (p === '/pointshub/admin/rewards' && method === 'GET') {
    const rows = [...db.rewards].sort((a, b) => Number(b.active) - Number(a.active) || b.id - a.id);
    return ok({ items: rows, total: rows.length });
  }
  if (p === '/pointshub/admin/rewards' && method === 'POST') {
    const b = body || {};
    const name = String(b.name || '').trim();
    if (!name) return fail(400, '名称必填且不超过 128 字');
    const cost = Number(b.cost);
    if (!cost || cost <= 0) return fail(400, '所需积分必须为正整数');
    const kind = String(b.kind || 'physical');
    if (!(db.configs.reward_kinds || ['physical']).includes(kind)) return fail(400, '当前未启用「' + ({ physical: '实物', voucher: '券码', entitlement: '权益' }[kind] || kind) + '」类型，请到「业务配置 → 权益类型」勾选启用，或改选其他已启用类型');
    const stock = db.configs.stock_enabled ? (b.stock == null || b.stock === '' ? null : Math.max(0, Number(b.stock))) : null;
    const r = { id: db.seq.reward++, name, kind, image: String(b.image || ''), cost, stock, active: true, created_at: nowISO() };
    db.rewards.push(r); saveDb();
    return ok(r);
  }
  let rt = p.match(/^\/pointshub\/admin\/rewards\/(\d+)$/);
  if (rt && method === 'PUT') {
    const r = db.rewards.find((x) => x.id === Number(rt[1]));
    if (!r) return fail(404, '权益不存在');
    const b = body || {};
    if (b.name != null) r.name = String(b.name).trim();
    if (b.kind != null) r.kind = String(b.kind);
    if (b.image != null) r.image = String(b.image);
    if (b.cost != null) r.cost = Number(b.cost);
    if (b.stock !== undefined) r.stock = db.configs.stock_enabled ? (b.stock === null || b.stock === '' ? null : Math.max(0, Number(b.stock))) : null;
    if (b.active != null) r.active = !!b.active;
    saveDb();
    return ok(r);
  }
  if (rt && method === 'DELETE') {
    const id = Number(rt[1]);
    const used = db.redemptions.some((x) => x.reward_id === id && x.status !== 'rejected');
    if (used) return fail(400, '该权益已有兑换记录，不能删除；请改为下架');
    db.rewards = db.rewards.filter((x) => x.id !== id); saveDb();
    return ok({ ok: true });
  }
  rt = p.match(/^\/pointshub\/admin\/rewards\/(\d+)\/stock-adjust$/);
  if (rt && method === 'POST') {
    const r = db.rewards.find((x) => x.id === Number(rt[1]));
    if (!r) return fail(404, '权益不存在');
    if (r.stock == null) return fail(400, '不限量权益无需调整库存');
    const next = r.stock + Number((body || {}).delta || 0);
    if (next < 0) return fail(400, '库存不能为负');
    r.stock = next; saveDb();
    return ok(r);
  }

  // ---------- 管理端：兑换 ----------
  if (p === '/pointshub/admin/redemptions' && method === 'GET') {
    let rows = [...db.redemptions];
    const st = url.get('status');
    if (['pending', 'approved', 'rejected'].includes(st)) rows = rows.filter((r) => r.status === st);
    const kw = String(url.get('q') || '').trim();
    if (kw) rows = rows.filter((r) => r.member_name.includes(kw) || r.member_code.includes(kw) || r.reward_name.includes(kw));
    rows.sort((a, b) => (a.status === 'pending' ? 0 : 1) - (b.status === 'pending' ? 0 : 1) || b.id - a.id);
    return ok({ items: rows, total: rows.length });
  }
  let rr = p.match(/^\/pointshub\/admin\/redemptions\/(\d+)\/approve$/);
  if (rr && method === 'POST') {
    const r = db.redemptions.find((x) => x.id === Number(rr[1]));
    if (!r) return fail(404, '兑换单不存在');
    const res = applyRedemption(db, r, actor);
    if (res.error) return fail(422, res.error);
    saveDb();
    return ok(r);
  }
  rr = p.match(/^\/pointshub\/admin\/redemptions\/(\d+)\/reject$/);
  if (rr && method === 'POST') {
    const r = db.redemptions.find((x) => x.id === Number(rr[1]));
    if (!r) return fail(404, '兑换单不存在');
    if (r.status !== 'pending') return fail(409, '该兑换单已处理，请刷新查看');
    r.status = 'rejected';
    r.decided_by = actor.id;
    r.decided_by_name = actor.username;
    r.decided_at = nowISO();
    r.decision_remark = String((body || {}).remark || '').trim();
    // 驳回时把提交时冻结的积分原额返还。
    const freeze = db.ledger.find((l) => l.redemption_id === r.id && l.source === 'redeem_freeze');
    if (freeze) {
      db.ledger.push({
        id: db.seq.ledger++, member_id: r.member_id, delta: -freeze.delta, category: 'redeem',
        reason: '兑换驳回返还 ' + r.reward_name + ' ×' + r.quantity, source: 'redeem_refund',
        operator_id: actor.id, operator_name: actor.username, redemption_id: r.id,
        occurred_at: nowISO(), created_at: nowISO(),
      });
    }
    saveDb();
    return ok(r);
  }

  // ---------- 管理端：模板与配置 ----------
  if (p === '/pointshub/admin/templates' && method === 'GET') return ok({ items: templateView(db) });
  if (p === '/pointshub/admin/templates/import' && method === 'POST') {
    const b = body || {};
    const t = b.template || b;
    if (!t || !t.name || !t.configs || !t.terms) return fail(400, '模板 JSON 至少需要 name、terms、configs 三个字段');
    const known = new Set(CONFIG_DEFS.map((d) => d.key));
    const unknown = Object.keys(t.configs).filter((k) => !known.has(k));
    if (unknown.length) return fail(400, '模板包含未知配置键：' + unknown.join('、'));
    const id = t.id || 'custom-' + Date.now();
    const item = { id, name: String(t.name), desc: String(t.desc || '自定义导入模板'), terms: t.terms, configs: t.configs, builtin: false };
    const i = db.customTemplates.findIndex((x) => x.id === id);
    if (i >= 0) db.customTemplates[i] = item; else db.customTemplates.push(item);
    saveDb();
    return ok({ item: templateView(db).find((x) => x.id === id) });
  }
  if (p === '/business-configs' && method === 'GET') return ok({ items: configView(db) });
  if ((p === '/business-configs' || p === '/pointshub/admin/business-configs') && method === 'PUT') {
    const items = (body || {}).items || [];
    if (!Array.isArray(items) || !items.length) return fail(400, '没有要保存的配置项');
    const touchedTerms = items.some((it) => it && it.key === 'terms');
    for (const it of items) {
      const def = CONFIG_DEFS.find((d) => d.key === it.key);
      if (!def) return fail(400, '未知配置键：' + it.key);
      if (def.type === 'number') {
        const n = Number(it.value);
        const { min, max } = def.options || {};
        if (Number.isNaN(n) || (min != null && n < min) || (max != null && n > max)) return fail(400, def.name + ' 取值需在 ' + min + '-' + max + ' 之间');
        db.configs[def.key] = n;
      } else if (def.type === 'switch') {
        db.configs[def.key] = !!it.value;
      } else if (def.type === 'radio') {
        if (!def.options.options.some((o) => o.value === it.value)) return fail(400, def.name + ' 取值不合法');
        db.configs[def.key] = it.value;
      } else if (def.type === 'multiselect') {
        const arr = Array.isArray(it.value) ? it.value : String(it.value || '').split(',');
        if (arr.some((v) => !def.options.options.some((o) => o.value === v))) return fail(400, def.name + ' 含未启用选项');
        db.configs[def.key] = arr;
      } else if (def.type === 'json') {
        try { db.configs[def.key] = typeof it.value === 'string' ? JSON.parse(it.value) : it.value; } catch (e) { return fail(400, def.name + ' 不是合法 JSON'); }
      } else {
        db.configs[def.key] = it.value;
      }
    }
    // 业务配置或模板套用改了术语时，反向同步到系统语言包，避免两处展示不一致。
    if (touchedTerms) {
      db.systemConfigs = db.systemConfigs || {};
      db.systemConfigs.terms = clonePlain(db.configs.terms);
    }
    saveDb();
    return ok({ items: configView(db) });
  }

  // ---------- 备份 ----------
  if (p === '/backups' && method === 'GET') {
    return ok({ items: [...db.backups].sort((a, b) => (a.created_at < b.created_at ? 1 : -1)), dir: db.settings.backup_dir, auto_enabled: db.settings.auto_backup, interval_hours: db.settings.backup_interval_hours });
  }
  if (p === '/backups' && method === 'POST') {
    const d = new Date();
    const name = 'pointshub-' + d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0') + '-' + String(d.getHours()).padStart(2, '0') + String(d.getMinutes()).padStart(2, '0') + '.zip';
    db.backups.unshift({ name, size: 2_300_000 + Math.floor(Math.random() * 400000), created_at: nowISO() });
    saveDb();
    return ok({ name });
  }
  let bt = p.match(/^\/backups\/(.+)\/restore$/);
  if (bt && method === 'POST') {
    if (!db.backups.some((b) => b.name === decodeURIComponent(bt[1]))) return fail(404, '备份不存在');
    return ok({ ok: true, restored: decodeURIComponent(bt[1]) });
  }
  bt = p.match(/^\/backups\/(.+)$/);
  if (bt && method === 'DELETE') {
    const name = decodeURIComponent(bt[1]);
    db.backups = db.backups.filter((b) => b.name !== name); saveDb();
    return ok({ ok: true });
  }
  if (p === '/backups/upload' && method === 'POST') {
    const f = form && form.get('file');
    if (!f) return fail(400, '请选择备份文件');
    const name = String(f.name || 'uploaded-backup.zip');
    if (!db.backups.some((b) => b.name === name)) db.backups.unshift({ name, size: f.size, created_at: nowISO() });
    saveDb();
    return ok({ name });
  }

  // ---------- 概览（只做统计，不返回明细） ----------
  if (p === '/pointshub/admin/overview') {
    const today = new Date().toDateString();
    const todayRows = db.ledger.filter((l) => new Date(l.occurred_at).toDateString() === today);
    const dayKey = (d) => d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
    const days = [];
    for (let i = 6; i >= 0; i--) { const x = new Date(); x.setHours(0, 0, 0, 0); x.setDate(x.getDate() - i); days.push(x); }
    const trend = days.map((x) => {
      const key = dayKey(x);
      const rs = db.ledger.filter((l) => dayKey(new Date(l.occurred_at)) === key);
      return {
        label: (x.getMonth() + 1) + '/' + x.getDate(),
        plus: rs.filter((l) => l.delta > 0).reduce((s, l) => s + l.delta, 0),
        minus: -rs.filter((l) => l.delta < 0).reduce((s, l) => s + l.delta, 0),
      };
    });
    let reward = 0, penalty = 0, redeem = 0;
    db.ledger.forEach((l) => {
      if (l.category === 'redeem') redeem += -l.delta;
      else if (l.delta > 0) reward += l.delta;
      else penalty += -l.delta;
    });
    const groupMap = new Map();
    db.members.forEach((m) => {
      const g = m.group_name || '未分组';
      const o = groupMap.get(g) || { name: g, members: 0, balance: 0 };
      o.members += 1;
      o.balance += balanceOf(db, m.id);
      groupMap.set(g, o);
    });
    const groups = [...groupMap.values()].sort((a, b) => b.balance - a.balance);
    const active = db.members.filter((m) => m.status === 'active');
    const totalBalance = active.reduce((s, m) => s + balanceOf(db, m.id), 0);
    return ok({
      members: db.members.length,
      active_members: active.length,
      pending: db.redemptions.filter((r) => r.status === 'pending').length,
      rewards: db.rewards.filter((r) => r.active).length,
      today_plus: todayRows.filter((l) => l.delta > 0).reduce((s, l) => s + l.delta, 0),
      today_minus: -todayRows.filter((l) => l.delta < 0).reduce((s, l) => s + l.delta, 0),
      today_count: todayRows.length,
      trend,
      mix: { reward, penalty, redeem },
      groups,
      redeem_stats: {
        pending: db.redemptions.filter((r) => r.status === 'pending').length,
        approved: db.redemptions.filter((r) => r.status === 'approved').length,
        rejected: db.redemptions.filter((r) => r.status === 'rejected').length,
      },
      avg_balance: active.length ? Math.round(totalBalance / active.length) : 0,
    });
  }

  // ---------- 个人中心 ----------
  if (p === '/pointshub/admin/profile' && method === 'GET') {
    return ok({ ...userView(actor), password_min_length: Number((db.systemConfigs || {}).admin_password_min_length) || 6 });
  }
  if (p === '/pointshub/admin/profile/password' && method === 'PUT') {
    const b = body || {};
    if (String(b.old_password || '') !== (actor.password || DEMO_PASS)) return fail(400, '当前密码不正确');
    const min = Number((db.systemConfigs || {}).admin_password_min_length) || 6;
    const next = String(b.new_password || '');
    if (next.length < min) return fail(400, '新密码至少 ' + min + ' 位');
    if (next === b.old_password) return fail(400, '新密码不能与当前密码相同');
    actor.password = next; saveDb();
    return ok({ ok: true });
  }
  if (p === '/pointshub/admin/profile/security' && method === 'PUT') {
    const b = body || {};
    const list = Array.isArray(b.security_questions) ? b.security_questions : [];
    if (list.length !== 3) return fail(400, '请设置 3 组安全问题');
    const seen = new Set();
    for (let i = 0; i < 3; i++) {
      const q = String(list[i].question || '').trim();
      const a = String(list[i].answer || '').trim();
      if (!q || !a) return fail(400, '请填写第 ' + (i + 1) + ' 组安全问题和答案');
      if (a.length < 2) return fail(400, '第 ' + (i + 1) + ' 组答案至少 2 个字符');
      if (seen.has(q.toLowerCase())) return fail(400, '三组安全问题不能重复');
      seen.add(q.toLowerCase());
    }
    actor.security_questions = list.map((x) => ({ question: String(x.question).trim(), answer: String(x.answer).trim() }));
    actor.security_question = actor.security_questions[0].question;
    actor.security_answer = actor.security_questions[0].answer;
    saveDb();
    const qs = actor.security_questions.map((x) => x.question);
    return ok({ ok: true, security_questions: qs, security_question_count: 3, security_question: qs[0], has_security_question: true });
  }
  if (p === '/pointshub/auth/forgot/questions' && method === 'POST') {
    const account = String((body || {}).account || '').trim();
    const u = db.users.find((x) => x.username === account && x.status === 'active');
    const qs = u && Array.isArray(u.security_questions) ? u.security_questions.map((x) => x.question) : [];
    return ok({ has_questions: qs.length > 0, questions: qs });
  }
  if (p === '/pointshub/auth/forgot/reset' && method === 'POST') {
    const b = body || {};
    const u = db.users.find((x) => x.username === String(b.account || '').trim() && x.status === 'active');
    const qa = u && Array.isArray(u.security_questions) ? u.security_questions : [];
    const ans = Array.isArray(b.answers) ? b.answers : [];
    if (!qa.length || ans.length !== qa.length || qa.some((x, i) => String(ans[i] || '').trim().toLowerCase() !== x.answer.toLowerCase())) return fail(400, '安全问题答案不正确');
    if (String(b.new_password || '').length < 6) return fail(400, '新密码至少 6 位');
    u.password = String(b.new_password); saveDb();
    return ok({ ok: true });
  }

  // ---------- 管理员与权限 ----------
  if (p === '/pointshub/admin/users' && method === 'GET') {
    return ok({ items: db.users.map(userView), perms: PERM_DEFS, roles: [{ key: 'super', name: '超管' }, { key: 'admin', name: '管理员' }] });
  }
  if (p === '/pointshub/admin/users' && method === 'POST') {
    const b = body || {};
    const username = String(b.username || '').trim();
    if (!/^[a-zA-Z][a-zA-Z0-9_]{2,19}$/.test(username)) return fail(400, '账号需 3-20 位字母数字下划线，且以字母开头');
    if (db.users.some((u) => u.username === username)) return fail(400, '账号已存在');
    if (String(b.password || '').length < 8) return fail(400, '初始密码至少 8 位');
    const u = { id: db.seq.user++, username, name: String(b.name || '').trim() || username, role: b.role === 'super' ? 'super' : 'admin', perms: b.role === 'super' ? ['*'] : (b.perms || []), status: 'active', password: String(b.password || ''), security_question: '', security_answer: '', last_login_at: null, created_at: nowISO() };
    db.users.push(u); saveDb();
    return ok(u);
  }
  let ut = p.match(/^\/pointshub\/admin\/users\/(\d+)$/);
  if (ut && method === 'PATCH') {
    const u = db.users.find((x) => x.id === Number(ut[1]));
    if (!u) return fail(404, '账号不存在');
    if (u.role === 'super') return fail(403, '超管权限不可削减');
    const b = body || {};
    if (b.name != null) u.name = String(b.name).trim();
    if (b.perms != null) u.perms = b.perms;
    if (b.status === 'active' || b.status === 'disabled') u.status = b.status;
    saveDb();
    return ok(u);
  }
  if (ut && method === 'DELETE') {
    const u = db.users.find((x) => x.id === Number(ut[1]));
    if (!u) return fail(404, '账号不存在');
    if (u.role === 'super') return fail(403, '超管账号不可删除');
    db.users = db.users.filter((x) => x.id !== u.id); saveDb();
    return ok({ ok: true });
  }
  ut = p.match(/^\/pointshub\/admin\/users\/(\d+)\/reset-password$/);
  if (ut && method === 'POST') {
    const u = db.users.find((x) => x.id === Number(ut[1]));
    if (!u) return fail(404, '账号不存在');
    if (String((body || {}).password || '').length < 8) return fail(400, '新密码至少 8 位');
    u.password = String((body || {}).password);
    saveDb();
    return ok({ ok: true });
  }

  // ---------- 数据库迁移 ----------
  if (p === '/pointshub/admin/migrate/drivers') {
    return ok({ current: 'sqlite', items: [
      { key: 'sqlite', name: 'SQLite（当前）', note: '单文件，零运维；适合单机与飞牛 NAS' },
      { key: 'mysql', name: 'MySQL 8', note: '需要可用的 MySQL 实例与空库' },
      { key: 'postgres', name: 'PostgreSQL 14+', note: '需要可用的 PG 实例与空库' },
    ] });
  }
  if (p === '/pointshub/admin/migrate/plan' && method === 'POST') {
    const b = body || {};
    if (!b.driver || b.driver === 'sqlite') return fail(400, '请选择目标驱动（MySQL 或 PostgreSQL）');
    if (!String(b.dsn || '').trim()) return fail(400, '请填写连接串');
    await sleep(500);
    return ok({ target: b.driver, tables: tableCounts(db), warnings: ['迁移期间请停止写入，保证源库快照一致'] });
  }
  if (p === '/pointshub/admin/migrate/run' && method === 'POST') {
    const b = body || {};
    if (b.confirm !== 'MIGRATE') return fail(400, '请输入确认词 MIGRATE');
    if (!b.driver || !String(b.dsn || '').trim()) return fail(400, '请选择驱动并填写连接串');
    await sleep(900);
    return ok({
      target: b.driver,
      results: tableCounts(db).map((t) => ({ table: t.name, rows: t.rows, status: 'ok', message: '已复制' })),
      restart_required: true,
      restart_hint: '迁移完成：把启动参数的 -db-driver 改为 ' + b.driver + '、-db-dsn 改为目标连接串，重启后生效。',
    });
  }

  // ---------- 图片上传 ----------
  if (p === '/pointshub/admin/uploads' && method === 'POST') {
    const f = form && form.get('file');
    if (!f) return fail(400, '请选择图片');
    if (!String(f.type || '').startsWith('image/')) return fail(400, '只支持图片文件');
    if (f.size > 2 * 1024 * 1024) return fail(400, '图片不能超过 2MB');
    const url = await fileToDataURL(f);
    return ok({ path: url });
  }

  return fail(404, '接口不存在（mock）：' + (method + ' ' + p));
}

// 导出：mock 直接生成 CSV 内容，下载行为由 api.js 统一处理。
export function mockExport(path) {
  const db = loadDb();
  const [p, search] = String(path).split('?');
  const url = new URLSearchParams(search || '');
  const esc = (v) => '"' + String(v == null ? '' : v).replace(/"/g, '""') + '"';
  const line = (cells) => cells.map(esc).join(',');
  const memberName = (id) => (db.members.find((m) => m.id === id) || {}).name || '';

  if (p === '/pointshub/admin/export/members') {
    const rows = [line(['编号', '姓名', '部门', '状态', '当前积分', '创建时间'])];
    db.members.forEach((m) => rows.push(line([m.code, m.name, m.group_name, m.status === 'active' ? '正常' : '离职停用', balanceOf(db, m.id), m.created_at.slice(0, 16).replace('T', ' ')])));
    return { filename: '成员台账.csv', content: '\uFEFF' + rows.join('\r\n') };
  }
  if (p === '/pointshub/admin/export/ledger') {
    let rows = [...db.ledger];
    if (url.get('member_id')) rows = rows.filter((l) => l.member_id === Number(url.get('member_id')));
    rows.sort((a, b) => b.id - a.id);
    const out = [line(['时间', '成员', '类型', '分值', '事由', '来源'])];
    rows.forEach((l) => out.push(line([l.occurred_at.slice(0, 16).replace('T', ' '), memberName(l.member_id), l.category, l.delta, l.reason, l.source])));
    return { filename: '积分流水.csv', content: '\uFEFF' + out.join('\r\n') };
  }
  if (p === '/pointshub/admin/export/redemptions') {
    const rows = [line(['提交时间', '成员', '编号', '权益', '数量', '消耗积分', '状态', '审核人', '审核备注'])];
    [...db.redemptions].sort((a, b) => b.id - a.id).forEach((r) => rows.push(line([
      r.created_at.slice(0, 16).replace('T', ' '), r.member_name, r.member_code, r.reward_name, r.quantity, r.total_cost,
      r.status === 'pending' ? '待审核' : r.status === 'approved' ? '已发放' : '已驳回', r.decided_by_name, r.decision_remark,
    ])));
    return { filename: '兑换记录.csv', content: '\uFEFF' + rows.join('\r\n') };
  }
  return null;
}
