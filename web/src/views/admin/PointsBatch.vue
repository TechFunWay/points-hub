<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import Icon from '../../components/Icon.vue';
import { call } from '../../api.js';
import { toast, toastError, confirmSheet } from '../../ui.js';
import { terms } from '../../terms.js';

// 批量录入独立页：按分组把成员加载到可编辑列表，逐人填写分值/分类/备注；
// 顶部与底部的「一键设置」把同一套类型、分值、分类套用到所有人，最后统一添加。
const members = ref([]);
const rows = ref([]);
const group = ref('');
const kw = ref('');
const loading = ref(false);
const busy = ref(false);
const result = ref(null);
const categories = ref([]);
// apply*：勾选的字段才会被「应用到全部」批量覆盖，未勾选保持各行原值。
// 类型/积分/分类默认勾（等价于旧的「一键整套套用」）；备注默认不勾——
// 备注通常逐人不同，避免一键误清空，需要批量加同一备注时再手动勾上。
const quick = ref({
  reward: true, amount: '10', category: '', reason: '', tags: [], tagInput: '',
  applyReward: true, applyAmount: true, applyCategory: true, applyReason: false, applyTags: false,
});

const groups = computed(() => {
  const map = new Map();
  members.value.forEach((m) => {
    const g = m.group_name || '未分组';
    map.set(g, (map.get(g) || 0) + 1);
  });
  return [...map.entries()]
    .map(([name, count]) => ({ name, count }))
    .sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'));
});

const groupMembers = computed(() => {
  const q = kw.value.trim().toLowerCase();
  let list = members.value;
  if (group.value) list = list.filter((m) => (m.group_name || '未分组') === group.value);
  if (q) list = list.filter((m) => `${m.name} ${m.code}`.toLowerCase().includes(q));
  return list;
});

const checkedRows = computed(() => rows.value.filter((r) => r.checked));
const allChecked = computed(() => rows.value.length > 0 && rows.value.every((r) => r.checked));

const categoryOptions = computed(() => {
  const names = categories.value.map((c) => (typeof c === 'string' ? c : c.name)).filter(Boolean);
  return [...new Set([...names, '奖励加分', '处罚扣分'])];
});

async function loadMembers() {
  loading.value = true;
  try {
    const all = [];
    let pageNo = 1;
    let totalCount = 1;
    while (all.length < totalCount && pageNo <= 20) {
      const d = await call(`/pointshub/admin/members?page=${pageNo}&size=100&status=active`, { admin: true });
      const items = d.items || [];
      all.push(...items);
      totalCount = d.total || 0;
      if (!items.length) break;
      pageNo++;
    }
    members.value = all.sort((a, b) => String(a.code).localeCompare(String(b.code), 'zh-CN'));
  } catch (e) { members.value = []; } finally { loading.value = false; }
}

async function loadMeta() {
  try {
    const d = await call('/business-configs', { admin: true });
    const map = {};
    (d.items || []).forEach((x) => { map[x.key] = x.value; });
    categories.value = (map.points_categories && map.points_categories.items) || [];
  } catch (e) { /* 配置读取失败时用默认分类 */ }
}

onMounted(() => { loadMembers(); loadMeta(); });

function loadRows() {
  const exists = new Set(rows.value.map((r) => r.member_id));
  const added = groupMembers.value.filter((m) => !exists.has(m.id));
  if (!added.length) return toastError('当前范围没有可加载的新成员');
  rows.value = [...rows.value, ...added.map((m) => ({
    member_id: m.id,
    name: m.name,
    code: m.code,
    group_name: m.group_name || '未分组',
    balance: m.balance,
    checked: true,
    reward: quick.value.reward,
    amount: String(quick.value.amount || ''),
    category: quick.value.category,
    reason: '',
    tags: [],
    tagInput: '',
  }))];
  result.value = null;
  toast(`已加载 ${added.length} 人`);
}

function toggleAll(e) {
  const v = e.target.checked;
  rows.value.forEach((r) => { r.checked = v; });
}
function removeRow(id) { rows.value = rows.value.filter((r) => r.member_id !== id); }
async function clearRows() {
  if (!(await confirmSheet('清空列表', '已填写的内容会全部丢弃，成员需要重新加载。', '清空'))) return;
  rows.value = [];
  result.value = null;
}
function setRowReward(r, v) {
  if (r.reward === v) return;
  r.reward = v;
  r.category = '';
}

