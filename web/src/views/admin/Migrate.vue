<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call } from '../../api.js';
import { toast, toastError } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import DataList from '../../components/DataList.vue';

const drivers = ref([]);
const current = ref('sqlite');
const driver = ref('mysql');
const dsn = ref('');
const showDsn = ref(false);
const checking = ref(false);
const plan = ref(null);
const confirmWord = ref('');
const running = ref(false);
const result = ref(null);

onMounted(async () => {
  try {
    const d = await call('/pointshub/admin/migrate/drivers', { admin: true });
    drivers.value = d.items || [];
    current.value = d.current || 'sqlite';
  } catch (e) { /* 权限不足时保持空列表 */ }
});
const target = computed(() => drivers.value.find((x) => x.key === driver.value));
const canRun = computed(() => plan.value && confirmWord.value.trim() === 'MIGRATE' && !running.value);
const planCols = [
  { key: 'name', label: '表名', role: 'title' },
  { key: 'owner', label: '归属' },
  { key: 'rows', label: '行数', class: 'num', metric: true },
  { key: 'action', label: '动作' },
  { key: 'blocker', label: '挡因' },
];
const resultCols = [
  { key: 'table', label: '表名', role: 'title' },
  { key: 'rows', label: '行数', class: 'num', metric: true },
  { key: 'message', label: '结果' },
];

function pick(k) {
  if (k === current.value) return toast('当前已在使用的驱动无需迁移');
  driver.value = k; plan.value = null; result.value = null;
}
async function check() {
  if (!dsn.value.trim()) return toastError('请填写目标库连接串');
  checking.value = true; plan.value = null; result.value = null;
  try { plan.value = await call('/pointshub/admin/migrate/plan', { method: 'POST', body: { driver: driver.value, dsn: dsn.value }, admin: true }); }
  catch (e) { /* toast 已提示 */ } finally { checking.value = false; }
}
async function run() {
  running.value = true;
  try {
    result.value = await call('/pointshub/admin/migrate/run', { method: 'POST', body: { driver: driver.value, dsn: dsn.value, confirm: confirmWord.value.trim() }, admin: true });
    toast('迁移完成');
  } catch (e) { /* toast 已提示 */ } finally { running.value = false; }
}
</script>

<template>
  <Shell>
    <div class="pane" style="padding:16px 18px;display:flex;gap:10px;align-items:flex-start">
      <Icon name="db" style="color:var(--b600)" />
      <div style="font-size:calc(11.5px * var(--font-scale, 1));color:var(--ink2);line-height:1.8;flex:1">
        <b style="color:var(--ink)">换库迁移：SQLite 平滑迁到 MySQL / PostgreSQL。</b>迁移只读取源库、写入目标空库，业务代码零改动；迁完改启动参数重启生效。目标库非空会被拒绝，误触不会毁数据。
      </div>
      <span class="pill wait">当前 {{ current === 'sqlite' ? 'SQLite' : current }}</span>
    </div>

    <div class="pane">
      <div class="pane-h"><h3>① 选择目标数据库</h3></div>
      <div class="drvgrid">
        <button v-for="d in drivers" :key="d.key" class="drv" :class="{ on: driver === d.key, cur: d.key === current }" @click="pick(d.key)">
          <span class="drv-ic"><Icon :name="d.key === 'sqlite' ? 'db' : 'cube'" /></span>
          <span style="flex:1;min-width:0"><b>{{ d.name }}</b><span>{{ d.note }}</span></span>
          <span v-if="d.key === current" class="pill ok">当前</span>
          <span v-else-if="driver === d.key" class="pill wait">目标</span>
        </button>
      </div>
    </div>

    <div class="pane">
      <div class="pane-h"><h3>② 填写连接串</h3><span class="kbadge">密码型输入，不回显</span></div>
      <div style="padding:0 18px 16px">
        <div class="fld" style="margin-bottom:10px">
          <label>{{ target ? target.name : '目标库' }} DSN</label>
          <div style="display:flex;gap:8px">
            <input v-model="dsn" :type="showDsn ? 'text' : 'password'" :placeholder="driver === 'mysql' ? 'user:pass@tcp(10.0.0.9:3306)/pointshub?charset=utf8mb4' : 'postgres://user:pass@10.0.0.9:5432/pointshub?sslmode=disable'" />
            <button class="btn gh sm" @click="showDsn = !showDsn">{{ showDsn ? '隐藏' : '显示' }}</button>
          </div>
        </div>
        <button class="btn pri" :disabled="checking" @click="check">{{ checking ? '检查中…' : '检查目标库' }}</button>
      </div>
    </div>

    <div v-if="plan" class="pane">
      <div class="pane-h"><h3>③ 迁移计划</h3><span class="pill wait">{{ plan.tables.length }} 张表</span></div>
      <DataList :columns="planCols" :rows="plan.tables" row-key="name" empty-text="没有需要迁移的表">
        <template #cell-name="{ row: t }"><span class="kbadge" style="color:var(--ink)">{{ t.name }}</span></template>
        <template #cell-blocker="{ row: t }"><span v-if="t.blocker" class="pill no">{{ t.blocker }}</span><span v-else class="pill ok">无</span></template>
      </DataList>
      <div style="padding:0 18px 16px">
        <div v-for="w in plan.warnings" :key="w" class="rdnote" style="margin-bottom:8px">{{ w }}</div>
        <div class="fld" style="margin-top:6px"><label>输入确认词 MIGRATE 后执行</label><input v-model="confirmWord" placeholder="MIGRATE" /></div>
        <button class="btn pri" :disabled="!canRun" @click="run">{{ running ? '迁移中，请稍候…' : '开始迁移' }}</button>
      </div>
    </div>

    <div v-if="result" class="pane">
      <div class="pane-h"><h3>④ 迁移结果</h3><span class="pill ok">完成</span></div>
      <DataList :columns="resultCols" :rows="result.results" row-key="table" empty-text="暂无迁移结果">
        <template #cell-table="{ row: r }"><span class="kbadge" style="color:var(--ink)">{{ r.table }}</span></template>
        <template #cell-message="{ row: r }"><span class="pill ok">{{ r.message }}</span></template>
      </DataList>
      <div style="padding:0 18px 16px">
        <div class="rdnote" style="margin-bottom:10px">{{ result.restart_hint }}</div>
        <div class="kbadge" style="line-height:1.8">重启前请先下载一份备份；确认新库数据无误后再切换，旧 SQLite 文件建议保留一周。</div>
      </div>
    </div>
  </Shell>
</template>
