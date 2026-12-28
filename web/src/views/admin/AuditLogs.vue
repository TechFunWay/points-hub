<script setup>
import { ref, computed, nextTick, onMounted, onBeforeUnmount, watch } from 'vue';
import Shell from './Shell.vue';
import DataList from '../../components/DataList.vue';
import Icon from '../../components/Icon.vue';
import { call, downloadFile } from '../../api.js';
import { toast } from '../../ui.js';
import { usePagedList } from '../../utils/usePagedList.js';
import { getCachedAdminProfile } from '../../utils/adminProfile.js';

const size = 20;
const kw = ref('');
const appliedQ = ref('');
const isSuper = getCachedAdminProfile()?.role === 'super';

const { rows, total, page, loading, pages, load, flip } = usePagedList({
  size,
  fetchPage(targetPage) {
    return call('/pointshub/admin/audit-logs?' + params(true, targetPage), { admin: true });
  },
});

const cols = [
  { key: 'created_at', label: '时间', role: 'title', width: '158px' },
  { key: 'username', label: '操作人', mobile: 'hide', width: '110px' },
  { key: 'action_label', label: '操作', mobile: 'hide', width: '140px' },
  { key: 'target', label: '对象', mobile: 'hide', width: '118px' },
  { key: 'detail', label: '详情', class: 'audit-detail-cell' },
  { key: 'ip', label: 'IP', mobile: 'hide', width: '128px' },
];

function params(withPage, targetPage = page.value) {
  const p = new URLSearchParams();
  if (withPage) {
    p.set('page', String(targetPage));
    p.set('size', String(size));
  }
  if (appliedQ.value) p.set('q', appliedQ.value);
  return p.toString();
}

onMounted(load);

function applySearch() {
  appliedQ.value = kw.value.trim();
  page.value = 1;
  load();
}
function clearSearch() {
  kw.value = '';
  appliedQ.value = '';
  page.value = 1;
  load();
}
function exportCsv() {
  const q = params(false);
  downloadFile('/pointshub/admin/audit-logs/export' + (q ? '?' + q : ''), '审计记录.csv');
}
function targetText(r) {
  if (!r.target_label && !r.target_id) return '—';
  if (r.target_id > 0) return (r.target_label || '对象') + ' #' + r.target_id;
  return r.target_label || '—';
}
function who(r) {
  return r.username || '系统';
}

// 审计记录手动清理（仅超级管理员）：清空全部 / 按时间段；保留天数与条数在系统配置中设置并由系统自动清理。
const cleanOpen = ref(false);
const cleanMode = ref('all');
const cleanStart = ref('');
const cleanEnd = ref('');
const cleanPreview = ref(null);
const cleanPreviewing = ref(false);
const cleanPreviewError = ref('');
const cleanRunning = ref(false);
let previewTimer = 0;
let previewSeq = 0;

const cleanModes = [
  { key: 'all', label: '一键清空', desc: '删除全部审计记录' },
  { key: 'range', label: '按时间段', desc: '删除指定日期范围内的记录' },
];

const cleanHint = computed(() => {
  switch (cleanMode.value) {
    case 'all': return '将删除全部审计记录。清理范围不受当前搜索条件影响。';
    case 'range': return '删除开始日期至结束日期（含首尾两天）之间的审计记录。';
    default: return '';
  }
});
const remainingAfter = computed(() => {
  const p = cleanPreview.value;
  if (!p) return 0;
  return Math.max(0, Number(p.total_before || 0) - Number(p.matched || 0));
});
const confirmText = computed(() => {
  const n = Number(cleanPreview.value?.matched || 0);
  if (cleanRunning.value) return '清理中…';
  if (cleanMode.value === 'all') return n > 0 ? `确认清空全部 ${n} 条` : '确认清空';
  return n > 0 ? `确认清理 ${n} 条` : '确认清理';
});
const confirmDisabled = computed(() => cleanPreviewing.value || cleanRunning.value || !cleanPreview.value || Number(cleanPreview.value.matched || 0) <= 0);

