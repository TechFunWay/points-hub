<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call, adminToken, apiBase } from '../../api.js';
import { applyAuthHeader } from '../../gateway.js';
import { toast, toastError, confirmSheet } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import DataList from '../../components/DataList.vue';
const cols = [
  { key: 'name', label: '文件名', role: 'title' },
  { key: 'size', label: '大小', class: 'num' },
  { key: 'created_at', label: '创建时间' },
  { key: 'actions', label: '操作', role: 'actions', align: 'center' },
];
const items = ref([]); const dir = ref(''); const busy = ref(false); const file = ref(null);
const saving = ref(false);
const MODES = [['daily', '每天一次'], ['every_days', '每隔几天'], ['weekly', '每周'], ['monthly', '每月'], ['every_hours', '每隔几小时']];
const WEEKDAYS = [[1, '周一'], [2, '周二'], [3, '周三'], [4, '周四'], [5, '周五'], [6, '周六'], [7, '周日']];
const sched = ref({ enabled: true, mode: 'daily', time: '03:00', weekday: 1, day: 1, interval_days: 1, interval_hours: 24, keep_count: 7, anchor: '', next_run_at: '' });
// 备份目录：默认目录 + 部署形态对应的候选；飞牛只允许从授权目录 / 共享目录里选。
const CUSTOM_DIR = '__custom__';
const dirInfo = ref({ dir: '', default_dir: '', is_custom: false, fnos: false, candidates: [], hint: '' });
const dirChoice = ref('');
const dirCustom = ref('');
const dirSaving = ref(false);
async function load() {
  const d = await call('/pointshub/admin/backups', { admin: true });
  items.value = d.items || []; dir.value = d.dir || '';
  if (d.schedule) sched.value = Object.assign({}, sched.value, d.schedule);
  else sched.value.enabled = !!d.auto_enabled;
}
onMounted(() => { load(); loadDir(); });

