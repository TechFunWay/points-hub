<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call } from '../../api.js';
import { toast } from '../../ui.js';
import Icon from '../../components/Icon.vue';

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

/* ---------- 安全问题 ---------- */
const QUESTIONS = ['母亲的姓名', '出生的城市', '第一所就读的学校', '最喜欢的老师', '第一份工作'];
const secForm = ref({ question: '', answer: '' });
const secEditing = ref(false);
const secBusy = ref(false);
function startSecurity() {
  secForm.value = { question: (me.value && me.value.security_question) || QUESTIONS[0], answer: '' };
  secEditing.value = true;
}
async function saveSecurity() {
  if (!secForm.value.question) return toast('请选择安全问题');
  if (String(secForm.value.answer).trim().length < 2) return toast('答案至少 2 个字符');
  secBusy.value = true;
  try {
    const d = await call('/pointshub/admin/profile/security', { method: 'PUT', body: { question: secForm.value.question, answer: secForm.value.answer }, admin: true });
    me.value = { ...me.value, has_security_question: true, security_question: d.security_question };
    secEditing.value = false;
    secForm.value = { question: '', answer: '' };
    toast('安全问题已保存');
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
        <span>账号由超管创建</span>
        <span>登录账号不可修改</span>
      </div>
    </div>

    <div class="prof-grid">
      <div class="pane">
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

      <div class="pane">
        <div class="pane-h"><h3>安全问题</h3><span class="pill" :class="me && me.has_security_question ? 'ok' : 'no'">{{ me && me.has_security_question ? '已设置' : '未设置' }}</span></div>
        <div v-if="!secEditing">
          <div class="cfrow">
            <div class="ci">
              <b>{{ me && me.has_security_question ? me.security_question : '还没有设置安全问题' }}</b>
              <span>{{ me && me.has_security_question ? '忘记密码时可凭答案向超管申请重置' : '设置一个只有你知道答案的问题，便于找回账号' }}</span>
            </div>
            <button class="btn gh sm" @click="startSecurity">{{ me && me.has_security_question ? '更换问题' : '去设置' }}</button>
          </div>
          <div class="sechint">
            安全问题用于身份核验，答案只保存在本机；请避免使用他人可查到的公开信息。
          </div>
        </div>
        <div v-else class="prof-form">
          <div class="fld">
            <label>选择问题</label>
            <div class="qpick">
              <button v-for="q in QUESTIONS" :key="q" type="button" class="qbtn" :class="{ on: secForm.question === q }" @click="secForm.question = q">{{ q }}</button>
            </div>
          </div>
          <div class="fld"><label>答案</label><input v-model="secForm.answer" placeholder="仅自己知道，区分大小写" @keyup.enter="saveSecurity" /></div>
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