function applyAll() {
  if (!rows.value.length) return toastError('请先加载成员');
  const q = quick.value;
  const picks = [];
  if (q.applyReward) picks.push('类型');
  if (q.applyAmount) {
    const n = Number(q.amount);
    if (!n || n < 1 || n > 100000) return toastError('一键设置的积分需为 1-100000');
    picks.push('积分');
  }
  if (q.applyCategory) picks.push('分类');
  if (q.applyReason) picks.push('备注');
  if (q.applyTags) picks.push('标签');
  if (!picks.length) return toastError('请先勾选要批量设置的字段');
  // 只覆盖勾选字段，未勾选的保持各行原值（不调 setRowReward，避免切类型连带清空分类）。
  const reasonVal = (q.reason || '').trim();
  rows.value.forEach((r) => {
    if (q.applyReward) r.reward = q.reward;
    if (q.applyAmount) r.amount = String(Number(q.amount));
    if (q.applyCategory) r.category = q.category;
    if (q.applyReason) r.reason = reasonVal;
    if (q.applyTags) r.tags = [...q.tags];
  });
  toast(`已把${picks.join('、')}应用到 ${rows.value.length} 人`);
}

// 标签：与单个添加表单一致——回车/逗号添加，最多 6 个，去重去空，失焦也提交。
function pushTag(tags, raw) {
  const t = (raw || '').trim().replace(/[,，]/g, '');
  if (!t) return false;
  if (tags.length >= 6) { toastError('最多 6 个标签'); return false; }
  if (!tags.includes(t)) tags.push(t);
  return true;
}
function addQuickTag() { if (pushTag(quick.value.tags, quick.value.tagInput)) quick.value.tagInput = ''; }
function onQuickTagKey(e) { if (e.key === 'Enter' || e.key === ',' || e.key === '，') { e.preventDefault(); addQuickTag(); } }
function removeQuickTag(t) { quick.value.tags = quick.value.tags.filter((x) => x !== t); }
function addRowTag(r) { if (pushTag(r.tags, r.tagInput)) r.tagInput = ''; }
function onRowTagKey(r, e) { if (e.key === 'Enter' || e.key === ',' || e.key === '，') { e.preventDefault(); addRowTag(r); } }
function removeRowTag(r, t) { r.tags = r.tags.filter((x) => x !== t); }

async function refreshBalances() {
  await loadMembers();
  const map = new Map(members.value.map((m) => [m.id, m]));
  rows.value.forEach((r) => {
    const m = map.get(r.member_id);
    if (m) { r.balance = m.balance; r.name = m.name; r.code = m.code; r.group_name = m.group_name || '未分组'; }
  });
}

async function submit() {
  const picked = checkedRows.value;
  if (!picked.length) return toastError('请先勾选要录入的成员');
  for (const r of picked) {
    const n = Number(r.amount);
    if (!n || n < 1 || n > 100000) return toastError(`${r.name} 的分值需为 1-100000`);
  }
  busy.value = true;
  try {
    const d = await call('/pointshub/admin/ledger/batch', {
      method: 'POST',
      admin: true,
      body: {
        items: picked.map((r) => ({
          member_id: r.member_id,
          reward: r.reward,
          amount: Number(r.amount),
          category: r.category,
          reason: (r.reason || '').trim(),
          tags: r.tags,
        })),
      },
    });
    const fails = d.failed || [];
    if (!fails.length) {
      toast(`已添加 ${d.success} 条${terms.value.points}记录`);
      rows.value = [];
      result.value = null;
    } else {
      toast(`成功 ${d.success} 条，失败 ${fails.length} 条`);
      const ids = new Set(fails.map((f) => f.member_id));
      rows.value = rows.value.filter((r) => ids.has(r.member_id));
      result.value = { success: d.success || 0, failed: fails };
    }
    await refreshBalances();
  } catch (e) { /* toast 已提示 */ } finally { busy.value = false; }
}
</script>

