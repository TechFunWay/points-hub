<template>
  <!-- 仅首次注册的超级管理员会渲染本组件；只保留横幅入口，不再显示右下角悬浮按钮，避免遮挡页面操作按钮 -->
  <div v-if="showBanner" class="sup-banner">
    <span class="sup-banner-txt">
      ❤ <button class="sup-link" @click="open">支持作者</button>（不支持也不影响使用）。
    </span>
    <button class="sup-banner-x" title="关闭" aria-label="关闭赞赏横幅" @click="dismissBanner">×</button>
  </div>

  <SupportModal v-model="visible" :scope="scope" @seen="onSeen" @dismiss="onDismiss" @supported="onSupported" />
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import SupportModal from './SupportModal.vue';
import { call } from '../api.js';
import {
  getBannerDismissedVersion, getSupportedVersion, markBannerDismissed,
  markSupported, markVersionPrompted, shouldShowBanner,
} from '../utils/support';

defineProps({ scope: { type: String, default: 'admin' } });

const visible = ref(false);
const version = ref('');
const supportedVersion = ref(getSupportedVersion());
const bannerDismissed = ref(getBannerDismissedVersion());
const supported = computed(() => !!version.value && supportedVersion.value === version.value);
const showBanner = computed(() => !supported.value && shouldShowBanner(version.value, supportedVersion.value, bannerDismissed.value));

function markCurrent() {
  markVersionPrompted(version.value);
  markBannerDismissed(version.value);
  bannerDismissed.value = version.value;
}

function open() {
  if (supported.value) return;
  markCurrent();
  visible.value = true;
}

function dismissBanner() {
  markCurrent();
}

function onSeen() {
  if (version.value) supportedVersion.value = version.value;
  markSupported(version.value);
  bannerDismissed.value = version.value;
}

function onDismiss() {
  markVersionPrompted(version.value);
}

function onSupported() {
  if (version.value) supportedVersion.value = version.value;
  markSupported(version.value);
  visible.value = false;
}

// 只保留超级管理员可见的顶部横幅入口，不主动弹窗、不显示悬浮按钮；已支持或关闭当前版本横幅后隐藏至下次升级。
onMounted(async () => {
  try {
    const d = await call('/version', { quiet: true });
    version.value = (d && d.version) || '';
  } catch (e) {
    version.value = '';
  }
});
</script>

<style scoped>
.sup-banner { display: flex; align-items: center; justify-content: space-between; gap: 6px; margin-bottom: 6px; padding: 3px 10px; font-size: 12px; line-height: 1.5; border: 1px solid color-mix(in srgb, #e8a33d 40%, transparent); background: color-mix(in srgb, #e8a33d 12%, var(--card)); border-radius: 8px; }
.sup-banner-txt { min-width: 0; color: var(--ink2); line-height: 1.5; }
.sup-link { border: 0; background: transparent; padding: 0; font: inherit; font-weight: 700; color: var(--b500); cursor: pointer; }
.sup-banner-x { flex-shrink: 0; width: 20px; height: 20px; border: 0; background: transparent; color: var(--muted); font-size: 15px; line-height: 1; cursor: pointer; }
</style>
