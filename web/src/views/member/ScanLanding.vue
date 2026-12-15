<script setup>
import { ref, onMounted } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call, setMemberToken } from '../../api.js';
import Icon from '../../components/Icon.vue';
import { applySiteName } from '../../site.js';
const route = useRoute(); const r = useRouter();
const state = ref('loading'); const msg = ref('正在识别你的身份…'); const name = ref('');
onMounted(async () => {
  const token = String(route.params.token || '');
  if (!token) { state.value = 'fail'; msg.value = '二维码缺少令牌，请重新扫码或联系管理员'; return; }
  // 二维码内容不变；扫到个人码后按「轻入口方式」决定：
  // 只有「个人唯一码」才扫即识别，查询码模式必须回查询页输入查询码，账号密码模式去登录页。
  let credMode = 'query_code';
  let loginMode = 'account_password';
  try {
    const t = await call('/pointshub/public/template');
    applySiteName(t.site_name);
    credMode = t.credential_mode || 'query_code';
    loginMode = t.member_login_mode || 'account_password';
  } catch (e) { /* 配置读取失败按查询码入口继续，回查询页 */ }
  if (credMode !== 'personal_qrcode') {
    state.value = 'fail';
    if (credMode === 'query_code' && loginMode === 'query_code') {
      msg.value = '当前使用查询码，正在前往查询页，请输入本人查询码…';
      setTimeout(() => r.replace('/q'), 800);
    } else {
      msg.value = '当前使用' + (loginMode === 'employee_password' ? '工号密码' : '账号密码') + '登录，正在前往登录页…';
      setTimeout(() => r.replace('/login'), 700);
    }
    return;
  }
  try {
    const d = await call('/pointshub/member/login', { method: 'POST', body: { token }, quiet: true });
    setMemberToken(d.token);
    name.value = (d.member && d.member.name) || '';
    state.value = 'ok';
    msg.value = '识别成功，正在进入…';
    setTimeout(() => r.replace('/m'), 500);
  } catch (e) {
    state.value = 'fail';
    const m = e && e.message ? String(e.message) : '';
    // api 层 401 会抛英文 unauthorized，这里统一给成员看得懂的中文提示。
    msg.value = /unauthorized/i.test(m) || !m ? '二维码无效或成员已停用，请联系管理员重新打印' : m;
  }
});
</script>
<template>
  <div class="wrap login-wrap">
    <div class="lwrap" style="text-align:center">
      <div class="logo" style="margin:0 auto"><Icon name="scan" /></div>
      <div class="lgreet" style="margin-top:16px">扫码查积分</div>
      <div class="lsub">{{ msg }}</div>
      <div v-if="state === 'fail'" style="margin-top:20px;display:flex;gap:8px;justify-content:center">
        <router-link class="btn pri sm" to="/q">手动输入查询码</router-link>
        <router-link class="btn gh sm" to="/login">去账号登录</router-link>
      </div>
    </div>
  </div>
</template>
