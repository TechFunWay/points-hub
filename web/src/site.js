import { ref } from 'vue';

// 站点名称：侧栏左上角、登录页品牌与浏览器标签页标题共用。
// 公开配置接口与管理员系统配置都会调用 applySiteName，所有页面跟随配置。
const CACHE_KEY = 'ph.site_name';
function cachedName() {
  try { return localStorage.getItem(CACHE_KEY) || ''; } catch (e) { return ''; }
}
export const siteName = ref(cachedName() || '积分管家');

export function applySiteName(name) {
  const v = String(name || '').trim() || '积分管家';
  siteName.value = v;
  document.title = v;
  try { localStorage.setItem(CACHE_KEY, v); } catch (e) {}
}
