<script setup>
import { ref, computed, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { call, setAdminToken, adminToken, MOCK } from '../../api.js';
import { confirmSheet } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import LoginFace from '../../components/LoginFace.vue';
import Captcha from '../../components/Captcha.vue';
import { getMode, setMode } from '../../theme.js';
import { captchaRequired, loadLoginSecurity } from '../../security.js';
import { siteName } from '../../site.js';
import { currentVersion } from '../../updates.js';
import { onFnOSGateway } from '../../gateway.js';

const r = useRouter();
const u = ref(''); const p = ref('');
const capCode = ref(''); const cap = ref(null);
const busy = ref(false); const err = ref('');
const focusField = ref(''); const shake = ref(false); const success = ref(false);
const dark = ref(getMode() === 'dark');
// 空库首次使用：还没有任何管理员时，登录页切换为「创建超级管理员」，
// 第一个注册的账号由底座自动成为超级管理员，之后由它在后台创建其他管理员。
const setupRequired = ref(false);
const setupConfirm = ref('');
// 飞牛一键登录：只在网关域出现（桌面图标打开的那一侧）。硬规矩——
// 绝不预取飞牛身份、绝不自动绑定，全部由用户点按钮 + 确认之后才走 /auth/fnos/*。
const onGateway = ref(false);
const fnosBusy = ref(false);
const bindOpen = ref(false);
const bindUser = ref('');
const bindPass = ref('');
const fnosAccount = ref('');
function toggleTheme() { dark.value = !dark.value; setMode(dark.value ? 'dark' : 'light'); }
onMounted(async () => {
  onGateway.value = onFnOSGateway();
  if (adminToken()) { r.replace('/a/overview'); return; }
  // 先读系统配置的验证码开关：关掉后本页不再展示验证码输入框。
  await loadLoginSecurity(true);
  try {
    const d = await call('/auth/setup-required', { quiet: true });
    setupRequired.value = !!(d && d.setup_required);
  } catch (e) { setupRequired.value = false; }
});

const mood = computed(() => {
  if (success.value) return 'happy';
  if (err.value) return 'error';
  if (busy.value) return 'thinking';
  if (focusField.value === 'password') return 'shy';
  if (focusField.value === 'account') return 'curious';
  return 'idle';
});
const moodLine = computed(() => ({
  happy: '身份确认，欢迎回来',
  error: '这次没对上，再试一次',
  thinking: '正在核对管理员身份…',
  shy: '密码不显示，我也不会偷看',
  curious: '在找你的管理员账号…',
  idle: '管理员通道，请出示账号',
}[mood.value]));

function clearErr() { if (err.value) err.value = ''; }
function fail(msg) { err.value = msg; shake.value = true; setTimeout(() => { shake.value = false; }, 480); }

async function submit() {
  if (busy.value) return;
  if (setupRequired.value) return submitSetup();
  if (!u.value.trim()) return fail('请填写管理员账号');
  if (!p.value) return fail('请填写密码');
  if (captchaRequired.value && !capCode.value.trim()) return fail('请输入验证码');
  err.value = '';
  busy.value = true;
  try {
    const d = await call('/pointshub/auth/login', {
      method: 'POST',
      body: {
        account: u.value.trim(),
        password: p.value,
        captcha_id: cap.value ? cap.value.id : '',
        captcha_code: capCode.value.trim(),
      },
      quiet: true,
    });
    if (d.kind !== 'admin') return fail('该账号不是管理员，请从用户登录进入');
    setAdminToken(d.token);
    success.value = true;
    setTimeout(() => r.replace('/a/overview'), 600);
  } catch (e) {
    fail(e.message || '登录失败');
    capCode.value = '';
    if (cap.value) cap.value.refresh();
  } finally { busy.value = false; }
}

async function submitSetup() {
  const username = u.value.trim();
  if (!/^[a-zA-Z][a-zA-Z0-9_]{2,19}$/.test(username)) return fail('账号需以字母开头，3-20 位字母/数字/下划线');
  if (p.value.length < 6) return fail('密码至少 6 位');
  if (p.value !== setupConfirm.value) return fail('两次密码不一致');
  err.value = '';
  busy.value = true;
  try {
    const d = await call('/auth/register', { method: 'POST', body: { username, password: p.value }, quiet: true });
    setAdminToken(d.token);
    success.value = true;
    setTimeout(() => r.replace('/a/overview'), 600);
  } catch (e) {
    fail(e.message || '创建失败，请重试');
  } finally { busy.value = false; }
}

// 飞牛一键登录：只在网关域（飞牛桌面图标打开）走这条路。
// 顺序刻意的：先只问一次「当前飞牛账号是谁」→ 弹确认框让用户点头 → 才真正登录；
// 账密登录与本页的自动跳转永远不碰飞牛身份（AGENTS：飞牛登录信息只在显式确认后使用）。
async function fnosLogin() {
  if (fnosBusy.value) return;
  // 兜底：底座脚本没加载完（极端网络）也不能抛 ReferenceError。
  if (typeof confirmSheet !== 'function') return fail('页面脚本未就绪，请刷新后重试');
  err.value = '';
  fnosBusy.value = true;
  try {
    const who = await call('/auth/fnos/identity', { method: 'POST', quiet: true });
    const name = (who && who.fnos_username) || '';
    fnosAccount.value = name;
    const ok = await confirmSheet('使用飞牛 NAS 登录', '将以飞牛账号「' + (name || '未知') + '」登录积分管家后台。\n该账号需已绑定一个管理员账号；没有绑定过可在下一步用管理员账号密码完成绑定。', '确认登录');
    if (!ok) { fnosBusy.value = false; return; }
    let d = null;
    try {
      d = await call('/auth/fnos/login', { method: 'POST', quiet: true });
    } catch (ex) {
      // 底座对「飞牛账号没绑定过应用账号」回的是 403 注册已关闭（本应用空库之后
      // 就关掉了自助注册），不是 binding_required。这一条必须翻成「去绑定」的引导，
      // 否则用户点完飞牛登录只看到「注册功能已关闭」，完全不知道下一步该干什么。
      const msg = String(ex && ex.message || '');
      if (/注册功能已关闭|未绑定|binding/i.test(msg) || !d) {
        bindOpen.value = true;
        err.value = '该飞牛账号还没绑定后台管理员，用下方表单绑定一个已有管理员账号即可';
        return;
      }
      throw ex;
    }
    if (d && d.binding_required) {
      // 未绑定：不自动建号——积分管家的后台权限只发给管理员账号，
      // 自动开一个进不去的账号只会让人以为「飞牛登录坏了」。
      bindOpen.value = true;
      bindUser.value = d.suggested_username || '';
      err.value = '该飞牛账号还没绑定后台管理员，请先绑定';
      return;
    }
    await finishFnos(d);
  } catch (ex) {
    fail(ex.message || '飞牛 NAS 登录失败');
  } finally { fnosBusy.value = false; }
}

async function fnosBind() {
  if (fnosBusy.value) return;
  if (!bindUser.value.trim() || !bindPass.value) return fail('请填写管理员账号与密码');
  err.value = '';
  fnosBusy.value = true;
  try {
    const d = await call('/auth/fnos/bind', {
      method: 'POST', quiet: true,
      body: { mode: 'bind', username: bindUser.value.trim(), password: bindPass.value },
    });
    await finishFnos(d);
    bindOpen.value = false;
  } catch (ex) {
    fail(ex.message || '绑定失败，请确认管理员账号与密码');
  } finally { fnosBusy.value = false; }
}

async function finishFnos(d) {
  if (!d || !d.token) return fail('飞牛登录没有返回有效会话');
  // 后台权限校验交给本应用自己的守卫：普通飞牛账号即使绑成功也进不了后台。
  try {
    await call('/pointshub/admin/overview', { admin: true, quiet: true });
  } catch (ex) {
    return fail('该飞牛账号绑定的应用账号没有后台权限，请在「管理员权限」里授权后重试');
  }
  setAdminToken(d.token);
  success.value = true;
  setTimeout(() => r.replace('/a/overview'), 500);
}
</script>

<template>
  <div class="login-page admin">
    <div class="login-grid">
      <aside class="login-side">
        <div class="brand-head">
          <div class="logo"><Icon name="cube" /></div>
          <div class="brand-copy">
            <h1>管理后台</h1>
            <p class="login-tag">{{ siteName }} · 仅限管理员账号</p>
          </div>
        </div>
        <div class="face-line">
          <LoginFace :mood="mood" />
          <p class="mood-line" :key="mood">{{ moodLine }}</p>
        </div>
      </aside>

      <main class="login-main">
        <form class="login-card" :class="{ shake }" @submit.prevent="submit">
          <div class="login-card-h"><b>{{ setupRequired ? '创建超级管理员' : '管理员登录' }}</b><span>{{ setupRequired ? '首次使用' : '账号 + 密码' }}</span></div>
          <p v-if="setupRequired" class="login-note" style="margin:0 0 10px;text-align:left">当前还没有管理员账号，本机第一个注册的账号将成为超级管理员，之后可在后台创建其他管理员。</p>
          <div class="fld">
            <label>管理员账号</label>
            <input v-model="u" autocomplete="username" :placeholder="setupRequired ? '字母开头，3-20 位' : '管理员账号'"
              @focus="focusField = 'account'" @blur="focusField = ''" @input="clearErr" />
          </div>
          <div class="fld">
            <label>密码</label>
            <input v-model="p" type="password" :autocomplete="setupRequired ? 'new-password' : 'current-password'" :placeholder="setupRequired ? '至少 6 位' : '请输入密码'"
              @focus="focusField = 'password'" @blur="focusField = ''" @input="clearErr" />
          </div>
          <div v-if="setupRequired" class="fld">
            <label>确认密码</label>
            <input v-model="setupConfirm" type="password" autocomplete="new-password" placeholder="再输入一次"
              @input="clearErr" />
          </div>
          <Captcha v-if="!setupRequired" ref="cap" v-model="capCode" />
          <template v-if="!setupRequired && onGateway && !bindOpen">
            <div class="fnos-split"><span>或</span></div>
            <button class="btn block" type="button" :disabled="fnosBusy" @click="fnosLogin">
              <Icon name="shield" />{{ fnosBusy ? '飞牛登录中…' : '使用飞牛 NAS 登录' }}
            </button>
          </template>
          <div v-if="bindOpen" class="fld fnos-bind" style="margin-top:10px">
            <label>绑定到已有管理员账号（飞牛：{{ fnosAccount || '未知' }}）</label>
            <input v-model="bindUser" autocomplete="username" placeholder="管理员账号" />
            <input v-model="bindPass" type="password" autocomplete="current-password" placeholder="该账号的密码" style="margin-top:8px" />
            <div style="display:flex;gap:8px;margin-top:8px">
              <button class="btn pri block" type="button" :disabled="fnosBusy" @click="fnosBind">绑定并登录</button>
              <button class="btn gh block" type="button" @click="bindOpen = false">取消</button>
            </div>
          </div>
          <div v-if="err" class="login-err">{{ err }}</div>
          <button class="btn pri block" type="submit" :disabled="busy">{{ busy ? (setupRequired ? '创建中…' : '登录中…') : (setupRequired ? '创建超级管理员 →' : '登录后台 →') }}</button>
          <p class="login-note">普通用户请从左下角返回用户登录</p>
          <router-link class="login-admin" to="/login">‹ 返回用户登录</router-link>
        </form>

        <div class="login-tools">
          <button class="login-tool-btn" @click="toggleTheme"><Icon :name="dark ? 'sun' : 'moon'" />{{ dark ? '亮色' : '暗色' }}</button>
          <span v-if="MOCK" class="login-mock">Mock · admin / 12345678</span>
          <span v-if="currentVersion" class="login-ver num">{{ currentVersion }}</span>
        </div>
      </main>
    </div>
  </div>
</template>
