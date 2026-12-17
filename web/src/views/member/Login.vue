<script setup>
// 用户登录窗口（固定地址 /login）：登录形态由业务配置「成员使用方式」决定。
// 查询码模式在 /login 内嵌查询页（不跳走路由），账号密码 / 工号密码显示对应表单；
// 管理员登录固定在 /a/login，管理员与用户始终是两个地址。
import { ref, computed, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { call, setMemberToken, setAdminToken, MOCK } from '../../api.js';
import Icon from '../../components/Icon.vue';
import LoginFace from '../../components/LoginFace.vue';
import Captcha from '../../components/Captcha.vue';
import { getMode, setMode } from '../../theme.js';
import { info } from './store.js';
import { captchaRequired, loadLoginSecurity } from '../../security.js';
import { siteName } from '../../site.js';
import { currentVersion } from '../../updates.js';
import Query from './Query.vue';

const r = useRouter();
const mode = ref('account_password');
const ready = ref(false);
const code = ref('');
const pw = ref('');
const capCode = ref('');
const cap = ref(null);
const busy = ref(false);
const err = ref('');
const focusField = ref('');
const shake = ref(false);
const success = ref(false);
const dark = ref(getMode() === 'dark');
function toggleTheme() { dark.value = !dark.value; setMode(dark.value ? 'dark' : 'light'); }

const isEmployee = computed(() => mode.value === 'employee_password');
const accountLabel = computed(() => (isEmployee.value ? '工号' : '账号'));
const accountPlaceholder = computed(() => (isEmployee.value ? '工号，如 A001' : '账号（未设置账号时可用编号）'));
const loginKind = computed(() => (isEmployee.value ? '工号密码登录' : '账号密码登录'));

onMounted(async () => {
  // 用户端入口不因已有管理员/成员会话自动跳首页：后台已登录或共用设备扫码时，
  // 必须留在当前入口页，否则会 2 秒后跳到首页，扫码验码也无法进行。
  let next = 'account_password';
  const t = await loadLoginSecurity(true);
  if (t) {
    info.value = Object.assign({}, info.value, t);
    next = t.member_login_mode || 'account_password';
  }
  if (next === 'query_code') { mode.value = 'query_code'; ready.value = true; return; }
  mode.value = next;
  ready.value = true;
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
  happy: '对上啦，欢迎回来',
  error: '这次没对上，再试一次',
  thinking: '正在核对…',
  shy: '我闭上眼睛，不偷看密码',
  curious: isEmployee.value ? '在找你的工号…' : '在找你的账号…',
  idle: '欢迎回来，先报上名来',
}[mood.value]));

function fail(msg) {
  err.value = msg;
  shake.value = true;
  setTimeout(() => { shake.value = false; }, 480);
}
function clearErr() { if (err.value) err.value = ''; }

async function submit() {
  if (busy.value) return;
  if (!code.value.trim()) return fail('请填写' + accountLabel.value);
  if (!pw.value) return fail('请填写密码');
  if (captchaRequired.value && !capCode.value.trim()) return fail('请输入验证码');
  err.value = '';
  busy.value = true;
  try {
    // 统一登录：成员编号进用户端，管理员账号自动进后台。
    // 管理端与用户端共用同一套账号密码校验，避免管理员在用户登录页反复试错被锁定。
    const d = await call('/pointshub/auth/login', {
      method: 'POST',
      body: {
        account: code.value.trim(),
        password: pw.value,
        captcha_id: cap.value ? cap.value.id : '',
        captcha_code: capCode.value.trim(),
      },
      quiet: true,
    });
    if (d.kind === 'admin') {
      setAdminToken(d.token);
      success.value = true;
      setTimeout(() => r.replace('/a/overview'), 650);
      return;
    }
    setMemberToken(d.token);
    success.value = true;
    setTimeout(() => r.replace('/m'), 650);
  } catch (e) {
    fail(e.message || '登录失败');
    capCode.value = '';
    if (cap.value) cap.value.refresh();
  } finally { busy.value = false; }
}
</script>

<template>
  <Query v-if="mode === 'query_code'" />
  <div v-else class="login-page">
    <div class="login-grid">
      <aside class="login-side">
        <div class="brand-head">
          <div class="logo"><Icon name="cube" /></div>
          <div class="brand-copy">
            <h1>{{ siteName }}</h1>
            <p class="login-tag">{{ info.terms.subtitle || '通用积分与激励平台' }}</p>
          </div>
        </div>
        <div class="face-line">
          <LoginFace :mood="mood" />
          <p class="mood-line" :key="mood">{{ moodLine }}</p>
        </div>
      </aside>

      <main class="login-main">
        <form v-if="ready" class="login-card" :class="{ shake }" @submit.prevent="submit">
          <div class="login-card-h"><b>用户登录</b><span>{{ loginKind }}</span></div>
          <div class="fld">
            <label>{{ accountLabel }}</label>
            <input v-model="code" autocomplete="username" :placeholder="accountPlaceholder"
              @focus="focusField = 'account'" @blur="focusField = ''" @input="clearErr" />
          </div>
          <div class="fld">
            <label>密码</label>
            <input v-model="pw" type="password" autocomplete="current-password" placeholder="请输入密码"
              @focus="focusField = 'password'" @blur="focusField = ''" @input="clearErr" />
          </div>
          <Captcha ref="cap" v-model="capCode" />
          <div v-if="err" class="login-err">{{ err }}</div>
          <button class="btn pri block" :disabled="busy" type="submit">{{ busy ? '登录中…' : '登录' }}</button>
          <p class="login-note">密码由管理员设置，忘记可找管理员重置</p>
          <router-link class="login-admin" to="/a/login">管理员登录 ›</router-link>
        </form>
        <div v-else class="login-card"><div class="login-card-h"><b>用户登录</b><span>正在读取登录方式…</span></div></div>

        <div class="login-tools">
          <button class="login-tool-btn" @click="toggleTheme"><Icon :name="dark ? 'sun' : 'moon'" />{{ dark ? '亮色' : '暗色' }}</button>
          <span v-if="MOCK" class="login-mock">Mock · W0001 / 12345678</span>
          <span v-if="currentVersion" class="login-ver num">{{ currentVersion }}</span>
        </div>
      </main>
    </div>
  </div>
</template>
