// 打印：工牌个人码 / 统一入口码海报。用独立窗口写静态 HTML，避免把打印样式塞进应用页面。
import { siteName } from './site.js';
export function printCard({ title, subtitle = '', lines = [], qr = '', footer = '' }) {
  const w = window.open('', '_blank', 'width=720,height=900');
  if (!w) return;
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
  .foot{margin-top:18px;padding-top:14px;border-top:1px dashed #d8dee9;font-size:11px;color:#8b93a5;line-height:1.7}
  @media print{body{padding:0}.card{border:none;max-width:none}}
</style></head><body><div class="card">
  <div class="brand">${escapeHtml(siteName.value)}</div>
  <h1>${escapeHtml(title)}</h1>
  <div class="sub">${escapeHtml(subtitle)}</div>
  ${qr ? `<img src="${qr}" alt="二维码" />` : ''}
  <div class="lines">${lines.map((l) => `<div>${escapeHtml(l)}</div>`).join('')}</div>
  <div class="foot">${escapeHtml(footer)}</div>
</div><script>window.onload=function(){setTimeout(function(){window.print()},260)}<\/script></body></html>`;
  w.document.write(html);
  w.document.close();
}

function escapeHtml(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}
