<script setup>
import { ref, computed, nextTick, onMounted, onUnmounted } from 'vue';
import { useRouter } from 'vue-router';
import Shell from './Shell.vue';
import DataList from '../../components/DataList.vue';
import Icon from '../../components/Icon.vue';
import { call, upload, downloadFile } from '../../api.js';
import { toast, toastError, confirmSheet } from '../../ui.js';
import { terms } from '../../terms.js';
import { takeAdminScannedMember } from '../../utils/adminScan.js';
import jsQR from 'jsqr';

const router = useRouter();

// 页面 = 积分流水列表；录入收进「添加记录」弹窗，避免表单长期占满首屏。
const rows = ref([]);
const total = ref(0);
const page = ref(1);
const size = 20;
const loading = ref(false);
const tab = ref('all'); // all | plus | minus
const sort = ref('newest');
const filterOpen = ref(false);
const draft = ref({ q: '', category: '', from: '', to: '' });
const applied = ref({ q: '', category: '', from: '', to: '' });
const activeCount = computed(() => Object.values(applied.value).filter(Boolean).length);
// 长备注默认两行截断，点一下展开全文；用 id 集合记录展开项。
const expandedReasons = ref(new Set());
function toggleReason(id) {
  const next = new Set(expandedReasons.value);
  if (next.has(id)) next.delete(id); else next.add(id);
  expandedReasons.value = next;
}

const members = ref([]);
const categories = ref([]);
const reasons = ref([]);

const showAdd = ref(false);
const busy = ref(false);
const undoingId = ref(0);
const tagInput = ref('');
const importResult = ref(null);
const form = ref({ member_id: '', reward: true, category: '', amount: '10', reason: '', tags: [] });
const scanSource = ref(false);

// 成员用可搜索下拉：原生 select 在大量成员时不好找，也容易被固定高度裁字。
const memberQuery = ref('');
const memberOpen = ref(false);
const memberIndex = ref(0);
const selectedMember = computed(() => members.value.find((m) => m.id === form.value.member_id));
const filteredMembers = computed(() => {
  const q = memberQuery.value.trim().toLowerCase();
  const sel = selectedMember.value;
  // 已选中时输入框显示「姓名（编号）」，再次聚焦不应把它当成搜索词。
  if (!q || (sel && q === `${sel.name}（${sel.code}）`.toLowerCase())) return members.value;
  return members.value.filter((m) => String(m.name).toLowerCase().includes(q) || String(m.code).toLowerCase().includes(q));
});

function openMemberPicker() {
  memberOpen.value = true;
  // 再次打开时高亮当前已选成员，方便直接换人。
  const i = filteredMembers.value.findIndex((m) => m.id === form.value.member_id);
  memberIndex.value = i >= 0 ? i : 0;
}
// 选完人后焦点仍在输入框，再点不会触发 focus；补 click 打开。
// 文本是「姓名（编号）」展示态时全选，直接输入即开始搜索换人。
function onMemberClick(e) {
  if (!memberOpen.value) openMemberPicker();
  const sel = selectedMember.value;
  if (sel && e.currentTarget && e.currentTarget.select && memberQuery.value.trim().toLowerCase() === `${sel.name}（${sel.code}）`.toLowerCase()) {
    e.currentTarget.select();
  }
}
function onMemberQuery() { form.value.member_id = ''; memberOpen.value = true; memberIndex.value = 0; }
function pickMember(m) {
  form.value.member_id = m.id;
  memberQuery.value = `${m.name}（${m.code}）`;
  memberOpen.value = false;
}
function moveMember(step) {
  if (!memberOpen.value) { memberOpen.value = true; return; }
  const n = filteredMembers.value.length;
  if (!n) return;
  memberIndex.value = (memberIndex.value + step + n) % n;
}
function chooseMember() {
  if (!memberOpen.value) return;
  const sel = selectedMember.value;
  if (sel && memberQuery.value.trim().toLowerCase() === `${sel.name}（${sel.code}）`.toLowerCase()) {
    memberOpen.value = false;
    return;
  }
  const m = filteredMembers.value[memberIndex.value] || filteredMembers.value[0];
  if (m) pickMember(m);
}
// 点击面板内的按钮（如「清空」）会立刻移除该按钮，等到 document 收到冒泡时
// e.target 已脱离文档，closest 会误判成「点了外部」。改用事件派发时缓存的路径判断。
function pathHasClass(e, cls) {
  const path = typeof e.composedPath === 'function' ? e.composedPath() : [];
  if (path.length) return path.some((n) => n && n.classList && n.classList.contains(cls));
  return !!(e.target.closest && e.target.closest('.' + cls));
}
function onDocClick(e) {
  if (memberOpen.value && !pathHasClass(e, 'mpicker')) memberOpen.value = false;
}
onMounted(() => document.addEventListener('click', onDocClick));
onUnmounted(() => { document.removeEventListener('click', onDocClick); stopCamera(); });

function ledgerParams(withPage) {
  const params = new URLSearchParams();
  if (withPage) {
    params.set('page', String(page.value));
    params.set('size', String(size));
  }
  params.set('sort', sort.value);
  if (tab.value !== 'all') params.set('direction', tab.value);
  ['q', 'category', 'from', 'to'].forEach((k) => {
    if (applied.value[k]) params.set(k, applied.value[k]);
  });
  return params.toString();
}

async function load() {
  loading.value = true;
  try {
    const d = await call('/pointshub/admin/ledger?' + ledgerParams(true), { admin: true });
    rows.value = d.items || [];
    total.value = d.total || 0;
  } catch (e) { rows.value = []; total.value = 0; } finally { loading.value = false; }
}

