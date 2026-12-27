<script setup>
// 排行榜大屏：独立全屏页面，凭管理后台生成的大屏令牌只读展示，不需要登录。
// 展示哪些榜单、默认统计周期、每榜条数、是否排除兑换、最近动态与刷新间隔沿用「业务配置 → 排行榜」；
// 页面顶部可按开始/结束日期查询任意时间段，不选时沿用业务配置的统计周期。
import { ref, computed, watch, onMounted, onUnmounted } from 'vue';
import { useRoute } from 'vue-router';
import Icon from '../components/Icon.vue';
import AutoScrollList from '../components/AutoScrollList.vue';
import { call } from '../api.js';

const route = useRoute();

// 大屏模板：只切换根节点 data-template 与链接里的 template 参数，同一份数据渲染，切换不重新拉取。
const TEMPLATES = [
  { key: 'classic', name: '星蓝经典', short: '星蓝', desc: '深蓝经典：顶部三榜 + 底部两榜 + 右侧动态' },
  { key: 'gold', name: '黑金荣耀', short: '黑金', desc: '黑金质感：榜首焦点大榜 + 下方四宫格 + 右侧动态' },
  { key: 'aurora', name: '极光矩阵', short: '极光', desc: '紫青极光：双列等宽矩阵 + 右侧动态' },
  { key: 'paper', name: '云白简报', short: '云白', desc: '浅色高对比：左侧动态 + 右侧榜单' },
  { key: 'wall', name: '数据墙', short: '数据墙', desc: '多列并排 + 紧凑行，适合时间段内数据很多时一屏看更多' },
];
const validTemplate = (v) => TEMPLATES.some(t => t.key === v);
const initialTpl = String(route.query.template || '').trim();
const template = ref(validTemplate(initialTpl) ? initialTpl : 'classic');
const templatePicked = ref(validTemplate(initialTpl));

function pickTemplate(key) {
  if (!validTemplate(key)) return;
  template.value = key;
  templatePicked.value = true;
  // 同步写到 hash 路由的 query 上，刷新或复制当前地址仍保留所选模板；不改 token/日期参数。
  try {
    const raw = window.location.hash.replace(/^#/, '');
    const qi = raw.indexOf('?');
    const path = qi >= 0 ? raw.slice(0, qi) : raw;
    const sp = new URLSearchParams(qi >= 0 ? raw.slice(qi + 1) : '');
    sp.set('template', key);
    window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search + '#' + path + '?' + sp.toString());
  } catch (e) { /* 地址栏不可写时忽略，模板仍立即生效 */ }
}

const token = ref(String(route.query.token || '').trim());
const data = ref(null);
const loading = ref(true);
const busy = ref(false);
const err = ref('');
const invalidToken = ref(false);
const now = ref(new Date());
const fullscreen = ref(false);
const rangeFrom = ref(String(route.query.from || '').trim());
const rangeTo = ref(String(route.query.to || '').trim());
const appliedFrom = ref(rangeFrom.value);
const appliedTo = ref(rangeTo.value);
const rangeErr = ref('');
const rangeBusy = ref(false);
let refreshTimer = 0;
let clockTimer = 0;
const prevTitle = document.title;

const siteName = computed(() => (data.value && data.value.site_name) || '积分管家');
const pointsTerm = computed(() => (data.value && data.value.terms && data.value.terms.points) || '积分');
const periodLabel = computed(() => (data.value && data.value.period_label) || '');
const topN = computed(() => (data.value && data.value.top_n) || 0);
const panels = computed(() => (data.value && Array.isArray(data.value.panels) ? data.value.panels : []));
const activity = computed(() => (data.value && data.value.activity) || { enabled: false, limit: 0, rows: [] });
const activityOn = computed(() => !!activity.value.enabled);
const subtitle = computed(() => {
  if (!data.value || !data.value.enabled) return '全员' + pointsTerm.value + '排行榜';
  const parts = [periodLabel.value, '每榜前 ' + topN.value + ' 名'];
  const sec = Number(data.value.refresh_seconds || 0);
  parts.push(sec > 0 ? '每 ' + sec + ' 秒自动刷新' : '自动刷新已关闭');
  return parts.join(' · ');
});
const rangeSummary = computed(() => {
  const f = appliedFrom.value;
  const t = appliedTo.value;
  if (f && t) return '按所选时间段统计：' + f + ' 至 ' + t;
  if (f) return '按所选时间段统计：' + f + ' 起';
  if (t) return '按所选时间段统计：截至 ' + t;
  return '';
});
const generatedTime = computed(() => {
  const t = data.value && data.value.generated_at;
  return t ? String(t).slice(11, 19) : '';
});

const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
const pad = (n) => String(n).padStart(2, '0');
const clockTime = computed(() => pad(now.value.getHours()) + ':' + pad(now.value.getMinutes()) + ':' + pad(now.value.getSeconds()));
const clockDate = computed(() => (now.value.getMonth() + 1) + '月' + now.value.getDate() + '日 ' + WEEKDAYS[now.value.getDay()]);

function typeLabel(t) { return t === 'plus' ? '加分' : t === 'minus' ? '扣分' : '兑换'; }
function fmt(t) {
  if (!t) return '';
  const d = new Date(t);
  if (Number.isNaN(d.getTime())) return String(t);
  return pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes());
}
function shortDate(v) { return v && v.length === 10 ? v.slice(5) : (v || ''); }
function panelFlag(p) {
  if (p.key === 'balance') {
    if (data.value && data.value.range_active && data.value.to_date) return '截至 ' + shortDate(data.value.to_date);
    return '当前';
  }
  return periodLabel.value;
}
function panelFlagTitle(p) {
  if (p.key === 'balance') {
    if (data.value && data.value.range_active && data.value.to_date) return '截至 ' + data.value.to_date + ' 的累计积分';
    return '当前累计可用积分';
  }
  return periodLabel.value;
}
function panelKey(p) {
  return (data.value && data.value.generated_at || '') + '|' + p.key + '|' + (p.rows ? p.rows.length : 0);
}
const feedKey = computed(() => {
  const a = activity.value;
  return (data.value && data.value.generated_at || '') + '|feed|' + (a.rows ? a.rows.length : 0);
});

function clearRefresh() { if (refreshTimer) { clearTimeout(refreshTimer); refreshTimer = 0; } }
function schedule(sec) {
  clearRefresh();
  const s = Number(sec || 0);
  if (!s || s < 1) return;
  refreshTimer = window.setTimeout(() => { fetchData(false); }, s * 1000);
}
function applyTitle() {
  document.title = siteName.value + ' · 全员' + pointsTerm.value + '排行榜';
}
async function fetchData(first = false) {
  if (busy.value) return;
  busy.value = true;
  if (first) loading.value = true;
  try {
    const qs = new URLSearchParams();
    qs.set('token', token.value);
    if (appliedFrom.value) qs.set('from', appliedFrom.value);
    if (appliedTo.value) qs.set('to', appliedTo.value);
    const d = await call('/pointshub/public/bigscreen?' + qs.toString(), { quiet: true });
    data.value = d;
    // 链接未指定模板时跟随业务配置的默认模板；用户已在本页选过模板则不再覆盖。
    if (!templatePicked.value && d && validTemplate(d.template)) template.value = d.template;
    applyTitle();
    err.value = '';
    invalidToken.value = false;
    schedule((d && d.refresh_seconds) || 0);
  } catch (e) {
    const msg = (e && e.message) || '大屏数据加载失败，请检查网络后重试';
    err.value = msg;
    if (msg.indexOf('大屏链接') >= 0) {
      invalidToken.value = true;
      clearRefresh();
    } else if (data.value && data.value.enabled) {
      // 已显示过数据时保留旧数据继续展示，按原刷新间隔或 15 秒后重试；0 表示不自动刷新。
      const sec = Number(data.value.refresh_seconds || 0);
      schedule(sec > 0 ? sec : 0);
    } else {
      schedule(15);
    }
  } finally {
    busy.value = false;
    loading.value = false;
  }
}

