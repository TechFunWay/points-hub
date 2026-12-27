<template>
  <Teleport to="body">
    <div v-if="modelValue" class="sup-mask">
      <div class="sup-panel" role="dialog" aria-modal="true" aria-labelledby="sup-title">
        <button class="sup-x" aria-label="关闭" @click="close">×</button>
        <div class="sup-heart">♥</div>
        <h3 id="sup-title">你觉得它值多少？</h3>
        <p class="sup-desc">按你认可的价值支持，<b>不支持也不影响使用，全凭自愿</b>。</p>
        <img class="sup-qr" :src="qrImage" alt="微信赞赏码" width="200" height="273" @click="zoom = true" />
        <span class="sup-tip">微信扫码赞赏</span>
        <p class="sup-note">已支付可点「已支持」发送一次匿名计数（与支付记录无关）</p>
        <div class="sup-acts">
          <button class="sup-btn ghost" :disabled="sending" @click="close">暂不支持</button>
          <button class="sup-btn pri" :disabled="sending" @click="openAmount">已支持</button>
        </div>
      </div>
    </div>

    <!-- 支持金额：点击「已支持」后选择或填写，仅用于匿名计数，不做支付核验 -->
    <div v-if="amountDialog" class="sup-amask" @click.self="closeAmount">
      <div class="sup-apanel" role="dialog" aria-modal="true" aria-labelledby="sup-amount-title">
        <button class="sup-x" aria-label="关闭" @click="closeAmount">×</button>
        <h3 id="sup-amount-title">填写赞赏金额</h3>
        <p class="sup-adesc">金额仅用于自愿统计，不做支付核验。</p>
        <div class="sup-presets">
          <button v-for="p in presets" :key="p" type="button" class="sup-preset" :class="{ on: amount === p }" @click="selectPreset(p)">{{ p }} 元</button>
        </div>
        <div class="sup-custom">
          <span>或输入</span>
          <input v-model.number="customAmount" type="number" min="0" step="0.01" placeholder="金额（元）" @input="amount = Number(customAmount) || 0" />
        </div>
        <p v-if="amount === 0" class="sup-awarn">未填写将以 0 元上报</p>
        <div class="sup-acts">
          <button class="sup-btn ghost" :disabled="sending" @click="closeAmount">取消</button>
          <button class="sup-btn pri" :disabled="sending" @click="confirmAmount">{{ sending ? '发送中…' : '确定' }}</button>
        </div>
      </div>
    </div>

    <!-- 收款码放大：手机可长按保存或转发，避免在小图上反复扫码 -->
    <div v-if="zoom" class="sup-zoom" @click="zoom = false">
      <img :src="qrImage" alt="微信赞赏码放大图" />
      <p>长按图片可保存或转发，再用微信扫一扫</p>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, watch } from 'vue';
import qrImage from '../assets/wechat-qr.png';
import { sendDonateSupport } from '../api.js';
import { showSupportThanks } from '../utils/support-thanks';

const props = defineProps({
  modelValue: Boolean,
  scope: { type: String, default: 'admin' },
});
const emit = defineEmits(['update:modelValue', 'dismiss', 'seen', 'supported']);

const sending = ref(false);
const zoom = ref(false);
const amountDialog = ref(false);
const presets = [1, 5, 10, 50, 100, 200, 500];
const customAmount = ref('');
const amount = ref(0);

function resetAmount() {
  amountDialog.value = false;
  customAmount.value = '';
  amount.value = 0;
}
watch(() => props.modelValue, (v) => { if (!v) { zoom.value = false; resetAmount(); } });

function close() {
  emit('dismiss');
  emit('update:modelValue', false);
}

// 「已支持」先写本地永久标记，进入金额步骤；金额仅用于匿名计数（接口不记身份）。
function openAmount() {
  if (sending.value) return;
  emit('seen');
  resetAmount();
  amountDialog.value = true;
}
function selectPreset(p) {
  amount.value = p;
  customAmount.value = '';
}
function closeAmount() {
  if (sending.value) return;
  resetAmount();
}
async function confirmAmount() {
  if (sending.value) return;
  sending.value = true;
  const paidAmount = amount.value || 0;
  const ok = await sendDonateSupport(props.scope, paidAmount);
  sending.value = false;
  // 「已支持」以本地永久标记为准；匿名计数只是附带上报，统计被管理员关闭、
  // 启动参数关闭或网络失败时，不能把用户挡在弹窗里（文案已写明「不影响你的支持」）。
  if (!ok) console.warn('支持作者匿名计数未发送（不影响本地已支持状态）');
  resetAmount();
  showSupportThanks(paidAmount);
  emit('supported');
  emit('update:modelValue', false);
}
</script>

