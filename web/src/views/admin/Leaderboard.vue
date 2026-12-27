<script setup>
// 全员积分排行榜：榜单维度、周期、每榜条数、最近动态条数都在「业务配置 → 排行榜」里。
// 页面支持按开始/结束日期查询任意时间段（不选则沿用业务配置的统计周期），按配置的间隔自动刷新。
import { ref, computed, onMounted, onUnmounted } from 'vue';
import Shell from './Shell.vue';
import Icon from '../../components/Icon.vue';
import { call } from '../../api.js';
import { terms } from '../../terms.js';
import { toast, toastError, copyText as copyToClipboard, selectNodeText } from '../../ui.js';

const data = ref(null);
const loading = ref(true);
const busy = ref(false);
const err = ref('');
const activeKey = ref('');
const fromDate = ref('');
const toDate = ref('');
const appliedFrom = ref('');
const appliedTo = ref('');
const me = ref(null);
// 底部说明与「去业务配置」链接只给有业务配置权限的人看（超管或持有 config.edit）。
const canEditConfig = computed(() => {
  const m = me.value;
  if (!m) return false;
  if (m.role === 'super') return true;
  const ps = m.perms || [];
  return ps.includes('*') || ps.includes('config.edit');
});
let timer = 0;

// 大屏展示：从后台获取固定大屏链接，供电视/大屏浏览器全屏打开；大屏内容沿用排行榜业务配置。
const bigScreen = ref(null);
const bigScreenBusy = ref(false);
const bigLinkEl = ref(null);
const bigTemplates = [
  { key: 'classic', name: '星蓝经典', desc: '深蓝经典：顶部三榜 + 底部两榜 + 右侧动态' },
  { key: 'gold', name: '黑金荣耀', desc: '黑金质感：榜首焦点大榜 + 下方四宫格 + 右侧动态' },
  { key: 'aurora', name: '极光矩阵', desc: '紫青极光：双列等宽矩阵 + 右侧动态' },
  { key: 'paper', name: '云白简报', desc: '浅色高对比：左侧动态 + 右侧榜单' },
  { key: 'wall', name: '数据墙', desc: '多列并排 + 紧凑行，适合时间段内数据很多时一屏看更多' },
];
const bigTemplate = ref('classic');
const bigTemplateDesc = computed(() => (bigTemplates.find(t => t.key === bigTemplate.value) || bigTemplates[0]).desc);
async function openBigScreen() {
  if (bigScreenBusy.value) return;
  bigScreenBusy.value = true;
  try {
    const d = await call('/pointshub/admin/bigscreen-link', { admin: true });
    bigScreen.value = d;
    bigTemplate.value = d && d.template ? d.template : 'classic';
  } catch (e) { /* toast 已提示 */ } finally { bigScreenBusy.value = false; }
}
// 选择模板后重新向后台取链接：链接里会带上 template 参数，令牌不变，已打开的令牌不会失效。
async function pickBigTemplate(key) {
  if (!bigScreen.value || bigScreenBusy.value) return;
  const url = bigScreen.value.url || '';
  if (bigTemplate.value === key && url.indexOf('template=') >= 0) return;
  bigScreenBusy.value = true;
  try {
    const d = await call('/pointshub/admin/bigscreen-link?template=' + encodeURIComponent(key), { admin: true });
    bigScreen.value = d;
    bigTemplate.value = d && d.template ? d.template : key;
  } catch (e) { /* toast 已提示 */ } finally { bigScreenBusy.value = false; }
}
async function copyBigLink() {
  if (!bigScreen.value) return;
  if (await copyToClipboard(bigScreen.value.url)) { toast('大屏链接已复制'); return; }
  if (selectNodeText(bigLinkEl.value)) toast('已自动选中，请手动复制');
  else toastError('复制失败，请长按手动选择链接');
}
function openBigWindow() {
  if (bigScreen.value && bigScreen.value.url) window.open(bigScreen.value.url, '_blank', 'noopener');
}

