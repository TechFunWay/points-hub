// 二维码 / 复制链接用的「应用原生地址」基址：由 /pointshub/public/template 的 public_base_url 下发。
// 飞牛网关域下服务端会换成 <当前主机>:<应用端口>（不带 /app/<包名> 前缀）；直连就是当前访问地址。
// 公开配置尚未返回时，网关域用 /version 的 servicePort 兜底，避免短暂拼出网关前缀地址。
import { ref } from 'vue';
import { onFnOSGateway } from './gateway.js';

export const publicBaseUrl = ref('');
export const servicePort = ref('');

export function applyPublicBaseUrl(v) {
  const s = String(v || '').trim().replace(/\/+$/, '');
  if (s) publicBaseUrl.value = s;
}

export function applyServicePort(v) {
  const s = String(v == null ? '' : v).trim();
  if (/^\d+$/.test(s) && s !== '0') servicePort.value = s;
}

function hostForUrl(hostname) {
  const h = String(hostname || '');
  if (!h) return '';
  if (h.includes(':') && !h.startsWith('[')) return '[' + h + ']';
  return h;
}

export function appPublicBase() {
  if (publicBaseUrl.value) return publicBaseUrl.value;
  if (typeof window === 'undefined') return '';
  if (onFnOSGateway() && servicePort.value) {
    const host = hostForUrl(window.location.hostname);
    if (host) return 'http://' + host + ':' + servicePort.value;
  }
  return String(window.location.origin + window.location.pathname).replace(/\/+$/, '');
}
