<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call } from '../../api.js';
import { toast } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import AppearancePrefs from '../../components/AppearancePrefs.vue';

const me = ref(null);
const loading = ref(true);
const minLen = ref(10);
const roleName = computed(() => (me.value && me.value.role === 'super' ? '超级管理员' : '管理员'));
const initial = computed(() => String((me.value && me.value.name) || '管').trim().charAt(0));
function fmt(t) { return t ? new Date(t).toLocaleString('zh-CN', { hour12: false }) : '从未登录'; }

async function load() {
  loading.value = true;
  try {
    const d = await call('/pointshub/admin/profile', { admin: true });
    me.value = d;
    minLen.value = Number(d.password_min_length) || 10;
  } catch (e) { /* 读取失败时保留占位，避免整页报错 */ } finally { loading.value = false; }
}
onMounted(load);

/* ---------- 修改密码 ---------- */
const pw = ref({ old_password: '', new_password: '', confirm: '' });
const pwBusy = ref(false);
function clearPw() { pw.value = { old_password: '', new_password: '', confirm: '' }; }
async function savePw() {
  if (!pw.value.old_password) return toast('请填写当前密码');
  if (pw.value.new_password.length < minLen.value) return toast('新密码至少 ' + minLen.value + ' 位');
  if (pw.value.new_password !== pw.value.confirm) return toast('两次输入的新密码不一致');
  pwBusy.value = true;
  try {
    await call('/pointshub/admin/profile/password', { method: 'PUT', body: { old_password: pw.value.old_password, new_password: pw.value.new_password }, admin: true });
    clearPw();
    toast('密码已修改，下次登录请用新密码');
  } catch (e) { /* toast 已提示 */ } finally { pwBusy.value = false; }
}

/* ---------- 飞牛账号设置（纯飞牛账号补本地登录） ---------- */
const acct = ref({ username: '', password: '', confirm: '', email: '', phone: '' });
const acctBusy = ref(false);
async function saveAccount() {
  if (!acct.value.password) return toast('请填写新密码');
  if (acct.value.password.length < minLen.value) return toast('新密码至少 ' + minLen.value + ' 位');
  if (acct.value.password !== acct.value.confirm) return toast('两次输入的新密码不一致');
  acctBusy.value = true;
  try {
    await call('/pointshub/admin/profile/account', { method: 'PUT', body: { username: acct.value.username.trim(), password: acct.value.password, email: acct.value.email.trim(), phone: acct.value.phone.trim() }, admin: true });
    toast('账号设置成功，以后可用账号密码登录');
    acct.value = { username: '', password: '', confirm: '', email: '', phone: '' };
    await load();
  } catch (e) { /* toast 已提示 */ } finally { acctBusy.value = false; }
}

/* ---------- 安全问题（三组自设问答，找回密码时三组都要用） ---------- */
const EMPTY_SEC = () => [{ question: '', answer: '' }, { question: '', answer: '' }, { question: '', answer: '' }];
const secForm = ref({ items: EMPTY_SEC() });
const secEditing = ref(false);
const secBusy = ref(false);
const secQuestions = computed(() => (me.value && me.value.security_questions) || []);
const secCount = computed(() => secQuestions.value.length);
function startSecurity() {
  const qs = secQuestions.value;
  secForm.value = { items: [0, 1, 2].map((i) => ({ question: qs[i] || '', answer: '' })) };
  secEditing.value = true;
}
async function saveSecurity() {
  const items = secForm.value.items.map((it) => ({ question: String(it.question || '').trim(), answer: String(it.answer || '').trim() }));
  for (let i = 0; i < 3; i++) {
    if (!items[i].question || !items[i].answer) return toast('请填写第 ' + (i + 1) + ' 组安全问题和答案');
    if (items[i].answer.length < 2) return toast('第 ' + (i + 1) + ' 组答案至少 2 个字符');
  }
  if (new Set(items.map((it) => it.question.toLowerCase())).size < 3) return toast('三组安全问题不能重复');
  secBusy.value = true;
  try {
    const d = await call('/pointshub/admin/profile/security', { method: 'PUT', body: { security_questions: items }, admin: true });
    me.value = { ...me.value, has_security_question: true, security_question: d.security_question, security_questions: d.security_questions, security_question_count: d.security_question_count };
    secEditing.value = false;
    secForm.value = { items: EMPTY_SEC() };
    toast('三组安全问题已保存');
  } catch (e) { /* toast 已提示 */ } finally { secBusy.value = false; }
}
</script>

