<script setup>
import { ref, onMounted } from 'vue';
import { call, setMemberToken, serverLogout } from '../../api.js';
import Icon from '../../components/Icon.vue';
import MemberLayout from './MemberLayout.vue';
import { BRAND_LIST, brandName, setBrand, currentBrand, getMode, setMode } from '../../theme.js';
import { info } from './store.js';
import { currentVersion } from '../../updates.js';
function grad(b) { return { ink: '#4338ca,#6366f1,#8b5cf6', teal: '#115e59,#0d9488,#0891b2', clay: '#7c2d12,#c2410c,#f97316', gold: '#101a33,#1d2c50,#a6821c' }[b] || '#6366f1,#8b5cf6'; }
function desc(b) { return { ink: '靛蓝 · 科技质感', teal: '青碧 · 清爽专注', clay: '暖橙 · 车间热力', gold: '藏青鎏金 · 端庄' }[b] || ''; }
import { useRouter } from 'vue-router';
const r = useRouter();
const me = ref(null);
onMounted(async () => { me.value = await call('/pointshub/me', { member: true }); });
async function logout() {
  // 网关域上成员会话是 Cookie，退出必须让服务端一起清掉。
  await serverLogout();
  setMemberToken(''); r.replace('/login');
}
</script>
<template>
  <MemberLayout>
    <div class="hero slim m-hero"><div class="hrow"><div><div class="hname">个人中心</div><div class="hsub">{{ info.terms.member || '成员' }} · {{ me ? me.code : '' }}</div></div><div class="havatar">{{ me ? me.name[0] : '' }}</div></div></div>
    <div class="pad" style="margin-top:-10px;position:relative;z-index:3" v-if="me">
      <div class="card stat-cards" style="padding:16px;display:grid;grid-template-columns:1fr 1fr 1fr;gap:8px;text-align:center"><div><b class="num" style="font-size:calc(18px * var(--font-scale, 1));color:var(--b600)">{{ me.balance }}</b><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted)">可用{{ info.terms.points || '积分' }}</div></div><div><b class="num" style="font-size:calc(18px * var(--font-scale, 1))">{{ me.name }}</b><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted)">{{ info.terms.member || '成员' }}</div></div><div><b class="num" style="font-size:calc(14px * var(--font-scale, 1))">{{ me.group_name }}</b><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted)">{{ info.terms.group || '分组' }}</div></div></div>
    </div>
    <div class="pad" style="margin-top:16px"><div class="card" style="overflow:hidden">
      <router-link class="mrow" to="/m/redemptions"><span class="mr-ic" style="background:var(--warnbg);color:var(--warn)"><Icon name="gift" /></span><span class="mr-tx"><b>我的兑换</b><span>查看申请与发放状态</span></span><Icon name="arrow" /></router-link>
      <router-link class="mrow" to="/m/code"><span class="mr-ic" style="background:var(--okbg);color:var(--ok)"><Icon name="scan" /></span><span class="mr-tx"><b>我的二维码与查询码</b><span>出示给管理员扫码录分，查询码本人不可改</span></span><Icon name="arrow" /></router-link>
      <div class="mrow" style="cursor:default;border-bottom:none"><span class="mr-ic" style="background:var(--b50);color:var(--b600)"><Icon name="palette" /></span><span class="mr-tx"><b>外观</b><span>暗色 {{ getMode() === 'dark' ? '已开启' : '未开启' }} · 当前主题 {{ brandName(currentBrand()) }}</span></span>
        <button class="btn gh sm" @click="setMode(getMode() === 'dark' ? 'light' : 'dark')">切换</button></div>
    </div>
    <div class="card" style="margin-top:12px;padding:14px 16px"><div style="font-size:calc(12px * var(--font-scale, 1));font-weight:800;margin-bottom:10px">主题色</div>
      <div class="brand-cards" style="display:grid;grid-template-columns:1fr 1fr;gap:8px">
        <button v-for="b in BRAND_LIST" :key="b[0]" class="bcard" :class="{ on: currentBrand() === b[0] }" @click="setBrand(b[0])"><span class="bgrad" :style="'background:linear-gradient(135deg,' + grad(b[0]) + ')'" /><span><b>{{ b[1] }}</b><span>{{ desc(b[0]) }}</span></span></button>
      </div>
    </div>
    <div class="card" style="margin-top:12px;overflow:hidden">
      <div class="mrow" style="cursor:default"><span class="mr-ic" style="background:var(--card2);color:var(--ink2)"><Icon name="sun" /></span><span class="mr-tx"><b>显示模式</b><span>跟随系统时随设备深浅色自动切换</span></span><div style="display:flex;gap:5px"><button v-for="m in [['auto', '自动'], ['light', '亮'], ['dark', '暗']]" :key="m[0]" class="btn sm" :class="getMode() === m[0] ? 'pri' : 'gh'" @click="setMode(m[0])">{{ m[1] }}</button></div></div>
      <button class="mrow" @click="logout" style="border-bottom:none"><span class="mr-ic" style="background:var(--badbg);color:var(--bad)"><Icon name="logout" /></span><span class="mr-tx"><b>退出登录</b><span>返回扫码登录页</span></span></button>
    </div></div>
    <div style="text-align:center;font-size:calc(10.5px * var(--font-scale, 1));color:var(--muted);margin:2px 0 6px">积分管家 · {{ currentVersion }}</div>
    <div style="height:16px"></div>
</MemberLayout>
</template>
