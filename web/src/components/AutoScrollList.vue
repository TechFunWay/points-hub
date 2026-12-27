<script setup>
// 大屏长列表自动滚动：内容超过容器高度时，复制一份做无缝循环；内容较短时不滚动。
// 榜单刷新后由 watchKey 触发重新测量，窗口尺寸变化由 ResizeObserver 触发。
import { ref, nextTick, onMounted, onBeforeUnmount, watch } from 'vue';

const props = defineProps({
  speed: { type: Number, default: 30 }, // 每秒滚动像素
  watchKey: { type: [String, Number], default: '' },
});
const wrap = ref(null);
const group = ref(null);
const running = ref(false);
const distance = ref(0);
const duration = ref(0);
let ro = null;

function measure() {
  if (!wrap.value || !group.value) return;
  const contentH = group.value.scrollHeight;
  const viewH = wrap.value.clientHeight;
  const need = contentH > viewH + 4;
  running.value = need;
  distance.value = need ? contentH + 8 : 0;
  duration.value = need ? Math.max(8, (contentH + 8) / Math.max(4, props.speed)) : 0;
}

onMounted(() => {
  nextTick(measure);
  if (typeof ResizeObserver !== 'undefined') {
    ro = new ResizeObserver(measure);
    if (wrap.value) ro.observe(wrap.value);
    if (group.value) ro.observe(group.value);
  }
});
watch(() => props.watchKey, () => nextTick(measure));
onBeforeUnmount(() => { if (ro) ro.disconnect(); });
</script>

<template>
  <div ref="wrap" class="as-wrap">
    <div
      class="as-track"
      :class="{ run: running }"
      :style="running ? { '--as-dist': distance + 'px', '--as-dur': duration + 's' } : null"
    >
      <div ref="group" class="as-group"><slot /></div>
      <div v-if="running" class="as-group" aria-hidden="true"><slot /></div>
    </div>
  </div>
</template>

<style scoped>
.as-wrap { height: 100%; min-height: 0; overflow: hidden; position: relative; }
.as-track { display: flex; flex-direction: column; will-change: transform; }
.as-track.run { animation: as-scroll var(--as-dur) linear infinite; }
.as-group { display: flex; flex-direction: column; flex: none; }
.as-track.run .as-group + .as-group { margin-top: 8px; }
@keyframes as-scroll {
  from { transform: translateY(0); }
  to { transform: translateY(calc(var(--as-dist) * -1)); }
}
@media (prefers-reduced-motion: reduce) {
  .as-track.run { animation: none; }
}
</style>
