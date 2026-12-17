// 管理员扫成员码时，/s/:token 先把成员识别好，再把结果交给 /a/points 打开录入弹窗。
// 用 sessionStorage 做一次性的页间传递（同一标签页内 replace 路由，不落请求参数）。
const KEY = 'pointshub.admin_scan_pending';
let memoryPending = null;

export function stashAdminScannedMember(member) {
  if (!member || !member.id) return;
  memoryPending = member;
  try { sessionStorage.setItem(KEY, JSON.stringify(member)); } catch (e) { /* 隐私模式用内存兜底 */ }
}

export function takeAdminScannedMember() {
  let member = memoryPending;
  memoryPending = null;
  try {
    const raw = sessionStorage.getItem(KEY);
    sessionStorage.removeItem(KEY);
    if (raw) member = JSON.parse(raw);
  } catch (e) { /* 忽略存储读取失败 */ }
  return member && member.id ? member : null;
}
