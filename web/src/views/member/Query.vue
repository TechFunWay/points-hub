<script setup>
// 查询码轻入口：独立页面 /#/q，不叫登录、不挂链接，只能扫入口码打开或手动输入地址。
// 表单校验通过后与账号登录进入同一个用户端。
import { ref, computed, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { call, setMemberToken, MOCK } from '../../api.js';
import Icon from '../../components/Icon.vue';
import LoginFace from '../../components/LoginFace.vue';
import Captcha from '../../components/Captcha.vue';
import { currentMode, setMode } from '../../theme.js';
import { info } from './store.js';
import { captchaRequired, loadLoginSecurity } from '../../security.js';

const r = useRouter();
const ready = ref(false);
const qc = ref('');
const code = ref('');
const capCode = ref('');
const cap = ref(null);
const needCode = ref(false);
const maxLen = ref(12);
const busy = ref(false);
const err = ref('');
const focusField = ref('');
const shake = ref(false);
const success = ref(false);
const dark = ref(currentMode() === 'dark');
function toggleTheme() { dark.value = !dark.value; setMode(dark.value ? 'dark' : 'light'); }

onMounted(async () => {
  // 扫码/查询入口始终展示查询页，不因已有会话自动跳首页；是否显示本页由登录方式配置决定。
  let mode = 'query_code';
  const t = await loadLoginSecurity(true);
  if (t) {
    info.value = Object.assign({}, info.value, t);
    needCode.value = !!t.require_code_with_query;
    maxLen.value = Number(t.credential_length) || 12;
    mode = t.member_login_mode || 'account_password';
  }
  if (mode !== 'query_code') { r.replace('/'); return; }
  ready.value = true;
});

const mood = computed(() => {
  if (success.value) return 'happy';
  if (err.value) return 'error';
  if (busy.value) return 'thinking';
  if (focusField.value === 'query') return 'curious';
  return 'idle';
});
const moodLine = computed(() => ({
  happy: '查到啦，这就是你的积分',
  error: '这次没对上，再核对一下',
  thinking: '正在查你的积分…',
  curious: '慢慢输，不着急',
  idle: '扫到了，请输入查询码',
}[mood.value]));

function fail(msg) { err.value = msg; shake.value = true; setTimeout(() => { shake.value = false; }, 480); }
function clearErr() { if (err.value) err.value = ''; }

async function submit() {
  if (busy.value) return;
  if (!qc.value.trim()) return fail('请输入查询码');
  if (captchaRequired.value && !capCode.value.trim()) return fail('请输入验证码');
  err.value = '';
  busy.value = true;
  try {
    const d = await call('/pointshub/member/login', {
      method: 'POST',
      body: {
        query_code: qc.value.trim(),
        code: needCode.value ? code.value.trim() : '',
        captcha_id: cap.value ? cap.value.id : '',
        captcha_code: capCode.value.trim(),
      },
      quiet: true,
    });
    setMemberToken(d.token);
    success.value = true;
    setTimeout(() => r.replace('/m'), 650);
  } catch (e) {
    fail(e.message || '查询码无效');
    capCode.value = '';
    if (cap.value) cap.value.refresh();
  } finally { busy.value = false; }
}
</script>

<template>
  <div class="login-page" data-kb-scroll>
    <div class="login-grid">
      <aside class="login-side">
        <div class="brand-head">
          <div class="logo"><Icon name="scan" /></div>
          <div class="brand-copy">
            <h1>查询积分</h1>
            <p class="login-tag">用管理员发放的查询码即可查询，不需要密码</p>
          </div>
        </div>
        <div class="face-line">
          <LoginFace :mood="mood" />
          <p class="mood-line" :key="mood">{{ moodLine }}</p>
        </div>
      </aside>

      <main class="login-main">
        <form v-if="ready" class="login-card" :class="{ shake }" @submit.prevent="submit">
          <div class="login-card-h"><b>积分查询</b><span>查询码</span></div>
          <div class="fld">
            <label>查询码</label>
            <input v-model="qc" :maxlength="maxLen" inputmode="numeric" placeholder="输入查询码" class="qcode"
              @focus="focusField = 'query'" @blur="focusField = ''" @input="clearErr" />
          </div>
          <div v-if="needCode" class="fld">
            <label>账号</label>
            <input v-model="code" placeholder="查询码需配合账号使用" @input="clearErr" />
          </div>
          <Captcha ref="cap" v-model="capCode" />
          <div v-if="err" class="login-err">{{ err }}</div>
          <button class="btn pri block" :disabled="busy" type="submit">{{ busy ? '查询中…' : '查询我的积分' }}</button>
          <p class="login-note">查询码由管理员发放，印在工牌或贴在公示栏</p>
          <router-link class="login-admin" to="/a/login">管理员登录 ›</router-link>
        </form>
        <div v-else class="login-card"><div class="login-card-h"><b>积分查询</b><span>正在读取登录方式…</span></div></div>

        <div class="login-tools">
          <button class="login-tool-btn" @click="toggleTheme"><Icon :name="dark ? 'sun' : 'moon'" />{{ dark ? '亮色' : '暗色' }}</button>
          <span v-if="MOCK" class="login-mock">Mock · 查询码 120000</span>
        </div>
      </main>
    </div>
  </div>
</template>
