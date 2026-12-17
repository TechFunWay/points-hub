<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call } from '../../api.js';
import { terms } from '../../terms.js';

const d = ref(null);
const loading = ref(true);
onMounted(async () => {
  try { d.value = await call('/pointshub/admin/overview', { admin: true }); }
  catch (e) { d.value = null; }
  finally { loading.value = false; }
});

const kpis = computed(() => {
  const x = d.value || {};
  const t = terms.value;
  return [
    { t: t.member + '总数', v: x.members || 0, d: `在职 ${x.active_members || 0} 人`, c: 'var(--b600)', to: '/a/members' },
    { t: '待审核兑换', v: x.pending || 0, d: x.pending ? '需尽快处理' : '暂无待办', c: 'var(--warn)', warn: !!x.pending, to: '/a/audit' },
  { t: '上架' + t.reward, v: x.rewards || 0, d: '实物 / 券码 / 权益', c: 'var(--ok)', to: '/a/gifts' },
    { t: '今日流水', v: x.today_count || 0, d: `+${x.today_plus || 0} / -${x.today_minus || 0} 分`, c: 'var(--bad)', to: '/a/points' },
  ];
});

const trend = computed(() => (d.value && d.value.trend) || []);
const trendMax = computed(() => Math.max(1, ...trend.value.flatMap((t) => [t.plus, t.minus])));
const weekPlus = computed(() => trend.value.reduce((s, t) => s + t.plus, 0));
const weekMinus = computed(() => trend.value.reduce((s, t) => s + t.minus, 0));
function barH(v) { return Math.max(2, Math.round((v / trendMax.value) * 100)) + '%'; }

const mix = computed(() => {
  const m = (d.value && d.value.mix) || { reward: 0, penalty: 0, redeem: 0 };
  const total = m.reward + m.penalty + m.redeem;
  const C = 2 * Math.PI * 58;
  let offset = 0;
  const segs = [
    { key: 'reward', label: '奖励加分', value: m.reward, color: 'var(--ok)' },
    { key: 'penalty', label: '处罚扣分', value: m.penalty, color: 'var(--bad)' },
    { key: 'redeem', label: '兑换消耗', value: m.redeem, color: 'var(--b600)' },
  ].map((s) => {
    const len = total ? (s.value / total) * C : 0;
    const seg = { ...s, len, offset, pct: total ? Math.round((s.value / total) * 100) : 0 };
    offset += len;
    return seg;
  });
  return { total, segs, C };
});

const groups = computed(() => (d.value && d.value.groups) || []);
const groupMax = computed(() => Math.max(1, ...groups.value.map((g) => Math.abs(g.balance))));
function groupW(v) { return Math.max(4, Math.round((Math.abs(v) / groupMax.value) * 100)) + '%'; }

const rs = computed(() => (d.value && d.value.redeem_stats) || { pending: 0, approved: 0, rejected: 0 });
const rsTotal = computed(() => rs.value.pending + rs.value.approved + rs.value.rejected);
const rsItems = computed(() => [
  { label: '待审核', value: rs.value.pending, color: 'var(--warn)' },
  { label: '已发放', value: rs.value.approved, color: 'var(--ok)' },
  { label: '已驳回', value: rs.value.rejected, color: 'var(--bad)' },
]);
function rsW(v) { return rsTotal.value ? (v / rsTotal.value) * 100 + '%' : '0%'; }
</script>

