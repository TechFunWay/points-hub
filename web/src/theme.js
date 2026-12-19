import { reactive } from 'vue';
import { peek, adminToken, memberToken } from './api.js';

const BRANDS = {
  ink: { b50: '#eef2ff', b100: '#e0e7ff', b500: '#6366f1', b600: '#4f46e5', b700: '#4338ca', accent: '#f59e0b', hero1: '#4338ca', hero2: '#6366f1', hero3: '#8b5cf6' },
  teal: { b50: '#f0fdfa', b100: '#ccfbf1', b500: '#14b8a6', b600: '#0d9488', b700: '#0f766e', accent: '#f97316', hero1: '#115e59', hero2: '#0d9488', hero3: '#0891b2' },
  clay: { b50: '#fff7ed', b100: '#ffedd5', b500: '#f97316', b600: '#ea580c', b700: '#c2410c', accent: '#0ea5e9', hero1: '#7c2d12', hero2: '#c2410c', hero3: '#f97316' },
  gold: { b50: '#fbf7ee', b100: '#f3ead2', b500: '#c9a227', b600: '#a6821c', b700: '#8a6a12', accent: '#101a33', hero1: '#101a33', hero2: '#1d2c50', hero3: '#a6821c' },
};
export const BRAND_LIST = [['ink', '墨青靛'], ['teal', '深空青'], ['clay', '窑火橙'], ['gold', '藏青金']];
export const FONT_SCALE_OPTIONS = [['1', '标准'], ['1.1', '较大'], ['1.2', '大']];
export const MODE_LIST = [['auto', '跟随系统'], ['light', '亮色'], ['dark', '暗色']];
export const THEME_DEFAULTS = { display_mode: 'auto', font_scale: '1', brand_color: 'ink' };

export function grad(b) {
  return { ink: 'linear-gradient(135deg,#4338ca,#8b5cf6)', teal: 'linear-gradient(135deg,#115e59,#0891b2)', clay: 'linear-gradient(135deg,#7c2d12,#f97316)', gold: 'linear-gradient(135deg,#101a33,#a6821c)' }[b] || '#6366f1';
}
export function brandName(b) { const x = BRAND_LIST.find((i) => i[0] === b); return x ? x[1] : b; }
export function modeName(m) { const x = MODE_LIST.find((i) => i[0] === m); return x ? x[1] : m; }
export function fontScaleName(f) { const x = FONT_SCALE_OPTIONS.find((i) => i[0] === String(f)); return x ? x[1] : String(f); }

// 外观偏好来源（2026-12-19 起）：个人偏好（绑定登录账号，存数据库）→ 系统默认（system_configs）→ 内置默认。
// localStorage 只做「上次生效值的首屏缓存」，避免刷新时闪一下默认色；真正来源永远是服务端，
// 每次启动都会重新解析并覆盖缓存。旧版本地偏好键 ph.brand / ph.mode / ph.font_scale 已废弃并清理。
const CACHE_KEY = 'ph.theme_cache';
function normMode(v) { return ['auto', 'light', 'dark'].includes(v) ? v : 'auto'; }
function normFont(v) { const s = String(v); return FONT_SCALE_OPTIONS.some((o) => o[0] === s) ? s : '1'; }
function normBrand(v) { return BRANDS[v] ? v : 'ink'; }
function normSystem(s) {
  const src = s || {};
  return { display_mode: normMode(src.display_mode), font_scale: normFont(src.font_scale), brand_color: normBrand(src.brand_color) };
}
function normPersonal(p) {
  const src = p || {};
  return {
    display_mode: src.display_mode && ['auto', 'light', 'dark'].includes(src.display_mode) ? src.display_mode : '',
    font_scale: src.font_scale && FONT_SCALE_OPTIONS.some((o) => o[0] === String(src.font_scale)) ? String(src.font_scale) : '',
    brand_color: src.brand_color && BRANDS[src.brand_color] ? src.brand_color : '',
  };
}

export const theme = reactive({
  brand: 'ink', mode: 'auto', fontScale: 1,
  system: { ...THEME_DEFAULTS },
  personal: { display_mode: '', font_scale: '', brand_color: '' },
  hasPersonal: false, scope: '', loaded: false,
});

function readCache() {
  try {
    const c = JSON.parse(localStorage.getItem(CACHE_KEY) || 'null');
    if (c && BRANDS[c.brand] && ['auto', 'light', 'dark'].includes(c.mode)) {
      theme.brand = c.brand; theme.mode = c.mode; theme.fontScale = Number(normFont(c.fontScale));
    }
  } catch (e) { /* 缓存损坏按默认值首屏，随后由服务端覆盖 */ }
  try { ['ph.brand', 'ph.mode', 'ph.font_scale'].forEach((k) => localStorage.removeItem(k)); } catch (e) {}
}
function writeCache() {
  try { localStorage.setItem(CACHE_KEY, JSON.stringify({ brand: theme.brand, mode: theme.mode, fontScale: String(theme.fontScale) })); } catch (e) {}
}

export function currentMode() { return theme.mode === 'auto' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : theme.mode; }
export function currentBrand() { return theme.brand; }
export function getMode() { return theme.mode; }
export function getFontScale() { return theme.fontScale; }
export function applyTheme() {
  const root = document.documentElement;
  const b = BRANDS[theme.brand] || BRANDS.ink;
  const vs = { ...b, ...lightVars() };
  if (currentMode() === 'dark') Object.assign(vs, darkVars());
  for (const k in vs) root.style.setProperty('--' + k, vs[k]);
  root.style.setProperty('--font-scale', String(theme.fontScale));
  root.dataset.mode = currentMode();
  root.dataset.brand = theme.brand;
}
function applyEffective(eff) {
  const e = eff || {};
  theme.mode = normMode(e.display_mode);
  theme.brand = normBrand(e.brand_color);
  theme.fontScale = Number(normFont(e.font_scale));
  writeCache();
  applyTheme();
}

