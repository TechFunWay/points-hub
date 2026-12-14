// Mock 数据持久层：数据存 localStorage，刷新页面不丢，方便连续点页面验收。
// 真实后端就绪后整个 src/mock 目录可直接删除。
import { buildSeed } from './seed.js';

const KEY = 'ph.mock.db.v1';

let cache = null;

export function loadDb() {
  if (cache) return cache;
  try {
    const raw = localStorage.getItem(KEY);
    if (raw) { cache = JSON.parse(raw); return cache; }
  } catch (e) { /* 解析失败则重建 */ }
  cache = buildSeed();
  saveDb();
  return cache;
}

export function saveDb() {
  if (!cache) return;
  try { localStorage.setItem(KEY, JSON.stringify(cache)); } catch (e) { /* 配额满时仅内存生效 */ }
}

export function resetDb() {
  cache = buildSeed();
  saveDb();
  return cache;
}

if (typeof window !== 'undefined') {
  // 控制台可用：__phMockReset() 恢复初始演示数据
  window.__phMockReset = () => { resetDb(); window.location.reload(); };
}
