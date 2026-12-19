<script setup>
// 全员积分排行榜：榜单维度、周期、每榜条数、最近动态条数都在「业务配置 → 排行榜」里。
// 页面按配置自动排：左边是榜单（前 N 名），右边是最近动态；按配置的间隔自动刷新。
import { ref, computed, onMounted, onUnmounted } from 'vue';
import Shell from './Shell.vue';
import Icon from '../../components/Icon.vue';
import { call } from '../../api.js';
import { terms } from '../../terms.js';

const data = ref(null);
const loading = ref(true);
const busy = ref(false);
const err = ref('');
const activeKey = ref('');
let timer = 0;

const board = computed(() => (data.value && data.value.board) || null);
const activity = computed(() => (data.value && data.value.activity) || { rows: [], limit: 0 });
const periodLabel = computed(() => (data.value && data.value.period_label) || '');
const periodText = computed(() => {
  const k = data.value && data.value.period;
  if (k === 'year') return '按本年 1 月 1 日至今统计';
  if (k === 'all') return '按全部历史流水统计';
  return '按本月 1 日至今统计';
});
const topN = computed(() => (data.value && data.value.top_n) || 0);
const boardDesc = computed(() => (board.value && (board.value.desc || '')) || '');
const hasBoards = computed(() => !!(data.value && data.value.boards && data.value.boards.length));
const activityEnabled = computed(() => !!(activity.value && activity.value.enabled));