// applySystemDefaults 公开配置接口带回的系统默认值：只更新 system，不覆盖已加载的个人偏好。
export function applySystemDefaults(d) {
  if (!d) return;
  const raw = d.system && typeof d.system === 'object' ? d.system : d;
  if (raw.display_mode === undefined && raw.font_scale === undefined && raw.brand_color === undefined) return;
  theme.system = normSystem(raw);
  if (!theme.hasPersonal) applyEffective(theme.system);
}

// applyPrefsResponse 把 /pointshub/account/prefs 的返回应用到全局主题（保存后即时生效，无需刷新）。
export function applyPrefsResponse(d) {
  if (!d) return;
  if (d.system) theme.system = normSystem(d.system);
  if (d.personal) theme.personal = normPersonal(d.personal);
  theme.hasPersonal = !!d.has_personal;
  if (d.scope) theme.scope = d.scope;
  applyEffective(d.effective || theme.system);
}

function tokenScopes() {
  const hash = typeof location !== 'undefined' ? (location.hash || '') : '';
  const order = /^#\/m(\/|$)/.test(hash) ? ['member', 'admin'] : ['admin', 'member'];
  return order.filter((s) => (s === 'admin' ? !!adminToken() : !!memberToken()));
}

let inflight = null;
let loadGen = 0;

// loadTheme 解析当前生效外观：系统默认来自公开配置；已登录时再叠加该账号的个人偏好（空字段继承系统）。
// 用 peek 发请求：令牌过期时静默回落到系统默认，不在这里触发路由跳转（由具体页面接口负责）。
export async function loadTheme(force = false) {
  if (inflight && !force) return inflight;
  const gen = ++loadGen;
  inflight = (async () => {
    let system = null, personal = null, effective = null;
    try {
      const r = await peek('/pointshub/public/template');
      if (r.status === 200 && r.data && r.data.code === 0 && r.data.data) {
        const t = r.data.data;
        system = normSystem({ display_mode: t.display_mode, font_scale: t.font_scale, brand_color: t.brand_color });
      }
    } catch (e) { /* 网络抖动时保留上次系统默认 */ }
    for (const scope of tokenScopes()) {
      let r = null;
      try { r = await peek('/pointshub/account/prefs', scope === 'admin' ? { admin: true } : { member: true }); } catch (e) { r = null; }
      if (gen !== loadGen) return theme;
      if (r && r.status === 200 && r.data && r.data.code === 0 && r.data.data) {
        const d = r.data.data;
        system = normSystem(d.system || system || theme.system);
        personal = normPersonal(d.personal);
        effective = d.effective || null;
        theme.hasPersonal = !!d.has_personal;
        theme.scope = d.scope || scope;
        theme.personal = personal;
        break;
      }
    }
    if (gen !== loadGen) return theme;
    if (personal === null) {
      // 没有任何有效登录身份：回落到系统默认，不保留上一位登录用户的个人偏好。
      theme.hasPersonal = false; theme.scope = '';
      theme.personal = { display_mode: '', font_scale: '', brand_color: '' };
    }
    theme.system = system || theme.system;
    theme.loaded = true;
    applyEffective(effective || theme.system);
    return theme;
  })();
  return inflight;
}

// setMode 是侧栏/顶栏快捷深浅色切换：已登录时写入当前账号的显示模式偏好（与个人中心同源），
// 未登录的登录/查询码页只做当前页面预览，不落库也不写缓存。失败保持原值，不假装保存成功。
export async function setMode(m) {
  const v = normMode(m);
  const scope = tokenScopes()[0];
  if (!scope) { theme.mode = v; applyTheme(); return; }
  try {
    const r = await peek('/pointshub/account/prefs', { method: 'PUT', ...(scope === 'admin' ? { admin: true } : { member: true }), body: { display_mode: v } });
    if (r.status === 200 && r.data && r.data.code === 0 && r.data.data) applyPrefsResponse(r.data.data);
  } catch (e) { /* 网络异常保持原值，个人中心保存时会提示 */ }
}

function lightVars() { return { bg: '#f4f6fa', card: '#fff', card2: '#f8fafc', ink: '#0f1729', ink2: '#475069', muted: '#98a1b3', line: '#e8ebf1', line2: '#f1f3f7', ok: '#0e9f6e', okbg: '#e7f7f0', bad: '#e5484d', badbg: '#feecee', warn: '#c77800', warnbg: '#fdf3e0', side: '#101728', sideTx: '#aab3c5' }; }
function darkVars() { return { bg: '#0b101c', card: '#141b2b', card2: '#1a2336', ink: '#eef1f8', ink2: '#b3bcd0', muted: '#6d7891', line: '#232e46', line2: '#1c2740', ok: '#3dd598', okbg: 'rgba(61,213,152,.12)', bad: '#ff6369', badbg: 'rgba(255,99,105,.12)', warn: '#ffb224', warnbg: 'rgba(255,178,36,.12)', side: '#0d1322', sideTx: '#8a95ad' }; }

matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => { if (theme.mode === 'auto') applyTheme(); });
readCache();
applyTheme();