const board = computed(() => (data.value && data.value.board) || null);
const activity = computed(() => (data.value && data.value.activity) || { rows: [], limit: 0 });
const periodLabel = computed(() => (data.value && data.value.period_label) || '');
const periodText = computed(() => {
  const k = data.value && data.value.period;
  if (k === 'custom') return '按所选时间段统计';
  if (k === 'year') return '按本年 1 月 1 日至今统计';
  if (k === 'all') return '按全部历史流水统计';
  return '按本月 1 日至今统计';
});
const rangeActive = computed(() => !!(data.value && data.value.range_active));
const rangeText = computed(() => {
  const f = appliedFrom.value;
  const t = appliedTo.value;
  if (f && t) return f + ' 至 ' + t;
  if (f) return f + ' 起';
  if (t) return '截至 ' + t;
  return '';
});
const topN = computed(() => (data.value && data.value.top_n) || 0);
const boardDesc = computed(() => (board.value && (board.value.desc || '')) || '');
const hasBoards = computed(() => !!(data.value && data.value.boards && data.value.boards.length));
const activityEnabled = computed(() => !!(activity.value && activity.value.enabled));

function shortDate(v) { return v && v.length === 10 ? v.slice(5) : (v || ''); }
const balanceFlag = computed(() => {
  if (data.value && data.value.range_active && data.value.to_date) return '截至 ' + shortDate(data.value.to_date);
  return '当前';
});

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
    const qs = new URLSearchParams();
    if (activeKey.value) qs.set('board', activeKey.value);
    if (appliedFrom.value) qs.set('from', appliedFrom.value);
    if (appliedTo.value) qs.set('to', appliedTo.value);
    const q = qs.toString() ? '?' + qs.toString() : '';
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
function applyRange() {
  if (fromDate.value && toDate.value && fromDate.value > toDate.value) {
    toastError('开始日期不能晚于结束日期，请调整后再查询');
    return;
  }
  appliedFrom.value = fromDate.value;
  appliedTo.value = toDate.value;
  fetchData(false);
}
function resetRange() {
  fromDate.value = '';
  toDate.value = '';
  appliedFrom.value = '';
  appliedTo.value = '';
  fetchData(false);
}
function typeLabel(t) { return t === 'plus' ? '加分' : t === 'minus' ? '扣分' : '兑换'; }
function fmt(t) {
  if (!t) return '';
  const d = new Date(t);
  const p = (n) => String(n).padStart(2, '0');
  return p(d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
}
async function fetchMe() {
  try { me.value = await call('/pointshub/admin/profile', { admin: true, quiet: true }); } catch (e) { me.value = null; }
}
onMounted(() => { fetchMe(); fetchData(true); });
onUnmounted(clearTimer);
</script>

<template>
  <Shell>
    <div class="pane lb-pane">
      <div class="pane-h">
        <h3>全员{{ terms.points }}排行榜</h3>
        <div class="pills lb-pills">
          <span class="lb-meta" v-if="data && data.enabled">{{ periodLabel }} · 每榜前 {{ topN }} 名</span>
          <button class="btn gh sm" type="button" :disabled="bigScreenBusy" @click="openBigScreen">{{ bigScreenBusy ? '获取中…' : '大屏展示' }}</button>
          <button class="btn gh sm" type="button" :disabled="busy" @click="fetchData(true)">刷新</button>
        </div>
      </div>

      <div v-if="loading" class="card lb-state">正在加载排行榜…</div>
      <div v-else-if="err && !data" class="card lb-state" style="color:var(--bad)">{{ err }}</div>
      <div v-else-if="data && !data.enabled" class="card lb-state">
        排行榜未启用。请到「业务配置 → 排行榜」开启「启用积分排行榜」。
      </div>
      <template v-else-if="data && data.enabled">
        <div class="lb-range" role="search" aria-label="按时间段查询排行榜">
          <div class="lb-range-fields">
            <label class="lb-df"><span>开始日期</span><input v-model="fromDate" type="date" :max="toDate || undefined" aria-label="开始日期" /></label>
            <span class="lb-range-sep">至</span>
            <label class="lb-df"><span>结束日期</span><input v-model="toDate" type="date" :min="fromDate || undefined" aria-label="结束日期" /></label>
          </div>
          <div class="lb-range-acts">
            <button class="btn pri sm" type="button" :disabled="busy" @click="applyRange">{{ busy ? '查询中…' : '查询' }}</button>
            <button v-if="fromDate || toDate || appliedFrom || appliedTo" class="btn gh sm" type="button" :disabled="busy" @click="resetRange">清除</button>
          </div>
          <span v-if="rangeActive" class="lb-range-tip">按所选时间段统计：{{ rangeText }}（未选时按业务配置周期）</span>
        </div>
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
                <span class="lb-flag" :title="board && board.key === 'balance' ? balanceFlag : periodLabel">{{ board && board.key === 'balance' ? balanceFlag : periodLabel }}</span>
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

          <div v-if="canEditConfig" class="lb-note">
            <Icon name="gear" />
            <span>显示的榜单、默认统计周期、每榜条数、是否含兑换流水、最近动态条数与自动刷新间隔，都可以在「业务配置 → 排行榜」里改；本页上方的开始/结束日期可按任意时间段查询。</span>
            <router-link class="lb-cfg" to="/a/config">去业务配置 ›</router-link>
          </div>
        </template>
      </template>

      <!-- 大屏展示链接弹窗：只点关闭/复制/打开，不绑定遮罩点击关闭，避免选择链接时误关 -->
      <div v-if="bigScreen" class="mask">
        <div class="sheet bs-link-sheet" role="dialog" aria-modal="true">
          <div class="grab" />
          <h3 style="font-weight:800">排行榜大屏展示</h3>
          <p class="bs-link-desc">在电视或大屏浏览器中打开下面链接，可全屏展示排行榜；显示的榜单、默认统计周期、每榜条数、最近动态与自动刷新间隔跟随「业务配置 → 排行榜」的配置，大屏页面上也可选择开始/结束日期按时间段查看。</p>
          <div class="bs-tpl-row">
            <span class="bs-tpl-name">大屏模板</span>
            <div class="bs-tpl-choices" role="group" aria-label="选择大屏模板">
              <button
                v-for="t in bigTemplates"
                :key="t.key"
                type="button"
                class="bs-tpl-choice"
                :class="{ active: bigTemplate === t.key }"
                :aria-pressed="bigTemplate === t.key"
                :disabled="bigScreenBusy"
                @click="pickBigTemplate(t.key)"
              >{{ t.name }}</button>
            </div>
          </div>
          <p class="bs-tpl-tip">{{ bigTemplateDesc }}。复制的链接会固定该模板，大屏页面上也可随时切换。</p>
          <div ref="bigLinkEl" class="bs-link-text">{{ bigScreen.url }}</div>
          <div class="bs-link-actions">
            <button class="btn pri block" type="button" @click="copyBigLink">复制链接</button>
            <button class="btn gh block" type="button" @click="openBigWindow">新窗口打开</button>
          </div>
          <button class="btn gh block" style="margin-top:8px" type="button" @click="bigScreen = null">关闭</button>
        </div>
      </div>
    </div>
  </Shell>
</template>

<style scoped>
.lb-pane { display: flex; flex-direction: column; gap: 14px; }
.lb-pills { align-items: center; gap: 8px; }
.lb-meta { font-size: calc(11.5px * var(--font-scale, 1)); color: var(--ink2); font-weight: 700; }
.lb-state { margin: 0 18px; padding: 22px 18px; color: var(--muted); font-size: calc(12.5px * var(--font-scale, 1)); }
.lb-range { display: flex; align-items: center; flex-wrap: wrap; gap: 10px 12px; padding: 0 18px; }
.lb-range-fields { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.lb-df { display: inline-flex; align-items: center; gap: 6px; font-size: calc(11.5px * var(--font-scale, 1)); color: var(--ink2); font-weight: 700; }
.lb-df input { height: 32px; width: 136px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); color: var(--ink); padding: 0 8px; font-size: calc(12px * var(--font-scale, 1)); }
.lb-range-sep { color: var(--muted); font-size: calc(11.5px * var(--font-scale, 1)); }
.lb-range-acts { display: flex; align-items: center; gap: 6px; }
.lb-range-tip { font-size: calc(11px * var(--font-scale, 1)); color: var(--muted); line-height: 1.5; }

.lb-chips { display: flex; gap: 8px; flex-wrap: wrap; padding: 0 18px; }
.lb-chip { border: 1px solid var(--line); background: var(--card); color: var(--ink2); border-radius: 999px; padding: 7px 14px; font-size: calc(12px * var(--font-scale, 1)); font-weight: 700; }
.lb-chip.on { border-color: var(--b600); background: var(--b600); color: #fff; }

.lb-grid { display: grid; grid-template-columns: minmax(0, 1.15fr) minmax(0, .85fr); gap: 14px; align-items: start; padding: 0 18px; }
@media (max-width: 1000px) { .lb-grid { grid-template-columns: 1fr; } }
@media (max-width: 767px) {
  .lb-state { margin: 0 12px; }
  .lb-range { padding-left: 12px; padding-right: 12px; gap: 8px; }
  .lb-range-fields { width: 100%; flex-wrap: nowrap; gap: 6px; }
  .lb-df { flex: 1; min-width: 0; gap: 4px; }
  .lb-df span { flex: none; }
  .lb-df input { flex: 1; min-width: 0; width: auto; height: 34px; }
  .lb-chips, .lb-grid { padding-left: 12px; padding-right: 12px; }
  .lb-note { padding: 4px 12px 2px; }
  .lb-board { padding: 14px 14px 10px; }
  .lb-feed { padding: 14px 14px 8px; }
}

.lb-board { padding: 16px 18px 12px; }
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
.lb-feed { padding: 16px 16px 10px; background: var(--card2); border: 1px solid var(--line); border-radius: var(--r-card); }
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

.lb-note { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; padding: 4px 18px 2px; font-size: calc(11px * var(--font-scale, 1)); color: var(--muted); line-height: 1.6; }
.lb-note .ic { width: 14px; height: 14px; }
.lb-cfg { color: var(--b600); font-weight: 700; }

.bs-link-desc { margin: 8px 0 12px; font-size: calc(12px * var(--font-scale, 1)); color: var(--ink2); line-height: 1.65; }
.bs-link-text { padding: 10px 12px; border-radius: 10px; border: 1px solid var(--line); background: var(--card2); color: var(--ink); font-size: calc(12px * var(--font-scale, 1)); line-height: 1.65; word-break: break-all; user-select: all; -webkit-user-select: all; }
.bs-tpl-row { display: flex; align-items: flex-start; gap: 8px; margin-bottom: 6px; }
.bs-tpl-name { flex: none; padding-top: 6px; font-size: calc(11.5px * var(--font-scale, 1)); font-weight: 800; color: var(--ink2); }
.bs-tpl-choices { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; gap: 6px; }
.bs-tpl-choice { height: 30px; padding: 0 11px; border-radius: 999px; border: 1px solid var(--line); background: var(--card); color: var(--ink2); font-size: calc(11.5px * var(--font-scale, 1)); font-weight: 700; cursor: pointer; white-space: nowrap; }
.bs-tpl-choice:hover { border-color: var(--b600); color: var(--ink); }
.bs-tpl-choice.active { border-color: var(--b600); background: var(--b600); color: #fff; font-weight: 800; }
.bs-tpl-choice:disabled { opacity: .6; cursor: not-allowed; }
.bs-tpl-tip { margin: 0 0 10px; font-size: calc(11px * var(--font-scale, 1)); line-height: 1.55; color: var(--muted); }
.bs-link-actions { display: flex; gap: 8px; margin-top: 12px; }
</style>