function clearTimer() { if (timer) { clearTimeout(timer); timer = 0; } }
function schedule(sec) {
  clearTimer();
  if (!sec || sec < 1) return;
  timer = window.setTimeout(() => { fetchData(false); }, sec * 1000);
}
async function fetchData(showLoading = false) {
  if (busy.value) return;
  busy.value = true;
  if (showLoading) loading.value = true;
  err.value = '';
  try {
    const q = activeKey.value ? '?board=' + encodeURIComponent(activeKey.value) : '';
    const d = await call('/pointshub/admin/leaderboard' + q, { admin: true, quiet: true });
    data.value = d;
    if (d && d.enabled) {
      if (d.board && d.board.key) activeKey.value = d.board.key;
      else if (d.boards && d.boards.length) activeKey.value = d.boards[0].key;
      schedule(d.refresh_seconds || 0);
    } else {
      clearTimer();
    }
  } catch (e) {
    err.value = (e && e.message) || '排行榜加载失败';
    schedule(30);
  } finally { busy.value = false; loading.value = false; }
}
function switchBoard(k) {
  if (activeKey.value === k) return;
  activeKey.value = k;
  fetchData(false);
}
function typeLabel(t) { return t === 'plus' ? '加分' : t === 'minus' ? '扣分' : '兑换'; }
function fmt(t) {
  if (!t) return '';
  const d = new Date(t);
  const p = (n) => String(n).padStart(2, '0');
  return p(d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
}
onMounted(() => fetchData(true));
onUnmounted(clearTimer);
</script>

<template>
  <Shell>
    <div class="pane lb-pane">
      <div class="pane-h">
        <h3>全员{{ terms.points }}排行榜</h3>
        <div class="pills lb-pills">
          <span class="lb-meta" v-if="data && data.enabled">{{ periodLabel }} · 每榜前 {{ topN }} 名</span>
          <button class="btn gh sm" type="button" :disabled="busy" @click="fetchData(true)">刷新</button>
        </div>
      </div>

      <div v-if="loading" class="card lb-state">正在加载排行榜…</div>
      <div v-else-if="err && !data" class="card lb-state" style="color:var(--bad)">{{ err }}</div>
      <div v-else-if="data && !data.enabled" class="card lb-state">
        排行榜未启用。请到「业务配置 → 排行榜」开启「启用积分排行榜」。
      </div>
      <template v-else-if="data && data.enabled">
        <div v-if="!hasBoards" class="card lb-state">没有配置要显示的榜单。请到「业务配置 → 排行榜 → 显示的榜单」勾选要看的榜。</div>
        <template v-else>
          <div class="lb-chips">
            <button v-for="b in data.boards" :key="b.key" type="button" class="lb-chip" :class="{ on: activeKey === b.key }" @click="switchBoard(b.key)">
              {{ b.name }}
            </button>
          </div>

          <div class="lb-grid">
            <!-- 左：榜单 -->
            <section class="lb-board card">
              <div class="lb-head">
                <div>
                  <h4>{{ board ? board.name : '' }}</h4>
                  <p>{{ boardDesc }}<template v-if="board && board.key !== 'balance'"> · {{ periodText }}</template></p>
                </div>
                <span class="lb-flag">{{ board && board.key === 'balance' ? '当前' : periodLabel }}</span>
              </div>
              <div class="lb-rows">
                <div v-for="r in (board ? board.rows : [])" :key="r.member_id" class="lb-row" :class="{ top: r.rank <= 3 }">
                  <span class="lb-rank" :class="'rk' + r.rank">{{ r.rank }}</span>
                  <span class="lb-av">{{ (r.name || '?').slice(0, 1) }}</span>
                  <span class="lb-who"><b>{{ r.name }}</b><span>{{ r.code }} · {{ r.group_name || '未分组' }}</span></span>
                  <span class="lb-val num">{{ r.value }}<i>分</i></span>
                </div>
                <div v-if="!board || !board.rows.length" class="lb-empty">这个榜单暂无数据</div>
              </div>
              <div class="lb-foot">共 {{ board ? board.rows.length : 0 }} 条 · 最新数据 {{ data.generated_at }}</div>
            </section>

            <!-- 右：最近动态 -->
            <section v-if="activityEnabled" class="lb-feed">
              <div class="lb-feed-h">
                <h4>最近动态</h4>
                <span>最近 {{ activity.limit }} 条</span>
              </div>
              <div class="lb-feed-list">
                <div v-for="a in activity.rows" :key="a.id" class="lb-act">
                  <span class="lb-dot" :class="'t-' + a.type"></span>
                  <div class="lb-act-main">
                    <div class="lb-act-line">
                      <b>{{ a.member_name }}</b>
                      <span class="lb-kind" :class="'t-' + a.type">{{ typeLabel(a.type) }}</span>
                    </div>
                    <div class="lb-act-sub">{{ a.reason || a.category }} · {{ fmt(a.occurred_at) }}</div>
                  </div>
                  <b class="lb-delta num" :class="'t-' + a.type">{{ a.delta > 0 ? '+' : '' }}{{ a.delta }}</b>
                </div>
                <div v-if="!activity.rows.length" class="lb-empty">暂无动态</div>
              </div>
            </section>
            <section v-else class="lb-feed lb-feed-off">
              <div class="lb-feed-h"><h4>最近动态</h4></div>
              <div class="lb-empty">最近动态已关闭（业务配置 → 排行榜 → 最近动态条数为 0）</div>
            </section>
          </div>

          <div class="lb-note">
            <Icon name="gear" />
            <span>显示的榜单、统计周期、每榜条数、是否含兑换流水、最近动态条数与自动刷新间隔，都可以在「业务配置 → 排行榜」里改。</span>
            <router-link class="lb-cfg" to="/a/config">去业务配置 ›</router-link>
          </div>
        </template>
      </template>
    </div>
  </Shell>
</template>

<style scoped>
.lb-pane { display: flex; flex-direction: column; gap: 12px; }
.lb-pills { align-items: center; gap: 8px; }
.lb-meta { font-size: calc(11.5px * var(--font-scale, 1)); color: var(--ink2); font-weight: 700; }
.lb-state { padding: 22px 18px; color: var(--muted); font-size: calc(12.5px * var(--font-scale, 1)); }

.lb-chips { display: flex; gap: 6px; flex-wrap: wrap; }
.lb-chip { border: 1px solid var(--line); background: var(--card); color: var(--ink2); border-radius: 999px; padding: 7px 14px; font-size: calc(12px * var(--font-scale, 1)); font-weight: 700; }
.lb-chip.on { border-color: var(--b600); background: var(--b600); color: #fff; }

.lb-grid { display: grid; grid-template-columns: minmax(0, 1.15fr) minmax(0, .85fr); gap: 12px; align-items: start; }
@media (max-width: 1000px) { .lb-grid { grid-template-columns: 1fr; } }

.lb-board { padding: 14px 16px 10px; }
.lb-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 8px; padding-bottom: 10px; border-bottom: 1px solid var(--line); }
.lb-head h4 { font-size: calc(15px * var(--font-scale, 1)); font-weight: 800; }
.lb-head p { margin: 3px 0 0; font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); line-height: 1.5; }
.lb-flag { flex: none; padding: 3px 9px; border-radius: 999px; font-size: calc(10px * var(--font-scale, 1)); font-weight: 800; color: var(--b600); background: var(--b50); }
.lb-rows { display: flex; flex-direction: column; }
.lb-row { display: flex; align-items: center; gap: 9px; padding: 8px 4px; border-bottom: 1px solid var(--line2); }
.lb-row.top { background: color-mix(in srgb, var(--b500) 6%, transparent); border-radius: 9px; }
.lb-rank { flex: none; width: 26px; height: 26px; border-radius: 8px; display: grid; place-items: center; font-weight: 800; font-size: calc(12px * var(--font-scale, 1)); color: var(--muted); background: var(--card2); }
.lb-rank.rk1 { background: #f3c846; color: #453300; }
.lb-rank.rk2 { background: #c7d0dd; color: #28313f; }
.lb-rank.rk3 { background: #d99a63; color: #40230a; }
.lb-av { flex: none; width: 30px; height: 30px; border-radius: 9px; display: grid; place-items: center; background: var(--b50); color: var(--b600); font-weight: 800; font-size: calc(12px * var(--font-scale, 1)); }
.lb-who { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.lb-who b { font-size: calc(12.5px * var(--font-scale, 1)); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.lb-who span { font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.lb-val { flex: none; font-size: calc(15px * var(--font-scale, 1)); font-weight: 800; color: var(--b600); }
.lb-val i { font-style: normal; font-size: calc(10px * var(--font-scale, 1)); color: var(--muted); font-weight: 700; margin-left: 2px; }
.lb-empty { text-align: center; padding: 22px 10px; color: var(--muted); font-size: calc(12px * var(--font-scale, 1)); }
.lb-foot { padding-top: 8px; font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); }

/* 右侧动态：与左侧榜单刻意做成两种视觉——有纵线的时间流、彩色小标签 */
.lb-feed { padding: 14px 14px 8px; background: var(--card2); border: 1px solid var(--line); border-radius: var(--r-card); }
.lb-feed-h { display: flex; align-items: baseline; justify-content: space-between; padding: 0 2px 8px; border-bottom: 1px solid var(--line); }
.lb-feed-h h4 { font-size: calc(14px * var(--font-scale, 1)); font-weight: 800; }
.lb-feed-h span { font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); }
.lb-feed-list { position: relative; margin-top: 2px; }
.lb-act { display: flex; align-items: flex-start; gap: 8px; padding: 8px 2px; border-bottom: 1px dashed var(--line); }
.lb-act:last-child { border-bottom: none; }
.lb-dot { flex: none; width: 8px; height: 8px; border-radius: 50%; margin-top: 5px; }
.lb-dot.t-plus { background: var(--ok); }
.lb-dot.t-minus { background: var(--bad); }
.lb-dot.t-redeem { background: var(--b600); }
.lb-act-main { flex: 1; min-width: 0; }
.lb-act-line { display: flex; align-items: center; gap: 5px; }
.lb-act-line b { font-size: calc(12px * var(--font-scale, 1)); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lb-kind { flex: none; font-size: calc(9.5px * var(--font-scale, 1)); padding: 1px 5px; border-radius: 5px; font-weight: 800; color: #fff; }
.lb-kind.t-plus { background: var(--ok); }
.lb-kind.t-minus { background: var(--bad); }
.lb-kind.t-redeem { background: var(--b600); }
.lb-act-sub { font-size: calc(10px * var(--font-scale, 1)); color: var(--muted); margin-top: 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lb-delta { flex: none; font-size: calc(12.5px * var(--font-scale, 1)); font-weight: 800; }
.lb-delta.t-plus { color: var(--ok); }
.lb-delta.t-minus { color: var(--bad); }
.lb-delta.t-redeem { color: var(--b600); }
.lb-feed-off { opacity: .85; }

.lb-note { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; padding: 2px 2px 0; font-size: calc(11px * var(--font-scale, 1)); color: var(--muted); line-height: 1.6; }
.lb-note .ic { width: 14px; height: 14px; }
.lb-cfg { color: var(--b600); font-weight: 700; }
</style>