async function applyRange() {
  if (rangeBusy.value || busy.value) return;
  if (rangeFrom.value && rangeTo.value && rangeFrom.value > rangeTo.value) {
    rangeErr.value = '开始日期不能晚于结束日期，请调整后再查询';
    return;
  }
  rangeErr.value = '';
  appliedFrom.value = rangeFrom.value;
  appliedTo.value = rangeTo.value;
  rangeBusy.value = true;
  try { await fetchData(false); } finally { rangeBusy.value = false; }
}
async function resetRange() {
  if (rangeBusy.value || busy.value) return;
  rangeFrom.value = '';
  rangeTo.value = '';
  appliedFrom.value = '';
  appliedTo.value = '';
  rangeErr.value = '';
  rangeBusy.value = true;
  try { await fetchData(false); } finally { rangeBusy.value = false; }
}

async function toggleFullscreen() {
  try {
    if (document.fullscreenElement) await document.exitFullscreen();
    else if (document.documentElement.requestFullscreen) await document.documentElement.requestFullscreen();
  } catch (e) { /* 浏览器拒绝全屏时保持当前展示 */ }
}
function onFsChange() { fullscreen.value = !!document.fullscreenElement; }

// 同一标签页内粘贴另一条大屏链接（hash 只变 query）时同步切换模板；清除 template 参数则回到业务默认模板。
watch(() => route.query.template, (val) => {
  const key = String(val || '').trim();
  if (validTemplate(key)) {
    template.value = key;
    templatePicked.value = true;
    return;
  }
  templatePicked.value = false;
  const def = data.value && data.value.template;
  template.value = validTemplate(def) ? def : 'classic';
});
watch(() => route.query.token, (val) => {
  const next = String(val || '').trim();
  if (next === token.value) return;
  token.value = next;
  data.value = null;
  err.value = '';
  invalidToken.value = false;
  fetchData(true);
});

onMounted(() => {
  applyTitle();
  document.addEventListener('fullscreenchange', onFsChange);
  clockTimer = window.setInterval(() => { now.value = new Date(); }, 1000);
  fetchData(true);
});
onUnmounted(() => {
  clearRefresh();
  if (clockTimer) window.clearInterval(clockTimer);
  document.removeEventListener('fullscreenchange', onFsChange);
  if (prevTitle && document.title !== prevTitle) document.title = prevTitle;
});
</script>

<template>
  <div class="bs-page" :data-template="template">
    <div class="bs-bg-grid" aria-hidden="true"></div>
    <header class="bs-head">
      <div class="bs-brand">
        <div class="bs-mark"><Icon name="trophy" /></div>
        <div class="bs-heading">
          <div class="bs-eyebrow">{{ siteName }}</div>
          <h1>全员{{ pointsTerm }}排行榜</h1>
          <p>{{ subtitle }}</p>
        </div>
      </div>
      <div class="bs-right">
        <span v-if="err && data" class="bs-stale">刷新失败，展示上次数据</span>
        <div class="bs-clock">
          <b class="num">{{ clockTime }}</b>
          <span>{{ clockDate }}<template v-if="data && data.enabled"> · 更新于 {{ generatedTime }}</template></span>
        </div>
        <button class="bs-fs" type="button" :title="fullscreen ? '退出全屏' : '进入全屏'" @click="toggleFullscreen">
          <Icon name="scan" />
          <span>{{ fullscreen ? '退出全屏' : '进入全屏' }}</span>
        </button>
      </div>
    </header>

    <main class="bs-main">
      <div v-if="loading && !data" class="bs-state">
        <div class="bs-spinner"></div>
        <h2>正在加载{{ pointsTerm }}排行榜…</h2>
      </div>

      <div v-else-if="invalidToken" class="bs-state">
        <div class="bs-state-ic"><Icon name="shield" /></div>
        <h2>大屏链接无效或已失效</h2>
        <p>请到管理后台「排行榜 → 大屏展示」重新获取链接，再在电视或大屏浏览器中打开。</p>
      </div>

      <div v-else-if="err && !data" class="bs-state">
        <div class="bs-state-ic warn"><Icon name="chart" /></div>
        <h2>暂时无法连接排行榜数据</h2>
        <p>{{ err }}</p>
        <button class="bs-retry" type="button" @click="fetchData(true)">重新加载</button>
      </div>

      <div v-else-if="data && !data.enabled" class="bs-state">
        <div class="bs-state-ic"><Icon name="chart" /></div>
        <h2>排行榜暂未启用</h2>
        <p>请管理员在管理后台「业务配置 → 排行榜」中开启「启用积分排行榜」。</p>
      </div>

      <div v-else-if="data && !panels.length" class="bs-state">
        <div class="bs-state-ic"><Icon name="list" /></div>
        <h2>还没有要展示的榜单</h2>
        <p>请管理员在管理后台「业务配置 → 排行榜 → 显示的榜单」勾选要展示的榜单。</p>
      </div>

      <template v-else-if="data">
        <div class="bs-range-bar" role="search" aria-label="按时间段查询排行榜">
          <div class="bs-range-fields">
            <label class="bs-date"><span>开始日期</span><input v-model="rangeFrom" type="date" :max="rangeTo || undefined" aria-label="开始日期" /></label>
            <span class="bs-range-sep">至</span>
            <label class="bs-date"><span>结束日期</span><input v-model="rangeTo" type="date" :min="rangeFrom || undefined" aria-label="结束日期" /></label>
          </div>
          <div class="bs-range-acts">
            <button class="bs-range-btn pri" type="button" :disabled="rangeBusy || busy" @click="applyRange">{{ rangeBusy ? '查询中…' : '查询' }}</button>
            <button v-if="rangeFrom || rangeTo || appliedFrom || appliedTo" class="bs-range-btn" type="button" :disabled="rangeBusy || busy" @click="resetRange">清除</button>
          </div>
          <span v-if="rangeSummary" class="bs-range-label">{{ rangeSummary }}</span>
          <span v-if="rangeErr" class="bs-range-err" role="alert">{{ rangeErr }}</span>
          <div class="bs-tpl-pick" role="group" aria-label="大屏模板">
            <span class="bs-tpl-label">模板</span>
            <button
              v-for="t in TEMPLATES"
              :key="t.key"
              type="button"
              class="bs-tpl-btn"
              :class="{ active: template === t.key }"
              :title="t.desc"
              :aria-pressed="template === t.key"
              @click="pickTemplate(t.key)"
            >{{ t.short }}</button>
          </div>
        </div>
      <div class="bs-body" :class="{ 'no-feed': !activityOn }">
        <div class="bs-panels" :class="{ single: panels.length === 1 }" :data-count="panels.length">
          <section v-for="p in panels" :key="p.key" class="bs-panel" :class="{ 'is-dense': p.rows && p.rows.length > 8 }">
            <div class="bs-panel-head">
              <div class="bs-panel-title">
                <h3>{{ p.name }}<span v-if="p.rows && p.rows.length > 8" class="bs-count">{{ p.rows.length }} 人</span></h3>
                <p>{{ p.desc }}</p>
              </div>
              <span class="bs-flag" :title="panelFlagTitle(p)">{{ panelFlag(p) }}</span>
            </div>
            <div class="bs-panel-list">
              <AutoScrollList :watch-key="panelKey(p)" :speed="panels.length === 1 ? 44 : 30">
                <template v-if="p.rows && p.rows.length">
                  <div v-for="r in p.rows" :key="r.member_id" class="bs-row" :class="{ top: r.rank <= 3 }">
                    <span class="bs-rank" :class="'rk' + r.rank">{{ r.rank }}</span>
                    <span class="bs-av">{{ (r.name || '?').slice(0, 1) }}</span>
                    <span class="bs-who">
                      <b>{{ r.name }}</b>
                      <span>{{ r.code }} · {{ r.group_name || '未分组' }}</span>
                    </span>
                    <span class="bs-val num">{{ r.value }}<i>{{ pointsTerm }}</i></span>
                  </div>
                </template>
                <div v-else class="bs-empty">这个榜单暂无数据</div>
              </AutoScrollList>
            </div>
          </section>
        </div>

        <aside v-if="activityOn" class="bs-feed">
          <div class="bs-feed-head">
            <div>
              <h3>最近动态</h3>
              <p>最新 {{ activity.limit }} 条{{ pointsTerm }}变动</p>
            </div>
            <span class="bs-live"><i></i>实时</span>
          </div>
          <div class="bs-feed-list">
            <AutoScrollList :watch-key="feedKey" :speed="34">
              <template v-if="activity.rows && activity.rows.length">
                <div v-for="a in activity.rows" :key="a.id" class="bs-act">
                  <span class="bs-dot" :class="'t-' + a.type"></span>
                  <div class="bs-act-main">
                    <div class="bs-act-line">
                      <b>{{ a.member_name }}</b>
                      <span class="bs-kind" :class="'t-' + a.type">{{ typeLabel(a.type) }}</span>
                    </div>
                    <div class="bs-act-sub">{{ a.reason || a.category }} · {{ fmt(a.occurred_at) }}</div>
                  </div>
                  <b class="bs-delta num" :class="'t-' + a.type">{{ a.delta > 0 ? '+' : '' }}{{ a.delta }}</b>
                </div>
              </template>
              <div v-else class="bs-empty">暂无动态</div>
            </AutoScrollList>
          </div>
        </aside>
      </div>
      </template>
    </main>
  </div>
