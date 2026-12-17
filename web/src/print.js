// 打印：工牌个人码 / 统一入口码海报。用独立窗口写静态 HTML，避免把打印样式塞进应用页面。
import QRCode from 'qrcode';
import { siteName } from './site.js';

// 打印页里的二维码必须是图片数据（data URL）：成员二维码的 url 是 /#/s/<token> 这类页面链接，
// 直接塞进 <img src> 会显示成破图；成员端打印时传入的则已经是 QrCode 组件生成的图片数据。
async function toQrImage(qr) {
  if (!qr) return '';
  if (qr.startsWith('data:image/')) return qr;
  return QRCode.toDataURL(qr, {
    width: 460,
    margin: 1,
    errorCorrectionLevel: 'M',
    color: { dark: '#0f1729', light: '#ffffff' },
  });
}

export async function printCard({ title, subtitle = '', lines = [], qr = '', footer = '' }) {
  const w = window.open('', '_blank', 'width=720,height=900');
  if (!w) return;
  // 先同步开窗保住用户点击手势，再异步生成二维码图片，避免被浏览器当作弹窗拦截。
  let qrSrc = '';
  if (qr) {
    try { qrSrc = await toQrImage(qr); } catch (e) { console.error('二维码生成失败', e); }
  }
  const html = `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8" />
<title>${escapeHtml(title)}</title>
<style>
  *{box-sizing:border-box;margin:0;padding:0}
  body{font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",sans-serif;color:#0f1729;background:#fff;padding:32px}
  .card{max-width:420px;margin:0 auto;border:1.5px solid #d8dee9;border-radius:18px;padding:28px 26px;text-align:center}
  .brand{font-size:11px;font-weight:800;letter-spacing:.18em;color:#4f46e5;text-transform:uppercase}
  h1{font-size:22px;font-weight:800;margin:10px 0 4px;letter-spacing:-.4px}
  .sub{font-size:12px;color:#6b7488;line-height:1.7}
  img{width:230px;height:230px;display:block;margin:20px auto 14px}
  .lines{margin-top:6px;font-size:13px;line-height:2;color:#2b3448}
  .lines b{font-variant-numeric:tabular-nums}
  .qrwarn{margin:20px auto 14px;padding:28px 12px;border:1px dashed #d8dee9;border-radius:12px;font-size:12px;color:#b91c1c}
  .foot{margin-top:18px;padding-top:14px;border-top:1px dashed #d8dee9;font-size:11px;color:#8b93a5;line-height:1.7}
  @media print{body{padding:0}.card{border:none;max-width:none}}
</style></head><body><div class="card">
  <div class="brand">${escapeHtml(siteName.value)}</div>
  <h1>${escapeHtml(title)}</h1>
  <div class="sub">${escapeHtml(subtitle)}</div>
  ${qrSrc ? `<img src="${escapeHtml(qrSrc)}" alt="二维码" />` : (qr ? '<div class="qrwarn">二维码生成失败，请关闭后重试</div>' : '')}
  <div class="lines">${lines.map((l) => `<div>${escapeHtml(l)}</div>`).join('')}</div>
  <div class="foot">${escapeHtml(footer)}</div>
</div><script>window.onload=function(){setTimeout(function(){window.print()},260)}<\/script></body></html>`;
  w.document.write(html);
  w.document.close();
}

function escapeHtml(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}
