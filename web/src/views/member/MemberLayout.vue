<script setup>
import { ref, onMounted } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import Icon from '../../components/Icon.vue';
import SupportEntry from '../../components/SupportEntry.vue';
import { call, setMemberToken, serverLogout } from '../../api.js';
import { BRAND_LIST, grad, currentBrand, setBrand, getMode, setMode } from '../../theme.js';
import { info } from './store.js';

const route = useRoute(); const r = useRouter();
const me = ref(null);
const navs = [
  { p: '/m', n: '我的积分', t: '首页', i: 'home' },
  { p: '/m/ledger', n: '积分明细', t: '明细', i: 'list' },
  { p: '/m/shop', n: '礼品商城', t: '商城', i: 'gift' },
  { p: '/m/redemptions', n: '我的兑换', t: '兑换', i: 'trophy' },
  { p: '/m/mine', n: '个人设置', t: '我的', i: 'user' },
];
onMounted(async () => {
  try { me.value = await call('/pointshub/me', { member: true }); } catch (e) {}
  try { info.value = Object.assign({}, info.value, await call('/pointshub/public/template')); } catch (e) {}
});
async function logout() {
  await serverLogout();
  setMemberToken(''); r.replace('/login');
}
</script>
<template>
  <div class="mlayout">
    <aside class="mside">
      <div class="mside-brand"><span class="mside-logo"><Icon name="cube" /></span><b>积分管家</b></div>
      <div class="mside-user" v-if="me">
        <span class="mside-av">{{ me.name ? me.name[0] : '?' }}</span>
        <div style="min-width:0"><b>{{ me.name }}</b><span>{{ me.group_name }} · {{ me.code }}</span></div>
      </div>
      <div class="mside-bal" v-if="me">
        <div class="mside-bal-t">当前可用{{ info.terms.points || '积分' }}</div>
        <div class="mside-bal-v num" :style="me.balance < 0 ? 'color:var(--bad)' : ''">{{ me.balance }}<small>分</small></div>
      </div>
      <nav class="mside-nav">
        <router-link v-for="n in navs" :key="n.p" :to="n.p" class="mside-item" :class="{ on: route.path === n.p }"><Icon :name="n.i" /><span>{{ n.n }}</span></router-link>
      </nav>
      <div class="mside-theme">
        <button v-for="b in BRAND_LIST" :key="b[0]" class="mside-dot" :class="{ on: currentBrand() === b[0] }" :title="b[1]" :style="{ background: grad(b[0]) }" @click="setBrand(b[0])"></button>
      </div>
      <div class="mside-foot">
        <button class="mside-btn" @click="setMode(getMode() === 'dark' ? 'light' : 'dark')"><Icon :name="getMode() === 'dark' ? 'sun' : 'moon'" /><span>{{ getMode() === 'dark' ? '亮色' : '暗色' }}</span></button>
        <button class="mside-btn" @click="logout"><Icon name="logout" /><span>退出</span></button>
      </div>
    </aside>
    <main class="mmain"><SupportEntry scope="member" /><slot /></main>
    <nav class="mtab">
      <router-link v-for="n in navs" :key="n.p" :to="n.p" class="mtab-item" :class="{ on: route.path === n.p }"><Icon :name="n.i" /><span>{{ n.t }}</span></router-link>
    </nav>
  </div>
</template>
