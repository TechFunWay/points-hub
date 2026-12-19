// 管理员被路由守卫拦到登录页时记下目标页，登录成功后回到原处（例如扫兑换二维码打开的 /a/audit?scan=…）。
const KEY = 'ph.admin_after_login';

export function saveAdminAfterLogin(path) {
  try { if (path && path.startsWith('/a/')) sessionStorage.setItem(KEY, path); } catch (e) { /* 隐私模式忽略 */ }
}

export function takeAdminAfterLogin() {
  try {
    const p = sessionStorage.getItem(KEY);
    sessionStorage.removeItem(KEY);
    if (p && p.startsWith('/a/')) return p;
  } catch (e) { /* 隐私模式忽略 */ }
  return '/a/overview';
}
