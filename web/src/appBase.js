// 二维码 / 复制链接用的「应用原生地址」基址：由 /pointshub/public/template 的 public_base_url 下发。
// 飞牛网关域下服务端会换成 <当前主机>:<应用端口>（不带 /app/<包名> 前缀）；直连就是当前访问地址。
import { ref } from 'vue';

export const publicBaseUrl = ref('');

export function applyPublicBaseUrl(v) {
  const s = String(v || '').trim().replace(/\/+$/, '');
  if (s) publicBaseUrl.value = s;
}

export function appPublicBase() {
  if (publicBaseUrl.value) return publicBaseUrl.value;
  if (typeof window === 'undefined') return '';
  return String(window.location.origin + window.location.pathname).replace(/\/+$/, '');
}
