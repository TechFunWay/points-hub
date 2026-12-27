<script setup>
// 统一登录（管理员 / 成员同一个入口）+ 首次创建超级管理员。
// 飞牛网关域（从飞牛应用中心打开）提供「使用 NAS 登录」：
//   点它 → 授权弹窗（显示当前飞牛账号）→ 授权 → 查飞牛 id 是否已绑定应用账号
//     · 已绑定 → 直接登录
//     · 未绑定 → 创建应用账号 / 绑定已有账号 / 跳过暂不绑定（受「允许注册」开关限制）
//   首次安装（无账号）→ 默认是注册页 → 同样支持「使用 NAS 登录」授权后创建超级管理员。
import { ref, computed, onMounted, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call, setAdminToken, setMemberToken, adminToken, memberToken, MOCK } from '../../api.js';
import { toast } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import LoginFace from '../../components/LoginFace.vue';
import Captcha from '../../components/Captcha.vue';
import { currentMode, setMode } from '../../theme.js';
import { captchaRequired, loadLoginSecurity } from '../../security.js';
import { siteName } from '../../site.js';
import { currentVersion } from '../../updates.js';
import { onFnOSGateway } from '../../gateway.js';
import { takeAdminAfterLogin } from '../../utils/afterLogin.js';

const r = useRouter();
const route = useRoute();
const isAdminEntry = computed(() => String(route.path || '').startsWith('/a/login'));
const step = ref('login'); // login | register | unbound
const busy = ref(false); const err = ref('');
const u = ref(''); const p = ref('');
const capCode = ref(''); const cap = ref(null);
const focusField = ref(''); const shake = ref(false); const success = ref(false);
const dark = ref(currentMode() === 'dark');
const onGateway = ref(false);

// 首次使用（库里没有账号）：默认显示「创建超级管理员」注册页。
const setupRequired = ref(false);
const memberLoginMode = ref('account_password');
const regAccount = ref(''); const regPw = ref(''); const regPw2 = ref('');
const fnosAuthorized = ref(false); // 注册页已经通过飞牛授权
const fnosName = ref('');

// 授权弹窗（自己的仿飞牛授权弹窗，不是飞牛原生）
const authOpen = ref(false); const authBusy = ref(false); const authName = ref('');
const authInfo = ref(null);

// 未绑定时（登录页走完授权后）
const unbound = ref(null);
const unboundMode = ref(''); // '' | 'create' | 'bind'
const unboundAccount = ref(''); const unboundPw = ref(''); const unboundPw2 = ref('');

function clearErr() { if (err.value) err.value = ''; }
function fail(msg) { err.value = msg; shake.value = true; setTimeout(() => { shake.value = false; }, 480); }
function toggleTheme() { dark.value = !dark.value; setMode(dark.value ? 'dark' : 'light'); }

onMounted(async () => {
  onGateway.value = onFnOSGateway();
  if (adminToken()) { r.replace(takeAdminAfterLogin()); return; }
  if (memberToken() && !isAdminEntry.value) { r.replace('/m'); return; }
  const t = await loadLoginSecurity(true);
  if (t) memberLoginMode.value = t.member_login_mode || 'account_password';
  // 查询码模式下默认根路径属于成员端，直接进查询码页面；管理端 /a/login 仍显示管理员登录。
  if (!isAdminEntry.value && memberLoginMode.value === 'query_code') { r.replace('/q'); return; }
  try {
    const d = await call('/auth/setup-required', { quiet: true });
    setupRequired.value = !!(d && d.setup_required);
  } catch (e) { setupRequired.value = false; }
  step.value = setupRequired.value ? 'register' : 'login';
});

