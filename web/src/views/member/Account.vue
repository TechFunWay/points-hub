<script setup>
// 成员「账号设置」：飞牛身份进入的成员可以在这里把账号补起来 ——
// 设置账号、密码、邮箱、手机号，之后就能用 账号 / 邮箱 / 手机号 + 密码 登录。
// 邮箱和手机号只是登录名，不做验证码验证（没有短信/邮件通道）。
import { ref, onMounted } from 'vue';
import MemberLayout from './MemberLayout.vue';
import { call } from '../../api.js';
import { toast } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import { loadMemberMe } from './store.js';

const me = ref(null);
const account = ref('');
const email = ref('');
const phone = ref('');
const pw = ref('');
const pw2 = ref('');
const oldPw = ref('');
const busy = ref(false);

function fill(d) {
  me.value = d;
  account.value = d.account || '';
  email.value = d.email || '';
  phone.value = d.phone || '';
}

onMounted(async () => {
  try { fill(await call('/pointshub/me', { member: true })); } catch (e) { /* 未登录会被路由守卫带走 */ }
});

async function save() {
  if (busy.value) return;
  if (pw.value && pw.value.length < 8) return toast('密码至少 8 位');
  if (pw.value && pw.value !== pw2.value) return toast('两次输入的密码不一致');
  busy.value = true;
  try {
    const body = { account: account.value.trim(), email: email.value.trim(), phone: phone.value.trim() };
    if (pw.value) {
      body.password = pw.value;
      if (oldPw.value) body.old_password = oldPw.value;
    }
    const d = await call('/pointshub/me/account', { method: 'PUT', body, member: true });
    fill(d);
    pw.value = ''; pw2.value = ''; oldPw.value = '';
    await loadMemberMe();
    toast('已保存');
  } catch (e) { /* call 已提示 */ } finally { busy.value = false; }
}
</script>

<template>
  <MemberLayout>
    <div class="hero slim m-hero">
      <div class="hrow">
        <div><div class="hname">账号设置</div><div class="hsub">设置后可用账号 / 邮箱 / 手机号登录</div></div>
        <router-link class="havatar" to="/m"><Icon name="back" /></router-link>
      </div>
    </div>

    <div class="pad">
      <div class="card" style="padding:14px 16px">
        <p v-if="me && !me.has_password" class="fnos-tip" style="margin:0 0 10px">
          你目前是用飞牛账号进入的，还没有设置自己的账号密码。设置账号和密码后，以后也能在登录页用账号登录。
        </p>
        <div class="fld">
          <label>账号</label>
          <input v-model="account" autocomplete="username" placeholder="登录用的账号名，如 zhangsan" />
        </div>
        <div class="fld">
          <label>邮箱（登录名，可选）</label>
          <input v-model="email" autocomplete="email" placeholder="如 zhangsan@example.com" />
        </div>
        <div class="fld">
          <label>手机号（登录名，可选）</label>
          <input v-model="phone" autocomplete="tel" placeholder="如 13800138000" />
        </div>
        <div v-if="me && me.has_password" class="fld">
          <label>原密码（改密码时填）</label>
          <input v-model="oldPw" type="password" autocomplete="current-password" placeholder="原密码" />
        </div>
        <div class="fld">
          <label>{{ me && me.has_password ? '新密码（留空不改）' : '设置密码' }}</label>
          <input v-model="pw" type="password" autocomplete="new-password" placeholder="至少 8 位" />
        </div>
        <div class="fld">
          <label>确认密码</label>
          <input v-model="pw2" type="password" autocomplete="new-password" placeholder="再输入一次" />
        </div>
        <button class="btn pri block" :disabled="busy" @click="save">{{ busy ? '保存中…' : '保存' }}</button>
      </div>
    </div>
    <div style="height:16px"></div>
  </MemberLayout>
</template>

