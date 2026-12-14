// 入口判定：这次页面是从「直连端口」打开的，还是从「飞牛统一网关」打开的。
//
// 为什么必须判准：飞牛网关的接入层会把请求里的 Authorization 当成**它自己的**会话凭证，
// 应用自签的 JWT 它认不出来，直接回 200 纯文本 "invalid token"，请求根本到不了应用
// （真机实测：同一枚令牌直连 200、打到网关前缀 invalid token）。所以网关域上一律
// 不带 Authorization，登录态走 HttpOnly Cookie（主）+ X-App-Token（飞牛 App 手机
// WebView 可能不保存也不发 Cookie，留一条兜底通道）。直连端口维持原样。
//
// 判定口径与底座 fungo/web/app-url.js 的 resolveAppBase 一致：先看服务端注入的
// 标志位，再用 /app/<包名>/ 路径前缀兜底，避免标志在 WebView 里丢失时误发头。
const GW_PREFIX_RE = /^\/app\/[a-z0-9][a-z0-9-]*/;

export function onFnOSGateway() {
  if (typeof window === 'undefined') return false;
  if (window.__FNOS_GATEWAY__ === true) return true;
  const base = import.meta.env.BASE_URL || '/';
  const path = (window.location && window.location.pathname) || '';
  return base.startsWith('/app/') && path.startsWith(base);
}

// gatewayPrefix 不带尾斜杠；非网关环境返回空串。
export function gatewayPrefix() {
  if (!onFnOSGateway()) return '';
  const fromBuild = GW_PREFIX_RE.exec(import.meta.env.BASE_URL || '/');
  if (fromBuild) return fromBuild[0];
  const fromPath = GW_PREFIX_RE.exec((window.location && window.location.pathname) || '');
  return fromPath ? fromPath[0] : '';
}

// authHeader 按入口决定登录态往哪个请求头放：
//   直连 → Authorization: Bearer <jwt>（与升级前完全一致）
//   网关 → X-App-Token: <jwt>（不带 Authorization 字样，绕开接入层的拦截）
// 服务端 requireAdmin / requireMember 两条通道都认，见 server/pointshub/session_channel.go。
export function applyAuthHeader(headers, token) {
  if (!token) return headers;
  if (onFnOSGateway()) headers['X-App-Token'] = token;
  else headers.Authorization = 'Bearer ' + token;
  return headers;
}