<template>
  <Shell>
    <div class="kpis">
      <router-link class="kpi" v-for="x in kpis" :key="x.t" :to="x.to" :style="'--kc:' + x.c">
        <div class="kt">{{ x.t }}</div><div class="kv">{{ x.v }}</div><div class="kd" :class="{ warn: x.warn }">{{ x.d }}</div>
        <span class="kgo" aria-hidden="true">›</span>
      </router-link>
    </div>

    <div v-if="loading" class="pane" style="padding:24px;text-align:center;color:var(--muted);font-size:calc(12px * var(--font-scale, 1))">加载统计…</div>

    <template v-else>
      <div class="chart-grid">
        <!-- 近 7 天收支趋势 -->
        <div class="pane chartcard">
          <div class="pane-h">
            <h3>近 7 天{{ terms.points }}收支</h3>
            <span class="chart-legend"><i class="lg p"></i>获得 <b class="num">{{ weekPlus }}</b><i class="lg n"></i>支出 <b class="num">{{ weekMinus }}</b><em>单日峰值 {{ trendMax }}</em></span>
          </div>
          <div class="trend">
            <div v-for="t in trend" :key="t.label" class="tcol">
              <div class="tbars">
                <span class="tb p" :style="{ height: barH(t.plus) }" :title="t.label + ' 加分 ' + t.plus"></span>
                <span class="tb n" :style="{ height: barH(t.minus) }" :title="t.label + ' 扣分 ' + t.minus"></span>
              </div>
              <span class="tlabel">{{ t.label }}</span>
            </div>
          </div>
        </div>

        <!-- 积分构成 -->
        <div class="pane chartcard">
          <div class="pane-h"><h3>{{ terms.points }}构成</h3><span class="kbadge">累计</span></div>
          <div class="donut-wrap">
            <svg viewBox="0 0 160 160" class="donut">
              <circle cx="80" cy="80" r="58" fill="none" stroke="var(--line2)" stroke-width="18" />
              <circle v-for="s in mix.segs" :key="s.key" cx="80" cy="80" r="58" fill="none"
                :stroke="s.color" stroke-width="18" stroke-linecap="butt"
                :stroke-dasharray="s.len + ' ' + (mix.C - s.len)" :stroke-dashoffset="-s.offset"
                transform="rotate(-90 80 80)" />
            </svg>
            <div class="donut-center"><b class="num">{{ mix.total }}</b><span>累计{{ terms.points }}</span></div>
          </div>
          <div class="legend">
            <div v-for="s in mix.segs" :key="s.key" class="lgrow">
              <i :style="'background:' + s.color"></i><span>{{ s.label }}</span>
              <b class="num">{{ s.value }}</b><em>{{ s.pct }}%</em>
            </div>
          </div>
        </div>
      </div>

      <div class="chart-grid two">
        <!-- 部门积分分布 -->
        <div class="pane chartcard">
          <div class="pane-h"><h3>{{ terms.group }}{{ terms.points }}分布</h3><span class="kbadge">当前余额</span></div>
          <div class="grouplist">
            <div v-for="g in groups" :key="g.name" class="grow">
              <span class="gname">{{ g.name }}<em>{{ g.members }} 人</em></span>
              <span class="gbar"><i :style="{ width: groupW(g.balance) }"></i></span>
              <b class="num" :style="g.balance < 0 ? 'color:var(--bad)' : ''">{{ g.balance }}</b>
            </div>
            <div v-if="!groups.length" class="empty" style="padding:24px"><b>暂无{{ terms.group }}数据</b></div>
          </div>
        </div>

        <!-- 兑换状态 -->
        <div class="pane chartcard">
          <div class="pane-h"><h3>兑换状态</h3><span class="kbadge">共 {{ rsTotal }} 笔</span></div>
          <div class="rsstats">
            <div v-for="s in rsItems" :key="s.label" class="rsitem">
              <span class="rsdot" :style="'background:' + s.color"></span>
              <span>{{ s.label }}</span>
              <b class="num">{{ s.value }}</b>
            </div>
          </div>
          <div class="rsbar">
            <i v-for="s in rsItems" :key="s.label" :style="{ width: rsW(s.value), background: s.color }"></i>
          </div>
          <div class="rsnote">
            通过率 <b class="num">{{ rsTotal ? Math.round((rs.approved / rsTotal) * 100) : 0 }}%</b> · 待审核 {{ rs.pending }} 笔
          </div>
        </div>
      </div>

      <div class="pane cumcard">
        <div class="cum"><span>累计加分</span><b class="num" style="color:var(--ok)">+{{ mix.segs[0].value }}</b></div>
        <div class="cum"><span>累计扣分</span><b class="num" style="color:var(--bad)">-{{ mix.segs[1].value }}</b></div>
        <div class="cum"><span>兑换消耗</span><b class="num" style="color:var(--b600)">{{ mix.segs[2].value }}</b></div>
        <div class="cum"><span>人均{{ terms.points }}</span><b class="num">{{ d && d.avg_balance ? d.avg_balance : 0 }}</b></div>
      </div>
    </template>
  </Shell>
</template>
