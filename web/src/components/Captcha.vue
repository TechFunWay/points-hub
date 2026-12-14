<script setup>
// 图形验证码：图片由接口下发，点击换一张；校验在服务端一次性消费。
import { ref, onMounted, watch } from 'vue';
import { call } from '../api.js';
import { captchaRequired } from '../security.js';

defineProps({ modelValue: { type: String, default: '' } });
const emit = defineEmits(['update:modelValue']);
const id = ref('');
const image = ref('');
const loading = ref(false);
const failed = ref(false);

async function refresh() {
  loading.value = true;
  failed.value = false;
  image.value = '';
  id.value = '';
  try {
    const d = await call('/pointshub/captcha', { quiet: true });
    id.value = d.id;
    image.value = d.image;
  } catch (e) {
    failed.value = true;
  } finally { loading.value = false; }
}
defineExpose({ id, refresh });
onMounted(() => { if (captchaRequired.value) refresh(); });
// 页面停留期间管理员把开关打开时补拉一张，避免出现「要验证码却没有图」的空框。
watch(captchaRequired, (v) => { if (v && !id.value) refresh(); });
</script>

<template>
  <div v-if="captchaRequired" class="fld captcha-fld">
    <label>验证码</label>
    <div class="captcha-row">
      <input
        :value="modelValue"
        maxlength="4"
        autocomplete="off"
        spellcheck="false"
        placeholder="输入验证码"
        @input="$emit('update:modelValue', $event.target.value.toUpperCase())"
      />
      <button type="button" class="captcha-img" :class="{ loading }" title="看不清？换一张" @click="refresh">
        <img v-if="image" :src="image" alt="图形验证码" />
        <span v-else>{{ failed ? '加载失败，点击重试' : '加载中…' }}</span>
      </button>
    </div>
  </div>
</template>
