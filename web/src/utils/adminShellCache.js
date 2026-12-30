// 管理端外壳的次要数据缓存：切页时外壳会重新挂载，30 秒内复用待审核数与站点文案，
// 避免每次点菜单都重复请求；待审核数变化后最多 30 秒刷新一次。
import { adminToken } from '../api.js';

const TTL = 30000;
let cache = null; // { token, at, pending, meta }

export function getAdminShellCache() {
  const token = adminToken();
  if (!cache || cache.token !== token || Date.now() - cache.at > TTL) return null;
  return cache;
}

export function setAdminShellCache(pending, meta) {
  cache = { token: adminToken(), at: Date.now(), pending, meta };
}

export function clearAdminShellCache() {
  cache = null;
}
