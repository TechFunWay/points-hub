<script setup>
import { ref, computed, onMounted, onUnmounted, nextTick, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import Shell from './Shell.vue';
import { call, downloadFile } from '../../api.js';
import { toast, toastError } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import DataList from '../../components/DataList.vue';
import { terms } from '../../terms.js';
import jsQR from 'jsqr';

const rows = ref([]);
const tab = ref('pending');
const loading = ref(false);
const cur = ref(null);
const rejectRemark = ref('');
const busy = ref(false);
// fromScan=true 表示 cur 是通过扫兑换二维码识别出来的（扫码核销），否则是列表里点的「审核」。
const fromScan = ref(false);
const route = useRoute();
const router = useRouter();

async function load() {
  loading.value = true;
  try {
    const d = await call('/pointshub/admin/redemptions?status=' + tab.value + '&size=50', { admin: true });
    rows.value = d.items || [];
  } catch (e) { rows.value = []; } finally { loading.value = false; }
}
// 扫二维码链接（/#/r/<token> → /a/audit?scan=<token>）会在同一个路由组件里只改 query，
// 所以要 watch query.scan，不能只在 onMounted 里读一次。
// 注意：不能在 setup 里用 immediate watch（回调会早于下面的状态声明执行）。
function scanQueryNow() {
  const q = route.query.scan;
  const tok = Array.isArray(q) ? String(q[0] || '') : String(q || '');
  if (tok) resolveRedeemToken(tok);
}
onMounted(() => { load(); scanQueryNow(); });
watch(() => route.query.scan, () => { scanQueryNow(); });
onUnmounted(stopCamera);
function pick(t) { tab.value = t; cur.value = null; fromScan.value = false; load(); }
function open(r) { cur.value = r; fromScan.value = false; rejectRemark.value = ''; }

async function approve() {
  busy.value = true;
  try {
    await call('/pointshub/admin/redemptions/' + cur.value.id + '/approve', { method: 'POST', body: {}, admin: true });
    toast(fromScan.value ? '已确认发放，兑换二维码已失效' : '已发放并扣减积分与库存');
    cur.value = null; fromScan.value = false; load();
  } catch (e) { load(); } finally { busy.value = false; }
}
async function reject() {
  if (!rejectRemark.value.trim()) return toastError('请填写驳回原因，' + terms.value.member + '在「我的兑换」能看到');
  busy.value = true;
  try {
    await call('/pointshub/admin/redemptions/' + cur.value.id + '/reject', { method: 'POST', body: { remark: rejectRemark.value.trim() }, admin: true });
    toast(fromScan.value ? '已驳回，兑换二维码已失效' : '已驳回');
    cur.value = null; fromScan.value = false; load();
  } catch (e) { /* toast 已提示 */ } finally { busy.value = false; }
}
function fmt(t) { return t ? new Date(t).toLocaleString('zh-CN', { hour12: false }) : '—'; }
const st = { pending: ['待审核', 'wait'], approved: ['已发放', 'ok'], rejected: ['已驳回', 'no'] };
const cols = computed(() => [
  { key: 'member', label: terms.value.member, role: 'title' },
  { key: 'reward_name', label: '兑换' + terms.value.reward },
  { key: 'quantity', label: '数量', class: 'num' },
  { key: 'total_cost', label: '所需', class: 'num', metric: true },
  { key: 'member_balance', label: '提交时余额', class: 'num' },
  { key: 'created_at', label: '提交时间', mobile: 'hide' },
  { key: 'actions', label: '操作', role: 'actions', align: 'center' },
]);

// ---- 扫码核销：管理端扫成员的兑换二维码，识别兑换信息；确认发放 / 驳回后二维码失效 ----
const scanOpen = ref(false);
const scanText = ref('');
const scanErr = ref('');
const scanBusy = ref(false);
const scanVideo = ref(null);
const photoInput = ref(null);
const scanCameraOn = ref(false);
let scanStream = null;
let scanTimer = 0;
let scanDetector = null;
let scanCanvas = null;

const webCameraBlocked = ref(typeof window !== 'undefined' && (window.isSecureContext === false || !navigator.mediaDevices || !navigator.mediaDevices.getUserMedia));

// 兑换令牌：支持 链接（...#/r/<token>）与裸令牌两种写法。
function extractRedeemToken(raw) {
  const s = String(raw == null ? '' : raw).trim();
  const m = s.match(/#\/r\/([A-Za-z0-9_-]+)/);
  if (m) return m[1];
  if (/^[A-Za-z0-9_-]{20,64}$/.test(s)) return s;
  return '';
}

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

function stopScanTimer() { if (scanTimer) { clearTimeout(scanTimer); scanTimer = 0; } }
function stopCamera() {
  stopScanTimer();
  if (scanStream) { scanStream.getTracks().forEach((t) => t.stop()); scanStream = null; }
  scanCameraOn.value = false;
  scanDetector = null;
  if (scanVideo.value) scanVideo.value.srcObject = null;
}
function closeScan() {
  stopCamera();
  scanOpen.value = false;
  scanText.value = '';
  scanErr.value = '';
  scanBusy.value = false;
}
function openScan() {
  scanText.value = '';
  scanErr.value = '';
  scanOpen.value = true;
  if (webCameraBlocked.value) {
    scanErr.value = '当前是 HTTP 地址，浏览器不允许网页直接开摄像头；可用微信「扫一扫」扫成员出示的兑换二维码（已登录管理员会直接打开本页），或用下方上传/拍照识别二维码、手动输入兑换码。';
    return;
  }
  nextTick(() => startCamera());
}
function scheduleScanResume() { stopScanTimer(); scanTimer = window.setTimeout(scanFrame, 2200); }
async function scanFrame() {
  scanTimer = 0;
  if (!scanOpen.value || !scanCameraOn.value || scanBusy.value) return;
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
  if (scanOpen.value && scanCameraOn.value) scanTimer = window.setTimeout(scanFrame, 260);
}
async function startCamera() {
  stopCamera();
  if (!scanOpen.value) return;
  if (window.isSecureContext === false) {
    scanErr.value = '当前是 HTTP 地址，浏览器不允许网页直接开摄像头；可用微信「扫一扫」扫兑换二维码，或上传/拍照识别二维码、手动输入兑换码。';
    return;
  }
  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
    scanErr.value = '当前环境无法打开摄像头；可用微信「扫一扫」扫兑换二维码，或上传/拍照识别二维码、手动输入兑换码。';
    return;
  }
  try {
    const stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
    if (!scanOpen.value) { stream.getTracks().forEach((t) => t.stop()); return; }
    scanStream = stream;
    await nextTick();
    if (scanVideo.value) { scanVideo.value.srcObject = stream; try { await scanVideo.value.play(); } catch (e) { /* 忽略自动播放限制 */ } }
    if (typeof BarcodeDetector !== 'undefined') {
      try { scanDetector = new BarcodeDetector({ formats: ['qr_code'] }); } catch (e) { scanDetector = null; }
    } else {
      scanDetector = null;
    }
    scanCameraOn.value = true;
    scanErr.value = '';
    stopScanTimer();
    scanTimer = window.setTimeout(scanFrame, 350);
  } catch (e) {
    stopCamera();
    scanErr.value = '摄像头未开启：请在浏览器允许摄像头权限；也可用微信「扫一扫」扫兑换二维码，或上传/拍照识别二维码、手动输入兑换码。';
  }
}
function resolveScanText() { resolveScan(scanText.value, false); }
async function resolveScan(raw, fromCamera = false) {
  if (scanBusy.value) return;
  const token = extractRedeemToken(raw);
  if (!token) {
    scanErr.value = '没有识别到兑换二维码，请扫成员「我的兑换」里的兑换码，或粘贴兑换码文字';
    if (fromCamera) scheduleScanResume();
    return;
  }
  await resolveRedeemToken(token, fromCamera);
}
async function resolveRedeemToken(token, fromCamera = false) {
  if (scanBusy.value) return;
  scanBusy.value = true;
  scanErr.value = '';
  try {
    const r = await call('/pointshub/admin/redemptions/scan', { method: 'POST', admin: true, body: { token: token }, quiet: true });
    stopCamera();
    scanOpen.value = false;
    fromScan.value = true;
    rejectRemark.value = '';
    cur.value = r;
    if (route.query.scan) router.replace({ path: '/a/audit' });
  } catch (e) {
    scanErr.value = (e && e.message) || '兑换二维码无效或已失效';
    if (fromCamera) scheduleScanResume();
  } finally { scanBusy.value = false; }
}
async function scanFromImage(e) {
  const file = e.target.files && e.target.files[0];
  if (!file) return;
  scanErr.value = '';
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
        const codes = new BarcodeDetector({ formats: ['qr_code'] }).detect(img);
        if (codes && codes.length) raw = codes[0].rawValue || '';
      } catch (err) { /* 原生识别失败时用 jsQR 兜底 */ }
    }
    if (!raw) raw = decodeQrWithJs(img);
    if (!raw) { scanErr.value = '图片里没有识别到二维码，请换一张清晰的图片'; return; }
    scanBusy.value = false;
    await resolveScan(raw, false);
  } catch (err) {
    scanBusy.value = false;
    scanErr.value = '二维码图片识别失败，请换一张清晰的图片或手动输入兑换码';
  } finally {
    if (url) URL.revokeObjectURL(url);
    e.target.value = '';
    scanBusy.value = false;
  }
}
</script>

