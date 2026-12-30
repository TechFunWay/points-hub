<script setup>
import { onMounted } from 'vue';
import { setMemberToken, serverLogout } from '../../api.js';
import Icon from '../../components/Icon.vue';
import MemberLayout from './MemberLayout.vue';
import { loadTheme } from '../../theme.js';
import AppearancePrefs from '../../components/AppearancePrefs.vue';
import { info, memberMe, loadMemberMe, resetMemberCache } from './store.js';
import { currentVersion } from '../../updates.js';
import { useRouter } from 'vue-router';
const r = useRouter();
const me = memberMe;
onMounted(() => { loadMemberMe().catch(() => {}); });
async function logout() {
  // 网关域上成员会话是 Cookie，退出必须让服务端一起清掉。
  await serverLogout();
  resetMemberCache();
  setMemberToken('');
  // 退出后个人偏好立即失效，回到系统默认外观，避免下一位登录者看到上一位的主题。
  await loadTheme(true);
  r.replace('/');
}
</script>
<template>
  <MemberLayout>
    <div class="hero slim m-hero"><div class="hrow"><div><div class="hname">个人中心</div><div class="hsub">{{ info.terms.member || '成员' }} · {{ me ? me.code : '' }}</div></div><div class="havatar">{{ me ? me.name[0] : '' }}</div></div></div>
    <div class="pad" style="margin-top:-10px;position:relative;z-index:3" v-if="me">
      <div class="card stat-cards" style="padding:16px;display:grid;grid-template-columns:1fr 1fr 1fr;gap:8px;text-align:center"><div><b class="num" style="font-size:calc(18px * var(--font-scale, 1));color:var(--b600)">{{ me.balance }}</b><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted)">可用{{ info.terms.points || '积分' }}</div></div><div><b class="num" style="font-size:calc(18px * var(--font-scale, 1))">{{ me.name }}</b><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted)">{{ info.terms.member || '成员' }}</div></div><div><b class="num" style="font-size:calc(14px * var(--font-scale, 1))">{{ me.group_name }}</b><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted)">{{ info.terms.group || '分组' }}</div></div></div>
    </div>
    <div class="pad" style="margin-top:16px"><div class="card" style="overflow:hidden">
      <router-link class="mrow" to="/m/account"><span class="mr-ic" style="background:var(--b50);color:var(--b600)"><Icon name="user" /></span><span class="mr-tx"><b>账号设置</b><span>设置账号、密码、邮箱、手机号，之后可用账号登录</span></span><Icon name="arrow" /></router-link>
      <router-link class="mrow" to="/m/redemptions"><span class="mr-ic" style="background:var(--warnbg);color:var(--warn)"><Icon name="gift" /></span><span class="mr-tx"><b>我的兑换</b><span>查看申请与发放状态</span></span><Icon name="arrow" /></router-link>
      <router-link class="mrow" to="/m/code"><span class="mr-ic" style="background:var(--okbg);color:var(--ok)"><Icon name="scan" /></span><span class="mr-tx"><b>我的二维码与查询码</b><span>出示给管理员扫码录分，查询码本人不可改</span></span><Icon name="arrow" /></router-link>
    </div>
    <div class="card" style="margin-top:12px;padding:14px 16px">
      <AppearancePrefs context="member" />
    </div>
    <div class="card" style="margin-top:12px;overflow:hidden">
      <button class="mrow" @click="logout" style="border-bottom:none"><span class="mr-ic" style="background:var(--badbg);color:var(--bad)"><Icon name="logout" /></span><span class="mr-tx"><b>退出登录</b><span>返回扫码登录页</span></span></button>
    </div></div>
    <div style="text-align:center;font-size:calc(10.5px * var(--font-scale, 1));color:var(--muted);margin:2px 0 6px">积分管家 · {{ currentVersion }}</div>
    <div style="height:16px"></div>
</MemberLayout>
</template>
