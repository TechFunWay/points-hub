// 「版本与更新」全局状态：管理端 Shell 挂载时自动检查，版本号徽标 / 提示条 / 弹窗共用。
// 更新执行只对超级管理员开放（后端 can_apply 同源判断）；普通管理员只读，普通成员看不到入口。
import { computed, ref } from 'vue';
import { call } from './api.js';
import { applyServicePort } from './appBase.js';

const DISMISS_KEY = 'pointshub.update_dismissed';

function readDismissed() {
  try { return localStorage.getItem(DISMISS_KEY) || ''; } catch (e) { return ''; }
}
function writeDismissed(v) {
  try { localStorage.setItem(DISMISS_KEY, v); } catch (e) { /* 隐私模式忽略 */ }
}

export function versionWithV(v) {
  const s = String(v == null ? '' : v).trim();
  if (!s) return '';
  return /^v/i.test(s) ? s : 'v' + s;
}

export const appVersion = ref('');
export const updateInfo = ref(null);
export const updateChecking = ref(false);
export const updateError = ref('');
export const updateDialogVisible = ref(false);
export const updateApplying = ref(false);
export const updateApplyMessage = ref('');
export const updateApplyFailed = ref(false);
export const updateDismissed = ref(readDismissed());

export const hasUpdate = computed(() => updateInfo.value?.has_update === true);
export const currentVersion = computed(() => versionWithV(updateInfo.value?.current || appVersion.value));
export const latestVersion = computed(() => versionWithV(updateInfo.value?.latest || ''));
export const updateBannerVisible = computed(() => hasUpdate.value && (updateInfo.value?.latest || '') !== updateDismissed.value);
export const canApply = computed(() => updateInfo.value?.can_apply === true);

let refreshing = null;
let lastRefreshAt = 0;
let versionAt = 0;
let pollTimer = 0;
let pollBusy = false;
let pollCount = 0;
let startVersion = '';

export async function loadAppVersion(force = false) {
  if (!force && appVersion.value && Date.now() - versionAt < 60000) return;
  try {
    const d = await call('/version', { quiet: true });
    if (d && d.version) appVersion.value = String(d.version);
    if (d && d.servicePort) applyServicePort(d.servicePort);
    versionAt = Date.now();
  } catch (e) { /* 版本读取失败不挡页面 */ }
}

export async function refreshUpdate(force = false) {
  if (refreshing) return refreshing;
  if (!force && updateInfo.value && Date.now() - lastRefreshAt < 60000) return updateInfo.value;
  updateChecking.value = true;
  updateError.value = '';
  refreshing = (async () => {
    try {
      const d = await call('/pointshub/admin/update/status' + (force ? '?force=1' : ''), { admin: true, quiet: true });
      updateInfo.value = d;
      lastRefreshAt = Date.now();
      if (d && d.current) appVersion.value = String(d.current);
      if (d && d.apply && d.apply.running) resumeApplyPoll();
      return d;
    } catch (e) {
      updateError.value = (e && e.message) || '检查更新失败，请稍后再试';
      return null;
    } finally {
      updateChecking.value = false;
      refreshing = null;
    }
  })();
  return refreshing;
}

export async function checkUpdateNow() {
  // 手动「重新检查」绕开 24 小时缓存；直接走后端 POST /update/check。
  updateChecking.value = true;
  updateError.value = '';
  try {
    const d = await call('/pointshub/admin/update/check', { method: 'POST', admin: true, quiet: true });
    updateInfo.value = d;
    if (d && d.current) appVersion.value = String(d.current);
    if (d && d.apply && d.apply.running) resumeApplyPoll();
    return d;
  } catch (e) {
    updateError.value = (e && e.message) || '检查更新失败，请稍后再试';
    return null;
  } finally {
    updateChecking.value = false;
  }
}

export function openUpdateDialog() {
  updateDialogVisible.value = true;
  if (!updateInfo.value) refreshUpdate(false);
}
export function closeUpdateDialog() { updateDialogVisible.value = false; }

export function dismissUpdateBanner() {
  updateDismissed.value = updateInfo.value?.latest || '';
  writeDismissed(updateDismissed.value);
}

function stopUpdatePoll() {
  if (pollTimer) { clearInterval(pollTimer); pollTimer = 0; }
}

function startUpdatePoll() {
  stopUpdatePoll();
  pollCount = 0;
  pollBusy = false;
  pollTimer = setInterval(pollApply, 1500);
}

function resumeApplyPoll() {
  if (pollTimer) return;
  if (!startVersion) startVersion = String(updateInfo.value?.current || appVersion.value || '');
  updateApplying.value = true;
  updateApplyFailed.value = false;
  updateApplyMessage.value = updateInfo.value?.apply?.message || '正在更新…';
  startUpdatePoll();
}

async function pollApply() {
  if (pollBusy) return;
  pollBusy = true;
  pollCount++;
  try {
    const d = await call('/pointshub/admin/update/status', { admin: true, quiet: true });
    if (d) {
      updateInfo.value = d;
      if (d.current) appVersion.value = String(d.current);
      const ap = d.apply || {};
      if (ap.message) updateApplyMessage.value = ap.message;
      if (ap.stage === 'failed') {
        stopUpdatePoll();
        updateApplying.value = false;
        updateApplyFailed.value = true;
        updateApplyMessage.value = ap.message || '更新失败，请稍后再试';
        return;
      }
      if (ap.running) return;
      if (d.current && startVersion && d.current !== startVersion) {
        stopUpdatePoll();
        updateApplying.value = false;
        updateApplyFailed.value = false;
        updateApplyMessage.value = '已更新到 ' + versionWithV(d.current) + '，页面即将刷新…';
        setTimeout(() => window.location.reload(), 1200);
        return;
      }
    }
    if (pollCount > 120) {
      stopUpdatePoll();
      updateApplying.value = false;
      updateApplyFailed.value = true;
      updateApplyMessage.value = '等待更新完成超时，请手动刷新页面查看版本';
    }
  } catch (e) {
    // 更新重启中请求短暂失败属正常，继续轮询直到超过上限。
    if (pollCount > 120) {
      stopUpdatePoll();
      updateApplying.value = false;
      updateApplyFailed.value = true;
      updateApplyMessage.value = '等待服务恢复超时，请手动刷新页面查看版本';
    }
  } finally {
    pollBusy = false;
  }
}

export async function startUpdate() {
  if (updateApplying.value) return;
  if (!canApply.value) { updateError.value = '只有超级管理员可以执行系统更新'; return; }
  if (!hasUpdate.value) { updateError.value = '当前已是最新版本，无需更新'; return; }
  stopUpdatePoll();
  updateApplying.value = true;
  updateApplyFailed.value = false;
  updateApplyMessage.value = '正在启动更新…';
  updateError.value = '';
  startVersion = String(updateInfo.value?.current || appVersion.value || '');
  try {
    const d = await call('/pointshub/admin/update/apply', { method: 'POST', admin: true });
    if (d && d.message) updateApplyMessage.value = d.message;
    startUpdatePoll();
  } catch (e) {
    updateApplying.value = false;
    updateApplyFailed.value = true;
    updateApplyMessage.value = (e && e.message) || '启动更新失败，请稍后重试';
  }
}