<template>
  <Shell>
    <div class="batch-page">
      <div class="pane">
        <div class="batch-head">
          <div>
            <h3>批量录入{{ terms.points }}</h3>
            <p>按{{ terms.group }}加载成员，逐人填写分值；也可以用一键设置把分值与分类套用到全部。</p>
          </div>
          <router-link class="btn gh sm" to="/a/points"><Icon name="back" style="width:13px;height:13px" />返回流水</router-link>
        </div>

        <div class="pick-row">
          <div class="fld">
            <label>{{ terms.group }}</label>
            <select v-model="group">
              <option value="">全部{{ terms.group }}</option>
              <option v-for="g in groups" :key="g.name" :value="g.name">{{ g.name }}（{{ g.count }} 人）</option>
            </select>
          </div>
          <div class="fld">
            <label>搜索成员（可选）</label>
            <input v-model="kw" placeholder="姓名或编号" @keyup.enter="loadRows" />
          </div>
          <button class="btn pri loadbtn" :disabled="loading || !groupMembers.length" @click="loadRows">加载到列表</button>
          <span class="pick-count">当前范围 {{ groupMembers.length }} 人</span>
        </div>

        <div class="quickbar">
          <span class="qb-title">批量设置</span>
          <span class="qb-hint">勾选要批量改的字段，未勾的保持原值</span>
          <div class="qb-unit">
            <label class="qb-chk"><input type="checkbox" v-model="quick.applyReward" /><span>类型</span></label>
            <div class="mseg">
              <button type="button" class="in" :class="{ on: quick.reward }" @click="quick.reward = true">加分</button>
              <button type="button" class="out" :class="{ on: !quick.reward }" @click="quick.reward = false">扣分</button>
            </div>
          </div>
          <div class="qb-unit">
            <label class="qb-chk"><input type="checkbox" v-model="quick.applyAmount" /><span>积分</span></label>
            <input v-model="quick.amount" inputmode="numeric" placeholder="分值" />
          </div>
          <div class="qb-unit">
            <label class="qb-chk"><input type="checkbox" v-model="quick.applyCategory" /><span>分类</span></label>
            <select v-model="quick.category">
              <option value="">按类型默认</option>
              <option v-for="c in categoryOptions" :key="c" :value="c">{{ c }}</option>
            </select>
          </div>
          <div class="qb-unit reason-unit">
            <label class="qb-chk"><input type="checkbox" v-model="quick.applyReason" /><span>备注</span></label>
            <textarea v-model="quick.reason" rows="2" maxlength="255" placeholder="批量备注（可选，可多行）"></textarea>
          </div>
          <div class="qb-unit tags-unit">
            <label class="qb-chk"><input type="checkbox" v-model="quick.applyTags" /><span>标签</span></label>
            <div class="tagbox">
              <span v-for="t in quick.tags" :key="t" class="ptag">{{ t }}<button type="button" aria-label="移除标签" @click="removeQuickTag(t)">×</button></span>
              <input v-model="quick.tagInput" maxlength="16" placeholder="回车添加" @keydown="onQuickTagKey" @blur="addQuickTag" />
            </div>
          </div>
          <button class="btn gh sm apply-btn" :disabled="!rows.length" @click="applyAll">应用到全部</button>
        </div>
      </div>

      <div class="pane batch-list">
        <div class="list-head">
          <label class="chk"><input type="checkbox" :checked="allChecked" @change="toggleAll" />全选</label>
          <span class="lsum">已选 {{ checkedRows.length }} / {{ rows.length }} 人</span>
          <button v-if="rows.length" class="linkbtn" @click="clearRows">清空列表</button>
        </div>

        <div v-if="loading && !rows.length" class="batch-empty">正在加载{{ terms.member }}…</div>
        <div v-else-if="!rows.length" class="batch-empty">还没有成员<br />选择{{ terms.group }}后点「加载到列表」，再逐人填写{{ terms.points }}</div>

        <div v-else class="btable-wrap">
          <table class="btable">
            <thead>
              <tr>
                <th class="th-chk"></th>
                <th>{{ terms.member }}</th>
                <th>{{ terms.group }}</th>
                <th>类型</th>
                <th class="th-amt">积分</th>
                <th>分类</th>
                <th>备注</th>
                <th>标签</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in rows" :key="r.member_id" :class="{ off: !r.checked }">
                <td><input type="checkbox" v-model="r.checked" :aria-label="'选择 ' + r.name" /></td>
                <td><div class="bm"><b>{{ r.name }}</b><span>{{ r.code }} · 余额 {{ r.balance }}</span></div></td>
                <td class="bgroup">{{ r.group_name }}</td>
                <td>
                  <div class="mseg">
                    <button type="button" class="in" :class="{ on: r.reward }" @click="setRowReward(r, true)">加</button>
                    <button type="button" class="out" :class="{ on: !r.reward }" @click="setRowReward(r, false)">扣</button>
                  </div>
                </td>
                <td><input class="inp amt" v-model="r.amount" inputmode="numeric" :aria-label="r.name + ' 分值'" /></td>
                <td>
                  <select class="inp cat" v-model="r.category">
                    <option value="">按类型默认</option>
                    <option v-for="c in categoryOptions" :key="c" :value="c">{{ c }}</option>
                  </select>
                </td>
                <td><textarea class="inp reason-ta" v-model="r.reason" rows="2" maxlength="255" placeholder="可选"></textarea></td>
                <td>
                  <div class="tagbox rowtag">
                    <span v-for="t in r.tags" :key="t" class="ptag">{{ t }}<button type="button" aria-label="移除标签" @click="removeRowTag(r, t)">×</button></span>
                    <input v-model="r.tagInput" maxlength="16" placeholder="标签" @keydown="(e) => onRowTagKey(r, e)" @blur="addRowTag(r)" />
                  </div>
                </td>
                <td><button class="row-x" type="button" :aria-label="'移除 ' + r.name" @click="removeRow(r.member_id)"><Icon name="x" /></button></td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-if="rows.length" class="bcards">
          <article v-for="r in rows" :key="r.member_id" class="brow-card" :class="{ off: !r.checked }">
            <div class="brow-head">
              <input type="checkbox" v-model="r.checked" :aria-label="'选择 ' + r.name" />
              <span class="ua">{{ r.name[0] }}</span>
              <span class="brow-id"><b>{{ r.name }}</b><span>{{ r.code }} · 余额 {{ r.balance }}</span></span>
              <button class="row-x" type="button" @click="removeRow(r.member_id)"><Icon name="x" /></button>
            </div>
            <div class="brow-meta">{{ r.group_name }}</div>
            <div class="bfields">
              <label class="bf">
                <span>类型</span>
                <div class="mseg">
                  <button type="button" class="in" :class="{ on: r.reward }" @click="setRowReward(r, true)">加分</button>
                  <button type="button" class="out" :class="{ on: !r.reward }" @click="setRowReward(r, false)">扣分</button>
                </div>
              </label>
              <label class="bf"><span>积分</span><input class="inp" v-model="r.amount" inputmode="numeric" /></label>
              <label class="bf full">
                <span>分类</span>
                <select class="inp" v-model="r.category">
                  <option value="">按类型默认</option>
                  <option v-for="c in categoryOptions" :key="c" :value="c">{{ c }}</option>
                </select>
              </label>
              <label class="bf full"><span>备注</span><textarea class="inp reason-ta" v-model="r.reason" rows="2" maxlength="255" placeholder="可选"></textarea></label>
              <label class="bf full"><span>标签（回车添加）</span>
                <div class="tagbox">
                  <span v-for="t in r.tags" :key="t" class="ptag">{{ t }}<button type="button" aria-label="移除标签" @click="removeRowTag(r, t)">×</button></span>
                  <input v-model="r.tagInput" maxlength="16" placeholder="如：安全、5S" @keydown="(e) => onRowTagKey(r, e)" @blur="addRowTag(r)" />
                </div>
              </label>
            </div>
          </article>
        </div>

        <div v-if="result && result.failed.length" class="batch-fails">
          <div class="bfail-h">成功 {{ result.success }} 条，失败 {{ result.failed.length }} 条</div>
          <div v-for="f in result.failed" :key="f.member_id" class="srow">
            <span>{{ f.member_name || '成员' }}<template v-if="f.member_code">（{{ f.member_code }}）</template></span>
            <span class="bfail-msg">{{ f.message }}</span>
          </div>
        </div>
      </div>
    </div>

    <div class="batch-bottom">
      <div class="bbar">
        <span class="sum">已选 {{ checkedRows.length }} 人</span>
        <div class="qb-unit">
          <label class="qb-chk"><input type="checkbox" v-model="quick.applyReward" /><span>类型</span></label>
          <div class="mseg">
            <button type="button" class="in" :class="{ on: quick.reward }" @click="quick.reward = true">加分</button>
            <button type="button" class="out" :class="{ on: !quick.reward }" @click="quick.reward = false">扣分</button>
          </div>
        </div>
        <div class="qb-unit">
          <label class="qb-chk"><input type="checkbox" v-model="quick.applyAmount" /><span>积分</span></label>
          <input v-model="quick.amount" inputmode="numeric" placeholder="分值" />
        </div>
        <div class="qb-unit">
          <label class="qb-chk"><input type="checkbox" v-model="quick.applyCategory" /><span>分类</span></label>
          <select v-model="quick.category">
            <option value="">按类型默认</option>
            <option v-for="c in categoryOptions" :key="c" :value="c">{{ c }}</option>
          </select>
        </div>
        <div class="qb-unit reason-unit">
          <label class="qb-chk"><input type="checkbox" v-model="quick.applyReason" /><span>备注</span></label>
          <textarea v-model="quick.reason" rows="2" maxlength="255" placeholder="批量备注（可选，可多行）"></textarea>
        </div>
        <div class="qb-unit tags-unit">
          <label class="qb-chk"><input type="checkbox" v-model="quick.applyTags" /><span>标签</span></label>
          <div class="tagbox">
            <span v-for="t in quick.tags" :key="t" class="ptag">{{ t }}<button type="button" aria-label="移除标签" @click="removeQuickTag(t)">×</button></span>
            <input v-model="quick.tagInput" maxlength="16" placeholder="回车添加" @keydown="onQuickTagKey" @blur="addQuickTag" />
          </div>
        </div>
        <button class="btn gh sm apply-btn" :disabled="!rows.length" @click="applyAll">应用到全部</button>
        <button class="btn pri addbtn" :disabled="busy || !checkedRows.length" @click="submit">
          {{ busy ? '添加中…' : `添加 ${checkedRows.length} 条` }}
        </button>
      </div>
    </div>
  </Shell>
