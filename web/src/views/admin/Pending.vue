<script setup>
import { ref } from 'vue';
import { useRouter } from 'vue-router';
import { call, setAdminToken, serverLogout } from '../../api.js';
import { clearAdminProfileCache } from '../../utils/adminProfile.js';
import { clearAdminShellCache } from '../../utils/adminShellCache.js';

const r = useRouter();
const busy = ref(false);

async function retry() {
  if (busy.value) return;
  busy.value = true;
  try {
    await call('/pointshub/admin/overview', { admin: true, quiet: true });
    r.replace('/a/overview');
  } catch (e) { /* 仍无权限时留在本页 */ } finally { busy.value = false; }
}

async function logout() {
  await serverLogout();
  clearAdminProfileCache();
  clearAdminShellCache();
  setAdminToken('');
  r.replace('/a/login');
}
</script>

<template>
  <div class="login-page admin">
    <div class="login-main" style="min-height:100vh;display:flex;align-items:center;justify-content:center;padding:20px">
      <div class="login-card" style="max-width:430px;text-align:center">
        <div class="login-card-h" style="justify-content:center"><b>等待管理员授权</b></div>
        <p class="login-note" style="text-align:left;line-height:1.9">账号已经登录，但目前还没有后台权限。</p>
        <p class="login-note" style="text-align:left;line-height:1.9">请让超级管理员到「管理员权限」里给这个账号勾选权限，然后再点下面的「刷新权限」。</p>
        <button class="btn pri block" type="button" :disabled="busy" @click="retry">{{ busy ? '检查中…' : '刷新权限' }}</button>
        <button class="btn gh block" type="button" style="margin-top:8px" @click="logout">退出登录</button>
      </div>
    </div>
  </div>
</template>