<template>
  <Shell>
    <div class="pane profile-card">
      <div class="pc-avatar">{{ initial }}</div>
      <div class="pc-main">
        <div class="pc-name">{{ me ? me.name : '加载中…' }}<span class="pill ok">{{ roleName }}</span></div>
        <div class="pc-sub">{{ me ? me.username : '' }} · 上次登录 {{ fmt(me && me.last_login_at) }}</div>
      </div>
      <div class="pc-meta">
        <template v-if="me && me.has_password"><span>账号由超管创建</span>
        <span>登录账号不可修改</span></template>
        <template v-else-if="me"><span>飞牛账号登录</span>
        <span>可在下方设置账号</span></template>
      </div>
    </div>

    <div class="prof-grid">
      <div class="pane" style="grid-column:1/-1">
        <div class="pane-h"><h3>外观偏好</h3><span class="pill ok">跟随登录账号</span></div>
        <div class="prof-form"><AppearancePrefs context="admin" /></div>
      </div>

      <div v-if="me && me.has_password" class="pane">
        <div class="pane-h"><h3>修改密码</h3><span class="pill wait">至少 {{ minLen }} 位</span></div>
        <div class="prof-form">
          <div class="fld"><label>当前密码</label><input v-model="pw.old_password" type="password" autocomplete="current-password" placeholder="请输入当前密码" /></div>
          <div class="fld"><label>新密码</label><input v-model="pw.new_password" type="password" autocomplete="new-password" :placeholder="'至少 ' + minLen + ' 位'" /></div>
          <div class="fld"><label>确认新密码</label><input v-model="pw.confirm" type="password" autocomplete="new-password" placeholder="再输入一次" @keyup.enter="savePw" /></div>
          <div class="prof-actions">
            <button class="btn gh" @click="clearPw">清空</button>
            <button class="btn pri" :disabled="pwBusy" @click="savePw">{{ pwBusy ? '保存中…' : '保存新密码' }}</button>
          </div>
        </div>
      </div>

      <div v-if="me && !me.has_password" class="pane">
        <div class="pane-h"><h3>设置账号</h3><span class="pill wait">飞牛账号 · 还没有设置密码</span></div>
        <div class="prof-form">
          <div class="fld"><label>账号（登录名，可留空沿用 {{ me.username }}）</label><input v-model="acct.username" autocomplete="username" placeholder="字母开头，3-20 位字母/数字/下划线" /></div>
          <div class="fld"><label>新密码</label><input v-model="acct.password" type="password" autocomplete="new-password" :placeholder="'至少 ' + minLen + ' 位'" /></div>
          <div class="fld"><label>确认密码</label><input v-model="acct.confirm" type="password" autocomplete="new-password" placeholder="再输入一次" /></div>
          <div class="fld"><label>邮箱（可选）</label><input v-model="acct.email" placeholder="name@example.com" /></div>
          <div class="fld"><label>手机号（可选）</label><input v-model="acct.phone" placeholder="手机号" /></div>
          <div class="prof-actions">
            <button class="btn pri" :disabled="acctBusy" @click="saveAccount">{{ acctBusy ? '保存中…' : '保存账号设置' }}</button>
          </div>
        </div>
      </div>

      <div class="pane">
        <div class="pane-h"><h3>安全问题</h3><span class="pill" :class="secCount ? 'ok' : 'no'">{{ secCount === 3 ? '已设置' : secCount ? secCount + '/3 组' : '未设置' }}</span></div>
        <div v-if="!secEditing">
          <div v-if="secCount" class="cfrow">
            <div class="ci">
              <b>已设置 {{ secCount }} 组安全问题</b>
              <span v-if="secCount < 3">还差 {{ 3 - secCount }} 组，请点「补全安全问题」补齐；找回密码时三组答案都要用</span>
              <span v-else>忘记密码时在登录页答对三组答案，即可重置密码</span>
            </div>
            <button class="btn gh sm" @click="startSecurity">{{ secCount === 3 ? '更换问题' : '补全安全问题' }}</button>
          </div>
          <div v-else class="cfrow">
            <div class="ci">
              <b>还没有设置安全问题</b>
              <span>设置三组只有你知道答案的问题，忘记密码时可自助找回</span>
            </div>
            <button class="btn gh sm" @click="startSecurity">去设置</button>
          </div>
          <ol class="sec-qlist" v-if="secCount">
            <li v-for="(q, i) in secQuestions" :key="i"><i>{{ i + 1 }}</i><span>{{ q }}</span></li>
          </ol>
          <div class="sechint">
            安全问题用于身份核验，答案只保存在本机；三组问题都自己填，请避免使用他人可查到的公开信息。
          </div>
        </div>
        <div v-else class="prof-form">
          <p class="sec-edit-tip">自己填写三组问题和答案；三组答案全部答对才能重置密码。</p>
          <div class="fld" v-for="(it, i) in secForm.items" :key="i">
            <label>第 {{ i + 1 }} 组安全问题</label>
            <div class="sec-pair">
              <input v-model="it.question" maxlength="200" :placeholder="'问题 ' + (i + 1) + '，例如：母亲的姓名'" />
              <input v-model="it.answer" autocomplete="off" :placeholder="'答案 ' + (i + 1) + '（至少 2 个字符）'" />
            </div>
          </div>
          <div class="prof-actions">
            <button class="btn gh" @click="secEditing = false">取消</button>
            <button class="btn pri" :disabled="secBusy" @click="saveSecurity">{{ secBusy ? '保存中…' : '保存安全问题' }}</button>
          </div>
        </div>
      </div>
    </div>

    <div class="pane" style="padding:14px 18px;display:flex;gap:10px;align-items:flex-start">
      <Icon name="shield" style="color:var(--b600)" />
      <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--ink2);line-height:1.8">
        密码与安全答案只保存在本机数据库，不会上传。修改密码后当前登录状态保持有效；如果是公共电脑，请改完密码后从右上角菜单退出登录。
      </div>
    </div>
  </Shell>
</template>