</template>

<style scoped>
.batch-page { padding-bottom: 86px; }
.batch-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; padding: 16px 18px 0; flex-wrap: wrap; }
.batch-head h3 { font-size: calc(15px * var(--font-scale, 1)); font-weight: 800; }
.batch-head p { font-size: calc(11px * var(--font-scale, 1)); color: var(--muted); margin-top: 4px; line-height: 1.6; }

.pick-row { display: grid; grid-template-columns: 1.2fr 1fr auto auto; gap: 10px; align-items: end; padding: 14px 18px 14px; }
.pick-row .fld { margin: 0; }
.pick-row .fld label { font-size: calc(10.5px * var(--font-scale, 1)); margin-bottom: 5px; }
.pick-row .fld input, .pick-row .fld select { height: 38px; font-size: calc(13px * var(--font-scale, 1)); padding: 0 11px; }
.pick-row .loadbtn { height: 38px; white-space: nowrap; }
.pick-count { font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); align-self: center; padding-bottom: 10px; white-space: nowrap; }

.quickbar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin: 0 14px 14px; padding: 9px 11px; border: 1px dashed color-mix(in srgb, var(--b500) 30%, var(--line)); background: color-mix(in srgb, var(--b50) 45%, var(--card)); border-radius: 12px; }
.qb-title { font-size: calc(10.5px * var(--font-scale, 1)); font-weight: 800; color: var(--ink2); }
.qb-hint { font-size: calc(10px * var(--font-scale, 1)); color: var(--muted); }
.qb-unit { display: inline-flex; align-items: center; gap: 6px; }
.qb-chk { display: inline-flex; align-items: center; gap: 4px; font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); white-space: nowrap; cursor: pointer; user-select: none; }
.qb-chk input { width: 14px; height: 14px; accent-color: var(--b600); cursor: pointer; }
.qb-unit > input { width: 72px; height: 30px; border: 1px solid var(--line); background: var(--card); border-radius: 8px; padding: 0 8px; font-size: calc(12px * var(--font-scale, 1)); color: var(--ink); outline: none; }
.qb-unit > select { max-width: 132px; height: 30px; border: 1px solid var(--line); background: var(--card); border-radius: 8px; padding: 0 8px; font-size: calc(12px * var(--font-scale, 1)); color: var(--ink); outline: none; }
.qb-unit > textarea { width: 180px; height: 40px; border: 1px solid var(--line); background: var(--card); border-radius: 8px; padding: 5px 8px; font-size: calc(12px * var(--font-scale, 1)); color: var(--ink); outline: none; resize: vertical; line-height: 1.5; font-family: inherit; }
.tags-unit { align-items: flex-start; }
.tags-unit .tagbox { min-width: 200px; }
.tagbox { display: flex; flex-wrap: wrap; align-items: center; gap: 5px; min-height: 38px; padding: 4px 8px; border: 1.5px solid var(--line); border-radius: 9px; background: var(--card2); }
.tagbox:focus-within { border-color: var(--b500); background: var(--card); }
.tagbox input { flex: 1; min-width: 90px; height: 28px; border: 0; outline: 0; background: transparent; padding: 0; font-size: calc(12.5px * var(--font-scale, 1)); color: var(--ink); }
.ptag { display: inline-flex; align-items: center; gap: 2px; padding: 2px 7px; border-radius: 999px; background: var(--b50); color: var(--b600); font-size: calc(10.5px * var(--font-scale, 1)); line-height: 1.6; font-weight: 600; white-space: nowrap; }
.ptag button { border: 0; background: none; color: var(--b600); cursor: pointer; font-size: calc(13px * var(--font-scale, 1)); line-height: 1; padding: 0 2px; }

