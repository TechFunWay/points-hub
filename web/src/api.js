import { router } from './router.js';
import { toast, toastError } from './ui.js';
import { applyAuthHeader } from './gateway.js';
// API 前缀：直连版就是 /api；飞牛网关版必须带上网关前缀 /app/<包名>。
// 注意 window.__FNOS_GATEWAY__ 是底座在入口 HTML 里注入的**布尔标志**（=true），不是路径，
// 直接拼进 URL 会打出「true/api」，网关版每个接口都 404（2026-12-14 飞牛真机实测）。
// 前缀有两个来源，按优先级：构建期 VITE_BASE_PATH 落进 import.meta.env.BASE_URL；
// 构建期没带上就用标志位 + 地址栏现算（与底座 fungo/web/app-url.js 的口径一致）。
const GW_PREFIX_RE = /^\/app\/[a-z0-9][a-z0-9-]*/;
export function apiBase() {
  const fromBuild = GW_PREFIX_RE.exec(import.meta.env.BASE_URL || '/');
  if (fromBuild) return fromBuild[0] + '/api';
  if (typeof window !== 'undefined' && window.__FNOS_GATEWAY__ === true) {
    const fromPath = GW_PREFIX_RE.exec((window.location && window.location.pathname) || '/');
    if (fromPath) return fromPath[0] + '/api';
  }
  return '/api';
}
const base = apiBase();

// 前端先行开发开关：VITE_MOCK=1 时全部接口走 src/mock，不需要 Go 后端。
// 真实后端就绪后不设该变量即可，页面与调用代码零改动。
export const MOCK = import.meta.env.VITE_MOCK === '1';

export function memberToken() { return localStorage.getItem('ph.member.token') || ''; }
export function adminToken() { return localStorage.getItem('ph.admin.token') || ''; }
export function setMemberToken(t) { t ? localStorage.setItem('ph.member.token', t) : localStorage.removeItem('ph.member.token'); }
export function setAdminToken(t) { t ? localStorage.setItem('ph.admin.token', t) : localStorage.removeItem('ph.admin.token'); }

function saveBlob(blob, filename) {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = filename;
  a.click();
  URL.revokeObjectURL(a.href);
}

// 统一的响应处理：401 清令牌回登录页，业务 code 非 0 抛错并 toast。
function settle(status, data, { admin, member, quiet }) {
  if (status === 401) {
    if (member) { setMemberToken(''); router.push('/'); }
    else if (admin) { setAdminToken(''); router.push('/a/login'); }
    const msg = (data && data.message) || '请先登录';
    if (!quiet) toastError(msg);
    throw new Error(msg);
  }
  if (status >= 400 || (data && data.code !== undefined && data.code !== 0)) {
    const msg = (data && data.message) || '请求失败';
    if (!quiet) toastError(msg);
    throw new Error(msg);
  }
  return data ? data.data : undefined;
}

async function request(path, { method = 'GET', body, admin = false, member = false, form } = {}) {
  if (MOCK) {
    const { mockRequest } = await import('./mock/api.js');
    const res = await mockRequest(path, { method, body, admin, member, form });
    return { status: res.status, data: res.body };
  }
  const headers = {};
  if (!form) headers['Content-Type'] = 'application/json';
  // 登录态放哪个头由入口决定（网关域不能吃 Authorization，见 gateway.js）。
  if (admin && adminToken()) applyAuthHeader(headers, adminToken());
  else if (member && memberToken()) applyAuthHeader(headers, memberToken());
  const res = await fetch(base + path, { method, headers, body: form ? form : (body ? JSON.stringify(body) : undefined) });
  let data = {};
  try { data = await res.json(); } catch (e) { /* 非 JSON 响应 */ }
  return { status: res.status, data };
}

export async function call(path, opts = {}) {
  const r = await request(path, opts);
  return settle(r.status, r.data, opts);
}

// peek 只返回原始状态与响应体，不做 401 跳转与 toast：供主题解析等后台读取场景使用。
export async function peek(path, opts = {}) {
  return request(path, opts);
}

// 支持作者「已支持」匿名计数：管理端与成员端各走自己的已登录路由
// （成员令牌不是底座 user，不能直接调底座的 /api/donate/support）。
export async function sendDonateSupport(scope, amount = 0) {
  if (MOCK) return true;
  const token = scope === 'member' ? memberToken() : adminToken();
  const path = scope === 'member' ? '/pointshub/me/donate/support' : '/pointshub/admin/donate/support';
  const amt = Number(amount);
  try {
    const res = await fetch(base + path, { method: 'POST', headers: { ...applyAuthHeader({}, token), 'Content-Type': 'application/json' }, body: JSON.stringify({ amount: Number.isFinite(amt) && amt > 0 ? amt : 0 }) });
    const data = await res.json();
    return !!(data && data.data && data.data.ok);
  } catch (e) {
    return false;
  }
}

// 文件上传（CSV 导入 / 备份上传 / 图片上传）：表单与真实后端保持同一接口。
export async function upload(path, form, opts = {}) {
  const r = await request(path, { method: 'POST', form, admin: opts.admin, member: opts.member });
  return settle(r.status, r.data, opts);
}

export async function downloadFile(path, filename) {
  if (MOCK) {
    const { mockExport } = await import('./mock/api.js');
    const f = mockExport(path);
    if (!f) { toastError('该导出在 mock 模式下未实现'); return; }
    saveBlob(new Blob([f.content], { type: 'text/csv;charset=utf-8' }), filename || f.filename);
    return;
  }
  const res = await fetch(base + path, { headers: applyAuthHeader({}, adminToken()) });
  if (!res.ok) { toastError('导出失败'); return; }
  saveBlob(await res.blob(), filename || (path.split('/').pop() || 'export.csv'));
}

// 退出登录：先让服务端清掉网关域的会话 Cookie（Cookie 不分端口，只清本地存储的话，
// 下一位共用设备的人仍可能带着上一位的会话进来），再清本地令牌。
// 这一步失败不拦用户：服务端令牌本来就有 TTL，清不掉也只影响这台设备。
export async function serverLogout() {
  if (MOCK) return;
  try { await call('/pointshub/auth/logout', { method: 'POST', quiet: true }); } catch (e) { /* 幂等，忽略 */ }
}

export { toast };