function ymd(d) {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}
function clearPreviewTimer() {
  if (previewTimer) { clearTimeout(previewTimer); previewTimer = 0; }
}
function cleanupBody(dryRun) {
  const body = { mode: cleanMode.value, dry_run: !!dryRun };
  if (cleanMode.value === 'range') {
    if (!cleanStart.value || !cleanEnd.value) throw new Error('请选择开始日期和结束日期');
    body.start_date = cleanStart.value;
    body.end_date = cleanEnd.value;
  }
  return body;
}
async function runCleanPreview() {
  clearPreviewTimer();
  const seq = ++previewSeq;
  cleanPreview.value = null;
  cleanPreviewError.value = '';
  let body;
  try {
    body = cleanupBody(true);
  } catch (e) {
    cleanPreviewing.value = false;
    cleanPreviewError.value = e.message;
    return;
  }
  cleanPreviewing.value = true;
  try {
    const d = await call('/pointshub/admin/audit-logs/cleanup', { method: 'POST', body, admin: true, quiet: true });
    if (seq !== previewSeq) return;
    cleanPreview.value = d;
  } catch (e) {
    if (seq !== previewSeq) return;
    cleanPreviewError.value = e.message || '统计失败，请检查输入';
  } finally {
    if (seq === previewSeq) cleanPreviewing.value = false;
  }
}
watch([cleanMode, cleanStart, cleanEnd], () => {
  if (!cleanOpen.value) return;
  clearPreviewTimer();
  previewSeq += 1;
  cleanPreview.value = null;
  cleanPreviewError.value = '';
  cleanPreviewing.value = true;
  previewTimer = window.setTimeout(runCleanPreview, 260);
});

function openCleanup() {
  if (!isSuper) return;
  clearPreviewTimer();
  previewSeq += 1;
  cleanMode.value = 'all';
  if (!cleanStart.value || !cleanEnd.value) {
    const end = new Date();
    const start = new Date(end.getTime());
    start.setDate(start.getDate() - 29);
    cleanStart.value = ymd(start);
    cleanEnd.value = ymd(end);
  }
  cleanPreview.value = null;
  cleanPreviewError.value = '';
  cleanPreviewing.value = true;
  nextTick(() => {
    cleanOpen.value = true;
    runCleanPreview();
  });
}
function closeCleanup() {
  if (cleanRunning.value) return;
  cleanOpen.value = false;
  clearPreviewTimer();
  previewSeq += 1;
  cleanPreviewing.value = false;
}
async function submitCleanup() {
  if (cleanRunning.value || confirmDisabled.value) return;
  let body;
  try {
    body = cleanupBody(false);
  } catch (e) {
    cleanPreview.value = null;
    cleanPreviewError.value = e.message;
    return;
  }
  cleanRunning.value = true;
  try {
    const d = await call('/pointshub/admin/audit-logs/cleanup', { method: 'POST', body, admin: true });
    const deleted = Number(d.deleted || 0);
    cleanOpen.value = false;
    clearPreviewTimer();
    previewSeq += 1;
    toast(deleted > 0 ? `已清理 ${deleted} 条审计记录` : '没有符合条件的审计记录');
    page.value = 1;
    await load();
  } catch (e) {
    // call 已弹出常驻错误提示，保留清理弹窗让用户调整条件或重试。
  } finally {
    cleanRunning.value = false;
  }
}
onBeforeUnmount(() => {
  clearPreviewTimer();
  previewSeq += 1;
});
</script>