function syncDirChoice() {
  const d = dirInfo.value;
  const cur = d.dir || '';
  const list = d.candidates || [];
  if (list.some((c) => c.path === cur) || d.fnos) {
    dirChoice.value = cur;
    dirCustom.value = '';
  } else {
    dirChoice.value = CUSTOM_DIR;
    dirCustom.value = cur;
  }
}
async function loadDir() {
  const d = await call('/pointshub/admin/backup-dir', { admin: true });
  if (d) dirInfo.value = d;
  syncDirChoice();
}
const dirOptions = computed(() => {
  const list = (dirInfo.value.candidates || []).slice();
  const cur = dirInfo.value.dir;
  if (cur && !list.some((c) => c.path === cur)) list.unshift({ path: cur, label: '当前使用', kind: 'current' });
  return list;
});
const dirTarget = computed(() => (dirChoice.value === CUSTOM_DIR ? dirCustom.value.trim() : dirChoice.value));
const dirDirty = computed(() => !!dirTarget.value && dirTarget.value !== dirInfo.value.dir);
async function saveDir() {
  const target = dirTarget.value;
  if (!target) return toastError('请选择或填写备份目录');
  dirSaving.value = true;
  try {
    const d = await call('/pointshub/admin/backup-dir', { method: 'PUT', body: { path: target }, admin: true });
    if (d) dirInfo.value = d;
    syncDirChoice();
    toast('备份目录已保存');
    await load();
  } catch (e) {} finally { dirSaving.value = false; }
}
async function resetDir() {
  dirSaving.value = true;
  try {
    const d = await call('/pointshub/admin/backup-dir', { method: 'PUT', body: { path: '' }, admin: true });
    if (d) dirInfo.value = d;
    syncDirChoice();
    toast('已恢复默认备份目录');
    await load();
  } catch (e) {} finally { dirSaving.value = false; }
}
const weekdayName = (n) => (WEEKDAYS.find((x) => x[0] === Number(n)) || WEEKDAYS[0])[1];
const scheduleText = computed(() => {
  const s = sched.value;
  switch (s.mode) {
    case 'daily': return '每天 ' + s.time;
    case 'every_days': return '每 ' + s.interval_days + ' 天 ' + s.time;
    case 'weekly': return '每周' + weekdayName(s.weekday).replace('周', '') + ' ' + s.time;
    case 'monthly': return '每月 ' + s.day + ' 日 ' + s.time;
    case 'every_hours': return '从 ' + s.time + ' 起每 ' + s.interval_hours + ' 小时';
  }
  return '';
});
function fmtNext(v) {
  if (!v) return '';
  const d = new Date(v); if (isNaN(d.getTime())) return '';
  const p = (n) => String(n).padStart(2, '0');
  return (d.getMonth() + 1) + '/' + d.getDate() + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
}
const scheduleSummary = computed(() => {
  const s = sched.value;
  if (!s.enabled) return '自动备份已关闭；打开开关并保存后按上方时间自动执行，保留最近 ' + s.keep_count + ' 份。';
  let text = '按计划：' + scheduleText.value + ' 自动备份';
  if (s.mode === 'monthly') text += '（小月自动取当月最后一天）';
  text += '，保留最近 ' + s.keep_count + ' 份';
  if (s.next_run_at) text += ' · 下次约 ' + fmtNext(s.next_run_at);
  return text + '。';
});
async function saveSchedule() {
  const s = sched.value;
  if (!s.time) return toastError('请选择备份时间');
  saving.value = true;
  try {
    const res = await call('/pointshub/admin/backups/schedule', { method: 'PUT', body: {
      enabled: !!s.enabled, mode: s.mode, time: s.time,
      weekday: Number(s.weekday), day: Number(s.day),
      interval_days: Number(s.interval_days), interval_hours: Number(s.interval_hours),
      keep_count: Number(s.keep_count),
    }, admin: true });
    if (res && res.schedule) sched.value = Object.assign({}, sched.value, res.schedule);
    toast('自动备份设置已保存');
    load();
  } catch (e) {} finally { saving.value = false; }
}
async function create() { busy.value = true; try { await call('/pointshub/admin/backups', { method: 'POST', body: {}, admin: true }); toast('已创建备份快照'); load(); } catch (e) {} finally { busy.value = false; } }
async function download(name) {
  // 下载走与 api.js 同一套入口前缀与鉴权头：网关域必须带 /app/<包名> 且用 X-App-Token。
  const res = await fetch(apiBase() + '/pointshub/admin/backups/' + encodeURIComponent(name) + '/download', { headers: applyAuthHeader({}, adminToken()) });
  if (!res.ok) return toastError('下载失败');
  const b = await res.blob();
  const a = document.createElement('a');
  a.href = URL.createObjectURL(b); a.download = name; a.click(); URL.revokeObjectURL(a.href);
}
async function waitRestartReady() {
  await new Promise((r) => setTimeout(r, 1200)); // 等旧进程完成原地重启
  const url = apiBase() + '/health';
  for (let i = 0; i < 60; i++) {
    try {
      const r = await fetch(url, { cache: 'no-store' });
      if (r.ok) return true;
    } catch (e) {}
    await new Promise((r) => setTimeout(r, 500));
  }
  return false;
}
async function restore(name) {
  if (!(await confirmSheet('恢复备份', '将用 ' + name + ' 覆盖当前数据；恢复前会自动安全快照，失败自动回滚。恢复后服务会自动重启，无需手动启动。', '确认恢复'))) return;
  busy.value = true;
  try {
    await call('/pointshub/admin/backups/' + encodeURIComponent(name) + '/restore', { method: 'POST', body: {}, admin: true });
    toast('恢复完成，服务正在自动重启…');
    const ok = await waitRestartReady();
    if (ok) { location.reload(); return; }
    toastError('恢复完成，但服务重启较慢，请稍后刷新页面');
    load();
  } catch (e) {} finally { busy.value = false; }
}
async function del(name) {
  if (!(await confirmSheet('删除备份', '删除后不可找回：' + name, '确认删除'))) return;
  try { await call('/pointshub/admin/backups/' + encodeURIComponent(name), { method: 'DELETE', admin: true }); toast('已删除'); load(); } catch (e) {}
}
async function upload(e) {
  const f = e.target.files && e.target.files[0]; if (!f) return;
  const fd = new FormData(); fd.append('file', f);
  const res = await fetch(apiBase() + '/pointshub/admin/backups/upload', { method: 'POST', headers: applyAuthHeader({}, adminToken()), body: fd });
  const d = await res.json();
  if (d.code === 0) { toast('已上传并校验通过，可在列表恢复'); load(); } else { toastError(d.message || '上传失败'); }
}
function size(n) { return n > 1048576 ? (n / 1048576).toFixed(1) + ' MB' : (n / 1024).toFixed(0) + ' KB'; }
function fmtTime(t, short) {
  const d = new Date(t);
  const p = (n) => String(n).padStart(2, '0');
  const day = d.getFullYear() + '/' + p(d.getMonth() + 1) + '/' + p(d.getDate());
  const hm = p(d.getHours()) + ':' + p(d.getMinutes());
  return short ? day + ' ' + hm : day + ' ' + hm + ':' + p(d.getSeconds());
}
</script>
<template>
  <Shell>
    <div class="pane"><div class="pane-h"><h3>备份与恢复</h3><div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn pri sm" :disabled="busy" @click="create">＋ 立即备份</button><label class="btn gh sm" style="cursor:pointer">上传备份文件<input type="file" accept=".db,.gz,.zip,.tar" style="display:none" @change="upload" /></label></div></div>
      <div style="padding:0 18px 12px;font-size:calc(11px * var(--font-scale, 1));color:var(--muted);line-height:1.7">备份目录：<span class="kbadge">{{ dir }}</span> · 自动备份：{{ sched.enabled ? '已开启（' + scheduleText + '）' : '已关闭' }}<br />恢复前自动安全快照；失败自动回滚；支持从本地上传备份文件恢复（换机迁移）。</div>
      <DataList :columns="cols" :rows="items" row-key="name" empty-text="还没有备份，点右上「立即备份」">
        <template #mobile-title="{ row: b }">
          <div class="dl-title long"><b>{{ b.name }}</b></div>
        </template>
        <template #cell-name="{ row: b }"><b style="color:var(--ink)">{{ b.name }}</b></template>
        <template #cell-size="{ row: b }">{{ size(b.size) }}</template>
        <template #cell-created_at="{ row: b, mobile }"><span class="bk-time">{{ fmtTime(b.created_at, mobile) }}</span></template>
        <template #cell-actions="{ row: b }">
          <button class="btn gh sm" @click="download(b.name)">下载</button>
          <button class="btn gh sm" @click="restore(b.name)">恢复</button>
          <button class="btn gh sm" @click="del(b.name)">删除</button>
        </template>
      </DataList>
    </div>

    <div class="pane">
      <div class="pane-h">
        <h3>备份目录</h3>
        <span class="kbadge">{{ dirInfo.dir }}</span>
      </div>
      <div class="sched-body">
        <div class="sched-row">
          <label for="backup-dir-select">备份目录</label>
          <select id="backup-dir-select" v-model="dirChoice">
            <option v-for="c in dirOptions" :key="c.kind + ':' + c.path" :value="c.path">{{ c.label }} — {{ c.path }}</option>
            <option v-if="!dirInfo.fnos" :value="CUSTOM_DIR">自定义目录…</option>
          </select>
        </div>
        <div v-if="dirChoice === CUSTOM_DIR" class="sched-row">
          <label for="backup-dir-custom">自定义绝对路径</label>
          <input id="backup-dir-custom" v-model.trim="dirCustom" placeholder="如 /Users/me/points-backups" autocomplete="off" />
        </div>
        <div class="dir-actions">
          <button class="btn pri sm" :disabled="!dirDirty || dirSaving" @click="saveDir">{{ dirSaving ? '保存中…' : '保存备份目录' }}</button>
          <button v-if="dirInfo.is_custom" class="btn gh sm" :disabled="dirSaving" @click="resetDir">恢复默认</button>
        </div>
      </div>
      <div class="sched-foot"><span class="sched-hint">{{ dirInfo.hint }}</span></div>
    </div>

    <div class="pane sched-pane">
      <div class="pane-h">
        <h3>自动备份</h3>
        <div class="sched-switch"><span class="sched-state" :class="{ on: sched.enabled }">{{ sched.enabled ? '已开启' : '已关闭' }}</span><button type="button" class="sw" :class="{ on: sched.enabled }" :aria-pressed="sched.enabled" aria-label="自动备份开关" @click="sched.enabled = !sched.enabled"></button></div>
      </div>
      <div class="sched-body">
        <div class="sched-row">
          <label for="sched-mode">备份频率</label>
          <select id="sched-mode" v-model="sched.mode" :disabled="!sched.enabled">
            <option v-for="m in MODES" :key="m[0]" :value="m[0]">{{ m[1] }}</option>
          </select>
        </div>
        <div v-if="sched.mode === 'weekly'" class="sched-row">
          <label for="sched-weekday">星期</label>
          <select id="sched-weekday" v-model.number="sched.weekday" :disabled="!sched.enabled">
            <option v-for="d in WEEKDAYS" :key="d[0]" :value="d[0]">{{ d[1] }}</option>
          </select>
        </div>
        <div v-if="sched.mode === 'monthly'" class="sched-row">
          <label for="sched-day">每月几号</label>
          <select id="sched-day" v-model.number="sched.day" :disabled="!sched.enabled">
            <option v-for="n in 31" :key="n" :value="n">{{ n }} 日</option>
          </select>
        </div>
        <div v-if="sched.mode === 'every_days'" class="sched-row">
          <label for="sched-days">间隔天数</label>
          <div class="sched-unit"><input id="sched-days" v-model.number="sched.interval_days" type="number" min="1" max="365" :disabled="!sched.enabled" /><span>天</span></div>
        </div>
        <div v-if="sched.mode === 'every_hours'" class="sched-row">
          <label for="sched-hours">间隔小时</label>
          <div class="sched-unit"><input id="sched-hours" v-model.number="sched.interval_hours" type="number" min="1" max="720" :disabled="!sched.enabled" /><span>小时</span></div>
        </div>
        <div class="sched-row">
          <label for="sched-time">{{ sched.mode === 'every_hours' ? '起始时间' : '备份时间' }}</label>
          <input id="sched-time" v-model="sched.time" type="time" :disabled="!sched.enabled" />
        </div>
        <div class="sched-row">
          <label for="sched-keep">保留份数</label>
          <div class="sched-unit"><input id="sched-keep" v-model.number="sched.keep_count" type="number" min="1" max="100" :disabled="!sched.enabled" /><span>份</span></div>
        </div>
      </div>
      <div class="sched-foot">
        <span class="sched-hint">{{ scheduleSummary }}</span>
        <button class="btn pri sm" :disabled="saving" @click="saveSchedule">{{ saving ? '保存中…' : '保存自动备份设置' }}</button>
      </div>
    </div>

    <div class="pane" style="padding:14px 18px;display:flex;gap:10px"><Icon name="shield" style="color:var(--b600)" /><div style="font-size:calc(11px * var(--font-scale, 1));color:var(--ink2);line-height:1.7">建议每天自动备份并定期下载一份到本机：NAS 故障时用本地上传恢复。自动备份按本机时区的时间执行，服务在设定时间未运行会在启动后补做一次。</div></div>
  </Shell>
