// 管理端当前账号资料与权限的短时缓存：
// 1. 路由守卫在进入任何管理页前先读取资料并校验页面权限，没有权限不渲染页面；
// 2. 外壳组件复用同一份资料渲染左侧菜单，首帧就只生成有权限的菜单项，避免菜单闪入再消失。
import { adminToken, peek } from '../api.js';

let cached = null; // { token, profile, at }
let inflight = null; // { token, promise }

export function clearAdminProfileCache() {
  cached = null;
  inflight = null;
}

// 权限资料超过这个时长后，在路由切换完成后后台刷新，不阻塞本次切换。
export function adminProfileStale(maxAgeMs = 60000) {
  const token = adminToken();
  if (!token || !cached || cached.token !== token) return true;
  return Date.now() - cached.at > maxAgeMs;
}

export function getCachedAdminProfile() {
  const token = adminToken();
  if (!token || !cached || cached.token !== token) return null;
  return cached.profile;
}

// 超管持 * 全权限；普通管理员按授权权限格判断。
export function adminHasPerm(profile, perm) {
  if (!profile) return false;
  if (profile.role === 'super') return true;
  if (!perm) return true;
  const ps = profile.perms || [];
  return ps.includes('*') || ps.includes(perm);
}

// 返回 { status, profile }：status 为 HTTP 状态（网络失败为 0），401 表示登录已失效。
export async function loadAdminProfile({ force = false } = {}) {
  const token = adminToken();
  if (!token) return { status: 401, profile: null };
  if (!force && cached && cached.token === token) return { status: 200, profile: cached.profile };
  if (inflight && inflight.token === token) return inflight.promise;

  const entry = { token, promise: null };
  entry.promise = (async () => {
    let res = null;
    try { res = await peek('/pointshub/admin/profile', { admin: true }); } catch (e) { res = null; }
    if (!res) return { status: 0, profile: null };
    if (res.status === 401) return { status: 401, profile: null };
    const profile = res.status === 200 && res.data && res.data.code === 0 ? (res.data.data || null) : null;
    if (profile && adminToken() === token) cached = { token, profile, at: Date.now() };
    return { status: res.status, profile };
  })();
  inflight = entry;
  try { return await entry.promise; } finally { if (inflight === entry) inflight = null; }
}