<template>
  <Shell>
    <div class="pane">
      <div class="pane-h">
        <h3>兑换审核</h3>
        <div class="pills">
          <button v-for="t in [['pending', '待审核'], ['approved', '已通过'], ['rejected', '已驳回']]" :key="t[0]" class="btn sm" :class="tab === t[0] ? 'pri' : 'gh'" @click="pick(t[0])">{{ t[1] }}</button>
          <button class="btn pri sm" type="button" @click="openScan"><Icon name="scan" />扫码核销</button>
          <button class="btn gh sm" @click="downloadFile('/pointshub/admin/export/redemptions', '兑换记录.csv')">导出 CSV</button>
        </div>
      </div>
      <DataList :columns="cols" :rows="rows" row-key="id" :loading="loading" empty-text="暂无数据">
        <template #cell-member="{ row: r }">
          <span class="who"><span class="ua">{{ r.member_name[0] }}</span><span><b>{{ r.member_name }}</b><span>{{ r.member_code }}</span></span></span>
        </template>
        <template #mobile-title="{ row: r }">
          <span class="ua">{{ r.member_name[0] }}</span>
          <span class="dl-id"><b>{{ r.member_name }}</b><span>{{ r.member_code }}</span></span>
        </template>
        <template #mobile-badge="{ row: r }">
          <span class="pill" :class="st[r.status][1]">{{ st[r.status][0] }}</span>
        </template>
        <template #cell-reward_name="{ row: r }"><b style="color:var(--ink)">{{ r.reward_name }}</b></template>
        <template #cell-member_balance="{ row: r }">
          <span :style="r.member_balance < r.total_cost ? 'color:var(--bad)' : 'color:var(--ok)'">{{ r.member_balance }}</span>
        </template>
        <template #cell-created_at="{ row: r }"><span class="kbadge">{{ fmt(r.created_at) }}</span></template>
        <template #cell-actions="{ row: r, mobile }">
          <button v-if="r.status === 'pending'" class="btn pri sm" @click="open(r)">审核</button>
          <span v-else-if="!mobile" class="pill" :class="st[r.status][1]">{{ st[r.status][0] }}<template v-if="r.decided_by_name"> · {{ r.decided_by_name }}</template></span>
        </template>
      </DataList>
    </div>

    <div class="pane" style="padding:16px 18px;display:flex;gap:10px">
      <Icon name="shield" style="color:var(--b600)" />
      <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--ink2);line-height:1.7">strict 审核策略：提交时已冻结积分，点「通过并发放」时再实时校验库存，不足即拒绝、不发实物；通过后单事务扣库存并留审核人。驳回会把冻结的积分原额返还。成员「我的兑换」里的兑换二维码只能核销一次：确认发放或驳回后立即失效。</div>
    </div>

    <!-- 审核详情 / 扫码核销的兑换信息 -->
    <div v-if="cur" class="mask" @click.self="cur = null">
      <div class="sheet" style="max-height:90vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">{{ fromScan ? '兑换信息 · 扫码核销' : '审核兑换' }}</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 14px">单号 #{{ cur.id }} · 提交于 {{ fmt(cur.created_at) }}<template v-if="fromScan"> · 确认或驳回后二维码立即失效</template></div>

        <div class="audit-who">
          <span class="ua" style="width:36px;height:36px">{{ cur.member_name[0] }}</span>
          <div style="flex:1;min-width:0"><b class="audit-name">{{ cur.member_name }} · {{ cur.member_code }}</b><span class="audit-sub">提交时余额 <b class="num">{{ cur.member_balance }}</b> 分</span></div>
        </div>

        <div class="srow"><span>兑换{{ terms.reward }}</span><b>{{ cur.reward_name }}</b></div>
        <div class="srow"><span>数量</span><b class="num">×{{ cur.quantity }}</b></div>
        <div class="srow"><span>消耗积分</span><b class="num">{{ cur.total_cost }}</b></div>
        <div class="srow"><span>当前余额</span><b class="num" :style="cur.member_balance < cur.total_cost ? 'color:var(--bad)' : 'color:var(--ok)'">{{ cur.member_balance }}</b></div>
        <div v-if="cur.applicant_remark" class="rdnote" style="margin-top:10px">{{ terms.member }}备注：{{ cur.applicant_remark }}</div>
        <div v-if="cur.member_balance < cur.total_cost" class="rdnote bad" style="margin-top:10px">余额不足：strict 策略下无法发放，请先驳回或让{{ terms.member }}补足{{ terms.points }}</div>

        <div class="fld" style="margin-top:14px"><label>驳回原因（驳回时必填，{{ terms.member }}可见）</label><textarea v-model="rejectRemark" rows="3" maxlength="200" placeholder="如：积分不足 / 非本人领取，可多行说明" style="resize:vertical;line-height:1.6"></textarea></div>

        <button class="btn pri block" :disabled="busy || cur.member_balance < cur.total_cost" @click="approve">{{ busy ? '处理中…' : (fromScan ? '确认发放' : '通过并发放') }}</button>
        <button class="btn gh block" style="margin-top:8px;color:var(--bad)" :disabled="busy" @click="reject">驳回申请</button>
        <button class="btn block" style="margin-top:6px;color:var(--muted)" @click="cur = null">取消</button>
      </div>
    </div>

    <!-- 扫码核销：扫成员「我的兑换」里的兑换二维码 -->
    <div v-if="scanOpen" class="mask" @click.self="closeScan">
      <div class="sheet points-sheet scan-sheet">
        <div class="grab" />
        <h3 class="sheet-title">扫码核销兑换</h3>
        <div class="sheet-sub">扫成员「我的兑换」里的兑换二维码，识别兑换信息后点确认发放或驳回；处理后二维码立即失效</div>

        <div class="scan-box">
          <video ref="scanVideo" class="scan-video" muted playsinline></video>
          <div v-if="!scanCameraOn" class="scan-ph">
            <Icon name="scan" style="width:30px;height:30px" />
            <span>{{ scanErr || '正在打开摄像头…' }}</span>
          </div>
          <div v-else class="scan-frame" aria-hidden="true"></div>
        </div>
        <div v-if="scanCameraOn && scanErr" class="scan-status" role="status">{{ scanErr }}</div>
        <div class="scan-tip">手机端可直接用微信「扫一扫」扫成员的兑换二维码：当前已登录管理员会自动打开本页并显示兑换信息。也可对准摄像头、上传二维码图片或手动输入兑换码。</div>

        <div class="fld" style="margin-top:10px">
          <label>手动输入 / 扫码枪输入</label>
          <div class="scan-manual">
            <input v-model="scanText" placeholder="兑换二维码链接或兑换码" autocomplete="off" @keydown.enter.prevent="resolveScanText" />
            <button class="btn pri" :disabled="scanBusy" type="button" @click="resolveScanText">识别</button>
          </div>
        </div>

        <div class="scan-tools">
          <label class="btn gh sm" style="cursor:pointer">上传二维码图片<input class="scan-file" type="file" accept="image/*" style="display:none" @change="scanFromImage" /></label>
          <label class="btn sm" :class="webCameraBlocked ? 'pri' : 'gh'" style="cursor:pointer">拍照识别<input ref="photoInput" class="scan-file" type="file" accept="image/*" capture="environment" style="display:none" @change="scanFromImage" /></label>
          <button v-if="!webCameraBlocked" class="btn gh sm" type="button" @click="startCamera">重新打开摄像头</button>
        </div>
        <button class="btn block" style="margin-top:8px;color:var(--muted)" type="button" @click="closeScan">取消</button>
      </div>
    </div>
  </Shell>
