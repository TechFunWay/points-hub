<script setup>
import { onMounted } from 'vue';
import { call } from '../../api.js';
import Icon from '../../components/Icon.vue';
import MemberLayout from './MemberLayout.vue';
import { info, memberMe, recentFlows, loadMemberMe } from './store.js';
const me = memberMe; const flows = recentFlows;
onMounted(async () => {
  loadMemberMe().catch(() => {});
  try {
    const l = await call('/pointshub/me/ledger?size=3', { member: true });
    recentFlows.value = l.items || [];
  } catch (e) { /* 保留上次缓存，接口异常不闪空 */ }
});
function fmt(n) { return n > 0 ? '+' + n : String(n); }
</script>
<template>
  <MemberLayout>
  <template v-if="me">
    <div class="hero m-hero"><div class="hrow"><div><div class="hname">你好，{{ me.name }} 👋</div><div class="hsub">{{ me.group_name }} · 工号 {{ me.code }}</div></div><div class="havatar">{{ me.name[0] }}</div></div>
      <div style="margin-top:20px;display:flex;justify-content:space-between;align-items:flex-end;position:relative;z-index:2"><div style="font-size:calc(11px * var(--font-scale, 1));opacity:.85">连续出勤 · 保持零事故记录</div></div></div>
    <div class="balcard"><div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);font-weight:700">当前可用{{ info.terms.points || '积分' }}</div>
      <div class="big num" :style="me.balance < 0 ? 'color:var(--bad)' : ''">{{ me.balance }}<small>分</small></div>
      <div class="stat3"><div><b class="num" style="color:var(--ok)">+{{ me.balance }}</b><span>当前可用</span></div><div><b class="num">{{ flows.length }}</b><span>最近流水</span></div><div><b class="num">{{ me.group_name }}</b><span>{{ info.terms.group || '分组' }}</span></div></div></div>
    <div class="home-grid">
    <div>
    <div class="sech"><h3>快捷入口</h3></div>
    <div class="pad quick">
      <router-link class="qc" to="/m/ledger"><span class="qi c1"><Icon name="list" /></span><span><b>{{ info.terms.points || '积分' }}明细</b><span>每一笔可追溯</span></span></router-link>
      <router-link class="qc" to="/m/shop"><span class="qi c2"><Icon name="gift" /></span><span><b>兑换商城</b><span>好礼品等你兑</span></span></router-link>
      <router-link class="qc" to="/m/redemptions"><span class="qi c3"><Icon name="trophy" /></span><span><b>我的兑换</b><span>追踪发放进度</span></span></router-link>
      <router-link class="qc" to="/m/code"><span class="qi c4"><Icon name="scan" /></span><span><b>我的二维码</b><span>扫码录分凭证</span></span></router-link>
    </div>
    </div>
    <div>
    <div class="sech"><h3>最近流水</h3><router-link class="more" to="/m/ledger">全部 ›</router-link></div>
    <div class="pad"><div class="card" style="overflow:hidden">
      <div v-for="f in flows" :key="f.id" class="fitem"><span class="fdot" :class="f.category === 'redeem' ? 'ex' : (f.delta >= 0 ? 'in' : 'out')"><Icon :name="f.category === 'redeem' ? 'gift' : (f.delta >= 0 ? 'check' : 'x')" /></span><span class="fmain"><b>{{ f.reason || f.category }}</b><span>{{ f.category }} · {{ new Date(f.occurred_at).toLocaleString('zh-CN', { hour12: false }) }}</span></span><span class="fval num" :class="f.delta >= 0 ? 'p' : 'n'">{{ fmt(f.delta) }}</span></div>
      <div v-if="!flows.length" style="padding:28px;text-align:center;color:var(--muted);font-size:calc(12px * var(--font-scale, 1))">还没有流水记录</div>
    </div></div>
    </div>
    </div>
    <div style="height:16px"></div>
</template>
</MemberLayout>
</template>