.mseg { display: inline-flex; background: var(--card2); border: 1px solid var(--line); border-radius: 8px; padding: 2px; }
.mseg button { border: 0; background: none; padding: 4px 9px; border-radius: 6px; font-size: calc(10.5px * var(--font-scale, 1)); font-weight: 700; color: var(--muted); cursor: pointer; line-height: 1.5; }
.mseg button.on.in { background: color-mix(in srgb, var(--ok) 14%, transparent); color: var(--ok); }
.mseg button.on.out { background: color-mix(in srgb, var(--bad) 14%, transparent); color: var(--bad); }

.list-head { display: flex; align-items: center; gap: 12px; padding: 12px 16px; border-bottom: 1px solid var(--line2); }
.chk { display: inline-flex; align-items: center; gap: 6px; font-size: calc(11px * var(--font-scale, 1)); font-weight: 700; color: var(--ink2); cursor: pointer; }
.chk input, .btable input[type="checkbox"], .brow-head input[type="checkbox"] { width: 16px; height: 16px; accent-color: var(--b600); cursor: pointer; }
.lsum { font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); }
.linkbtn { margin-left: auto; border: 0; background: none; color: var(--b600); font-size: calc(10.5px * var(--font-scale, 1)); font-weight: 700; cursor: pointer; padding: 0; }

