<script setup>
import { ref, onMounted } from 'vue';
import { call } from '../../api.js';
import Icon from '../../components/Icon.vue';
import MemberLayout from './MemberLayout.vue';
const rows = ref([]); const total = ref(0); const type = ref('all'); const sums = ref({ p: 0, n: 0, bal: 0 });
async function load() {
  const d = await call('/pointshub/me/ledger?size=50' + (type.value === 'all' ? '' : '&type=' + type.value), { member: true });
  rows.value = d.items || []; total.value = d.total || rows.value.length;
  const all = await call('/pointshub/me/ledger?size=100', { member: true });
  let p = 0, n = 0;
  (all.items || []).forEach((f) => { if (f.delta >= 0) p += f.delta; else n += -f.delta; });
  sums.value = { p, n, bal: p - n };
}
onMounted(load);
function pick(t) { type.value = t; load(); }
function fmt(d) { return d > 0 ? '+' + d : String(d); }
</script>
<template>
  <MemberLayout>
    <div class="hero slim m-hero"><div class="hrow"><div><div class="hname">积分明细</div><div class="hsub">每一笔奖惩，清清楚楚 · 共 {{ total }} 条</div></div><router-link class="havatar" to="/m"><Icon name="back" /></router-link></div></div>
    <div style="padding:14px 16px" class="ledger-band"><div class="card stat-band" style="display:flex;padding:12px 4px"><div style="flex:1;text-align:center"><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted);font-weight:700">累计获得</div><b class="num" style="font-size:calc(17px * var(--font-scale, 1));color:var(--ok)">+{{ sums.p }}</b></div><div style="width:1px;background:var(--line2)"></div><div style="flex:1;text-align:center"><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted);font-weight:700">累计扣减</div><b class="num" style="font-size:calc(17px * var(--font-scale, 1));color:var(--bad)">-{{ sums.n }}</b></div><div style="width:1px;background:var(--line2)"></div><div style="flex:1;text-align:center"><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted);font-weight:700">当前余额</div><b class="num" style="font-size:calc(17px * var(--font-scale, 1));color:var(--b600)">{{ sums.bal }}</b></div></div></div>
    <div class="chips"><button class="chip" :class="{ on: type === 'all' }" @click="pick('all')">全部</button><button class="chip" :class="{ on: type === 'reward' }" @click="pick('reward')">奖励加分</button><button class="chip" :class="{ on: type === 'penalty' }" @click="pick('penalty')">处罚扣分</button><button class="chip" :class="{ on: type === 'redeem' }" @click="pick('redeem')">兑换扣减</button></div>
    <div class="pad"><div class="card" style="overflow:hidden">
      <div v-for="f in rows" :key="f.id" class="fitem"><span class="fdot" :class="f.category === 'redeem' ? 'ex' : (f.delta >= 0 ? 'in' : 'out')"><Icon :name="f.category === 'redeem' ? 'gift' : (f.delta >= 0 ? 'check' : 'x')" /></span><span class="fmain"><b>{{ f.reason || f.category }}</b><span>{{ f.category }} · {{ new Date(f.occurred_at).toLocaleString('zh-CN', { hour12: false }) }}</span></span><span class="fval num" :class="f.delta >= 0 ? 'p' : 'n'">{{ fmt(f.delta) }}</span></div>
      <div v-if="!rows.length" style="padding:32px;text-align:center;color:var(--muted);font-size:calc(12px * var(--font-scale, 1))">暂无记录</div>
    </div></div>
    <div style="height:16px"></div>
</MemberLayout>
</template>