<template>
  <Shell>
    <div class="pane audit-bar">
      <div class="audit-head">
        <div class="audit-title">
          <h3>审计记录 <span class="kbadge">共 {{ total }} 条</span></h3>
          <p>记录后台登录与成员、积分、礼品兑奖、配置等数据变更。默认仅超级管理员可见，普通管理员需在「管理员权限」中勾选「查看审计记录」。</p>
        </div>
        <div class="audit-acts">
          <div class="audit-search">
            <input v-model="kw" type="search" placeholder="搜索操作人、操作或详情" aria-label="搜索审计记录" @keyup.enter="applySearch" />
            <button v-if="kw || appliedQ" type="button" class="btn gh sm" @click="clearSearch">重置</button>
            <button type="button" class="btn pri sm" @click="applySearch">查询</button>
          </div>
          <button type="button" class="btn gh sm" @click="exportCsv">导出 CSV</button>
          <button v-if="isSuper" type="button" class="btn gh sm audit-entry" @click="openCleanup"><Icon name="trash" /> 清理记录</button>
        </div>
      </div>
    </div>

    <div class="pane">
      <DataList :columns="cols" :rows="rows" row-key="id" :loading="loading" empty-text="暂无审计记录">
        <template #mobile-title="{ row: r }">
          <span class="audit-ic"><Icon name="shield" /></span>
          <span class="dl-id"><b>{{ r.action_label }}</b><span>{{ r.created_at }} · {{ who(r) }}</span></span>
        </template>
        <template #cell-created_at="{ row: r }"><span class="audit-time num">{{ r.created_at }}</span></template>
        <template #cell-username="{ row: r }"><span class="audit-who">{{ who(r) }}</span></template>
        <template #cell-action_label="{ row: r }"><span class="pill ok">{{ r.action_label }}</span></template>
        <template #cell-target="{ row: r }"><span class="audit-target">{{ targetText(r) }}</span></template>
        <template #cell-detail="{ row: r }"><span class="audit-detail" :title="r.detail">{{ r.detail || '—' }}</span></template>
        <template #cell-ip="{ row: r }"><span class="audit-ip num">{{ r.ip || '—' }}</span></template>
      </DataList>

      <div v-if="total > size" class="pager">
        <span>共 {{ total }} 条 · 第 {{ page }} / {{ pages }} 页</span>
        <div style="display:flex;gap:6px">
          <button type="button" class="btn gh sm" :disabled="loading || page <= 1" @click="flip(-1)">上一页</button>
          <button type="button" class="btn gh sm" :disabled="loading || page >= pages" @click="flip(1)">下一页</button>
        </div>
      </div>
    </div>
  </Shell>

  <Teleport to="body">
    <div v-if="cleanOpen" class="mask">
      <div class="sheet clean-sheet" role="dialog" aria-modal="true" aria-labelledby="audit-clean-title">
        <div class="clean-head">
          <div>
            <h3 id="audit-clean-title">清理审计记录</h3>
            <p>清理范围是全部审计记录，不受当前搜索条件影响。删除后不可恢复，请先确认条件与预计删除数量。</p>
          </div>
          <button type="button" class="clean-x" aria-label="关闭清理弹窗" :disabled="cleanRunning" @click="closeCleanup"><Icon name="x" /></button>
        </div>

        <div class="clean-modes" role="group" aria-label="清理方式">
          <button v-for="m in cleanModes" :key="m.key" type="button" class="clean-mode" :class="{ on: cleanMode === m.key }" :disabled="cleanRunning" @click="cleanMode = m.key">
            <b>{{ m.label }}</b><span>{{ m.desc }}</span>
          </button>
        </div>

        <div v-if="cleanMode === 'range'" class="clean-fields">
          <label class="clean-field"><span>开始日期</span><input v-model="cleanStart" type="date" :disabled="cleanRunning" /></label>
          <label class="clean-field"><span>结束日期</span><input v-model="cleanEnd" type="date" :disabled="cleanRunning" /></label>
        </div>
        <p class="clean-note">{{ cleanHint }}</p>
        <p class="clean-auto-note">长期保留策略请到「系统配置 → 审计」设置保留天数与保留条数，系统会自动清理，无需手动维护；这里只用于临时清空或按时间段清理。<router-link to="/a/system" @click="closeCleanup">去系统配置</router-link></p>

        <div class="clean-preview" aria-live="polite">
          <template v-if="cleanPreviewing"><span class="clean-preview-msg">正在统计待清理记录…</span></template>
          <template v-else-if="cleanPreviewError"><span class="clean-error">{{ cleanPreviewError }}</span></template>
          <template v-else-if="cleanPreview">
            <span class="clean-stat"><span>当前共</span><b>{{ cleanPreview.total_before }}</b><span>条</span></span>
            <span class="clean-stat danger"><span>将删除</span><b>{{ cleanPreview.matched }}</b><span>条</span></span>
            <span class="clean-stat"><span>清理后剩余</span><b>{{ remainingAfter }}</b><span>条</span></span>
          </template>
        </div>
        <p v-if="cleanPreview && Number(cleanPreview.matched) > 0" class="clean-keep">清理完成会额外保留一条本次清理的审计记录，避免清空后无迹可查。</p>
        <p v-else-if="cleanPreview && Number(cleanPreview.matched) === 0" class="clean-keep">没有符合条件的审计记录，无需清理。</p>

        <div class="clean-actions">
          <button type="button" class="btn gh block" :disabled="cleanRunning" @click="closeCleanup">取消</button>
          <button type="button" class="btn block clean-danger" :disabled="confirmDisabled" @click="submitCleanup">{{ confirmText }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.audit-bar{padding:16px 18px}
.audit-head{display:flex;align-items:flex-start;justify-content:space-between;gap:16px;flex-wrap:wrap}
.audit-title h3{font-size:calc(14px * var(--font-scale, 1));font-weight:800}
.audit-title p{font-size:calc(11.5px * var(--font-scale, 1));color:var(--ink2);line-height:1.8;margin-top:4px}
.audit-acts{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.audit-search{display:flex;align-items:center;gap:6px}
.audit-search input{width:240px;height:32px;padding:0 10px;border:1px solid var(--line);border-radius:9px;background:var(--card);color:var(--ink);font-size:calc(12px * var(--font-scale, 1))}
.audit-entry{color:var(--bad);border-color:color-mix(in srgb,var(--bad) 28%,var(--line))}
.audit-entry :deep(.ic){width:13px;height:13px}
.audit-ic{width:28px;height:28px;border-radius:9px;background:var(--b50);color:var(--b600);display:grid;place-items:center;flex:none}
.audit-ic :deep(.ic){width:14px;height:14px}
.audit-time,.audit-ip{font-size:calc(11px * var(--font-scale, 1));white-space:nowrap}
.audit-who,.audit-target{font-size:calc(11.5px * var(--font-scale, 1));white-space:nowrap}
.audit-detail{display:block;font-size:calc(11.5px * var(--font-scale, 1));line-height:1.7;word-break:break-word}

.clean-sheet{max-width:560px}
.clean-head{display:flex;align-items:flex-start;justify-content:space-between;gap:12px}
.clean-head h3{font-size:calc(16px * var(--font-scale, 1));font-weight:800;color:var(--ink)}
.clean-head p{font-size:calc(11px * var(--font-scale, 1));color:var(--muted);line-height:1.7;margin-top:5px}
.clean-x{flex:none;width:28px;height:28px;border-radius:9px;display:grid;place-items:center;color:var(--muted);background:var(--card2)}
.clean-x :deep(.ic){width:14px;height:14px}
.clean-modes{display:grid;grid-template-columns:1fr 1fr;gap:8px;margin-top:14px}
.clean-mode{padding:10px 11px;border:1.5px solid var(--line);border-radius:12px;background:var(--card);text-align:left;transition:.15s;min-width:0}
.clean-mode b{display:block;font-size:calc(12.5px * var(--font-scale, 1));font-weight:800;color:var(--ink)}
.clean-mode span{display:block;font-size:calc(10.5px * var(--font-scale, 1));color:var(--muted);line-height:1.5;margin-top:3px}
.clean-mode.on{border-color:var(--b600);background:var(--b50)}
.clean-mode.on b{color:var(--b600)}
.clean-mode:disabled{opacity:.6}
.clean-fields{display:grid;grid-template-columns:1fr 1fr;gap:10px;margin-top:12px}
.clean-field{display:block;min-width:0}
.clean-field > span{display:block;font-size:calc(11px * var(--font-scale, 1));font-weight:700;color:var(--ink2);margin-bottom:5px}
.clean-field input{width:100%;min-width:0;height:36px;padding:0 10px;border:1px solid var(--line);border-radius:10px;background:var(--card);color:var(--ink);font-size:calc(12px * var(--font-scale, 1));box-sizing:border-box}
.clean-note{font-size:calc(11px * var(--font-scale, 1));color:var(--ink2);line-height:1.7;margin-top:12px}
.clean-auto-note{font-size:calc(10.5px * var(--font-scale, 1));color:var(--muted);line-height:1.7;margin-top:6px}
.clean-auto-note a{color:var(--b600);font-weight:700;text-decoration:underline}
.clean-preview{margin-top:10px;padding:11px 12px;border-radius:12px;border:1px solid transparent;background:var(--b50);display:flex;align-items:center;gap:14px;flex-wrap:wrap;min-height:50px;font-size:calc(11px * var(--font-scale, 1));color:var(--ink2)}
.clean-stat{display:inline-flex;align-items:baseline;gap:4px}
.clean-stat b{font-size:calc(18px * var(--font-scale, 1));font-weight:800;color:var(--ink);line-height:1.2}
.clean-stat.danger b{color:var(--bad)}
.clean-preview-msg{color:var(--muted)}
.clean-error{color:var(--bad);font-weight:700;line-height:1.6}
.clean-keep{font-size:calc(10.5px * var(--font-scale, 1));color:var(--muted);line-height:1.6;margin-top:7px}
.clean-actions{display:flex;gap:8px;margin-top:16px}
.clean-danger{background:var(--bad);color:#fff;box-shadow:0 6px 14px -4px color-mix(in srgb,var(--bad) 55%,transparent)}
.clean-danger:disabled{background:var(--card2);color:var(--muted);box-shadow:inset 0 0 0 1px var(--line);opacity:1}

html[data-mode=dark] .clean-mode.on{border-color:color-mix(in srgb,var(--b500) 62%,var(--line));background:var(--card2)}
html[data-mode=dark] .clean-mode.on b{color:color-mix(in srgb,var(--b500) 58%,var(--ink))}
html[data-mode=dark] .clean-mode.on span{color:var(--ink2)}
html[data-mode=dark] .clean-preview{border-color:var(--line);background:var(--card2)}
html[data-mode=dark] .clean-preview-msg{color:var(--ink2)}
html[data-mode=dark] .clean-field input{color-scheme:dark}
html[data-mode=dark] .clean-auto-note a{color:color-mix(in srgb,var(--b500) 58%,var(--ink))}

@media (max-width: 720px){
  .audit-bar{padding:12px}
  .audit-head{gap:10px}
  .audit-title p{font-size:calc(11px * var(--font-scale, 1))}
  .audit-acts{width:100%}
  .audit-search{flex:1;min-width:0}
  .audit-search input{width:100%;min-width:0;height:30px;font-size:calc(11.5px * var(--font-scale, 1))}
  .audit-search .btn,.audit-acts > .btn{flex:none;white-space:nowrap}
  :deep(.dl-meta-item.audit-detail-cell){grid-column:1 / -1;align-items:flex-start}
  :deep(.dl-meta-item.audit-detail-cell .dl-val){white-space:normal;overflow:visible;text-overflow:clip;font-weight:500;font-size:calc(11.5px * var(--font-scale, 1));line-height:1.65;word-break:break-word}
  .clean-sheet{padding:16px 16px calc(16px + env(safe-area-inset-bottom, 10px))}
  .clean-modes{gap:6px}
  .clean-mode{padding:9px 10px}
  .clean-fields{grid-template-columns:1fr}
  .clean-preview{gap:10px}
  .clean-actions .btn{padding:10px 12px}
}
</style>