function onSort() { page.value = 1; load(); }
function toggleFilter() {
  if (!filterOpen.value) draft.value = { ...applied.value };
  filterOpen.value = !filterOpen.value;
}
function applyFilter() {
  if (draft.value.from && draft.value.to && draft.value.from > draft.value.to) {
    return toastError('开始日期不能晚于结束日期');
  }
  applied.value = { ...draft.value };
  page.value = 1;
  filterOpen.value = false;
  load();
}
function resetFilter() {
  draft.value = { q: '', category: '', from: '', to: '' };
  applied.value = { q: '', category: '', from: '', to: '' };
  page.value = 1;
  load();
}
function exportCsv() {
  downloadFile('/pointshub/admin/export/ledger?' + ledgerParams(false), terms.value.points + '流水.csv');
}

async function loadMembers() {
  // 成员下拉要覆盖全员：底座分页上限 100，这里按页取完（通常 1-2 页）。
  try {
    const all = [];
    let pageNo = 1;
    let totalCount = 1;
    while (all.length < totalCount && pageNo <= 20) {
      const d = await call(`/pointshub/admin/members?page=${pageNo}&size=100&status=active`, { admin: true });
      const items = d.items || [];
      all.push(...items);
      totalCount = d.total || 0;
      if (!items.length) break;
      pageNo++;
    }
    members.value = all.sort((a, b) => String(a.code).localeCompare(String(b.code), 'zh-CN'));
  } catch (e) { members.value = []; }
}

async function loadMeta() {
  try {
    const d = await call('/business-configs', { admin: true });
    const map = {};
    (d.items || []).forEach((x) => { map[x.key] = x.value; });
    categories.value = (map.points_categories && map.points_categories.items) || [];
    reasons.value = (map.common_reasons && map.common_reasons.items) || [];
  } catch (e) { /* 配置读取失败时用默认分类 */ }
}

onMounted(() => {
  load(); loadMembers(); loadMeta();
  // 手机微信「扫一扫」走 /s/:token，管理员会话识别好成员后会把结果暂存到这里；
  // 进入积分录入页时自动打开添加记录弹窗并带出成员，不切换管理员登录身份。
  const scanned = takeAdminScannedMember();
  if (scanned) useScannedMember(scanned);
});

function pickTab(t) { tab.value = t; page.value = 1; load(); }
function flip(n) { page.value = Math.max(1, Math.min(Math.ceil(total.value / size) || 1, page.value + n)); load(); }

const categoryOptions = computed(() => {
  const names = categories.value.map((c) => c.name);
  const fallback = ['奖励加分', '处罚扣分'];
  return [...new Set([...names, ...fallback])];
});

function openAdd() {
  form.value = { member_id: '', reward: true, category: '', amount: '10', reason: '', tags: [] };
  scanSource.value = false;
  memberQuery.value = '';
  memberOpen.value = false;
  memberIndex.value = 0;
  tagInput.value = '';
  showAdd.value = true;
}

// ---- 管理端扫码识别成员：只带出成员身份，操作人仍是当前登录管理员 ----
const showScan = ref(false);
const scanVideo = ref(null);
const photoInput = ref(null);
const scanText = ref('');
const scanStatus = ref('');
const scanBusy = ref(false);
const scanCameraOn = ref(false);
let scanStream = null;
let scanTimer = 0;
let scanDetector = null;
let scanCanvas = null;
// 手机局域网 HTTP（非安全上下文）下浏览器不给网页摄像头权限；此时不白等 startCamera，
// 直接调起 input capture 的原生相机拍照识别（系统相机，不需要 HTTPS）。
const webCameraBlocked = ref(typeof window !== 'undefined' && (window.isSecureContext === false || !navigator.mediaDevices || !navigator.mediaDevices.getUserMedia));

// 手机 Edge / 局域网 HTTP 下浏览器不一定有 BarcodeDetector（或根本不开摄像头）；
// 纯 JS 的 jsQR 兜底：上传/拍照的二维码图片照样能解出来。
function decodeQrWithJs(source) {
  const w = source.videoWidth || source.naturalWidth || source.width || 0;
  const h = source.videoHeight || source.naturalHeight || source.height || 0;
  if (!w || !h) return '';
  const scale = Math.min(1, 720 / Math.max(w, h));
  const cw = Math.max(1, Math.round(w * scale));
  const ch = Math.max(1, Math.round(h * scale));
  if (!scanCanvas) scanCanvas = document.createElement('canvas');
  scanCanvas.width = cw; scanCanvas.height = ch;
  const ctx = scanCanvas.getContext('2d', { willReadFrequently: true });
  if (!ctx) return '';
  ctx.drawImage(source, 0, 0, cw, ch);
  const image = ctx.getImageData(0, 0, cw, ch);
  const code = jsQR(image.data, cw, ch);
  return code && code.data ? code.data : '';
}

function stopScanTimer() {
  if (scanTimer) { clearTimeout(scanTimer); scanTimer = 0; }
}
function stopCamera() {
  stopScanTimer();
  if (scanStream) { scanStream.getTracks().forEach((t) => t.stop()); scanStream = null; }
  scanCameraOn.value = false;
  scanDetector = null;
  if (scanVideo.value) scanVideo.value.srcObject = null;
}
function closeScan() {
  stopCamera();
  showScan.value = false;
  scanText.value = '';
  scanStatus.value = '';
  scanBusy.value = false;
}
function openScan() {
  scanText.value = '';
  scanStatus.value = '';
  showScan.value = true;
  if (webCameraBlocked.value) {
    scanStatus.value = '正在调起系统相机拍照识别…也可直接用微信「扫一扫」扫成员码。';
    nextTick(() => { if (photoInput.value) photoInput.value.click(); });
    return;
  }
  nextTick(() => startCamera());
}

