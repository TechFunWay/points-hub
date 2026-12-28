<script setup>
import { computed } from 'vue';

// 全站列表组件：桌面渲染表格，手机渲染紧凑卡片。
// 列定义里用 role 标记移动端位置：title（卡片标题）、status（右上状态）、actions（底部操作），
// 其余列进卡片的两列信息区；mobile:'hide' 表示该列只在桌面出现。
const props = defineProps({
  columns: { type: Array, required: true },
  rows: { type: Array, default: () => [] },
  rowKey: { type: [String, Function], default: 'id' },
  loading: { type: Boolean, default: false },
  loadingText: { type: String, default: '加载中…' },
  emptyText: { type: String, default: '暂无数据' },
});

const titleCol = computed(() => props.columns.find((c) => c.role === 'title') || props.columns[0] || {});
const statusCol = computed(() => props.columns.find((c) => c.role === 'status'));
const actionsCol = computed(() => props.columns.find((c) => c.role === 'actions'));
const metaCols = computed(() => props.columns.filter((c) =>
  c !== titleCol.value && c !== statusCol.value && c !== actionsCol.value && c.mobile !== 'hide'));

function alignOf(col) {
  return col.role === 'actions' ? 'center' : (col.align || '');
}

function keyOf(row, i) {
  if (typeof props.rowKey === 'function') return props.rowKey(row);
  return row[props.rowKey] != null ? row[props.rowKey] : i;
}
</script>

<template>
  <div class="dl">
    <table class="table dl-table">
      <thead>
        <tr><th v-for="c in columns" :key="c.key" :class="[c.role === 'actions' ? 'dl-act' : '']" :style="{ width: c.role === 'actions' ? (c.width || '1%') : c.width, textAlign: alignOf(c) }">{{ c.label }}</th></tr>
      </thead>
      <tbody>
        <tr v-for="(row, i) in rows" :key="keyOf(row, i)">
          <td v-for="c in columns" :key="c.key" :class="[c.class, c.role === 'actions' ? 'dl-act' : '']" :style="{ textAlign: alignOf(c) }">
            <slot :name="'cell-' + c.key" :row="row" :index="i">{{ row[c.key] }}</slot>
          </td>
        </tr>
        <tr v-if="loading && !rows.length"><td :colspan="columns.length" class="dl-state">{{ loadingText }}</td></tr>
        <tr v-else-if="!rows.length"><td :colspan="columns.length" class="dl-state">{{ emptyText }}</td></tr>
      </tbody>
    </table>

    <div class="dl-cards">
      <article v-for="(row, i) in rows" :key="keyOf(row, i)" class="dl-card">
        <div v-if="$slots['mobile-cover']" class="dl-cover">
          <slot name="mobile-cover" :row="row" :index="i" :mobile="true" />
        </div>
        <div class="dl-head">
          <slot name="mobile-title" :row="row" :index="i" :mobile="true">
            <div class="dl-title"><b>{{ row[titleCol.key] }}</b></div>
          </slot>
          <slot name="mobile-badge" :row="row" :index="i" :mobile="true">
            <slot v-if="statusCol" :name="'cell-' + statusCol.key" :row="row" :index="i" :mobile="true" />
          </slot>
        </div>
        <div v-if="metaCols.length" class="dl-meta">
          <div v-for="c in metaCols" :key="c.key" class="dl-meta-item" :class="[{ metric: c.metric }, c.class]">
            <span>{{ c.label }}</span>
            <span class="dl-val"><slot :name="'cell-' + c.key" :row="row" :index="i" :mobile="true">{{ row[c.key] }}</slot></span>
          </div>
        </div>
        <div v-if="actionsCol" class="dl-actions">
          <slot :name="'cell-' + actionsCol.key" :row="row" :index="i" :mobile="true" />
        </div>
      </article>
      <div v-if="loading && !rows.length" class="dl-empty">{{ loadingText }}</div>
      <div v-else-if="!rows.length" class="dl-empty">{{ emptyText }}</div>
    </div>
  </div>
</template>
