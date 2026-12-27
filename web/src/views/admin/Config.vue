<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import DataList from '../../components/DataList.vue';
import { call } from '../../api.js';
import { toast, toastError } from '../../ui.js';

const items = ref([]);
const loading = ref(true);
const editing = ref(null);
const draft = ref(null);
const busy = ref(false);

async function load() {
  loading.value = true;
  try { items.value = (await call('/business-configs', { admin: true })).items || []; }
  catch (e) { items.value = []; }
  finally { loading.value = false; }
}
onMounted(load);

// 文案语言包与外观主题统一放系统配置，这里不再重复展示 terms，避免两处各改一份。
const rows = computed(() => items.value.filter((x) => x.key !== 'terms'));
const cols = [
  { key: 'name', label: '配置项', role: 'title' },
  { key: 'group', label: '分组', width: '88px', mobile: 'hide' },
  { key: 'value', label: '当前值', metric: true },
  { key: 'type', label: '类型', width: '90px', mobile: 'hide' },
  { key: 'actions', label: '操作', role: 'actions', align: 'center', width: '92px' },
];

function typeLabel(x) {
  return x.type === 'json' ? 'JSON' : x.type === 'number' ? '数值' : x.type === 'switch' ? '开关' : x.type === 'radio' ? '单选' : x.type === 'multiselect' ? '多选' : '文本';
}
function summary(x) {
  const v = x.value;
  if (v === null || v === undefined) return '—';
  if (x.type === 'radio' && x.options && x.options.options) {
    const hit = x.options.options.find((o) => o.value === v);
    return hit ? hit.label : String(v);
  }
  if (Array.isArray(v)) {
    if (!v.length) return '未选择';
    return v.map((val) => {
      const hit = (x.options && x.options.options || []).find((o) => o.value === val);
      return hit ? hit.label : val;
    }).join('、');
  }
  if (typeof v === 'boolean') return v ? '开启' : '关闭';
  if (typeof v === 'object') return '已配置';
  return String(v);
}
function open(x) {
  editing.value = x;
  if (x.type === 'json') draft.value = x.options && x.options.mode === 'dynamic' ? JSON.stringify(x.value, null, 2) : JSON.parse(JSON.stringify(x.value));
  else if (x.type === 'multiselect') draft.value = Array.isArray(x.value) ? [...x.value] : [];
  else draft.value = x.value;
}
function toggleOpt(v) {
  const i = draft.value.indexOf(v);
  if (i >= 0) draft.value.splice(i, 1); else draft.value.push(v);
}
function formatJSON() {
  try { draft.value = JSON.stringify(JSON.parse(draft.value), null, 2); toast('已格式化'); } catch (e) { toastError('JSON 不合法：' + e.message); }
}
async function save() {
  busy.value = true;
  try {
    let v = draft.value;
    const t = editing.value.type;
    if (t === 'number') v = Number(v);
    if (t === 'json' && typeof v === 'string') v = JSON.parse(v);
    await call('/pointshub/admin/business-configs', { method: 'PUT', body: { items: [{ key: editing.value.key, value: v }] }, admin: true });
    toast(editing.value.name + ' 已保存');
    editing.value = null;
    load();
  } catch (e) { toastError(e instanceof SyntaxError ? 'JSON 不合法，请检查格式' : (e.message || '校验未通过')); } finally { busy.value = false; }
}
</script>

<template>
  <Shell>
    <div class="pane">
      <div class="pane-h"><h3>业务配置</h3><span class="pill ok">{{ rows.length }} 项 · 一条配置一行 · 仅改值</span></div>
      <div class="hintline">外观主题与文案语言包已统一到 <router-link to="/a/system">系统配置</router-link>；这里只保留积分、兑换等业务规则。</div>
      <DataList :columns="cols" :rows="rows" row-key="key" :loading="loading" empty-text="暂无业务配置">
        <template #cell-name="{ row: x }">
          <b style="color:var(--ink)">{{ x.name }}</b>
          <div class="cfg-desc">{{ x.description }}</div>
        </template>
        <template #mobile-title="{ row: x }">
          <div class="dl-title"><b>{{ x.name }}</b><span>{{ x.group }} · {{ typeLabel(x) }}</span></div>
        </template>
        <template #cell-group="{ row: x }"><span class="kbadge">{{ x.group }}</span></template>
        <template #cell-value="{ row: x }"><span class="cfg-val">{{ summary(x) }}</span></template>
        <template #cell-type="{ row: x }"><span class="kbadge">{{ typeLabel(x) }}</span></template>
        <template #cell-actions="{ row: x }">
          <button class="btn gh sm" @click="open(x)">修改</button>
        </template>
      </DataList>
    </div>

    <div v-if="editing" class="mask" @click.self="editing = null">
      <div class="sheet" style="max-height:90vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">{{ editing.name }}</h3>
        <div style="font-size:calc(10.5px * var(--font-scale, 1));color:var(--muted);margin:4px 0 12px">{{ editing.description }}（只能改值，不能改键与类型）</div>

        <template v-if="editing.type === 'switch'">
          <div class="cfrow" style="padding:14px 0"><div class="ci"><b>开启业务能力</b></div><div class="sw" :class="{ on: draft === true }" @click="draft = !draft"></div></div>
        </template>

        <template v-else-if="editing.type === 'radio'">
          <div class="msel">
            <button v-for="o in editing.options.options" :key="o.value" :class="{ on: draft === o.value }" @click="draft = o.value">{{ o.label }}</button>
          </div>
        </template>

        <template v-else-if="editing.type === 'multiselect'">
          <div class="msel">
            <button v-for="o in editing.options.options" :key="o.value" :class="{ on: draft.includes(o.value) }" @click="toggleOpt(o.value)">
              <span class="msel-tick">{{ draft.includes(o.value) ? '✓' : '' }}</span>{{ o.label }}
            </button>
          </div>
          <div class="kbadge" style="margin-top:8px">可勾选多项；至少保留一项才能用于新建权益</div>
        </template>

        <template v-else-if="editing.type === 'json' && editing.options && editing.options.mode === 'fixed'">
          <div class="fld" v-for="f in editing.options.fields" :key="f.key">
            <label>{{ f.label }}</label>
            <input v-model="draft[f.key]" :placeholder="f.default" />
          </div>
        </template>

        <template v-else-if="editing.type === 'json'">
          <div class="fld">
            <label>JSON（保存前自动校验）</label>
            <textarea v-model="draft" rows="8" style="font-family:ui-monospace,monospace;font-size:calc(16px * var(--font-scale, 1))" />
          </div>
          <button class="btn gh sm" style="margin-bottom:12px" @click="formatJSON">格式化 JSON</button>
        </template>

        <template v-else>
          <div class="fld"><label>值</label><input v-model="draft" :inputmode="editing.type === 'number' ? 'numeric' : 'text'" /></div>
        </template>

        <button class="btn pri block" :disabled="busy" @click="save">保存（立即生效）</button>
        <button class="btn block" style="margin-top:8px;color:var(--muted)" @click="editing = null">取消</button>
      </div>
    </div>
  </Shell>
</template>
