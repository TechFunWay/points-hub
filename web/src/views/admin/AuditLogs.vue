<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import DataList from '../../components/DataList.vue';
import Icon from '../../components/Icon.vue';
import { call, downloadFile } from '../../api.js';

const rows = ref([]);
const total = ref(0);
const page = ref(1);
const size = 20;
const loading = ref(true);
const kw = ref('');
const appliedQ = ref('');

const pages = computed(() => Math.max(1, Math.ceil(total.value / size)));

const cols = [
  { key: 'created_at', label: '时间', role: 'title', width: '158px' },
  { key: 'username', label: '操作人', mobile: 'hide', width: '110px' },
  { key: 'action_label', label: '操作', mobile: 'hide', width: '140px' },
  { key: 'target', label: '对象', mobile: 'hide', width: '118px' },
  { key: 'detail', label: '详情', class: 'audit-detail-cell' },
  { key: 'ip', label: 'IP', mobile: 'hide', width: '128px' },
];

function params(withPage) {
  const p = new URLSearchParams();
  if (withPage) {
    p.set('page', String(page.value));
    p.set('size', String(size));
  }
  if (appliedQ.value) p.set('q', appliedQ.value);
  return p.toString();
}

async function load() {
  loading.value = true;
  try {
    const d = await call('/pointshub/admin/audit-logs?' + params(true), { admin: true });
    rows.value = d.items || [];
    total.value = d.total || 0;
  } catch (e) {
    rows.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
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
function flip(step) {
  const next = page.value + step;
  if (next < 1 || next > pages.value) return;
  page.value = next;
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
          <button class="btn gh sm" :disabled="page <= 1" @click="flip(-1)">上一页</button>
          <button class="btn gh sm" :disabled="page >= pages" @click="flip(1)">下一页</button>
        </div>
      </div>
    </div>
  </Shell>
</template>

<style scoped>
.audit-bar{padding:16px 18px}
.audit-head{display:flex;align-items:flex-start;justify-content:space-between;gap:16px;flex-wrap:wrap}
.audit-title h3{font-size:calc(14px * var(--font-scale, 1));font-weight:800}
.audit-title p{font-size:calc(11.5px * var(--font-scale, 1));color:var(--ink2);line-height:1.8;margin-top:4px}
.audit-acts{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.audit-search{display:flex;align-items:center;gap:6px}
.audit-search input{width:240px;height:32px;padding:0 10px;border:1px solid var(--line);border-radius:9px;background:var(--card);color:var(--ink);font-size:calc(12px * var(--font-scale, 1))}
.audit-ic{width:28px;height:28px;border-radius:9px;background:var(--b50);color:var(--b600);display:grid;place-items:center;flex:none}
.audit-ic :deep(.ic){width:14px;height:14px}
.audit-time,.audit-ip{font-size:calc(11px * var(--font-scale, 1));white-space:nowrap}
.audit-who,.audit-target{font-size:calc(11.5px * var(--font-scale, 1));white-space:nowrap}
.audit-detail{display:block;font-size:calc(11.5px * var(--font-scale, 1));line-height:1.7;word-break:break-word}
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
}
</style>