function onPhotoCancel() {
  if (!scanBusy.value) scanStatus.value = '未拍照。可再点下方「拍照识别」，或直接用微信「扫一扫」扫成员码。';
}
function scheduleScanResume() {
  stopScanTimer();
  scanTimer = window.setTimeout(scanFrame, 2200);
}
async function scanFrame() {
  scanTimer = 0;
  if (!showScan.value || !scanCameraOn.value || scanBusy.value) return;
  try {
    if (scanVideo.value && scanVideo.value.readyState >= 2) {
      let raw = '';
      if (scanDetector) {
        const codes = await scanDetector.detect(scanVideo.value);
        if (codes && codes.length) raw = codes[0].rawValue || '';
      } else {
        raw = decodeQrWithJs(scanVideo.value);
      }
      if (raw) { await resolveScan(raw, true); return; }
    }
  } catch (e) { /* 单帧识别失败忽略，继续下一帧 */ }
  if (showScan.value && scanCameraOn.value) scanTimer = window.setTimeout(scanFrame, 260);
}
async function startCamera() {
  stopCamera();
  if (!showScan.value) return;
  if (window.isSecureContext === false) {
    scanStatus.value = '当前是 HTTP 地址，浏览器不允许网页直接开摄像头。已登录管理员时可用微信「扫一扫」扫成员码，或用下方上传/拍照识别二维码，也可手动输入。';
    return;
  }
  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
    scanStatus.value = '当前环境无法打开摄像头。已登录管理员时可用微信「扫一扫」扫成员码，或上传/拍照识别二维码、手动输入。';
    return;
  }
  scanStatus.value = '正在打开摄像头…';
  try {
    const stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
    if (!showScan.value) { stream.getTracks().forEach((t) => t.stop()); return; }
    scanStream = stream;
    await nextTick();
    if (scanVideo.value) { scanVideo.value.srcObject = stream; try { await scanVideo.value.play(); } catch (e) { /* 忽略自动播放限制 */ } }
    if (typeof BarcodeDetector !== 'undefined') {
      try { scanDetector = new BarcodeDetector({ formats: ['qr_code'] }); } catch (e) { scanDetector = null; }
    } else {
      scanDetector = null;
    }
    scanCameraOn.value = true;
    scanStatus.value = '';
    stopScanTimer();
    scanTimer = window.setTimeout(scanFrame, 350);
  } catch (e) {
    stopCamera();
    scanStatus.value = '摄像头未开启：请在浏览器允许摄像头权限；也可用微信「扫一扫」扫成员码，或上传/拍照识别二维码、手动输入。';
  }
}
// 把扫到的文本解析成 /ledger/scan 的请求体：个人码链接 / 原始个人码 → token，其它 → 查询码。
function parseScanPayload(text) {
  const raw = String(text == null ? '' : text).trim();
  if (!raw) return { ok: false, error: '请扫描员工二维码，或输入个人码 / 查询码' };
  const m = raw.match(/#\/s\/([A-Za-z0-9_-]+)/);
  if (m) return { ok: true, body: { token: m[1] } };
  if (/^[A-Za-z0-9]{20,64}$/.test(raw)) return { ok: true, body: { token: raw } };
  if (/#\/q(?:[?/#]|$)/.test(raw)) return { ok: false, error: '这是统一入口码，不含员工身份信息；请扫员工的个人二维码或工牌' };
  if (/^https?:\/\//i.test(raw) || raw.includes('#/')) return { ok: false, error: '没有识别到员工个人二维码，请扫员工「我的二维码」或管理端打印的工牌' };
  if (/\s/.test(raw) || raw.length > 32) return { ok: false, error: '未识别到有效的员工码，请扫码或输入查询码' };
  return { ok: true, body: { query_code: raw } };
}
function resolveScanText() { resolveScan(scanText.value, false); }
async function resolveScan(raw, fromCamera = false) {
  if (scanBusy.value) return;
  // 这是成员的兑换凭证二维码：不是员工身份码，转到「兑换审核」的扫码核销里识别兑换信息。
  // 仍用当前管理员登录态，不切换成员令牌。
  const redeem = String(raw == null ? '' : raw).match(/#\/r\/([A-Za-z0-9_-]+)/);
  if (redeem) {
    closeScan();
    router.push({ path: '/a/audit', query: { scan: redeem[1] } });
    return;
  }
  const parsed = parseScanPayload(raw);
  if (!parsed.ok) {
    scanStatus.value = parsed.error;
    if (fromCamera) scheduleScanResume();
    return;
  }
  scanBusy.value = true;
  scanStatus.value = '';
  try {
    const m = await call('/pointshub/admin/ledger/scan', { method: 'POST', admin: true, body: parsed.body, quiet: true });
    closeScan();
    useScannedMember(m);
  } catch (e) {
    scanStatus.value = (e && e.message) || '未找到对应成员或已停用';
    if (fromCamera) scheduleScanResume();
  } finally { scanBusy.value = false; }
}
function useScannedMember(m) {
  if (!m || !m.id) { toastError('未识别到成员，请重试'); return; }
  openAdd();
  form.value.member_id = m.id;
  memberQuery.value = m.name + '（' + m.code + '）';
  if (!members.value.some((x) => x.id === m.id)) members.value.push(m);
  scanSource.value = true;
  toast('已识别 ' + m.name + '（' + m.code + '），请填写加减分');
}
async function scanFromImage(e) {
  const file = e.target.files && e.target.files[0];
  if (!file) return;
  scanStatus.value = '';
  scanBusy.value = true;
  let url = '';
  try {
    url = URL.createObjectURL(file);
    const img = await new Promise((resolve, reject) => {
      const im = new Image();
      im.onload = () => resolve(im);
      im.onerror = () => reject(new Error('图片读取失败'));
      im.src = url;
    });
    let raw = '';
    if (typeof BarcodeDetector !== 'undefined') {
      try {
        const codes = await new BarcodeDetector({ formats: ['qr_code'] }).detect(img);
        if (codes && codes.length) raw = codes[0].rawValue || '';
      } catch (err) { /* 原生识别失败时用 jsQR 兜底 */ }
    }
    if (!raw) raw = decodeQrWithJs(img);
    if (!raw) { scanStatus.value = '图片里没有识别到二维码，请换一张清晰的图片'; return; }
    scanBusy.value = false;
    await resolveScan(raw, false);
  } catch (err) {
    scanBusy.value = false;
    scanStatus.value = '二维码图片识别失败，请换一张清晰的图片或手动输入';
  } finally {
    if (url) URL.revokeObjectURL(url);
    scanBusy.value = false;
    e.target.value = '';
  }
}

function addTag() {
  const t = tagInput.value.trim().replace(/[,，]/g, '');
  if (!t) return;
  if (form.value.tags.length >= 6) return toastError('最多 6 个标签');
  if (!form.value.tags.includes(t)) form.value.tags.push(t);
  tagInput.value = '';
}
function removeTag(t) { form.value.tags = form.value.tags.filter((x) => x !== t); }
function onTagKey(e) {
  if (e.key === 'Enter' || e.key === ',' || e.key === '，') {
    e.preventDefault();
    addTag();
  }
}

async function submit() {
  if (!form.value.member_id) return toastError('请从下拉中选择' + terms.value.member);
  const n = Number(form.value.amount);
  if (!n || n < 1) return toastError('分值需为 1-100000 的正整数');
  busy.value = true;
  try {
    const d = await call('/pointshub/admin/ledger', {
      method: 'POST',
      admin: true,
      body: {
        member_id: Number(form.value.member_id),
        reward: form.value.reward,
        amount: n,
        category: form.value.category,
        reason: form.value.reason.trim(),
        tags: form.value.tags,
        source: scanSource.value ? 'admin_scan' : 'admin_manual',
      },
    });
    toast((form.value.reward ? '已加 ' : '已扣 ') + n + ' 分，当前余额 ' + d.balance);
    const picked = members.value.find((x) => x.id === Number(form.value.member_id));
    if (picked) picked.balance = d.balance;
    showAdd.value = false;
    scanSource.value = false;
    page.value = 1;
    await load();
  } catch (e) { /* toast 已提示 */ } finally { busy.value = false; }
}

async function importCsv(e) {
  const f = e.target.files && e.target.files[0];
  if (!f) return;
  const fd = new FormData();
  fd.append('file', f);
  try {
    const d = await upload('/pointshub/admin/ledger/import', fd, { admin: true });
    importResult.value = d;
    toast(`导入成功 ${d.success} 条，失败 ${d.failed} 条`);
    page.value = 1;
    await Promise.all([load(), loadMembers()]);
  } catch (err) { /* toast 已提示 */ } finally { e.target.value = ''; }
}

function downloadTemplate() {
  const header = '编号,类型,分值,分类,备注,标签,时间';
  const rows = [
    'A001,奖励加分,10,奖励加分,首件合格,安全/5S,2026-12-13 09:30',
    'A002,处罚扣分,5,处罚扣分,批量不良返工,,2026-12-13 10:00',
  ];
  const content = '\uFEFF' + [header, ...rows].join('\r\n');
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }));
  a.download = terms.value.points + '导入模板.csv';
  a.click();
  URL.revokeObjectURL(a.href);
}

function fmtTime(t) {
  if (!t) return '—';
  const d = new Date(t);
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}
function memberName(r) { return r.member_name || '已删除成员'; }

async function undoRow(r) {
  if (!r.can_undo) return toastError(r.undo_reason || '该记录不能直接撤销');
  const change = r.delta > 0 ? '+' + r.delta : String(r.delta);
  const detail = r.reason ? '\n备注：' + r.reason : '';
  const ok = await confirmSheet(
    '撤销这条' + terms.value.points + '记录',
    memberName(r) + ' ' + change + ' 分（' + (r.category || '未分类') + '）' + detail + '\n撤销后这条记录会从流水与余额中移除，且不可恢复。',
    '确认撤销'
  );
  if (!ok) return;
  undoingId.value = r.id;
  try {
    const d = await call('/pointshub/admin/ledger/' + r.id, { method: 'DELETE', admin: true });
    toast('已撤销，' + (d.member_name || memberName(r)) + ' 当前余额 ' + d.balance + ' 分');
    await Promise.all([load(), loadMembers()]);
  } catch (e) { /* toast 已提示 */ } finally { undoingId.value = 0; }
}

const cols = computed(() => [
  { key: 'member', label: terms.value.member, role: 'title' },
  { key: 'change', label: '积分变化', role: 'status' },
  { key: 'category', label: '分类' },
  { key: 'reason', label: '备注', class: 'col-reason' },
  { key: 'tags', label: '标签' },
  { key: 'occurred_at', label: '时间', mobile: 'hide' },
  { key: 'actions', label: '操作', role: 'actions', align: 'center', width: '84px' },
]);
</script>

<template>
  <Shell>
    <div class="points-top">
      <div class="points-bar">
        <div class="points-row">
          <div class="ph-title"><h3>{{ terms.points }}流水</h3><span class="kbadge">共 {{ total }} 条</span></div>
          <div class="ph-actions">
            <button class="btn gh sm scan-btn" @click="openScan"><Icon name="scan" style="width:14px;height:14px" />扫码识别{{ terms.member }}</button>
            <router-link class="btn gh sm" to="/a/points/batch"><Icon name="users" style="width:14px;height:14px" />批量录入</router-link>
            <button class="btn pri sm" @click="openAdd"><Icon name="plus" style="width:14px;height:14px" />添加记录</button>
          </div>
        </div>
        <div class="points-row tools">
          <div class="seg-tabs" role="tablist">
            <button :class="{ on: tab === 'all' }" @click="pickTab('all')">全部</button>
            <button :class="{ on: tab === 'plus' }" @click="pickTab('plus')">加分</button>
            <button :class="{ on: tab === 'minus' }" @click="pickTab('minus')">扣分</button>
          </div>
          <div class="tool-actions">
            <select class="sortsel" v-model="sort" aria-label="排序" @change="onSort">
              <option value="newest">最新优先</option>
              <option value="oldest">最早优先</option>
              <option value="points_desc">分值从高到低</option>
              <option value="points_asc">分值从低到高</option>
            </select>
            <button class="btn gh sm filterbtn" :class="{ on: filterOpen }" @click="toggleFilter">
              <Icon name="filter" style="width:13px;height:13px" />筛选
              <span v-if="activeCount" class="fcount">{{ activeCount }}</span>
            </button>
            <label class="btn gh sm" style="cursor:pointer">导入 CSV<input type="file" accept=".csv" style="display:none" @change="importCsv" /></label>
            <button class="btn gh sm" @click="exportCsv">导出 CSV</button>
          </div>
        </div>
      </div>
      <div v-if="activeCount && !filterOpen" class="filter-tip">
        已应用 {{ activeCount }} 个筛选条件 · <button type="button" class="linkbtn" @click="resetFilter">清除</button>
      </div>
    </div>

    <div v-if="filterOpen" class="pane filter-pane">
      <div class="filters">
        <div class="fld"><label>成员 / 备注 / 标签</label><input v-model="draft.q" placeholder="姓名、编号、备注或标签" @keyup.enter="applyFilter" /></div>
        <div class="fld">
          <label>分类</label>
          <select v-model="draft.category">
            <option value="">全部分类</option>
            <option v-for="c in categoryOptions" :key="c" :value="c">{{ c }}</option>
          </select>
        </div>
        <div class="fld"><label>开始日期</label><input v-model="draft.from" type="date" /></div>
        <div class="fld"><label>结束日期</label><input v-model="draft.to" type="date" /></div>
        <div class="filter-actions">
          <button class="btn gh sm" @click="resetFilter">重置</button>
          <button class="btn pri sm" @click="applyFilter">查询</button>
        </div>
      </div>
    </div>

    <div class="hintline points-hint">
      批量录入：点右上「批量录入」按{{ terms.group }}加载成员逐人填写；也可<button type="button" class="linkbtn" @click="downloadTemplate">下载 CSV 模板</button>，按「编号、类型、分值、分类、备注、标签、时间」填好后导入，失败行会逐行提示。
    </div>

    <div class="pane points-list">
      <DataList :columns="cols" :rows="rows" row-key="id" :loading="loading" :empty-text="'还没有' + terms.points + '记录，点右上「添加记录」开始'">
        <template #cell-member="{ row: r }">
          <span class="who">
            <span class="ua">{{ memberName(r)[0] }}</span>
            <span><b>{{ memberName(r) }}</b><span>{{ r.member_code || '—' }}</span></span>
          </span>
        </template>
        <template #mobile-title="{ row: r }">
          <span class="ua">{{ memberName(r)[0] }}</span>
          <span class="dl-id"><b>{{ memberName(r) }}</b><span>{{ r.member_code || '—' }} · {{ fmtTime(r.occurred_at) }}</span></span>
        </template>
        <template #cell-change="{ row: r }">
          <span class="chg" :class="r.delta > 0 ? 'in' : 'out'">
            <span class="chg-ic"><Icon :name="r.delta > 0 ? 'plus' : 'minus'" /></span>
            <b class="num">{{ r.delta > 0 ? '+' + r.delta : r.delta }}</b>
          </span>
        </template>
        <template #cell-category="{ row: r }">
          <span class="pill" :class="r.delta > 0 ? 'ok' : 'no'">{{ r.category || (r.delta > 0 ? '奖励加分' : '处罚扣分') }}</span>
        </template>
        <template #cell-reason="{ row: r }">
          <span
            class="reason-text"
            :class="{ open: expandedReasons.has(r.id), 'is-empty': !r.reason }"
            :title="r.reason || ''"
            @click="toggleReason(r.id)"
          >{{ r.reason || '—' }}</span>
        </template>
        <template #cell-tags="{ row: r }">
          <span v-if="r.tags && r.tags.length" class="taglist">
            <span v-for="t in r.tags.slice(0, 2)" :key="t" class="ptag">{{ t }}</span>
            <span v-if="r.tags.length > 2" class="ptag more">+{{ r.tags.length - 2 }}</span>
          </span>
          <span v-else class="dash">—</span>
        </template>
        <template #cell-occurred_at="{ row: r }"><span class="time-text num">{{ fmtTime(r.occurred_at) }}</span></template>
        <template #cell-actions="{ row: r }">
          <button class="btn gh sm undo-btn" :disabled="undoingId === r.id" :title="r.can_undo ? '撤销这条录错的记录' : (r.undo_reason || '不可撤销')" @click="undoRow(r)">{{ undoingId === r.id ? '撤销中…' : '撤销' }}</button>
        </template>
      </DataList>

      <div class="pager" v-if="total > size">
        <span>共 {{ total }} 条 · 第 {{ page }} / {{ Math.ceil(total / size) }} 页</span>
        <div style="display:flex;gap:6px">
          <button class="btn gh sm" :disabled="page <= 1" @click="flip(-1)">上一页</button>
          <button class="btn gh sm" :disabled="page >= Math.ceil(total / size)" @click="flip(1)">下一页</button>
        </div>
      </div>
    </div>

    <div v-if="showAdd" class="mask" @click.self="showAdd = false">
      <div class="sheet points-sheet">
        <div class="grab" />
        <h3 class="sheet-title">添加{{ terms.points }}记录</h3>
        <div class="sheet-sub">录错可在流水列表点「撤销」纠正；正负分分别记入奖励与处罚流水</div>

        <div class="pform">
          <div class="fld">
            <label>{{ terms.member }}</label>
            <div class="mpicker">
              <input
                v-model="memberQuery"
                :placeholder="'搜索姓名或编号'"
                autocomplete="off"
                @focus="openMemberPicker"
                @click="onMemberClick"
                @input="onMemberQuery"
                @keydown.down.prevent="moveMember(1)"
                @keydown.up.prevent="moveMember(-1)"
                @keydown.enter.prevent="chooseMember"
                @keydown.esc="memberOpen = false"
              />
              <span class="mp-arrow"><Icon name="back" /></span>
              <div v-if="memberOpen" class="mp-list">
                <button
                  v-for="(m, i) in filteredMembers"
                  :key="m.id"
                  type="button"
                  class="mp-item"
                  :class="{ on: i === memberIndex }"
                  @mousedown.prevent="pickMember(m)"
                >
                  <span class="mp-name"><b>{{ m.name }}</b><em>{{ m.code }}</em></span>
                  <span class="mp-bal">余额 {{ m.balance }} 分</span>
                </button>
                <div v-if="!filteredMembers.length" class="mp-empty">没有匹配的{{ terms.member }}</div>
              </div>
            </div>
          </div>

          <div class="fld">
            <label>{{ terms.points }}类型</label>
            <div class="seg">
              <button type="button" :class="{ on: form.reward }" class="in" @click="form.reward = true; form.category = ''">
                <Icon name="plus" />奖励加分
              </button>
              <button type="button" :class="{ on: !form.reward }" class="out" @click="form.reward = false; form.category = ''">
                <Icon name="minus" />处罚扣分
              </button>
            </div>
          </div>

          <div class="two">
            <div class="fld">
              <label>分值</label>
              <input v-model="form.amount" inputmode="numeric" placeholder="正整数" />
            </div>
            <div class="fld">
              <label>分类（可选）</label>
              <select v-model="form.category">
                <option value="">按类型默认</option>
                <option v-for="c in categoryOptions" :key="c" :value="c">{{ c }}</option>
              </select>
            </div>
          </div>

          <div class="fld">
            <label>备注</label>
            <textarea v-model="form.reason" rows="3" maxlength="255" placeholder="如：首件合格 / 批量不良返工，可多行输入"></textarea>
            <div v-if="reasons.length" class="quick-reasons">
              <button v-for="r in reasons.slice(0, 4)" :key="r" type="button" class="qchip" :class="{ on: form.reason === r }" @click="form.reason = r">{{ r }}</button>
            </div>
          </div>

          <div class="fld">
            <label>标签（可选，回车添加）</label>
            <div class="tagbox">
              <span v-for="t in form.tags" :key="t" class="ptag editable">{{ t }}<button type="button" aria-label="移除标签" @click="removeTag(t)">×</button></span>
              <input v-model="tagInput" maxlength="16" placeholder="如：安全、5S、新人" @keydown="onTagKey" @blur="addTag" />
            </div>
          </div>
        </div>

        <div class="sheet-actions">
          <button class="btn gh" @click="showAdd = false">取消</button>
          <button class="btn pri" :disabled="busy" @click="submit">{{ busy ? '录入中…' : '确认录入' }}</button>
        </div>
      </div>
    </div>

    <!-- 扫码识别成员：只用管理员登录态调用，不会切换成成员登录 -->
    <div v-if="showScan" class="mask" @click.self="closeScan">
      <div class="sheet points-sheet scan-sheet">
        <div class="grab" />
        <h3 class="sheet-title">扫码识别{{ terms.member }}</h3>
        <div class="sheet-sub">只识别{{ terms.member }}身份，仍用当前管理员账号录入；不会切换登录身份</div>

        <div class="scan-box">
          <video ref="scanVideo" class="scan-video" muted playsinline></video>
          <div v-if="!scanCameraOn" class="scan-ph">
            <Icon name="scan" style="width:30px;height:30px" />
            <span>{{ scanStatus || '正在打开摄像头…' }}</span>
          </div>
          <div v-else class="scan-frame" aria-hidden="true"></div>
        </div>
        <div v-if="scanCameraOn && scanStatus" class="scan-status" role="status">{{ scanStatus }}</div>
        <div class="scan-tip">手机端可直接用微信「扫一扫」扫{{ terms.member }}的「我的二维码」或工牌：当前已登录管理员会自动识别并回到本页录入，不会跳去成员登录。也可对准摄像头、用扫码枪或手动输入。</div>

        <div class="fld" style="margin-top:10px">
          <label>手动输入 / 扫码枪输入</label>
          <div class="scan-manual">
            <input v-model="scanText" placeholder="员工码链接、个人码或查询码" autocomplete="off" @keydown.enter.prevent="resolveScanText" />
            <button class="btn pri" :disabled="scanBusy" type="button" @click="resolveScanText">识别</button>
          </div>
        </div>

        <div class="scan-tools">
          <label class="btn gh sm" style="cursor:pointer">上传二维码图片<input class="scan-file" type="file" accept="image/*" style="display:none" @change="scanFromImage" /></label>
          <label class="btn sm" :class="webCameraBlocked ? 'pri' : 'gh'" style="cursor:pointer">拍照识别<input ref="photoInput" class="scan-file" type="file" accept="image/*" capture="environment" style="display:none" @change="scanFromImage" @cancel="onPhotoCancel" /></label>
          <button v-if="!webCameraBlocked" class="btn gh sm" type="button" @click="startCamera">重新打开摄像头</button>
        </div>
        <button class="btn block" style="margin-top:8px;color:var(--muted)" type="button" @click="closeScan">取消</button>
      </div>
    </div>

    <div v-if="importResult" class="mask" @click.self="importResult = null">
      <div class="sheet points-sheet">
        <div class="grab" />
        <h3 class="sheet-title">导入结果</h3>
        <div class="sheet-sub">成功 {{ importResult.success }} 条，失败 {{ importResult.failed }} 条</div>
        <div v-if="importResult.errors && importResult.errors.length" class="err-list">
          <div v-for="(e, i) in importResult.errors" :key="i" class="srow">
            <span>第 {{ e.line }} 行</span>
            <span class="errmsg">{{ e.message }}</span>
          </div>
        </div>
        <div v-else class="all-ok">全部行导入成功</div>
        <div class="sheet-actions">
          <button class="btn gh" @click="downloadTemplate">下载模板</button>
          <button class="btn pri" @click="importResult = null">知道了</button>
        </div>
      </div>
    </div>
  </Shell>
</template>

<style scoped>
.points-top { position: sticky; top: 60px; z-index: 7; background: var(--bg); padding-bottom: 10px; }
.points-bar { display: flex; flex-direction: column; gap: 10px; background: var(--card); border: 1px solid var(--line); border-radius: 14px; padding: 11px 14px; }
.points-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap; }
.ph-actions { display: flex; align-items: center; gap: 6px; }
.ph-title { display: flex; align-items: baseline; gap: 8px; }
.ph-title h3 { font-size: calc(14px * var(--font-scale, 1)); font-weight: 800; }
.tool-actions { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin-left: auto; }
.sortsel { height: 32px; border: 1px solid var(--line); background: var(--card2); color: var(--ink); border-radius: 9px; padding: 0 8px; font-size: calc(12px * var(--font-scale, 1)); }
.filterbtn.on { border-color: color-mix(in srgb, var(--b500) 45%, transparent); color: var(--b600); background: var(--b50); }
.fcount { display: inline-flex; align-items: center; justify-content: center; min-width: 15px; height: 15px; padding: 0 4px; border-radius: 999px; background: var(--b600); color: #fff; font-size: calc(9.5px * var(--font-scale, 1)); font-weight: 800; margin-left: 2px; }
.filter-tip { font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); padding: 6px 4px 0; }
.filter-pane { margin-bottom: 12px; }
.filters { display: grid; grid-template-columns: 1.4fr 1fr .8fr .8fr auto; gap: 10px; align-items: end; padding: 13px 16px; }
.filters .fld { margin: 0; }
.filters .fld label { font-size: calc(10.5px * var(--font-scale, 1)); margin-bottom: 4px; }
.filters input, .filters select { height: 38px; font-size: calc(16px * var(--font-scale, 1)); padding: 0 11px; }
.filter-actions { display: flex; gap: 6px; }
.points-hint { margin: 0 2px 10px; }
.points-list { padding-top: 2px; }
.io-tools { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.linkbtn { border: 0; background: none; color: var(--b600); font-weight: 700; cursor: pointer; padding: 0; font-size: inherit; }
.err-list { max-height: 40vh; overflow-y: auto; border: 1px solid var(--line); border-radius: 12px; padding: 4px 10px; margin: 2px 0 4px; }
.errmsg { color: var(--bad); font-size: calc(11px * var(--font-scale, 1)); text-align: right; flex: 1; margin-left: 10px; }
.all-ok { font-size: calc(12px * var(--font-scale, 1)); color: var(--muted); text-align: center; padding: 10px 0; }
.seg-tabs { display: inline-flex; gap: 2px; padding: 2px; border: 1px solid var(--line); background: var(--card2); border-radius: 10px; }
.seg-tabs button { border: 0; background: none; color: var(--ink2); font-size: calc(12px * var(--font-scale, 1)); line-height: 1; padding: 7px 11px; border-radius: 8px; cursor: pointer; font-weight: 600; }
.seg-tabs button.on { background: var(--card); color: var(--ink); box-shadow: 0 1px 2px rgba(0, 0, 0, .06); font-weight: 700; }

.chg { display: inline-flex; align-items: center; gap: 6px; font-weight: 800; font-size: calc(13px * var(--font-scale, 1)); }
.chg-ic { width: 20px; height: 20px; border-radius: 50%; display: inline-flex; align-items: center; justify-content: center; }
.chg-ic .ic { width: 12px; height: 12px; stroke-width: 2.6; }
.chg.in { color: var(--ok); }
.chg.in .chg-ic { background: color-mix(in srgb, var(--ok) 14%, transparent); }
.chg.out { color: var(--bad); }
.chg.out .chg-ic { background: color-mix(in srgb, var(--bad) 14%, transparent); }

.reason-text { color: var(--ink2); white-space: pre-line; overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; cursor: pointer; }
.reason-text.open { display: block; -webkit-line-clamp: unset; line-clamp: unset; overflow: visible; }
.reason-text.is-empty { color: var(--muted); cursor: default; }
/* 手机卡片：备注独占整行并排到最后，避免把分类/标签/时间挤散 */
.points-list :deep(.dl-meta-item.col-reason) { grid-column: 1 / -1; order: 99; }
.points-list :deep(.col-reason .dl-val) { white-space: normal; overflow: visible; }
@media (min-width: 901px) {
  .points-list :deep(td.col-reason) { max-width: 380px; }
}
.dash { color: var(--muted); }
.time-text { font-size: calc(13px * var(--font-scale, 1)); font-weight: 600; color: var(--ink2); white-space: nowrap; font-variant-numeric: tabular-nums; }
.undo-btn { color: var(--bad); border-color: color-mix(in srgb, var(--bad) 30%, var(--line)); white-space: nowrap; }
.taglist { display: inline-flex; flex-wrap: wrap; gap: 4px; }
.ptag { display: inline-flex; align-items: center; gap: 2px; padding: 2px 7px; border-radius: 999px; background: var(--b50); color: var(--b600); font-size: calc(10.5px * var(--font-scale, 1)); line-height: 1.6; font-weight: 600; white-space: nowrap; }
.ptag.more { background: var(--card2); color: var(--muted); }
.taglist .ptag { font-size: calc(9.5px * var(--font-scale, 1)); padding: 1px 5px; line-height: 1.5; }
.ptag.editable { padding: 3px 4px 3px 8px; font-size: calc(12px * var(--font-scale, 1)); }
.ptag.editable button { border: 0; background: none; color: var(--b600); cursor: pointer; font-size: calc(14px * var(--font-scale, 1)); line-height: 1; padding: 0 3px; }

.points-sheet { max-width: 460px; max-height: 92vh; overflow-y: auto; }
.sheet-title { font-size: calc(17px * var(--font-scale, 1)); font-weight: 800; margin: 0; }
.sheet-sub { font-size: calc(11px * var(--font-scale, 1)); color: var(--muted); margin: 3px 0 14px; }
.pform { display: grid; gap: 12px; }
.pform .two { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.pform .fld { margin: 0; }
.pform label { font-size: calc(11px * var(--font-scale, 1)); color: var(--ink2); font-weight: 700; margin-bottom: 5px; display: block; }
.pform input, .pform select { width: 100%; height: 40px; font-size: calc(16px * var(--font-scale, 1)); padding: 0 12px; line-height: normal; }
.pform select { padding-right: 30px; }
.pform textarea { width: 100%; min-height: 82px; padding: 10px 12px; font-size: calc(16px * var(--font-scale, 1)); line-height: 1.55; border: 1.5px solid var(--line); border-radius: 11px; background: var(--card2); color: var(--ink); outline: none; resize: vertical; }
.pform textarea:focus { border-color: var(--b500); background: var(--card); box-shadow: 0 0 0 4px color-mix(in srgb, var(--b500) 12%, transparent); }

/* 可搜索成员下拉 */
.mpicker { position: relative; }
.mpicker input { padding-right: 34px; }
.mp-arrow { position: absolute; right: 12px; top: 50%; transform: translateY(-50%) rotate(-90deg); color: var(--muted); pointer-events: none; }
.mp-arrow .ic { width: 14px; height: 14px; }
.mp-list { position: absolute; left: 0; right: 0; top: calc(100% + 4px); z-index: 20; background: var(--card); border: 1px solid var(--line); border-radius: 12px; box-shadow: 0 12px 28px rgba(0, 0, 0, .18); max-height: 230px; overflow-y: auto; padding: 4px; }
.mp-item { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 10px; border: 0; background: none; padding: 8px 9px; border-radius: 9px; cursor: pointer; color: var(--ink); text-align: left; }
.mp-item:hover, .mp-item.on { background: var(--card2); }
.mp-name { display: flex; align-items: baseline; gap: 6px; min-width: 0; }
.mp-name b { font-size: calc(13px * var(--font-scale, 1)); }
.mp-name em { font-style: normal; font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); }
.mp-bal { font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); white-space: nowrap; }
.mp-empty { padding: 12px; text-align: center; font-size: calc(11px * var(--font-scale, 1)); color: var(--muted); }