const mood = computed(() => {
  if (success.value) return 'happy';
  if (err.value) return 'error';
  if (busy.value || authBusy.value) return 'thinking';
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

const isQueryMode = computed(() => memberLoginMode.value === 'query_code');
const isAdminPortal = computed(() => isAdminEntry.value || isQueryMode.value);
watch(() => route.path, () => {
  if (!isAdminEntry.value && memberLoginMode.value === 'query_code') r.replace('/q');
});
const isEmployee = computed(() => memberLoginMode.value === 'employee_password');
const loginTitle = computed(() => (isAdminPortal.value ? '管理员登录' : '登录'));
const unboundIsAdmin = computed(() => !!(unbound.value && unbound.value.fnos_is_admin));
const accountLabel = computed(() => (isAdminEntry.value ? '管理员账号' : (isEmployee.value ? '工号 / 管理员账号' : '账号')));
const accountPlaceholder = computed(() => (isAdminPortal.value ? '管理员账号 / 邮箱 / 手机号' : (isEmployee.value ? '工号 / 账号 / 邮箱 / 手机号' : '账号 / 邮箱 / 手机号（成员可用编号）')));

async function submitLogin() {
  if (busy.value) return;
  if (!u.value.trim()) return fail('请填写' + accountLabel.value);
  if (!p.value) return fail('请填写密码');
  if (captchaRequired.value && !capCode.value.trim()) return fail('请输入验证码');
  err.value = '';
  busy.value = true;
  try {
    const d = await call('/pointshub/auth/login', {
      method: 'POST',
      body: { account: u.value.trim(), password: p.value, captcha_id: cap.value ? cap.value.id : '', captcha_code: capCode.value.trim() },
      quiet: true,
    });
    if (d.kind === 'admin') {
      setAdminToken(d.token);
      success.value = true;
      try { await call('/pointshub/admin/overview', { admin: true, quiet: true }); }
      catch (e) { r.replace('/a/pending'); return; }
      setTimeout(() => r.replace(takeAdminAfterLogin()), 600);
      return;
    }
    setMemberToken(d.token);
    success.value = true;
    setTimeout(() => r.replace(d.redirect || '/m'), 600);
  } catch (e) {
    fail(e.message || '登录失败');
    capCode.value = '';
    if (cap.value) cap.value.refresh();
  } finally { busy.value = false; }
}

// 首次创建超级管理员：一个「账号」框，填邮箱 / 手机号 / 普通账号都可以（后端自动识别）。
async function submitRegister() {
  if (busy.value) return;
  if (!regAccount.value.trim()) return fail('请填写账号');
  if (regPw.value.length < 6) return fail('密码至少 6 位');
  if (regPw.value !== regPw2.value) return fail('两次密码不一致');
  err.value = '';
  busy.value = true;
  try {
    let d;
    if (fnosAuthorized.value) {
      d = await call('/auth/fnos/bind', { method: 'POST', quiet: true, body: { mode: 'register', account: regAccount.value.trim(), password: regPw.value } });
    } else {
      d = await call('/auth/register', { method: 'POST', quiet: true, body: { account: regAccount.value.trim(), password: regPw.value } });
    }
    setAdminToken(d.token);
    success.value = true;
    setTimeout(() => r.replace(takeAdminAfterLogin()), 600);
  } catch (e) {
    fail(e.message || '创建失败，请重试');
  } finally { busy.value = false; }
}

// 点【使用 NAS 登录】：只读一次当前飞牛账号，显示自己的授权确认弹窗。
async function openAuth() {
  if (authBusy.value) return;
  clearErr();
  authBusy.value = true;
  try {
    const who = await call('/pointshub/auth/fnos-state', { method: 'POST', quiet: true });
    authInfo.value = who || {};
    authName.value = (who && who.fnos_username) || '';
    authOpen.value = true;
  } catch (e) {
    fail(e.message || '未获取到飞牛 NAS 账号');
  } finally { authBusy.value = false; }
}

// 点【授权】后的分叉：已绑定 → 直接登录；未绑定 → 创建 / 绑定 / 跳过。
async function authorize() {
  if (authBusy.value) return;
  const info = authInfo.value || {};
  authBusy.value = true;
  err.value = '';
  try {
    if (info.admin_bound) {
      const d = await call('/auth/fnos/login', { method: 'POST', quiet: true });
      await finishFnos(d);
      authOpen.value = false;
      return;
    }
    if (info.member_bound) {
      const d = await call('/pointshub/member/fnos-login', { method: 'POST', quiet: true, body: {} });
      await finishMember(d);
      authOpen.value = false;
      return;
    }
    authOpen.value = false;
    if (info.first_admin_required) {
      // 首次安装：授权后显示「创建超级管理员账号」页
      fnosAuthorized.value = true;
      fnosName.value = info.fnos_username || '';
      step.value = 'register';
      return;
    }
    unbound.value = info;
    unboundMode.value = '';
    step.value = 'unbound';
  } catch (e) {
    fail(e.message || '飞牛 NAS 登录失败');
  } finally { authBusy.value = false; }
}

async function finishMember(d) {
  if (!d || !d.token) return fail('飞牛登录没有返回有效会话');
  setMemberToken(d.token);
  success.value = true;
  setTimeout(() => r.replace('/m'), 500);
}

// 绑定已有应用账号（accepts 账号 / 邮箱 / 手机号 + 密码）
async function submitUnboundBind() {
  if (busy.value) return;
  if (!unboundAccount.value.trim() || !unboundPw.value) return fail('请填写账号与密码');
  err.value = '';
  busy.value = true;
  let adminErr = null;
  try {
    try {
      const d = await call('/auth/fnos/bind', { method: 'POST', quiet: true, body: { mode: 'bind', username: unboundAccount.value.trim(), password: unboundPw.value } });
      await finishFnos(d);
      return;
    } catch (e) { adminErr = e; }
    const d = await call('/pointshub/member/fnos-login', { method: 'POST', quiet: true, body: { mode: 'bind', account: unboundAccount.value.trim(), password: unboundPw.value } });
    await finishMember(d);
  } catch (e) {
    fail((e && e.message) || (adminErr && adminErr.message) || '绑定失败，请确认账号与密码');
  } finally { busy.value = false; }
}

// 创建应用账号（账号框同样接受 邮箱 / 手机号 / 普通账号）
async function submitUnboundCreate() {
  if (busy.value) return;
  if (!unboundAccount.value.trim()) return fail('请填写账号');
  if (unboundPw.value.length < 6) return fail('密码至少 6 位');
  if (unboundPw.value !== unboundPw2.value) return fail('两次密码不一致');
  if (unbound.value && !unbound.value.can_register) return fail('当前未开放注册功能，请联系管理员');
  err.value = '';
  busy.value = true;
  try {
    if (unboundIsAdmin.value) {
      const d = await call('/auth/fnos/bind', { method: 'POST', quiet: true, body: { mode: 'register', account: unboundAccount.value.trim(), password: unboundPw.value } });
      await finishFnos(d);
    } else {
      const d = await call('/pointshub/member/fnos-login', { method: 'POST', quiet: true, body: { mode: 'register', account: unboundAccount.value.trim(), password: unboundPw.value } });
      await finishMember(d);
    }
  } catch (e) {
    fail(e.message || '创建失败，请重试');
  } finally { busy.value = false; }
}

// 跳过，暂不绑定：用飞牛 id 建一个无密码账号先登录，之后在个人中心设置账号。
async function skipBind() {
  if (busy.value) return;
  if (!fnosAuthorized.value && unbound.value && !unbound.value.can_register) return fail('当前未开放注册功能，请联系管理员');
  err.value = '';
  busy.value = true;
  try {
    if (fnosAuthorized.value || (authInfo.value && authInfo.value.fnos_is_admin)) {
      const username = (authInfo.value && authInfo.value.auto_username) || '';
      if (!username) return fail('没有拿到可用的账号名，请刷新后重试');
      const d = await call('/auth/fnos/bind', { method: 'POST', quiet: true, body: { mode: 'register', username, password: '' } });
      await finishFnos(d);
    } else {
      const d = await call('/pointshub/member/fnos-login', { method: 'POST', quiet: true, body: {} });
      await finishMember(d);
    }
  } catch (e) {
    fail(e.message || '创建账号失败，请重试');
  } finally { busy.value = false; }
}

function backToLogin() {
  unbound.value = null; unboundMode.value = '';
  unboundAccount.value = ''; unboundPw.value = ''; unboundPw2.value = '';
  authInfo.value = null; fnosAuthorized.value = false; fnosName.value = '';
  authOpen.value = false; err.value = '';
  step.value = 'login';
}

async function finishFnos(d) {
  if (!d || !d.token) return fail('飞牛登录没有返回有效会话');
  // 后台权限校验交给本应用自己的守卫。
  setAdminToken(d.token);
  try {
    await call('/pointshub/admin/overview', { admin: true, quiet: true });
  } catch (ex) {
    // 账号已创建/已绑定但还没有后台权限：进入「等待管理员授权」页，而不是报错。
    success.value = true;
    setTimeout(() => r.replace('/a/pending'), 300);
    return;
  }
  success.value = true;
  setTimeout(() => r.replace(takeAdminAfterLogin()), 500);
}
</script>

<template>
  <div class="login-page admin" data-kb-scroll>
    <div class="login-grid">
      <aside class="login-side">
        <div class="brand-head">
          <div class="logo"><Icon name="cube" /></div>
          <div class="brand-copy">
            <h1>{{ siteName }}</h1>
            <p class="login-tag">{{ isAdminPortal ? '管理员账号登录' : '通用积分与激励平台' }}</p>
          </div>
        </div>
        <div class="face-line">
          <LoginFace :mood="mood" />
          <p class="mood-line" :key="mood">{{ moodLine }}</p>
        </div>
      </aside>

      <main class="login-main">
        <!-- 登录 -->
        <form v-if="step === 'login'" class="login-card" :class="{ shake }" @submit.prevent="submitLogin">
          <div class="login-card-h"><b>{{ loginTitle }}</b><span>{{ isEmployee && !isAdminEntry ? '工号 + 密码' : '账号 + 密码' }}</span></div>
          <div class="fld">
            <label>{{ accountLabel }}</label>
            <input v-model="u" autocomplete="username" :placeholder="accountPlaceholder"
              @focus="focusField = 'account'" @blur="focusField = ''" @input="clearErr" />
          </div>
          <div class="fld">
            <label>密码</label>
            <input v-model="p" type="password" autocomplete="current-password" placeholder="请输入密码"
              @focus="focusField = 'password'" @blur="focusField = ''" @input="clearErr" />
          </div>
          <Captcha ref="cap" v-model="capCode" />
          <div v-if="err" class="login-err">{{ err }}</div>
          <button class="btn pri block" type="submit" :disabled="busy">{{ busy ? '登录中…' : '登录 →' }}</button>
          <template v-if="onGateway">
            <div class="fnos-split"><span>或</span></div>
            <button class="btn block fnos-nas-btn" type="button" :disabled="authBusy" @click="openAuth">
              <Icon name="shield" />{{ authBusy ? '读取飞牛账号中…' : '使用 NAS 登录' }}
            </button>
          </template>
          <p v-if="isQueryMode" class="login-note"><router-link to="/q">成员请用查询码登录 →</router-link></p>
          <p class="login-note"><router-link class="login-forgot" to="/forgot">忘记密码？点这里找回 →</router-link></p>
        </form>

        <!-- 创建超级管理员（首次使用） -->
        <form v-else-if="step === 'register'" class="login-card" :class="{ shake }" @submit.prevent="submitRegister">
          <div class="login-card-h"><b>创建超级管理员</b><span>首次使用</span></div>
          <p class="login-note" style="margin:0 0 10px;text-align:left">
            当前还没有管理员账号，第一个注册的账号将成为超级管理员。
            <template v-if="fnosAuthorized">已授权飞牛账号「{{ fnosName }}」，创建时会绑定该飞牛账号。</template>
          </p>
          <div class="fld">
            <label>账号</label>
            <input v-model="regAccount" autocomplete="username" placeholder="账号 / 邮箱 / 手机号"
              @focus="focusField = 'account'" @blur="focusField = ''" @input="clearErr" />
          </div>
          <div class="fld">
            <label>密码</label>
            <input v-model="regPw" type="password" autocomplete="new-password" placeholder="至少 6 位"
              @focus="focusField = 'password'" @blur="focusField = ''" @input="clearErr" />
          </div>
          <div class="fld">
            <label>确认密码</label>
            <input v-model="regPw2" type="password" autocomplete="new-password" placeholder="再输入一次" @input="clearErr" />
          </div>
          <div v-if="err" class="login-err">{{ err }}</div>
          <button class="btn pri block" type="submit" :disabled="busy">{{ busy ? '创建中…' : '创建超级管理员 →' }}</button>
          <template v-if="onGateway && !fnosAuthorized">
            <div class="fnos-split"><span>或</span></div>
            <button class="btn block fnos-nas-btn" type="button" :disabled="authBusy" @click="openAuth">
              <Icon name="shield" />{{ authBusy ? '读取飞牛账号中…' : '使用 NAS 登录' }}
            </button>
          </template>
          <template v-if="fnosAuthorized">
            <button class="btn gh block" type="button" style="margin-top:8px" :disabled="busy" @click="skipBind">跳过，暂不绑定，先用飞牛身份进入</button>
          </template>
          <p class="login-note">忘记密码请联系管理员</p>
        </form>

        <!-- 未绑定：创建 / 绑定 / 跳过 -->
        <div v-else-if="step === 'unbound'" class="login-card">
          <div class="login-card-h"><b>绑定应用账号</b><span>飞牛账号 {{ unbound ? unbound.fnos_username : '' }}</span></div>
          <p class="login-note" style="margin:0 0 10px;text-align:left">这个飞牛账号还没有绑定应用账号。创建后默认为普通用户，由超级管理员在后台「管理员权限」里设置角色和权限。</p>

          <template v-if="unboundMode === ''">
            <button v-if="unbound && unbound.can_register" class="btn pri block" type="button" @click="unboundMode = 'create'; unboundAccount = ''; unboundPw = ''; unboundPw2 = ''; clearErr()">创建应用账号</button>
            <button class="btn block" type="button" style="margin-top:8px" @click="unboundMode = 'bind'; unboundAccount = ''; unboundPw = ''; clearErr()">绑定已有账号</button>
            <button v-if="unbound && unbound.can_register" class="btn gh block" type="button" style="margin-top:8px" :disabled="busy" @click="skipBind">跳过，暂不绑定，直接用飞牛身份进入</button>
            <div v-if="unbound && !unbound.can_register" class="login-err" style="margin-top:12px">当前未开放注册功能，请联系管理员开通账号</div>
          </template>

          <template v-else-if="unboundMode === 'create'">
            <div class="fld">
              <label>账号</label>
              <input v-model="unboundAccount" autocomplete="username" placeholder="账号 / 邮箱 / 手机号" @input="clearErr" />
            </div>
            <div class="fld"><label>密码</label><input v-model="unboundPw" type="password" autocomplete="new-password" placeholder="至少 6 位" @input="clearErr" /></div>
            <div class="fld"><label>确认密码</label><input v-model="unboundPw2" type="password" autocomplete="new-password" placeholder="再输入一次" @input="clearErr" /></div>
            <div v-if="err" class="login-err">{{ err }}</div>
            <button class="btn pri block" type="button" :disabled="busy" @click="submitUnboundCreate">{{ busy ? '创建中…' : '创建并登录' }}</button>
            <button class="btn block" type="button" style="margin-top:8px;color:var(--muted)" @click="unboundMode = ''; clearErr()">返回</button>
          </template>

          <template v-else>
            <div class="fld">
              <label>已有应用账号</label>
              <input v-model="unboundAccount" autocomplete="username" placeholder="账号 / 邮箱 / 手机号" @input="clearErr" />
            </div>
            <div class="fld"><label>密码</label><input v-model="unboundPw" type="password" autocomplete="current-password" placeholder="该账号的密码" @input="clearErr" /></div>
            <div v-if="err" class="login-err">{{ err }}</div>
            <button class="btn pri block" type="button" :disabled="busy" @click="submitUnboundBind">{{ busy ? '绑定中…' : '绑定并登录' }}</button>
            <button class="btn block" type="button" style="margin-top:8px;color:var(--muted)" @click="unboundMode = ''; clearErr()">返回</button>
          </template>
          <p v-if="step === 'unbound'" class="login-note" style="margin-top:10px"><button type="button" class="login-admin" style="border:0;background:none;padding:0;cursor:pointer" @click="backToLogin">‹ 退出到登录页面</button></p>
        </div>

        <!-- 授权弹窗（仿飞牛影视的授权确认） -->
        <div v-if="authOpen" class="mask auth-mask" role="dialog" aria-modal="true">
          <div class="sheet auth-sheet">
            <div class="grab" />
            <div class="auth-logo"><Icon name="cube" /></div>
            <h3 class="auth-title">授权登录</h3>
            <p class="auth-ask">「{{ siteName }}」正在请求你的 NAS 账号登录，是否确认授权？</p>
            <div class="auth-who"><span class="auth-av">{{ (authName || '?').slice(0, 1) }}</span><b>{{ authName || '未知账号' }}</b></div>
            <button class="btn pri block" type="button" :disabled="authBusy" @click="authorize">{{ authBusy ? '处理中…' : '授权' }}</button>
            <button class="btn gh block" type="button" style="margin-top:8px" @click="authOpen = false">取消</button>
            <p class="auth-tip">如需使用其他飞牛账号：请先在飞牛退出并登录其他账号，再从飞牛应用中心打开本应用。</p>
          </div>
        </div>

        <div class="login-tools">
          <button class="login-tool-btn" @click="toggleTheme"><Icon :name="dark ? 'sun' : 'moon'" />{{ dark ? '亮色' : '暗色' }}</button>
          <span v-if="MOCK" class="login-mock">Mock · admin / 12345678</span>
          <span v-if="currentVersion" class="login-ver num">{{ currentVersion }}</span>
        </div>
      </main>
    </div>
  </div>
</template>

<style scoped>
.login-forgot { color: var(--b600); font-weight: 700; }
.fnos-nas-btn { height: 44px; font-size: calc(14px * var(--font-scale, 1)); font-weight: 700; }
.auth-mask { align-items: center; justify-content: center; padding: 20px; }
.auth-sheet { max-width: 380px; width: calc(100vw - 32px); text-align: center; padding-top: 22px; border-radius: 20px; padding-bottom: 22px; max-height: calc(100dvh - 40px); overflow-y: auto; }
.auth-logo { width: 52px; height: 52px; border-radius: 15px; margin: 0 auto 8px; display: grid; place-items: center; background: var(--b50); color: var(--b600); }
.auth-logo .ic { width: 26px; height: 26px; }
.auth-title { font-size: calc(18px * var(--font-scale, 1)); font-weight: 800; margin: 0; }
.auth-ask { font-size: calc(12px * var(--font-scale, 1)); color: var(--ink2); line-height: 1.6; margin: 8px 0 12px; }
.auth-who { display: flex; align-items: center; justify-content: center; gap: 8px; margin: 0 0 14px; font-size: calc(14px * var(--font-scale, 1)); }
.auth-av { width: 28px; height: 28px; border-radius: 50%; background: var(--b600); color: #fff; display: grid; place-items: center; font-size: calc(12px * var(--font-scale, 1)); font-weight: 800; }
.auth-tip { font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); line-height: 1.6; margin: 10px 0 0; }
</style>