</template>

<style scoped>
/* 管理端扫码核销（与积分录入的扫码弹窗同款样式） */
.scan-sheet { max-width: 460px; }
.scan-box { position: relative; width: 100%; height: 260px; max-height: 300px; margin-bottom: 8px; border-radius: 14px; overflow: hidden; background: #0b101c; display: flex; align-items: center; justify-content: center; color: #cbd5e1; }
.scan-video { width: 100%; height: 100%; object-fit: cover; display: block; }
.scan-ph { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; padding: 20px; text-align: center; font-size: calc(12px * var(--font-scale, 1)); line-height: 1.6; }
.scan-frame { position: absolute; left: 50%; top: 50%; width: 56%; height: 0; padding-top: 56%; border: 2px solid rgba(255,255,255,.9); border-radius: 14px; transform: translate(-50%, -50%); box-shadow: 0 0 0 999px rgba(0, 0, 0, .25); pointer-events: none; }
.scan-status { margin: 0 0 8px; font-size: calc(11.5px * var(--font-scale, 1)); line-height: 1.6; color: var(--bad); }
.scan-tip { font-size: calc(11px * var(--font-scale, 1)); line-height: 1.7; color: var(--muted); }
.scan-manual { display: flex; gap: 8px; }
.scan-manual input { flex: 1; min-width: 0; width: auto; }
.scan-manual .btn { flex-shrink: 0; height: 40px; }
.scan-tools { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 4px; }
</style>
