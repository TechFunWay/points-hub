<script setup>
// 管理员找回密码：账号 → 回答已设置的三组安全问题 → 设置新密码。
// 三组答案全部答对，后端才会重置密码（/pointshub/auth/forgot/reset）。
import { ref, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '../../api.js';
import Icon from '../../components/Icon.vue';
import { siteName } from '../../site.js';
import { currentVersion } from '../../updates.js';

const r = useRouter();
const step = ref('account'); // account | answers | done
const account = ref('');
const questions = ref([]);
const answers = ref([]);
const newPw = ref('');
const newPw2 = ref('');
const busy = ref(false);
const err = ref('');

onMounted(() => { try { account.value = sessionStorage.getItem('ph.forgot.account') || ''; } catch (e) {} });

async function checkAccount() {
  if (busy.value) return;
  const a = String(account.value || '').trim();
  if (!a) return (err.value = '请输入账号');
  err.value = '';
  busy.value = true;
  try {
    const d = await call('/pointshub/auth/forgot/questions', { method: 'POST', body: { account: a }, quiet: true });
    if (!d || !d.has_questions) { err.value = '该账号没有设置安全问题，请联系管理员'; return; }
    questions.value = d.questions || [];
    answers.value = questions.value.map(() => '');
    try { sessionStorage.setItem('ph.forgot.account', a); } catch (e) {}
    step.value = 'answers';
  } catch (e) { err.value = (e && e.message) || '查询失败，请稍后重试'; }
  finally { busy.value = false; }
}

async function submitReset() {
  if (busy.value) return;
  for (let i = 0; i < answers.value.length; i++) {
    if (!String(answers.value[i] || '').trim()) return (err.value = '请填写所有安全问题的答案');
  }
  if (newPw.value.length < 6) return (err.value = '新密码至少 6 位');
  if (newPw.value !== newPw2.value) return (err.value = '两次输入的新密码不一致');
  err.value = '';
  busy.value = true;
  try {
    await call('/pointshub/auth/forgot/reset', {
      method: 'POST',
      body: { account: String(account.value).trim(), answers: answers.value.map((x) => String(x).trim()), new_password: newPw.value },
      quiet: true,
    });
    step.value = 'done';
  } catch (e) { err.value = (e && e.message) || '重置失败，请稍后重试'; }
  finally { busy.value = false; }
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
            <p class="login-tag">找回密码</p>
          </div>
        </div>
        <div class="face-line">
          <p class="mood-line">回答三组安全问题，重置管理员密码</p>
        </div>
      </aside>

      <main class="login-main">
        <form v-if="step === 'account'" class="login-card" @submit.prevent="checkAccount">
          <div class="login-card-h"><b>找回密码</b><span>第 1 步 / 共 2 步</span></div>
          <p class="login-note" style="text-align:left;margin:0 0 12px">输入要找回的管理员账号（账号 / 邮箱 / 手机号）。</p>
          <div class="fld">
            <label>账号</label>
            <input v-model="account" autocomplete="username" placeholder="账号 / 邮箱 / 手机号" @input="err = ''" />
          </div>
          <div v-if="err" class="login-err">{{ err }}</div>
          <button class="btn pri block" type="submit" :disabled="busy">{{ busy ? '查询中…' : '下一步 →' }}</button>
          <p class="login-note"><router-link to="/a/login">返回登录</router-link></p>
        </form>

        <form v-else-if="step === 'answers'" class="login-card" @submit.prevent="submitReset">
          <div class="login-card-h"><b>回答安全问题</b><span>第 2 步 / 共 2 步</span></div>
          <p class="login-note" style="text-align:left;margin:0 0 12px">答对下面 {{ questions.length }} 组安全问题后，即可设置新密码。</p>
          <p v-if="questions.length < 3" class="login-err">该账号目前只设置了 {{ questions.length }} 组安全问题，登录后请到「个人中心 → 安全问题」补全三组。</p>
          <div v-for="(q, i) in questions" :key="i" class="fld">
            <label>{{ i + 1 }}. {{ q }}</label>
            <input v-model="answers[i]" autocomplete="off" placeholder="请输入答案" />
          </div>
          <div class="fld">
            <label>新密码</label>
            <input v-model="newPw" type="password" autocomplete="new-password" placeholder="新密码（至少 6 位）" @input="err = ''" />
          </div>
          <div class="fld">
            <label>确认新密码</label>
            <input v-model="newPw2" type="password" autocomplete="new-password" placeholder="再输入一次" @input="err = ''" />
          </div>
          <div v-if="err" class="login-err">{{ err }}</div>
          <button class="btn pri block" type="submit" :disabled="busy">{{ busy ? '提交中…' : '重置密码 →' }}</button>
          <p class="login-note">
            <button type="button" class="forgot-link" @click="step = 'account'; err = ''">← 换个账号</button>
            <span class="forgot-sep">·</span>
            <router-link to="/a/login">返回登录</router-link>
          </p>
        </form>

        <div v-else class="login-card">
          <div class="login-card-h"><b>密码已重置</b><span>完成</span></div>
          <p class="login-note" style="text-align:left;margin:0 0 12px">请用新密码登录管理员账号。</p>
          <router-link class="btn pri block" to="/a/login">返回登录 →</router-link>
        </div>

        <div class="login-tools">
          <span v-if="currentVersion" class="login-ver num">{{ currentVersion }}</span>
        </div>
      </main>
    </div>
  </div>
</template>

<style scoped>
.forgot-link { border: 0; background: none; padding: 0; cursor: pointer; color: var(--b600); font-size: inherit; font-family: inherit; font-weight: 700; }
.forgot-sep { margin: 0 6px; color: var(--muted); }
.login-note a { color: var(--b600); font-weight: 700; }
</style>