</template>
<style scoped>
.bk-time{font-size:calc(12px * var(--font-scale, 1));color:var(--ink);font-variant-numeric:tabular-nums;white-space:nowrap}
.sched-switch{display:flex;align-items:center;gap:9px}
.sched-state{font-size:calc(10.5px * var(--font-scale, 1));font-weight:700;color:var(--muted)}
.sched-state.on{color:var(--ok)}
.sched-body{padding:4px 18px 14px;display:grid;grid-template-columns:repeat(auto-fit,minmax(210px,1fr));gap:12px 18px;align-items:end}
.sched-row{display:flex;flex-direction:column;gap:6px;min-width:0}
.sched-row label{font-size:calc(10.5px * var(--font-scale, 1));font-weight:800;color:var(--ink2)}
.sched-row select,.sched-row input{width:100%;height:38px;background:var(--card2);border:1.5px solid var(--line);border-radius:10px;padding:0 11px;font-size:calc(13.5px * var(--font-scale, 1));outline:none;color:var(--ink)}
.sched-row select:focus,.sched-row input:focus{border-color:var(--b500);background:var(--card)}
.sched-row select:disabled,.sched-row input:disabled{opacity:.55;cursor:not-allowed}
.sched-unit{display:flex;align-items:center;gap:7px}
.sched-unit input{flex:1;min-width:0}
.sched-unit span{font-size:calc(10.5px * var(--font-scale, 1));color:var(--muted);flex-shrink:0}
.sched-foot{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;padding:0 18px 16px}
.sched-hint{font-size:calc(10.5px * var(--font-scale, 1));color:var(--muted);line-height:1.6;flex:1;min-width:200px}
.dir-actions{display:flex;align-items:center;gap:8px;flex-wrap:wrap;padding-bottom:2px}
@media (max-width:767px){
  .sched-body{grid-template-columns:1fr;padding:2px 12px 12px;gap:10px}
  .sched-row select,.sched-row input{font-size:calc(16px * var(--font-scale, 1));height:40px}
  .sched-foot{padding:0 12px 14px}
  .sched-hint{font-size:calc(10px * var(--font-scale, 1));min-width:0}
  .dir-actions{padding-bottom:0}
}
</style>
