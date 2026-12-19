<script setup>
import { ref, computed, onMounted } from 'vue';
import { call } from '../api.js';
import { toast } from '../ui.js';
import { theme, BRAND_LIST, MODE_LIST, FONT_SCALE_OPTIONS, brandName, modeName, fontScaleName, grad, loadTheme, applyPrefsResponse } from '../theme.js';

// 个人外观偏好：保存到登录账号（管理员按 user.id，成员按成员 id），换浏览器登录后仍生效。
// 每一项都可以单独「继承系统配置」：传空串清除该项，后端按字段回落到系统默认。
const props = defineProps({ context: { type: String, default: 'member' } });
const isAdmin = computed(() => props.context === 'admin');
const busy = ref('');
const authOpts = () => (isAdmin.value ? { admin: true } : { member: true });
const systemBrand = computed(() => brandName(theme.system.brand_color));
const systemMode = computed(() => modeName(theme.system.display_mode));
const systemFont = computed(() => fontScaleName(theme.system.font_scale));

function desc(b) { return { ink: '靛蓝 · 科技质感', teal: '青碧 · 清爽专注', clay: '暖橙 · 车间热力', gold: '藏青鎏金 · 端庄' }[b] || ''; }

const NAMES = { display_mode: '显示模式', font_scale: '界面字号', brand_color: '品牌主题色' };
async function save(patch) {
  if (busy.value) return;
  const field = Object.keys(patch)[0];
  busy.value = field;
  try {
    const d = await call('/pointshub/account/prefs', { method: 'PUT', body: patch, ...authOpts() });
    applyPrefsResponse(d);
    toast(patch[field] === '' ? NAMES[field] + '已恢复为跟随系统配置' : NAMES[field] + '已保存到账号');
  } catch (e) { /* toast 已提示 */ } finally { busy.value = ''; }
}
async function resetAll() {
  if (busy.value) return;
  busy.value = 'all';
  try {
    const d = await call('/pointshub/account/prefs', { method: 'DELETE', ...authOpts() });
    applyPrefsResponse(d);
    toast('已全部恢复为跟随系统配置');
  } catch (e) { /* toast 已提示 */ } finally { busy.value = ''; }
}
onMounted(() => { if (!theme.loaded || theme.scope !== props.context) loadTheme(true); });
</script>

<template>
  <div class="ap">
    <div class="ap-top">
      <div><b v-if="context === 'member'">外观偏好</b><span>保存在登录账号里，换浏览器登录也会保持；未单独设置的项跟随系统配置。</span></div>
      <button v-if="theme.hasPersonal" type="button" class="btn gh sm ap-reset" :disabled="!!busy" @click="resetAll">{{ busy === 'all' ? '恢复中…' : '全部恢复继承' }}</button>
    </div>

    <div class="ap-block">
      <div class="ap-label">品牌主题色<span>系统默认：{{ systemBrand }} · 当前生效：{{ brandName(theme.brand) }}</span></div>
      <div class="ap-brands">
        <button type="button" class="bcard" :class="{ on: !theme.personal.brand_color }" :disabled="!!busy" @click="save({ brand_color: '' })">
          <span class="bgrad ap-inh-sw" :style="{ background: grad(theme.system.brand_color) }">系统</span>
          <span><b>继承系统配置</b><span>跟随系统默认（{{ systemBrand }}）</span></span>
        </button>
        <button v-for="b in BRAND_LIST" :key="b[0]" type="button" class="bcard" :class="{ on: theme.personal.brand_color === b[0] }" :disabled="!!busy" @click="save({ brand_color: b[0] })">
          <span class="bgrad" :style="{ background: grad(b[0]) }" />
          <span><b>{{ b[1] }}</b><span>{{ desc(b[0]) }}</span></span>
        </button>
      </div>
    </div>

    <div class="ap-block">
      <div class="ap-label">显示模式<span>系统默认：{{ systemMode }} · 当前生效：{{ modeName(theme.mode) }}</span></div>
      <div class="ap-opts">
        <button type="button" class="ap-opt" :class="{ on: !theme.personal.display_mode }" :disabled="!!busy" @click="save({ display_mode: '' })">继承系统配置</button>
        <button v-for="m in MODE_LIST" :key="m[0]" type="button" class="ap-opt" :class="{ on: theme.personal.display_mode === m[0] }" :disabled="!!busy" @click="save({ display_mode: m[0] })">{{ m[1] }}</button>
      </div>
    </div>

    <div class="ap-block" style="margin-bottom:0">
      <div class="ap-label">界面字号<span>系统默认：{{ systemFont }} · 当前生效：{{ fontScaleName(String(theme.fontScale)) }}</span></div>
      <div class="ap-opts">
        <button type="button" class="ap-opt" :class="{ on: !theme.personal.font_scale }" :disabled="!!busy" @click="save({ font_scale: '' })">继承系统配置</button>
        <button v-for="f in FONT_SCALE_OPTIONS" :key="f[0]" type="button" class="ap-opt" :class="{ on: theme.personal.font_scale === f[0] }" :disabled="!!busy" @click="save({ font_scale: f[0] })">{{ f[1] }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.ap{display:flex;flex-direction:column;gap:12px}
.ap-top{display:flex;align-items:flex-start;justify-content:space-between;gap:10px;flex-wrap:wrap}
.ap-top b{display:block;font-size:calc(13px * var(--font-scale,1));font-weight:800;color:var(--ink)}
.ap-top span{display:block;margin-top:3px;font-size:calc(11px * var(--font-scale,1));color:var(--muted);line-height:1.6}
.ap-reset{flex-shrink:0}
.ap-block{padding-top:12px;border-top:1px solid var(--line)}
.ap-label{display:flex;align-items:baseline;justify-content:space-between;gap:8px;flex-wrap:wrap;margin-bottom:8px;font-size:calc(12px * var(--font-scale,1));font-weight:800;color:var(--ink)}
.ap-label span{font-size:calc(10.5px * var(--font-scale,1));font-weight:500;color:var(--muted)}
.ap-brands{display:grid;grid-template-columns:repeat(auto-fill,minmax(168px,1fr));gap:8px}
.ap-inh-sw{display:inline-flex;align-items:center;justify-content:center;font-size:calc(10px * var(--font-scale,1));font-weight:800;color:#fff;text-shadow:0 1px 2px rgba(0,0,0,.28);box-shadow:inset 0 0 0 1.5px rgba(255,255,255,.55)}
.ap-opts{display:flex;flex-wrap:wrap;gap:6px}
.ap-opt{display:inline-flex;align-items:center;justify-content:center;min-height:32px;padding:6px 12px;border-radius:10px;border:1.5px solid var(--line);background:var(--card2);font-size:calc(12px * var(--font-scale,1));font-weight:700;color:var(--ink2);cursor:pointer}
.ap-opt.on{border-color:var(--b600);background:var(--b50);color:var(--b700)}
.ap-opt:disabled,.bcard:disabled{opacity:.65;cursor:default}
:global(html[data-mode=dark]) .ap-opt.on{background:var(--card2);color:var(--b500)}
@media (max-width:520px){
  .ap{gap:10px}
  .ap-brands{grid-template-columns:repeat(2,minmax(0,1fr));gap:7px}
  .ap-brands .bcard{padding:8px 9px;gap:8px;border-radius:12px}
  .ap-brands .bgrad{width:32px;height:32px;border-radius:10px}
  .ap-opt{min-height:30px;padding:5px 10px;font-size:calc(11.5px * var(--font-scale,1))}
}
</style>
