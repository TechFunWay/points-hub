<script setup>
import { onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import Icon from '../../components/Icon.vue';
import { call, setMemberToken, serverLogout } from '../../api.js';
import { currentMode, setMode } from '../../theme.js';
import { info, memberMe, loadMemberMe } from './store.js';
import { siteName, applySiteName } from '../../site.js';

const route = useRoute(); const r = useRouter();
const mainEl = ref(null);
const me = memberMe;
const navs = [
  { p: '/m', n: '我的积分', t: '首页', i: 'home' },
  { p: '/m/ledger', n: '积分明细', t: '明细', i: 'list' },
  { p: '/m/shop', n: '兑换商城', t: '兑换商城', i: 'gift' },
  { p: '/m/redemptions', n: '我的兑换', t: '兑换', i: 'trophy' },
  { p: '/m/mine', n: '个人设置', t: '我的', i: 'user' },
];
watch(() => route.fullPath, () => { if (mainEl.value) mainEl.value.scrollTop = 0; });
onMounted(async () => {
  try { await loadMemberMe(); } catch (e) {}
  try { const t = await call('/pointshub/public/template'); info.value = Object.assign({}, info.value, t); applySiteName(t.site_name); } catch (e) {}
});
async function logout() {
  await serverLogout();
  setMemberToken(''); r.replace('/');
}
</script>
<template>
  <div class="mlayout">
    <aside class="mside">
      <div class="mside-brand"><span class="mside-logo"><Icon name="cube" /></span><b>{{ siteName }}</b></div>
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
      <div class="mside-foot">
        <button class="mside-btn" @click="setMode(currentMode() === 'dark' ? 'light' : 'dark')"><Icon :name="currentMode() === 'dark' ? 'sun' : 'moon'" /><span>{{ currentMode() === 'dark' ? '亮色' : '暗色' }}</span></button>
        <button class="mside-btn" @click="logout"><Icon name="logout" /><span>退出</span></button>
      </div>
    </aside>
    <main ref="mainEl" class="mmain" data-kb-scroll><slot /></main>
    <nav class="mtab">
      <router-link v-for="n in navs" :key="n.p" :to="n.p" class="mtab-item" :class="{ on: route.path === n.p }"><Icon :name="n.i" /><span>{{ n.t }}</span></router-link>
    </nav>
  </div>
</template>