.batch-empty { padding: 44px 16px; text-align: center; color: var(--muted); font-size: calc(11.5px * var(--font-scale, 1)); line-height: 2; }

.btable-wrap { overflow-x: auto; }
.btable { width: 100%; border-collapse: collapse; font-size: calc(12px * var(--font-scale, 1)); }
.btable th { text-align: left; font-size: calc(10px * var(--font-scale, 1)); font-weight: 800; color: var(--muted); padding: 9px 8px; background: var(--card2); border-bottom: 1px solid var(--line); white-space: nowrap; }
.btable td { padding: 7px 8px; border-bottom: 1px solid var(--line2); vertical-align: middle; }
.btable tr.off { opacity: .5; }
.btable .th-chk { width: 34px; }
.btable .th-amt { text-align: right; }
.bm { display: flex; flex-direction: column; gap: 1px; min-width: 110px; }
.bm b { font-size: calc(12px * var(--font-scale, 1)); color: var(--ink); }
.bm span { font-size: calc(9.5px * var(--font-scale, 1)); color: var(--muted); }
.bgroup { font-size: calc(11px * var(--font-scale, 1)); color: var(--ink2); white-space: nowrap; }
.inp { width: 100%; height: 32px; border: 1.5px solid var(--line); border-radius: 8px; background: var(--card2); padding: 0 8px; font-size: calc(12.5px * var(--font-scale, 1)); color: var(--ink); outline: none; }
.inp:focus { border-color: var(--b500); background: var(--card); }
.inp.amt { width: 76px; text-align: right; font-variant-numeric: tabular-nums; }
.inp.cat { width: 118px; }
.inp.reason-ta { height: auto; min-height: 52px; padding: 6px 8px; line-height: 1.5; resize: vertical; font-family: inherit; }
.btable td .rowtag { min-width: 150px; width: 180px; }
.row-x { width: 28px; height: 28px; border-radius: 8px; border: 0; background: none; color: var(--muted); display: inline-flex; align-items: center; justify-content: center; cursor: pointer; }
.row-x .ic { width: 14px; height: 14px; }
.row-x:hover { background: var(--badbg); color: var(--bad); }

