<template>
  <div v-if="showBanner" class="sup-banner">
    <span class="sup-banner-txt">
      ♥ <button class="sup-link" @click="open">支持作者</button><span class="sup-long">（不支持也不影响使用）</span><span class="sup-short">，不支持也不影响使用</span>。
    </span>
    <button class="sup-banner-x" title="关闭" aria-label="关闭赞赏横幅" @click="dismissBanner">×</button>
  </div>

  <!-- 浮动按钮桌面常驻；手机端横幅关闭/已支持后也必须还能找到入口 -->
  <button class="sup-float" :class="{ 'sup-float-behind-banner': showBanner }" aria-label="支持作者" @click="open">♥ 支持作者</button>

  <SupportModal v-model="visible" :scope="scope" @seen="onSeen" @dismiss="onDismiss" @supported="onSupported" />
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import SupportModal from './SupportModal.vue';

defineProps({ scope: { type: String, default: 'admin' } });
import {
  getBannerDismissedVersion, getSupportedVersion, markBannerDismissed,
  markSupported, markVersionPrompted, shouldAutoPrompt, shouldShowBanner,
} from '../utils/support';

const visible = ref(false);
const version = ref('');
const supportedVersion = ref(getSupportedVersion());
const bannerDismissed = ref(getBannerDismissedVersion());
const showBanner = computed(() => shouldShowBanner(version.value, supportedVersion.value, bannerDismissed.value));

let timer = 0;

function markCurrent() {
  markVersionPrompted(version.value);
  markBannerDismissed(version.value);
  bannerDismissed.value = version.value;
}

function open() {
  markCurrent();
  visible.value = true;
}

function dismissBanner() {
  markCurrent();
}

function onSeen() {
  markSupported(version.value);
}

function onDismiss() {
  markVersionPrompted(version.value);
}

function onSupported() {
  supportedVersion.value = version.value;
  visible.value = false;
}

// 每个版本首次进入自动弹一次；页面已有业务弹窗时不叠加，等它关掉再弹。
function schedule(attempt = 0) {
  if (!shouldAutoPrompt(version.value)) return;
  if (document.querySelector('.sheet') || document.querySelector('[role="dialog"]')) {
    if (attempt < 20) timer = setTimeout(() => schedule(attempt + 1), 1500);
    return;
  }
  markVersionPrompted(version.value);
  visible.value = true;
}

onMounted(async () => {
  try {
    const r = await fetch('/api/health');
    const d = await r.json();
    version.value = (d && d.data && d.data.version) || '';
  } catch (e) {
    version.value = '';
  }
  if (version.value) timer = setTimeout(() => schedule(), 2500);
});

onBeforeUnmount(() => clearTimeout(timer));
</script>

<style scoped>
.sup-banner { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 10px; padding: 6px 10px; font-size: 12px; border: 1px solid color-mix(in srgb, #e8a33d 40%, transparent); background: color-mix(in srgb, #e8a33d 12%, var(--card)); border-radius: 10px; }
.sup-banner-txt { min-width: 0; color: var(--ink2); }
.sup-link { border: 0; background: transparent; padding: 0; font: inherit; font-weight: 700; color: var(--b500); cursor: pointer; }
.sup-banner-x { flex-shrink: 0; width: 22px; height: 22px; border: 0; background: transparent; color: var(--muted); font-size: 16px; line-height: 1; cursor: pointer; }
.sup-float { display: none; }
.sup-short { display: none; }
@media (max-width: 767px) {
  .sup-long { display: none; }
  .sup-short { display: inline; }
  .sup-float { position: fixed; right: 12px; bottom: calc(14px + env(safe-area-inset-bottom, 0px)); z-index: 40; display: inline-flex; align-items: center; gap: 4px; height: 34px; padding: 0 12px; border-radius: 999px; border: 1px solid var(--line); background: var(--card); color: var(--ink); font-size: calc(11.5px * var(--font-scale, 1)); font-weight: 700; cursor: pointer; box-shadow: 0 4px 14px rgba(0, 0, 0, 0.14); }
  .sup-float.sup-float-behind-banner { display: none; }
}
@media (min-width: 768px) {
  .sup-float { position: fixed; right: 22px; bottom: 22px; z-index: 40; display: inline-flex; align-items: center; gap: 6px; height: 36px; padding: 0 14px; border-radius: 999px; border: 1px solid var(--line); background: var(--card); color: var(--ink); font-size: 13px; font-weight: 700; cursor: pointer; box-shadow: 0 6px 18px rgba(0, 0, 0, 0.08); }
}
</style>
