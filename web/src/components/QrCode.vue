<script setup>
// 二维码渲染：前端生成，不依赖后端；真实后端也可改为返回图片地址，组件接口不变。
import { ref, watch } from 'vue';
import QRCode from 'qrcode';

const props = defineProps({
  value: { type: String, default: '' },
  size: { type: Number, default: 200 },
  caption: { type: String, default: '' },
});
const src = ref('');
const error = ref('');
async function render() {
  error.value = '';
  if (!props.value) { src.value = ''; return; }
  try {
    src.value = await QRCode.toDataURL(props.value, {
      width: Math.max(240, props.size * 2),
      margin: 1,
      errorCorrectionLevel: 'M',
      color: { dark: '#0f1729', light: '#ffffff' },
    });
  } catch (e) {
    error.value = '二维码生成失败';
  }
}
watch(() => [props.value, props.size], render, { immediate: true });
defineExpose({ src });
</script>

<template>
  <div class="qrbox" :style="{ width: size + 'px' }">
    <img v-if="src" :src="src" :width="size" :height="size" alt="二维码" />
    <div v-else class="qrph" :style="{ height: size + 'px' }">{{ error || '需要令牌才能生成' }}</div>
    <div v-if="caption" class="qrcap">{{ caption }}</div>
  </div>
</template>