.bcards { display: none; }
.brow-card { border: 1px solid var(--line); border-radius: 12px; background: var(--card); margin: 0 10px 8px; padding: 10px; }
.brow-card.off { opacity: .55; }
.brow-head { display: flex; align-items: center; gap: 8px; }
.brow-head .ua { width: 32px; height: 32px; border-radius: 9px; font-size: calc(11.5px * var(--font-scale, 1)); }
.brow-id { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 1px; }
.brow-id b { font-size: calc(12.5px * var(--font-scale, 1)); color: var(--ink); }
.brow-id span { font-size: calc(9.5px * var(--font-scale, 1)); color: var(--muted); }
.brow-meta { font-size: calc(10px * var(--font-scale, 1)); color: var(--muted); margin: 5px 0 0 24px; }
.bfields { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-top: 9px; }
.bf { display: block; min-width: 0; }
.bf > span { display: block; font-size: calc(9.5px * var(--font-scale, 1)); color: var(--muted); margin-bottom: 3px; }
.bf.full { grid-column: 1 / -1; }
.bf .mseg { width: 100%; }
.bf .mseg button { flex: 1; padding: 5px 0; }

.batch-fails { margin: 10px 14px 14px; padding: 10px 12px; border: 1px solid color-mix(in srgb, var(--bad) 35%, var(--line)); background: var(--badbg); border-radius: 10px; }
.bfail-h { font-size: calc(11.5px * var(--font-scale, 1)); font-weight: 800; color: var(--bad); margin-bottom: 3px; }
.bfail-msg { font-size: calc(10.5px * var(--font-scale, 1)); color: var(--bad); }

.batch-bottom { position: fixed; left: 224px; right: 0; bottom: 0; z-index: 18; background: color-mix(in srgb, var(--card) 94%, transparent); backdrop-filter: blur(10px); border-top: 1px solid var(--line); padding: 10px 24px calc(10px + env(safe-area-inset-bottom, 0px)); }
.bbar { max-width: 1180px; margin: 0 auto; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.bbar .sum { font-size: calc(10.5px * var(--font-scale, 1)); color: var(--muted); white-space: nowrap; }
.bbar .addbtn { margin-left: auto; white-space: nowrap; }

@media (max-width: 1023px) {
  .batch-bottom { left: 72px; }
}
@media (max-width: 900px) {
  .pick-row { grid-template-columns: 1fr 1fr; }
  .pick-row .loadbtn { grid-column: 1 / -1; }
  .pick-count { grid-column: 1 / -1; padding-bottom: 0; }
}
@media (max-width: 767px) {
  .batch-page { padding-bottom: 150px; }
  .batch-bottom { left: 0; padding: 8px 12px calc(8px + env(safe-area-inset-bottom, 0px)); }
  .pick-row { padding: 12px; }
  .quickbar { margin: 0 10px 10px; }
  .qb-hint { display: none; }
  .btable-wrap { display: none; }
  .bcards { display: block; padding-top: 10px; }
  .bbar { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
  .bbar .sum { flex: 1 1 auto; }
  .bbar .qb-unit > input { flex: 1; min-width: 0; width: auto; }
  .bbar .qb-unit > select { flex: 1; min-width: 0; max-width: none; }
  .bbar .qb-unit > textarea { flex: 1; min-width: 0; width: auto; }
  .bbar .tags-unit, .quickbar .tags-unit, .bbar .reason-unit, .quickbar .reason-unit { flex: 1 1 100%; }
  .bbar .tags-unit .tagbox, .quickbar .tags-unit .tagbox { width: 100%; min-width: 0; }
  .bbar .reason-unit > textarea, .quickbar .reason-unit > textarea { width: 100%; }
  .bbar .apply-btn { flex: 1 1 40%; }
  .bbar .addbtn { flex: 1 1 40%; margin-left: 0; }
}
</style>