<style scoped>
.sup-mask { position: fixed; inset: 0; z-index: 70; display: flex; align-items: center; justify-content: center; padding: 16px; background: rgba(15, 17, 21, 0.55); }
.sup-panel { position: relative; width: 100%; max-width: 320px;max-height:92vh;max-height:92dvh; overflow: hidden; background: var(--card); color: var(--ink); border-radius: 16px; padding: 16px 16px 14px; text-align: center; box-shadow: 0 20px 60px rgba(0, 0, 0, 0.22); }
.sup-x { position: absolute; right: 8px; top: 6px; width: 30px; height: 30px; border: 0; background: transparent; color: var(--muted); font-size: 20px; line-height: 1; cursor: pointer; }
.sup-heart { width: 38px; height: 38px; margin: 0 auto 6px; border-radius: 12px; display: flex; align-items: center; justify-content: center; background: color-mix(in srgb, var(--b500) 12%, transparent); color: var(--b500); font-size: 18px; }
.sup-panel h3 { font-size: 15px; font-weight: 800; margin: 0; }
.sup-desc { margin: 4px 0 8px; font-size: 10px; line-height: 16px; color: var(--muted); white-space: nowrap; }
.sup-desc b { color: var(--ink); }
.sup-qr { width: 200px; height: auto; border: 1px solid var(--line); border-radius: 10px; background: #fff; padding: 6px; cursor: zoom-in; }
.sup-tip { display: block; margin-top: 2px; font-size: 10px; color: var(--muted); }
.sup-note { margin: 6px 0 0; font-size: 9px; line-height: 12px; color: var(--muted); white-space: nowrap; }
.sup-acts { display: flex; gap: 10px; margin-top: 12px; }
.sup-btn { flex: 1; height: 36px; border-radius: 10px; font-size: 13px; font-weight: 700; border: 0; cursor: pointer; }
.sup-btn.ghost { background: transparent; color: var(--muted); }
.sup-btn.pri { background: var(--b500); color: #fff; }
.sup-btn:disabled { opacity: 0.6; }
.sup-amask { position: fixed; inset: 0; z-index: 75; display: flex; align-items: center; justify-content: center; padding: 16px; background: rgba(15, 17, 21, 0.55); }
.sup-apanel { position: relative; width: 100%; max-width: 300px; background: var(--card); color: var(--ink); border-radius: 16px; padding: 16px 16px 14px; text-align: center; box-shadow: 0 20px 60px rgba(0, 0, 0, 0.22); }
.sup-apanel h3 { font-size: 15px; font-weight: 800; margin: 0; }
.sup-adesc { margin: 4px 0 10px; font-size: 11px; color: var(--muted); }
.sup-presets { display: flex; flex-wrap: wrap; justify-content: center; gap: 6px; }
.sup-preset { border: 1px solid var(--line); background: var(--card2); color: var(--ink); border-radius: 999px; padding: 5px 10px; font-size: 12px; font-weight: 600; cursor: pointer; }
.sup-preset.on { border-color: var(--b500); color: var(--b600); background: var(--b50); }
.sup-custom { display: flex; align-items: center; justify-content: center; gap: 6px; margin-top: 10px; font-size: 11px; color: var(--muted); }
.sup-custom input { width: 112px; height: 34px; padding: 0 8px; border: 1.5px solid var(--line); border-radius: 9px; background: var(--card2); color: var(--ink); text-align: center; font-size: 16px; outline: none; }
.sup-custom input:focus { border-color: var(--b500); background: var(--card); }
.sup-awarn { margin: 6px 0 0; font-size: 10.5px; color: var(--warn); }
.sup-zoom { position: fixed; inset: 0; z-index: 80; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; background: rgba(0, 0, 0, 0.8); padding: 16px; }
.sup-zoom img { width: 100%; max-width: 420px; height: auto; border-radius: 12px; background: #fff; padding: 10px; }
.sup-zoom p { color: rgba(255, 255, 255, 0.85); font-size: 12px; margin: 0; }
</style>
