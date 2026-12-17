const BRANDS = {
  ink: { b50: '#eef2ff', b100: '#e0e7ff', b500: '#6366f1', b600: '#4f46e5', b700: '#4338ca', accent: '#f59e0b', hero1: '#4338ca', hero2: '#6366f1', hero3: '#8b5cf6' },
  teal: { b50: '#f0fdfa', b100: '#ccfbf1', b500: '#14b8a6', b600: '#0d9488', b700: '#0f766e', accent: '#f97316', hero1: '#115e59', hero2: '#0d9488', hero3: '#0891b2' },
  clay: { b50: '#fff7ed', b100: '#ffedd5', b500: '#f97316', b600: '#ea580c', b700: '#c2410c', accent: '#0ea5e9', hero1: '#7c2d12', hero2: '#c2410c', hero3: '#f97316' },
  gold: { b50: '#fbf7ee', b100: '#f3ead2', b500: '#c9a227', b600: '#a6821c', b700: '#8a6a12', accent: '#101a33', hero1: '#101a33', hero2: '#1d2c50', hero3: '#a6821c' },
};
export const BRAND_LIST = [['ink', '墨青靛'], ['teal', '深空青'], ['clay', '窑火橙'], ['gold', '藏青金']];
export const FONT_SCALE_OPTIONS = [['1', '标准'], ['1.1', '较大'], ['1.2', '大']];
export function grad(b) {
  return { ink: 'linear-gradient(135deg,#4338ca,#8b5cf6)', teal: 'linear-gradient(135deg,#115e59,#0891b2)', clay: 'linear-gradient(135deg,#7c2d12,#f97316)', gold: 'linear-gradient(135deg,#101a33,#a6821c)' }[b] || '#6366f1';
}
export function brandName(b) { const x = BRAND_LIST.find((i) => i[0] === b); return x ? x[1] : b; }
const savedFontScale = Number(localStorage.getItem('ph.font_scale') || 1);
const state = { brand: localStorage.getItem('ph.brand') || 'ink', mode: localStorage.getItem('ph.mode') || 'auto', fontScale: FONT_SCALE_OPTIONS.some((o) => Number(o[0]) === savedFontScale) ? savedFontScale : 1 };
function lightVars() { return { bg: '#f4f6fa', card: '#fff', card2: '#f8fafc', ink: '#0f1729', ink2: '#475069', muted: '#98a1b3', line: '#e8ebf1', line2: '#f1f3f7', ok: '#0e9f6e', okbg: '#e7f7f0', bad: '#e5484d', badbg: '#feecee', warn: '#c77800', warnbg: '#fdf3e0', side: '#101728', sideTx: '#aab3c5' }; }
function darkVars() { return { bg: '#0b101c', card: '#141b2b', card2: '#1a2336', ink: '#eef1f8', ink2: '#b3bcd0', muted: '#6d7891', line: '#232e46', line2: '#1c2740', ok: '#3dd598', okbg: 'rgba(61,213,152,.12)', bad: '#ff6369', badbg: 'rgba(255,99,105,.12)', warn: '#ffb224', warnbg: 'rgba(255,178,36,.12)', side: '#0d1322', sideTx: '#8a95ad' }; }
export function currentMode() { return state.mode === 'auto' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : state.mode; }
export function currentBrand() { return state.brand; }
export function applyTheme() { const root = document.documentElement; const b = BRANDS[state.brand] || BRANDS.ink; const vs = { ...b, ...lightVars() }; if (currentMode() === 'dark') Object.assign(vs, darkVars()); for (const k in vs) root.style.setProperty('--' + k, vs[k]); root.style.setProperty('--font-scale', String(state.fontScale)); root.dataset.mode = currentMode(); root.dataset.brand = state.brand; }
export function setBrand(b) { state.brand = b; localStorage.setItem('ph.brand', b); applyTheme(); }
export function setMode(m) { state.mode = m; localStorage.setItem('ph.mode', m); applyTheme(); }
export function getMode() { return state.mode; }
export function getFontScale() { return state.fontScale; }
export function setFontScale(v) { const n = Number(v); if (!Number.isFinite(n) || n < 1 || n > 1.2) return; state.fontScale = n; localStorage.setItem('ph.font_scale', String(n)); applyTheme(); }
matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => { if (state.mode === 'auto') applyTheme(); });
applyTheme();
