<script setup>
import { ref, computed, onMounted } from 'vue';
import MemberLayout from './MemberLayout.vue';
import { call } from '../../api.js';
import Icon from '../../components/Icon.vue';
import { info } from './store.js';

const rows = ref([]);
const loading = ref(true);
const tab = ref('all');
const tabs = [['all', '全部'], ['pending', '待发放'], ['approved', '已发放'], ['rejected', '已驳回']];

const counts = computed(() => {
  const c = { all: rows.value.length, pending: 0, approved: 0, rejected: 0 };
  rows.value.forEach((r) => { c[r.status] += 1; });
  return c;
});
const shown = computed(() => (tab.value === 'all' ? rows.value : rows.value.filter((r) => r.status === tab.value)));

onMounted(async () => {
  try {
    const d = await call('/pointshub/me/redemptions?size=50', { member: true });
    rows.value = d.items || [];
  } finally { loading.value = false; }
});

const st = {
  pending: { label: '待发放', cls: 'wait' },
  approved: { label: '已发放', cls: 'ok' },
  rejected: { label: '已驳回', cls: 'no' },
};
function fmt(t) { return new Date(t).toLocaleString('zh-CN', { hour12: false, month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }); }
</script>

<template>
  <MemberLayout>
    <div class="hero slim m-hero">
      <div class="hrow">
        <div><div class="hname">我的兑换</div><div class="hsub">共 {{ rows.length }} 条申请 · 发放以管理员确认为准</div></div>
        <router-link class="havatar" to="/m"><Icon name="back" /></router-link>
      </div>
    </div>

    <div class="chips" style="padding-top:14px">
      <button v-for="t in tabs" :key="t[0]" class="chip" :class="{ on: tab === t[0] }" @click="tab = t[0]">
        {{ t[1] }}<span v-if="counts[t[0]]" style="opacity:.7;margin-left:4px">{{ counts[t[0]] }}</span>
      </button>
    </div>

    <div class="pad">
      <div v-if="loading" class="card" style="padding:16px">
        <div v-for="i in 3" :key="i" class="sk" style="height:56px;margin-bottom:10px"></div>
      </div>

      <div v-else-if="!shown.length" class="card empty">
        <span class="mr-ic" style="background:var(--warnbg);color:var(--warn);margin:0 auto 10px"><Icon name="gift" /></span>
        <b>{{ tab === 'all' ? '还没有兑换申请' : '这个状态下没有记录' }}</b>
        <span>去{{ info.terms.reward || '礼品' }}商城挑一件，提交后等管理员发放</span>
        <router-link class="btn pri block" to="/m/shop" style="max-width:220px">去商城看看</router-link>
      </div>

      <template v-else>
        <div v-for="r in shown" :key="r.id" class="card rdcard">
          <div class="rdhead">
            <b>{{ r.reward_name }}</b>
            <span class="pill" :class="st[r.status].cls">{{ st[r.status].label }}</span>
          </div>
          <div class="rdmeta">
            <span>×{{ r.quantity }}</span>
            <span>消耗 <b class="num">{{ r.total_cost }}</b> 分</span>
            <span>{{ fmt(r.created_at) }}</span>
          </div>
          <div v-if="r.applicant_remark" class="rdnote">备注：{{ r.applicant_remark }}</div>
          <div v-if="r.status === 'rejected' && r.decision_remark" class="rdnote bad">驳回原因：{{ r.decision_remark }}</div>
          <div v-if="r.status === 'approved'" class="rdnote ok">
            发放人：{{ r.decided_by_name || '管理员' }} · {{ fmt(r.decided_at) }}
          </div>
        </div>
      </template>
    </div>
    <div style="height:16px"></div>
  </MemberLayout>
</template>
