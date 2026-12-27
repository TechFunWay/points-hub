let el = null;
let hideTimer = null;

function clearToast() {
  if (hideTimer) { clearTimeout(hideTimer); hideTimer = null; }
  if (el) { el.remove(); el = null; }
}

// toast(msg, msOrOptions)：普通提示默认 1.9 秒自动消失；
// 传 toastError(msg) 的「错误提示」默认常驻，必须由用户手动关闭（点右侧关闭按钮）。
export function toast(msg, msOrOptions) {
  clearToast();
  const opts = msOrOptions && typeof msOrOptions === "object" ? msOrOptions : {};
  const isError = opts.type === "error";
  const box = document.createElement("div");
  box.className = "toast" + (isError ? " toast-error" : "");
  if (isError) box.setAttribute("role", "alert");
  const text = document.createElement("span");
  text.className = "toast-msg";
  text.textContent = msg;
  box.appendChild(text);
  if (isError) {
    const close = document.createElement("button");
    close.type = "button";
    close.className = "toast-close";
    close.setAttribute("aria-label", "关闭错误提示");
    close.textContent = "关闭";
    close.onclick = () => { if (el === box) clearToast(); };
    box.appendChild(close);
  }
  document.body.appendChild(box);
  el = box;
  const ms = Number(msOrOptions);
  const persistent = isError && opts.persist !== false;
  const ttl = persistent ? 0 : (ms > 0 ? ms : (Number(opts.ms) > 0 ? Number(opts.ms) : 1900));
  if (ttl > 0) hideTimer = setTimeout(() => { if (el === box) clearToast(); }, ttl);
}

export function toastError(msg, opts = {}) {
  return toast(msg, Object.assign({ type: "error", persist: true }, opts));
}

// 复制文本：Clipboard API 只在 https 或 localhost 这类安全上下文可用，
// 内网 http（如 172.18.x.x:8915）直接降级到 execCommand；仍失败则返回 false，
// 由调用方自动选中文本让用户长按复制。
export async function copyText(text) {
  const s = String(text == null ? "" : text);
  if (!s) return false;
  if (window.isSecureContext && navigator.clipboard && navigator.clipboard.writeText) {
    try { await navigator.clipboard.writeText(s); return true; } catch (e) { /* 继续降级 */ }
  }
  const ta = document.createElement("textarea");
  ta.value = s;
  ta.setAttribute("readonly", "");
  ta.style.cssText = "position:fixed;top:0;left:0;width:1px;height:1px;padding:0;border:0;outline:0;opacity:0;";
  document.body.appendChild(ta);
  try {
    ta.focus();
    ta.select();
    ta.setSelectionRange(0, s.length);
    return document.execCommand("copy");
  } catch (e) {
    return false;
  } finally {
    document.body.removeChild(ta);
  }
}

// 全选某个节点的文本内容，复制失败时的兜底（移动端长按即可复制）。
export function selectNodeText(node) {
  if (!node) return false;
  try {
    const range = document.createRange();
    range.selectNodeContents(node);
    const sel = window.getSelection();
    sel.removeAllRanges();
    sel.addRange(range);
    return true;
  } catch (e) {
    return false;
  }
}
export function confirmSheet(title, body, okText) {
  return new Promise((resolve) => {
    const mask = document.createElement("div");
    mask.className = "mask";
    const sheet = document.createElement("div");
    sheet.className = "sheet";
    const grab = document.createElement("div");
    grab.className = "grab";
    const h = document.createElement("h3");
    h.textContent = title;
    h.setAttribute("style", "font-size:16px;font-weight:800");
    const d = document.createElement("div");
    d.setAttribute("style", "font-size:11px;color:var(--muted);margin:4px 0 14px");
    d.textContent = body;
    const row = document.createElement("div");
    row.setAttribute("style", "display:flex;gap:8px");
    const ok = document.createElement("button");
    ok.className = "btn pri block";
    ok.textContent = okText || "确认";
    const no = document.createElement("button");
    no.className = "btn gh block";
    no.textContent = "取消";
    row.append(ok, no);
    sheet.append(grab, h, d, row);
    mask.append(sheet);
    document.body.appendChild(mask);
    const done = (v) => { mask.remove(); resolve(v); };
    ok.onclick = () => done(true);
    no.onclick = () => done(false);
    mask.onclick = (e) => { if (e.target === mask) done(false); };
  });
}
