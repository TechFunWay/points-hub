// 上传文件（礼品图片）的展示地址换算。
// 数据库统一保存 /uploads/... 规范相对地址；直连端口部署下页面就在根路径，能直接取到。
// 飞牛网关域下页面挂在 /app/techfunway-points-hub/ 下，<img src="/uploads/..."> 会请求
// 到网关根路径（404），所以展示时补上网关前缀；直连或已经带前缀的原样返回。
import { gatewayPrefix } from '../gateway.js';

const ABSOLUTE_RE = /^(?:[a-z][a-z\d+.-]*:|\/\/)/i;

export function assetUrl(path) {
  const s = String(path || '').trim();
  if (!s || ABSOLUTE_RE.test(s)) return s;
  const prefix = gatewayPrefix();
  if (!prefix) return s;
  const full = s.startsWith('/') ? s : '/' + s;
  if (full === prefix || full.startsWith(prefix + '/')) return full;
  return prefix + full;
}