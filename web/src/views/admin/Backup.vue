<script setup>
import { ref, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call, adminToken } from '../../api.js';
import { toast, confirmSheet } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import DataList from '../../components/DataList.vue';
const cols = [
  { key: 'name', label: '文件名', role: 'title' },
  { key: 'size', label: '大小', class: 'num' },
  { key: 'created_at', label: '创建时间' },
  { key: 'actions', label: '操作', role: 'actions', align: 'right' },
];
const items = ref([]); const dir = ref(''); const auto = ref(false); const hours = ref(24); const busy = ref(false); const file = ref(null);
async function load() {
  const d = await call('/pointshub/admin/backups', { admin: true });
  items.value = d.items || []; dir.value = d.dir || ''; auto.value = !!d.auto_enabled; hours.value = d.interval_hours || 24;
}
onMounted(load);
async function create() { busy.value = true; try { await call('/pointshub/admin/backups', { method: 'POST', body: {}, admin: true }); toast('已创建备份快照'); load(); } catch (e) {} finally { busy.value = false; } }
async function download(name) {
  const res = await fetch('/api/pointshub/admin/backups/' + encodeURIComponent(name) + '/download', { headers: { Authorization: 'Bearer ' + adminToken() } });
  if (!res.ok) return toast('下载失败');
  const b = await res.blob();
  const a = document.createElement('a');
  a.href = URL.createObjectURL(b); a.download = name; a.click(); URL.revokeObjectURL(a.href);
}
async function restore(name) {
  if (!(await confirmSheet('恢复备份', '将用 ' + name + ' 覆盖当前数据；恢复前会自动安全快照，失败自动回滚。', '确认恢复'))) return;
  try { await call('/pointshub/admin/backups/' + encodeURIComponent(name) + '/restore', { method: 'POST', body: {}, admin: true }); toast('恢复完成，请刷新页面'); load(); } catch (e) {}
}
async function del(name) {
  if (!(await confirmSheet('删除备份', '删除后不可找回：' + name, '确认删除'))) return;
  try { await call('/pointshub/admin/backups/' + encodeURIComponent(name), { method: 'DELETE', admin: true }); toast('已删除'); load(); } catch (e) {}
}
async function upload(e) {
  const f = e.target.files && e.target.files[0]; if (!f) return;
  const fd = new FormData(); fd.append('file', f);
  const res = await fetch('/api/pointshub/admin/backups/upload', { method: 'POST', headers: { Authorization: 'Bearer ' + adminToken() }, body: fd });
  const d = await res.json();
  if (d.code === 0) { toast('已上传并校验通过，可在列表恢复'); load(); } else { toast(d.message || '上传失败'); }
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
      <div style="padding:0 18px 12px;font-size:11px;color:var(--muted);line-height:1.7">备份目录：<span class="kbadge">{{ dir }}</span> · 自动备份：{{ auto ? '已开启（每 ' + hours + ' 小时）' : '未开启' }}<br />恢复前自动安全快照；失败自动回滚；支持从本地上传备份文件恢复（换机迁移）。</div>
      <DataList :columns="cols" :rows="items" row-key="name" empty-text="还没有备份，点右上「立即备份」">
        <template #mobile-title="{ row: b }">
          <div class="dl-title long"><b>{{ b.name }}</b></div>
        </template>
        <template #cell-name="{ row: b }"><b style="color:var(--ink)">{{ b.name }}</b></template>
        <template #cell-size="{ row: b }">{{ size(b.size) }}</template>
        <template #cell-created_at="{ row: b, mobile }"><span class="kbadge">{{ fmtTime(b.created_at, mobile) }}</span></template>
        <template #cell-actions="{ row: b }">
          <button class="btn gh sm" @click="download(b.name)">下载</button>
          <button class="btn gh sm" @click="restore(b.name)">恢复</button>
          <button class="btn gh sm" @click="del(b.name)">删除</button>
        </template>
      </DataList>
    </div>
    <div class="pane" style="padding:14px 18px;display:flex;gap:10px"><Icon name="shield" style="color:var(--b600)" /><div style="font-size:11px;color:var(--ink2);line-height:1.7">建议每天自动备份并定期下载一份到本机：NAS 故障时用本地上传恢复。</div></div>
  </Shell>
</template>