.seg { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.seg button { height: 40px; display: inline-flex; align-items: center; justify-content: center; gap: 5px; border: 1.5px solid var(--line); border-radius: 11px; background: var(--card); color: var(--ink2); font-size: calc(13px * var(--font-scale, 1)); font-weight: 700; cursor: pointer; }
.seg button .ic { width: 13px; height: 13px; }
.seg button.in.on { border-color: color-mix(in srgb, var(--ok) 55%, transparent); background: color-mix(in srgb, var(--ok) 12%, transparent); color: var(--ok); }
.seg button.out.on { border-color: color-mix(in srgb, var(--bad) 50%, transparent); background: color-mix(in srgb, var(--bad) 10%, transparent); color: var(--bad); }

.quick-reasons { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 8px; }
.qchip { border: 1px solid var(--line); background: var(--card2); color: var(--ink2); font-size: calc(11px * var(--font-scale, 1)); padding: 4px 9px; border-radius: 999px; cursor: pointer; }
.qchip.on { border-color: color-mix(in srgb, var(--b500) 45%, transparent); color: var(--b600); background: var(--b50); }

.tagbox { display: flex; flex-wrap: wrap; align-items: center; gap: 5px; min-height: 42px; padding: 5px 8px; border: 1.5px solid var(--line); border-radius: 11px; background: var(--card); }
.tagbox input { flex: 1; min-width: 110px; height: 28px; border: 0; outline: 0; background: transparent; padding: 0; font-size: calc(16px * var(--font-scale, 1)); }
.sheet-actions { display: flex; gap: 8px; justify-content: flex-end; margin-top: 16px; }
.sheet-actions .btn { min-width: 96px; }

@media (max-width: 900px) {
  .points-top { top: 52px; }
  .points-bar { padding: 10px 12px; }
  .filters { grid-template-columns: 1fr 1fr; }
  .filter-actions { grid-column: 1 / -1; justify-content: flex-end; }
}
@media (max-width: 430px) {
  .filters { grid-template-columns: 1fr; }
  .filter-actions { grid-column: auto; }
}
@media (max-width: 360px) {
  .tool-actions { display: grid; grid-template-columns: 1fr 1fr; }
  .tool-actions .sortsel,
  .tool-actions .btn { width: 100%; justify-content: center; }
}
@media (max-width: 640px) {
  .points-row.tools { flex-direction: column; align-items: stretch; gap: 8px; }
  .tool-actions { margin-left: 0; }
  .pform .two { grid-template-columns: 1fr; }
  .sheet-actions .btn { flex: 1; }
}

/* 管理端扫码识别成员 */
.scan-sheet { max-width: 460px; }
.scan-box { position: relative; width: 100%; aspect-ratio: 4 / 3; max-height: 300px; margin-bottom: 8px; border-radius: 14px; overflow: hidden; background: #0b101c; display: flex; align-items: center; justify-content: center; color: #cbd5e1; }
.scan-video { width: 100%; height: 100%; object-fit: cover; display: block; }
.scan-ph { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; padding: 20px; text-align: center; font-size: calc(12px * var(--font-scale, 1)); line-height: 1.6; }
.scan-frame { position: absolute; left: 50%; top: 50%; width: 56%; aspect-ratio: 1; border: 2px solid rgba(255,255,255,.9); border-radius: 14px; transform: translate(-50%, -50%); box-shadow: 0 0 0 999px rgba(0, 0, 0, .25); pointer-events: none; }
.scan-status { margin: 0 0 8px; font-size: calc(11.5px * var(--font-scale, 1)); line-height: 1.6; color: var(--bad); }
.scan-tip { font-size: calc(11px * var(--font-scale, 1)); line-height: 1.7; color: var(--muted); }
.scan-manual { display: flex; gap: 8px; }
.scan-manual input { flex: 1; min-width: 0; width: auto; }
.scan-manual .btn { flex-shrink: 0; height: 40px; }
.scan-tools { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 4px; }
</style>