</template>

<style scoped>
.bs-page {
  position: fixed;
  inset: 0;
  z-index: 80;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  /* 主题变量：默认星蓝经典；data-template=gold/aurora/paper/wall 在文件末尾覆盖这些变量 */
  --t-bg: radial-gradient(1100px 680px at 8% -8%, rgba(38, 116, 255, .26), transparent 62%), radial-gradient(900px 600px at 100% 0%, rgba(0, 188, 255, .12), transparent 56%), linear-gradient(158deg, #050b16 0%, #081527 48%, #050b15 100%);
  --t-grid: rgba(120, 175, 255, .045);
  --t-ink: #e8f2ff;
  --t-strong: #f3f9ff;
  --t-text: #eef7ff;
  --t-muted: #8ba8c8;
  --t-soft: #7f9ec2;
  --t-muted-strong: #9fb9da;
  --t-faint: #7896ba;
  --t-accent: #58d5ff;
  --t-accent-soft: #75ddff;
  --t-val: #62e2ff;
  --t-val-shadow: 0 0 18px rgba(57, 192, 255, .22);
  --t-line: rgba(104, 166, 255, .16);
  --t-panel-line: rgba(93, 160, 255, .24);
  --t-line-soft: rgba(126, 176, 240, .16);
  --t-row-line: rgba(126, 176, 240, .1);
  --t-head-bg: linear-gradient(180deg, rgba(5, 12, 24, .55), rgba(5, 12, 24, 0));
  --t-head-after: linear-gradient(90deg, rgba(64, 196, 255, .75), rgba(64, 196, 255, .08) 60%, transparent);
  --t-panel-bg: linear-gradient(180deg, rgba(15, 36, 66, .9) 0%, rgba(8, 21, 40, .92) 100%);
  --t-panel-shadow: 0 1px 0 rgba(255, 255, 255, .05) inset, 0 18px 46px rgba(0, 0, 0, .28);
  --t-panel-top: linear-gradient(90deg, transparent, rgba(88, 206, 255, .85), transparent);
  --t-feed-bg: linear-gradient(180deg, rgba(12, 30, 56, .88) 0%, rgba(7, 18, 35, .92) 100%);
  --t-feed-shadow: 0 1px 0 rgba(255, 255, 255, .04) inset, 0 18px 46px rgba(0, 0, 0, .24);
  --t-bar-bg: rgba(9, 24, 46, .72);
  --t-bar-line: rgba(93, 160, 255, .22);
  --t-input-bg: rgba(8, 20, 38, .85);
  --t-input-line: rgba(104, 166, 255, .3);
  --t-input-ink: #e6f2ff;
  --t-btn-bg: rgba(16, 40, 74, .6);
  --t-btn-hover: rgba(30, 84, 150, .72);
  --t-btn-line: rgba(104, 166, 255, .32);
  --t-btn-hover-line: rgba(104, 196, 255, .55);
  --t-btn-ink: #a9c9ee;
  --t-btn-ink-hover: #eaf6ff;
  --t-pri-bg: linear-gradient(135deg, #7ee8ff, #2f9cff);
  --t-pri-line: rgba(88, 206, 255, .45);
  --t-pri-ink: #042238;
  --t-chip-bg: rgba(42, 143, 235, .16);
  --t-chip-line: rgba(88, 206, 255, .28);
  --t-chip-ink: #75ddff;
  --t-rank-bg: rgba(118, 154, 204, .14);
  --t-rank-line: rgba(140, 176, 226, .12);
  --t-rank-ink: #9fb9da;
  --t-row-top: linear-gradient(90deg, rgba(64, 170, 255, .1), rgba(64, 170, 255, 0));
  --t-av-bg: rgba(38, 116, 214, .22);
  --t-av-line: rgba(102, 182, 255, .26);
  --t-av-ink: #7bdcff;
  --t-mark-bg: linear-gradient(145deg, #7ee8ff 0%, #2f9cff 55%, #1756d6 100%);
  --t-mark-ink: #062033;
  --t-mark-shadow: 0 0 0 1px rgba(255, 255, 255, .22) inset, 0 12px 34px rgba(20, 107, 255, .35);
  --t-state-bg: rgba(31, 96, 190, .22);
  --t-state-line: rgba(88, 184, 255, .3);
  --t-spinner-line: rgba(104, 178, 255, .22);
  --t-live-bg: rgba(34, 197, 94, .12);
  --t-live-line: rgba(74, 222, 128, .28);
  --t-live-ink: #6ee7a0;
  --t-live-dot: #4ade80;
  --t-live-glow: rgba(74, 222, 128, .9);
  --t-plus: #5ee59a;
  --t-minus: #fb8b9d;
  --t-redeem: #7cb6ff;
  --t-plus-dot: #4ade80;
  --t-minus-dot: #fb7185;
  --t-redeem-dot: #60a5fa;
  --t-plus-dot-glow: rgba(74, 222, 128, .65);
  --t-minus-dot-glow: rgba(251, 113, 133, .6);
  --t-redeem-dot-glow: rgba(96, 165, 250, .65);
  --t-kind-ink: #061421;
  --t-plus-kind: rgba(74, 222, 128, .88);
  --t-minus-kind: rgba(251, 113, 133, .9);
  --t-redeem-kind: rgba(96, 165, 250, .9);
  --t-input-scheme: dark;
  color: var(--t-ink);
  font-family: "PingFang SC", "Microsoft YaHei", "Noto Sans SC", ui-sans-serif, system-ui, sans-serif;
  background: var(--t-bg);
}
.bs-bg-grid {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background-image:
    linear-gradient(var(--t-grid) 1px, transparent 1px),
    linear-gradient(90deg, var(--t-grid) 1px, transparent 1px);
  background-size: 52px 52px;
  mask-image: linear-gradient(180deg, rgba(0, 0, 0, .8), rgba(0, 0, 0, .25));
}
.bs-head {
  position: relative;
  z-index: 1;
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: clamp(14px, 1.8vh, 26px) clamp(20px, 2.4vw, 48px);
  border-bottom: 1px solid var(--t-line);
  background: var(--t-head-bg);
}
.bs-head::after {
  content: "";
  position: absolute;
  left: clamp(20px, 2.4vw, 48px);
  right: clamp(20px, 2.4vw, 48px);
  bottom: -1px;
  height: 1px;
  background: var(--t-head-after);
}
.bs-brand { display: flex; align-items: center; gap: clamp(12px, 1.1vw, 20px); min-width: 0; }
.bs-mark {
  flex: none;
  width: clamp(44px, 3.6vw, 68px);
  height: clamp(44px, 3.6vw, 68px);
  border-radius: clamp(12px, 1vw, 18px);
  display: grid;
  place-items: center;
  color: var(--t-mark-ink);
  background: var(--t-mark-bg);
  box-shadow: var(--t-mark-shadow);
}
.bs-mark .ic { width: 56%; height: 56%; stroke-width: 2; }
.bs-heading { min-width: 0; }
.bs-eyebrow {
  font-size: clamp(11px, .85vw, 16px);
  letter-spacing: .22em;
  color: var(--t-accent);
  font-weight: 800;
}
.bs-heading h1 {
  margin: 2px 0 0;
  font-size: clamp(22px, 2.25vw, 42px);
  line-height: 1.15;
  font-weight: 900;
  letter-spacing: .03em;
  color: var(--t-strong);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bs-heading p {
  margin: clamp(4px, .5vh, 8px) 0 0;
  font-size: clamp(11px, .92vw, 17px);
  color: var(--t-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bs-right { flex: none; display: flex; align-items: center; gap: clamp(10px, 1.2vw, 22px); }
.bs-stale {
  padding: 4px 10px;
  border-radius: 999px;
  border: 1px solid rgba(255, 173, 86, .35);
  background: rgba(255, 149, 50, .12);
  color: #ffc37a;
  font-size: clamp(10px, .75vw, 13px);
  font-weight: 700;
}
.bs-clock { text-align: right; line-height: 1.1; }
.bs-clock b {
  display: block;
  font-size: clamp(22px, 2vw, 38px);
  font-weight: 800;
  letter-spacing: .04em;
  color: var(--t-text);
}
.bs-clock span {
  display: block;
  margin-top: 4px;
  font-size: clamp(10px, .76vw, 14px);
  color: var(--t-soft);
  white-space: nowrap;
}
.bs-fs {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: clamp(7px, .6vw, 11px) clamp(10px, .9vw, 16px);
  border-radius: 999px;
  border: 1px solid var(--t-btn-line);
  background: var(--t-btn-bg);
  color: var(--t-btn-ink);
  font-size: clamp(11px, .82vw, 14px);
  font-weight: 700;
  cursor: pointer;
  transition: background .18s, color .18s, border-color .18s;
}
.bs-fs:hover { background: var(--t-btn-hover); color: var(--t-btn-ink-hover); border-color: var(--t-btn-hover-line); }
.bs-fs .ic { width: 1.2em; height: 1.2em; }

.bs-main {
  position: relative;
  z-index: 1;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: clamp(12px, 1.5vh, 24px) clamp(16px, 2vw, 40px) clamp(16px, 2vh, 30px);
}
.bs-range-bar {
  flex: none;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 12px;
  margin-bottom: clamp(8px, .8vh, 14px);
  padding: 8px 12px;
  border-radius: 12px;
  border: 1px solid var(--t-bar-line);
  background: var(--t-bar-bg);
}
.bs-range-fields { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.bs-date { display: inline-flex; align-items: center; gap: 6px; font-size: clamp(11px, .78vw, 14px); color: var(--t-muted-strong); font-weight: 700; }
.bs-date input {
  height: 32px;
  padding: 0 8px;
  border-radius: 8px;
  border: 1px solid var(--t-input-line);
  background: var(--t-input-bg);
  color: var(--t-input-ink);
  font-size: clamp(11px, .78vw, 14px);
  color-scheme: var(--t-input-scheme);
}
.bs-range-sep { color: var(--t-soft); font-size: clamp(11px, .78vw, 14px); }
.bs-range-acts { display: flex; align-items: center; gap: 6px; }
.bs-range-btn {
  height: 32px;
  padding: 0 14px;
  border-radius: 8px;
  border: 1px solid var(--t-btn-line);
  background: var(--t-btn-bg);
  color: var(--t-btn-ink);
  font-size: clamp(11px, .78vw, 14px);
  font-weight: 700;
  cursor: pointer;
}
.bs-range-btn.pri { border-color: var(--t-pri-line); background: var(--t-pri-bg); color: var(--t-pri-ink); }
.bs-range-btn:disabled { opacity: .55; cursor: not-allowed; }
.bs-range-label { font-size: clamp(10px, .72vw, 13px); color: var(--t-muted); }
.bs-range-err { font-size: clamp(10px, .72vw, 13px); color: var(--t-minus); font-weight: 700; }

.bs-state {
  margin: auto;
  max-width: 620px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  padding: 28px;
}
.bs-state-ic {
  width: clamp(58px, 4.8vw, 84px);
  height: clamp(58px, 4.8vw, 84px);
  border-radius: 22px;
  display: grid;
  place-items: center;
  color: var(--t-accent);
  background: var(--t-state-bg);
  border: 1px solid var(--t-state-line);
}
.bs-state-ic.warn { color: #ffc37a; background: rgba(160, 92, 24, .2); border-color: rgba(255, 179, 92, .3); }
.bs-state-ic .ic { width: 44%; height: 44%; }
.bs-state h2 { margin: 0; font-size: clamp(19px, 1.7vw, 30px); font-weight: 800; color: var(--t-strong); }
.bs-state p { margin: 0; font-size: clamp(12px, .95vw, 17px); line-height: 1.75; color: var(--t-muted); }
.bs-retry {
  margin-top: 4px;
  padding: 10px 24px;
  border-radius: 999px;
  border: none;
  cursor: pointer;
  font-size: clamp(12px, .9vw, 16px);
  font-weight: 800;
  color: var(--t-pri-ink);
  background: var(--t-pri-bg);
}
.bs-spinner {
  width: 42px;
  height: 42px;
  border-radius: 50%;
  border: 3px solid var(--t-spinner-line);
  border-top-color: var(--t-accent);
  animation: bs-spin .9s linear infinite;
}
@keyframes bs-spin { to { transform: rotate(360deg); } }

.bs-body {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(280px, 26vw, 460px);
  gap: clamp(12px, 1.1vw, 22px);
}
.bs-body.no-feed { grid-template-columns: minmax(0, 1fr); }
.bs-panels {
  min-height: 0;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, clamp(250px, 23vw, 380px)), 1fr));
  grid-auto-rows: minmax(0, 1fr);
  gap: clamp(10px, 1vw, 20px);
}
.bs-body.no-feed .bs-panels {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, clamp(210px, 17vw, 340px)), 1fr));
}
/* 4 个榜且带动态时排成 2×2；5 个榜排成上 3 下 2（下面两个平分宽度），避免最后一行留空一列。 */
.bs-body:not(.no-feed) .bs-panels[data-count="4"] { grid-template-columns: repeat(4, minmax(0, 1fr)); }
.bs-body:not(.no-feed) .bs-panels[data-count="4"] .bs-panel { grid-column: span 2; }
.bs-body:not(.no-feed) .bs-panels[data-count="5"] { grid-template-columns: repeat(6, minmax(0, 1fr)); }
.bs-body:not(.no-feed) .bs-panels[data-count="5"] .bs-panel { grid-column: span 2; }
.bs-body:not(.no-feed) .bs-panels[data-count="5"] .bs-panel:nth-child(4),
.bs-body:not(.no-feed) .bs-panels[data-count="5"] .bs-panel:nth-child(5) { grid-column: span 3; }
.bs-panel {
  position: relative;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: clamp(12px, 1.05vw, 22px) clamp(12px, 1.15vw, 24px) clamp(8px, .75vw, 14px);
  border-radius: clamp(12px, .95vw, 20px);
  border: 1px solid var(--t-panel-line);
  background: var(--t-panel-bg);
  box-shadow: var(--t-panel-shadow);
  overflow: hidden;
}
.bs-panel::before {
  content: "";
  position: absolute;
  top: 0;
  left: 12%;
  right: 12%;
  height: 2px;
  background: var(--t-panel-top);
  opacity: .8;
}
.bs-panel-head {
  flex: none;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  padding-bottom: clamp(7px, .55vw, 12px);
  border-bottom: 1px solid var(--t-line-soft);
}
.bs-panel-title { min-width: 0; }
.bs-panel-title h3 {
  margin: 0;
  font-size: clamp(15px, 1.28vw, 26px);
  line-height: 1.25;
  font-weight: 800;
  color: var(--t-strong);
  letter-spacing: .02em;
}
.bs-panel-title p {
  margin: 3px 0 0;
  font-size: clamp(10px, .72vw, 14px);
  line-height: 1.45;
  color: var(--t-soft);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.bs-flag {
  flex: none;
  max-width: 46%;
  overflow: hidden;
  text-overflow: ellipsis;
  margin-top: 2px;
  padding: 3px 9px;
  border-radius: 999px;
  border: 1px solid var(--t-chip-line);
  background: var(--t-chip-bg);
  color: var(--t-chip-ink);
  font-size: clamp(9px, .68vw, 13px);
  font-weight: 800;
  white-space: nowrap;
}
.bs-panel-list { flex: 1; min-height: 0; margin-top: clamp(4px, .35vw, 8px); }

.bs-row {
  display: flex;
  align-items: center;
  gap: clamp(6px, .62vw, 12px);
  padding: clamp(5px, .5vw, 10px) clamp(2px, .3vw, 6px);
  border-bottom: 1px solid var(--t-row-line);
  border-radius: 8px;
}
.bs-row.top { background: var(--t-row-top); }
.bs-rank {
  flex: none;
  width: clamp(23px, 1.9vw, 36px);
  height: clamp(23px, 1.9vw, 36px);
  border-radius: clamp(7px, .5vw, 10px);
  display: grid;
  place-items: center;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: clamp(11px, .92vw, 18px);
  font-weight: 800;
  color: var(--t-rank-ink);
  background: var(--t-rank-bg);
  border: 1px solid var(--t-rank-line);
}
.bs-rank.rk1 { background: linear-gradient(140deg, #ffe188 0%, #f2ad24 100%); color: #3b2700; border-color: rgba(255, 230, 150, .55); box-shadow: 0 0 14px rgba(245, 180, 40, .24); }
.bs-rank.rk2 { background: linear-gradient(140deg, #e2eaf5 0%, #aab8ca 100%); color: #202c3c; border-color: rgba(255, 255, 255, .45); }
.bs-rank.rk3 { background: linear-gradient(140deg, #f0b47d 0%, #cf8646 100%); color: #351c06; border-color: rgba(255, 205, 160, .4); }
.bs-av {
  flex: none;
  width: clamp(27px, 2.3vw, 44px);
  height: clamp(27px, 2.3vw, 44px);
  border-radius: 50%;
  display: grid;
  place-items: center;
  font-size: clamp(11px, .9vw, 17px);
  font-weight: 800;
  color: var(--t-av-ink);
  background: var(--t-av-bg);
  border: 1px solid var(--t-av-line);
}
.bs-who { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 1px; line-height: 1.25; }
.bs-who b {
  font-size: clamp(12px, 1vw, 20px);
  font-weight: 700;
  color: var(--t-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bs-who span {
  font-size: clamp(9px, .68vw, 14px);
  color: var(--t-soft);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bs-val {
  flex: none;
  font-size: clamp(15px, 1.28vw, 27px);
  font-weight: 800;
  color: var(--t-val);
  white-space: nowrap;
  text-shadow: var(--t-val-shadow);
}
.bs-val i {
  font-style: normal;
  margin-left: 3px;
  font-size: clamp(9px, .66vw, 13px);
  font-weight: 700;
  color: var(--t-muted);
  text-shadow: none;
}
.bs-empty {
  padding: clamp(18px, 2vw, 36px) 10px;
  text-align: center;
  color: var(--t-faint);
  font-size: clamp(11px, .85vw, 16px);
}

.bs-feed {
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: clamp(12px, 1.05vw, 22px) clamp(12px, 1vw, 20px) clamp(8px, .75vw, 14px);
  border-radius: clamp(12px, .95vw, 20px);
  border: 1px solid var(--t-bar-line);
  background: var(--t-feed-bg);
  box-shadow: var(--t-feed-shadow);
}
.bs-feed-head {
  flex: none;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  padding-bottom: clamp(7px, .55vw, 12px);
  border-bottom: 1px solid var(--t-line-soft);
}
.bs-feed-head h3 {
  margin: 0;
  font-size: clamp(15px, 1.25vw, 25px);
  font-weight: 800;
  color: var(--t-strong);
}
.bs-feed-head p {
  margin: 3px 0 0;
  font-size: clamp(10px, .72vw, 14px);
  color: var(--t-soft);
}
.bs-live {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 9px;
  border-radius: 999px;
  background: var(--t-live-bg);
  border: 1px solid var(--t-live-line);
  color: var(--t-live-ink);
  font-size: clamp(9px, .68vw, 13px);
  font-weight: 800;
}
.bs-live i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--t-live-dot);
  box-shadow: 0 0 8px var(--t-live-glow);
  animation: bs-pulse 1.8s ease-in-out infinite;
}
@keyframes bs-pulse { 0%, 100% { opacity: 1; } 50% { opacity: .35; } }
.bs-feed-list { flex: 1; min-height: 0; margin-top: clamp(4px, .35vw, 8px); }
.bs-act {
  display: flex;
  align-items: flex-start;
  gap: clamp(7px, .65vw, 12px);
  padding: clamp(6px, .6vw, 11px) 2px;
  border-bottom: 1px dashed var(--t-row-line);
}
.bs-dot {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  margin-top: 7px;
}
.bs-dot.t-plus { background: var(--t-plus-dot); box-shadow: 0 0 9px var(--t-plus-dot-glow); }
.bs-dot.t-minus { background: var(--t-minus-dot); box-shadow: 0 0 9px var(--t-minus-dot-glow); }
.bs-dot.t-redeem { background: var(--t-redeem-dot); box-shadow: 0 0 9px var(--t-redeem-dot-glow); }
.bs-act-main { flex: 1; min-width: 0; }
.bs-act-line { display: flex; align-items: center; gap: 6px; min-width: 0; }
.bs-act-line b {
  font-size: clamp(12px, .98vw, 19px);
  color: var(--t-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bs-kind {
  flex: none;
  padding: 1px 6px;
  border-radius: 5px;
  font-size: clamp(9px, .66vw, 13px);
  font-weight: 800;
  color: var(--t-kind-ink);
}
.bs-kind.t-plus { background: var(--t-plus-kind); }
.bs-kind.t-minus { background: var(--t-minus-kind); }
.bs-kind.t-redeem { background: var(--t-redeem-kind); }
.bs-act-sub {
  margin-top: 3px;
  font-size: clamp(9.5px, .72vw, 14px);
  color: var(--t-soft);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bs-delta { flex: none; font-size: clamp(13px, 1.05vw, 21px); font-weight: 800; }
.bs-delta.t-plus { color: var(--t-plus); }
.bs-delta.t-minus { color: var(--t-minus); }
.bs-delta.t-redeem { color: var(--t-redeem); }

@media (max-width: 1150px) {
  .bs-body:not(.no-feed) .bs-panels[data-count="4"],
  .bs-body:not(.no-feed) .bs-panels[data-count="5"] { grid-template-columns: repeat(auto-fit, minmax(min(100%, 250px), 1fr)); }
  .bs-body:not(.no-feed) .bs-panels[data-count="4"] .bs-panel,
  .bs-body:not(.no-feed) .bs-panels[data-count="5"] .bs-panel { grid-column: auto; }
}
@media (max-width: 900px) {
  .bs-page { overflow-y: auto; }
  .bs-range-bar { padding: 8px 10px; gap: 8px; }
  .bs-range-fields { width: 100%; flex-wrap: nowrap; gap: 6px; }
  .bs-date { flex: 1; min-width: 0; gap: 4px; }
  .bs-date span { flex: none; }
  .bs-date input { flex: 1; min-width: 0; width: auto; height: 34px; }
  .bs-head { flex-wrap: wrap; padding: 14px 16px; }
  .bs-right { width: 100%; justify-content: space-between; }
  .bs-heading h1 { font-size: 22px; }
  .bs-main { padding: 12px 14px 18px; }
  .bs-body { display: flex; flex-direction: column; height: auto; }
  .bs-panels { display: flex; flex-direction: column; }
  .bs-panel { height: 340px; }
  .bs-feed { height: 380px; }
}

/* ===== 大屏模板：模板切换按钮、数据多时的紧凑行、五套模板主题与布局 ===== */
.bs-tpl-pick { display: flex; align-items: center; gap: 5px; margin-left: auto; flex-wrap: wrap; }
.bs-tpl-label { font-size: clamp(10px, .72vw, 13px); color: var(--t-muted); font-weight: 700; margin-right: 2px; }
.bs-tpl-btn {
  height: 32px;
  padding: 0 12px;
  border-radius: 999px;
  border: 1px solid var(--t-btn-line);
  background: var(--t-btn-bg);
  color: var(--t-btn-ink);
  font-size: clamp(10px, .74vw, 13px);
  font-weight: 800;
  cursor: pointer;
  white-space: nowrap;
  transition: background .16s, color .16s, border-color .16s;
}
.bs-tpl-btn:hover { background: var(--t-btn-hover); color: var(--t-btn-ink-hover); }
.bs-tpl-btn.active { border-color: var(--t-pri-line); background: var(--t-pri-bg); color: var(--t-pri-ink); }
.bs-count {
  display: inline-block;
  margin-left: 6px;
  padding: 1px 6px;
  border-radius: 999px;
  border: 1px solid var(--t-chip-line);
  background: var(--t-chip-bg);
  color: var(--t-chip-ink);
  font-size: clamp(8px, .58vw, 11px);
  font-weight: 800;
  vertical-align: middle;
}

/* 单榜数据超过 8 人时自动压缩行高，一屏可以看到更多人；超出部分仍由列表无缝滚动展示 */
.bs-panel.is-dense .bs-panel-title p { display: none; }
.bs-panel.is-dense .bs-row { padding-top: clamp(3px, .3vw, 6px); padding-bottom: clamp(3px, .3vw, 6px); }
.bs-panel.is-dense .bs-rank { width: clamp(20px, 1.55vw, 30px); height: clamp(20px, 1.55vw, 30px); font-size: clamp(10px, .78vw, 15px); }
.bs-panel.is-dense .bs-av { width: clamp(23px, 1.85vw, 36px); height: clamp(23px, 1.85vw, 36px); font-size: clamp(10px, .78vw, 15px); }
.bs-panel.is-dense .bs-who b { font-size: clamp(11px, .86vw, 18px); }
.bs-panel.is-dense .bs-who span { font-size: clamp(8.5px, .62vw, 13px); }
.bs-panel.is-dense .bs-val { font-size: clamp(13px, 1.08vw, 23px); }

/* 黑金荣耀：黑底金色，首榜通栏作焦点大榜，其余榜单两列排布 */
.bs-page[data-template="gold"] {
  --t-bg: radial-gradient(1100px 680px at 10% -10%, rgba(212, 164, 70, .22), transparent 62%), radial-gradient(900px 600px at 100% 0%, rgba(140, 92, 24, .18), transparent 55%), linear-gradient(158deg, #090704 0%, #141008 50%, #080604 100%);
  --t-grid: rgba(226, 187, 110, .05);
  --t-ink: #f7e9c9; --t-strong: #fff7e3; --t-text: #f7e8c6; --t-muted: #c4ab7a; --t-soft: #a98f62; --t-muted-strong: #d8bf8e; --t-faint: #9b8358;
  --t-accent: #f3c75e; --t-accent-soft: #ffd978; --t-val: #ffd166; --t-val-shadow: 0 0 18px rgba(243, 199, 94, .22);
  --t-line: rgba(214, 169, 80, .22); --t-panel-line: rgba(214, 169, 80, .28); --t-line-soft: rgba(214, 169, 80, .18); --t-row-line: rgba(214, 169, 80, .12);
  --t-head-bg: linear-gradient(180deg, rgba(9, 6, 2, .62), rgba(9, 6, 2, 0));
  --t-head-after: linear-gradient(90deg, rgba(243, 199, 94, .82), rgba(243, 199, 94, .08) 60%, transparent);
  --t-panel-bg: linear-gradient(180deg, rgba(38, 29, 13, .93) 0%, rgba(16, 12, 5, .95) 100%);
  --t-panel-shadow: 0 1px 0 rgba(255, 236, 190, .06) inset, 0 20px 50px rgba(0, 0, 0, .45);
  --t-panel-top: linear-gradient(90deg, transparent, rgba(243, 199, 94, .88), transparent);
  --t-feed-bg: linear-gradient(180deg, rgba(31, 24, 11, .92) 0%, rgba(13, 10, 4, .95) 100%);
  --t-feed-shadow: 0 1px 0 rgba(255, 236, 190, .05) inset, 0 20px 50px rgba(0, 0, 0, .4);
  --t-bar-bg: rgba(23, 17, 8, .82); --t-bar-line: rgba(214, 169, 80, .25);
  --t-input-bg: rgba(15, 11, 5, .9); --t-input-line: rgba(214, 169, 80, .3); --t-input-ink: #f7e8c6;
  --t-btn-bg: rgba(38, 28, 11, .72); --t-btn-hover: rgba(78, 57, 20, .82); --t-btn-line: rgba(214, 169, 80, .34); --t-btn-hover-line: rgba(243, 199, 94, .6); --t-btn-ink: #e8cb91; --t-btn-ink-hover: #fff3d6;
  --t-pri-bg: linear-gradient(135deg, #ffe7a3, #e3ac38); --t-pri-line: rgba(243, 199, 94, .5); --t-pri-ink: #2b1b00;
  --t-chip-bg: rgba(214, 169, 80, .16); --t-chip-line: rgba(243, 199, 94, .32); --t-chip-ink: #f5cf77;
  --t-rank-bg: rgba(160, 125, 60, .18); --t-rank-line: rgba(214, 169, 80, .16); --t-rank-ink: #d5bb88;
  --t-row-top: linear-gradient(90deg, rgba(243, 199, 94, .13), rgba(243, 199, 94, 0));
  --t-av-bg: rgba(130, 92, 30, .26); --t-av-line: rgba(243, 199, 94, .28); --t-av-ink: #ffd978;
  --t-mark-bg: linear-gradient(145deg, #ffe7a3 0%, #e3ac38 55%, #9b6714 100%); --t-mark-ink: #2b1b00; --t-mark-shadow: 0 0 0 1px rgba(255, 246, 214, .28) inset, 0 12px 34px rgba(227, 172, 56, .32);
  --t-state-bg: rgba(160, 110, 30, .22); --t-state-line: rgba(243, 199, 94, .3); --t-spinner-line: rgba(214, 169, 80, .22);
  --t-live-bg: rgba(34, 197, 94, .14); --t-live-line: rgba(74, 222, 128, .3); --t-live-ink: #86efac;
  --t-plus: #86efac; --t-minus: #ff9aa8; --t-redeem: #93c5fd;
}

/* 极光矩阵：紫青极光，双列等宽榜单 */
.bs-page[data-template="aurora"] {
  --t-bg: radial-gradient(1000px 680px at 8% -10%, rgba(139, 92, 246, .3), transparent 60%), radial-gradient(900px 650px at 100% 0%, rgba(45, 212, 191, .18), transparent 58%), linear-gradient(158deg, #070b1c 0%, #10122e 48%, #050913 100%);
  --t-grid: rgba(167, 139, 250, .055);
  --t-ink: #e9e9ff; --t-strong: #f5f3ff; --t-text: #ecebff; --t-muted: #9a9cc8; --t-soft: #8b8fc0; --t-muted-strong: #b3b5e0; --t-faint: #7f83b5;
  --t-accent: #7dd3fc; --t-accent-soft: #a5f3fc; --t-val: #67e8f9; --t-val-shadow: 0 0 18px rgba(103, 232, 249, .24);
  --t-line: rgba(139, 92, 246, .24); --t-panel-line: rgba(139, 92, 246, .3); --t-line-soft: rgba(167, 139, 250, .18); --t-row-line: rgba(167, 139, 250, .13);
  --t-head-bg: linear-gradient(180deg, rgba(7, 8, 26, .62), rgba(7, 8, 26, 0));
  --t-head-after: linear-gradient(90deg, rgba(167, 139, 250, .8), rgba(103, 232, 249, .2) 55%, transparent);
  --t-panel-bg: linear-gradient(180deg, rgba(28, 29, 74, .9) 0%, rgba(10, 13, 34, .95) 100%);
  --t-panel-shadow: 0 1px 0 rgba(255, 255, 255, .06) inset, 0 20px 50px rgba(2, 4, 20, .42);
  --t-panel-top: linear-gradient(90deg, transparent, rgba(167, 139, 250, .88), rgba(103, 232, 249, .45), transparent);
  --t-feed-bg: linear-gradient(180deg, rgba(23, 23, 62, .9) 0%, rgba(8, 11, 29, .95) 100%);
  --t-feed-shadow: 0 1px 0 rgba(255, 255, 255, .05) inset, 0 20px 50px rgba(2, 4, 20, .38);
  --t-bar-bg: rgba(15, 16, 44, .8); --t-bar-line: rgba(139, 92, 246, .26);
  --t-input-bg: rgba(10, 12, 32, .9); --t-input-line: rgba(139, 92, 246, .34); --t-input-ink: #ecebff;
  --t-btn-bg: rgba(30, 31, 78, .7); --t-btn-hover: rgba(60, 56, 130, .82); --t-btn-line: rgba(139, 92, 246, .36); --t-btn-hover-line: rgba(125, 211, 252, .55); --t-btn-ink: #c7caf5; --t-btn-ink-hover: #f5f3ff;
  --t-pri-bg: linear-gradient(135deg, #a5f3fc, #818cf8); --t-pri-line: rgba(125, 211, 252, .5); --t-pri-ink: #070b1c;
  --t-chip-bg: rgba(129, 140, 248, .18); --t-chip-line: rgba(165, 180, 252, .32); --t-chip-ink: #c4b5fd;
  --t-rank-bg: rgba(129, 140, 248, .16); --t-rank-line: rgba(165, 180, 252, .16); --t-rank-ink: #b8bce8;
  --t-row-top: linear-gradient(90deg, rgba(139, 92, 246, .16), rgba(139, 92, 246, 0));
  --t-av-bg: rgba(99, 102, 241, .24); --t-av-line: rgba(165, 180, 252, .28); --t-av-ink: #c7d2fe;
  --t-mark-bg: linear-gradient(145deg, #c4b5fd 0%, #818cf8 52%, #0ea5e9 100%); --t-mark-ink: #070b1c; --t-mark-shadow: 0 0 0 1px rgba(255, 255, 255, .22) inset, 0 12px 34px rgba(99, 102, 241, .36);
  --t-state-bg: rgba(99, 102, 241, .22); --t-state-line: rgba(165, 180, 252, .3); --t-spinner-line: rgba(139, 92, 246, .22);
  --t-live-bg: rgba(34, 197, 94, .14); --t-live-line: rgba(74, 222, 128, .3); --t-live-ink: #86efac;
}

/* 云白简报：浅色高对比，动态在左、榜单在右 */
.bs-page[data-template="paper"] {
  --t-bg: radial-gradient(1000px 640px at 8% -10%, rgba(56, 189, 248, .12), transparent 60%), linear-gradient(158deg, #f8fbff 0%, #eef4fb 55%, #f6f8fb 100%);
  --t-grid: rgba(148, 163, 184, .12);
  --t-ink: #1e293b; --t-strong: #0f172a; --t-text: #1e293b; --t-muted: #64748b; --t-soft: #7b8aa0; --t-muted-strong: #475569; --t-faint: #94a3b8;
  --t-accent: #0e7490; --t-accent-soft: #0e7490; --t-val: #0e7490; --t-val-shadow: none;
  --t-line: #d5e1ee; --t-panel-line: #d5e1ee; --t-line-soft: #e2eaf3; --t-row-line: #e8eef5;
  --t-head-bg: linear-gradient(180deg, rgba(255, 255, 255, .75), rgba(255, 255, 255, 0));
  --t-head-after: linear-gradient(90deg, rgba(14, 116, 144, .55), rgba(14, 116, 144, .06) 60%, transparent);
  --t-panel-bg: linear-gradient(180deg, #ffffff, #f8fbff); --t-panel-shadow: 0 8px 24px rgba(15, 23, 42, .07);
  --t-panel-top: linear-gradient(90deg, transparent, rgba(14, 116, 144, .55), transparent);
  --t-feed-bg: linear-gradient(180deg, #ffffff, #f8fbff); --t-feed-shadow: 0 8px 24px rgba(15, 23, 42, .07);
  --t-bar-bg: rgba(255, 255, 255, .86); --t-bar-line: #d5e1ee;
  --t-input-bg: #ffffff; --t-input-line: #cbd9e8; --t-input-ink: #0f172a; --t-input-scheme: light;
  --t-btn-bg: #f1f6fb; --t-btn-hover: #e2edf8; --t-btn-line: #cbd9e8; --t-btn-hover-line: #94b8d8; --t-btn-ink: #334155; --t-btn-ink-hover: #0f172a;
  --t-pri-bg: linear-gradient(135deg, #0ea5e9, #0369a1); --t-pri-line: rgba(14, 116, 144, .5); --t-pri-ink: #ffffff;
  --t-chip-bg: rgba(14, 116, 144, .08); --t-chip-line: rgba(14, 116, 144, .24); --t-chip-ink: #0e7490;
  --t-rank-bg: #eef2f7; --t-rank-line: #dde6f0; --t-rank-ink: #64748b;
  --t-row-top: linear-gradient(90deg, rgba(14, 116, 144, .08), rgba(14, 116, 144, 0));
  --t-av-bg: #e0f2fe; --t-av-line: #bae6fd; --t-av-ink: #0369a1;
  --t-mark-bg: linear-gradient(145deg, #38bdf8 0%, #0284c7 58%, #075985 100%); --t-mark-ink: #ffffff; --t-mark-shadow: 0 0 0 1px rgba(255, 255, 255, .25) inset, 0 10px 24px rgba(2, 132, 199, .25);
  --t-state-bg: #e0f2fe; --t-state-line: #bae6fd; --t-spinner-line: #cfe0ef;
  --t-live-bg: rgba(22, 163, 74, .1); --t-live-line: rgba(22, 163, 74, .25); --t-live-ink: #15803d; --t-live-dot: #16a34a; --t-live-glow: rgba(22, 163, 74, .45);
  --t-plus: #15803d; --t-minus: #be123c; --t-redeem: #1d4ed8;
  --t-plus-dot: #16a34a; --t-minus-dot: #e11d48; --t-redeem-dot: #2563eb;
  --t-plus-dot-glow: rgba(22, 163, 74, .35); --t-minus-dot-glow: rgba(225, 29, 72, .35); --t-redeem-dot-glow: rgba(37, 99, 235, .35);
  --t-kind-ink: #0f172a; --t-plus-kind: #86efac; --t-minus-kind: #fda4af; --t-redeem-kind: #93c5fd;
}
.bs-page[data-template="paper"] .bs-rank.rk2 { border-color: #b6c4d6; }
.bs-page[data-template="paper"] .bs-state-ic.warn { color: #b45309; background: #fef3c7; border-color: #fcd34d; }
.bs-page[data-template="paper"] .bs-stale { color: #b45309; background: #fef3c7; border-color: #fcd34d; }

@media (max-width: 900px) {
  .bs-tpl-pick { width: 100%; margin-left: 0; }
  .bs-tpl-btn { height: 30px; padding: 0 10px; }
}

/* 桌面端模板布局：移动端保持统一堆叠，只切换主题色 */
@media (min-width: 901px) {
  /* 黑金荣耀：首榜通栏焦点 + 剩余榜单两列 */
  .bs-page[data-template="gold"] .bs-panels,
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="4"],
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="5"] { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="4"] .bs-panel,
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="5"] .bs-panel { grid-column: span 1; }
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="4"] .bs-panel:first-child,
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="4"] .bs-panel:last-child,
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="5"] .bs-panel:first-child,
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="2"] .bs-panel:last-child,
  .bs-page[data-template="gold"] .bs-body .bs-panels .bs-panel:first-child { grid-column: 1 / -1; }

  /* 极光矩阵：两列等宽，奇数个榜单时最后一个通栏 */
  .bs-page[data-template="aurora"] .bs-panels,
  .bs-page[data-template="aurora"] .bs-body .bs-panels[data-count="4"],
  .bs-page[data-template="aurora"] .bs-body .bs-panels[data-count="5"] { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .bs-page[data-template="aurora"] .bs-body .bs-panels[data-count="4"] .bs-panel,
  .bs-page[data-template="aurora"] .bs-body .bs-panels[data-count="5"] .bs-panel { grid-column: span 1; }
  .bs-page[data-template="aurora"] .bs-body .bs-panels[data-count="1"] .bs-panel,
  .bs-page[data-template="aurora"] .bs-body .bs-panels[data-count="3"] .bs-panel:last-child,
  .bs-page[data-template="aurora"] .bs-body .bs-panels[data-count="5"] .bs-panel:last-child { grid-column: 1 / -1; }

  /* 云白简报：动态在左、榜单在右 */
  .bs-page[data-template="paper"] .bs-body:not(.no-feed) { grid-template-columns: clamp(250px, 23vw, 380px) minmax(0, 1fr); }
  .bs-page[data-template="paper"] .bs-body:not(.no-feed) .bs-feed { grid-column: 1; grid-row: 1; }
  .bs-page[data-template="paper"] .bs-body:not(.no-feed) .bs-panels { grid-column: 2; grid-row: 1; }

  /* 数据墙：所有榜单横向并排成多列，每列占满高度并压缩行高，适合时间段内数据很多时一屏看更多 */
  .bs-page[data-template="wall"] .bs-body:not(.no-feed) { grid-template-columns: minmax(0, 1fr) clamp(230px, 19vw, 320px); }
  .bs-page[data-template="wall"] .bs-body .bs-panels,
  .bs-page[data-template="wall"] .bs-body .bs-panels[data-count="4"],
  .bs-page[data-template="wall"] .bs-body .bs-panels[data-count="5"] { grid-template-columns: repeat(auto-fit, minmax(155px, 1fr)); gap: clamp(8px, .65vw, 12px); }
  .bs-page[data-template="wall"] .bs-body .bs-panels .bs-panel,
  .bs-page[data-template="wall"] .bs-body .bs-panels[data-count="4"] .bs-panel,
  .bs-page[data-template="wall"] .bs-body .bs-panels[data-count="5"] .bs-panel { grid-column: auto; }
  .bs-page[data-template="wall"] .bs-panel { padding: clamp(8px, .65vw, 14px) clamp(8px, .7vw, 14px) clamp(6px, .5vw, 10px); border-radius: clamp(10px, .7vw, 14px); }
  .bs-page[data-template="wall"] .bs-panel-head { padding-bottom: clamp(5px, .4vw, 8px); }
  .bs-page[data-template="wall"] .bs-panel-title h3 { font-size: clamp(13px, .95vw, 20px); }
  .bs-page[data-template="wall"] .bs-panel-title p { display: none; }
  .bs-page[data-template="wall"] .bs-flag { padding: 2px 7px; font-size: clamp(8px, .58vw, 11px); }
  .bs-page[data-template="wall"] .bs-row { padding: clamp(3px, .25vw, 5px) 1px; gap: clamp(4px, .38vw, 8px); }
  .bs-page[data-template="wall"] .bs-rank { width: clamp(19px, 1.35vw, 25px); height: clamp(19px, 1.35vw, 25px); font-size: clamp(9px, .7vw, 13px); border-radius: 6px; }
  .bs-page[data-template="wall"] .bs-av { width: clamp(21px, 1.5vw, 29px); height: clamp(21px, 1.5vw, 29px); font-size: clamp(9px, .68vw, 13px); }
  .bs-page[data-template="wall"] .bs-who b { font-size: clamp(11px, .82vw, 16px); }
  .bs-page[data-template="wall"] .bs-who span { font-size: clamp(8px, .56vw, 11px); }
  .bs-page[data-template="wall"] .bs-val { font-size: clamp(12px, .98vw, 20px); }
  .bs-page[data-template="wall"] .bs-val i { font-size: clamp(8px, .54vw, 11px); margin-left: 2px; }
  .bs-page[data-template="wall"] .bs-count { font-size: clamp(8px, .52vw, 10px); padding: 0 4px; margin-left: 4px; }
}

/* 黑金荣耀 / 极光矩阵为多行网格，面板高度较小：行尺寸始终按紧凑口径，常驻 3 行也能完整展示，超过再滚动 */
.bs-page[data-template="gold"] .bs-row,
.bs-page[data-template="aurora"] .bs-row { padding-top: clamp(3px, .3vw, 6px); padding-bottom: clamp(3px, .3vw, 6px); }
.bs-page[data-template="gold"] .bs-rank,
.bs-page[data-template="aurora"] .bs-rank { width: clamp(20px, 1.55vw, 30px); height: clamp(20px, 1.55vw, 30px); font-size: clamp(10px, .78vw, 15px); }
.bs-page[data-template="gold"] .bs-av,
.bs-page[data-template="aurora"] .bs-av { width: clamp(23px, 1.85vw, 36px); height: clamp(23px, 1.85vw, 36px); font-size: clamp(10px, .78vw, 15px); }
.bs-page[data-template="gold"] .bs-who b,
.bs-page[data-template="aurora"] .bs-who b { font-size: clamp(11px, .86vw, 18px); }
.bs-page[data-template="gold"] .bs-who span,
.bs-page[data-template="aurora"] .bs-who span { font-size: clamp(8.5px, .62vw, 13px); }
.bs-page[data-template="gold"] .bs-val,
.bs-page[data-template="aurora"] .bs-val { font-size: clamp(13px, 1.08vw, 23px); }

@media (min-width: 901px) {
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="4"],
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="5"] { grid-template-rows: minmax(0, 1.32fr) minmax(0, 1fr) minmax(0, 1fr); }
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="2"],
  .bs-page[data-template="gold"] .bs-body .bs-panels[data-count="3"] { grid-template-rows: minmax(0, 1.3fr) minmax(0, 1fr); }
  .bs-page[data-template="aurora"] .bs-body .bs-panels[data-count="5"] { grid-template-rows: minmax(0, 1fr) minmax(0, 1fr) minmax(0, .82fr); }
}

/* 移动端大屏：页面自然纵向滚动，榜单卡片保持完整高度，不再被 flex 挤压 */
@media (max-width: 900px) {
  .bs-page { display: block; overflow-y: auto; }
  .bs-bg-grid { position: fixed; }
  .bs-main { display: block; }
  .bs-body { flex: none; min-height: 0; height: auto; }
  .bs-panels { flex: none; min-height: 0; }
  .bs-panel { height: auto; min-height: 340px; flex: none; }
  .bs-feed { height: auto; min-height: 380px; flex: none; }
}
</style>
