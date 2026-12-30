<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call, upload } from '../../api.js';
import { toast, toastError, confirmSheet } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import DataList from '../../components/DataList.vue';
import { terms } from '../../terms.js';
import { assetUrl } from '../../utils/assetUrl.js';
import { prepareGiftImage } from '../../utils/imageCompress.js';

const rows = ref([]);
const loading = ref(true);
const editing = ref(null);      // null | {} 新增 | row 编辑
const form = ref({ name: '', kind: 'physical', cost: 10, stock: 10, image: '' });
const busy = ref(false);
const uploading = ref(false);
const adjust = ref(null);       // { row, delta, note }
const detail = ref(null);       // 礼品详情：reward + summary + logs
const kindLabel = { physical: '实物', voucher: '券码', entitlement: '权益' };
const allowedKinds = ref(['physical']); // 业务配置「权益类型」里勾选的类型
const stockKindLabel = { init: '期初', in: '入库', out: '出库', redeem: '兑换出库', edit: '编辑调整' };
// 下拉只列已启用类型；编辑历史礼品时保留它原来的类型选项，避免配置收窄后无法保存。
const kinds = computed(() => {
  const list = allowedKinds.value.slice();
  if (form.value.kind && !list.includes(form.value.kind)) list.push(form.value.kind);
  return list.map((k) => [k, kindLabel[k] || k]);
});
const keepDisabledKind = computed(() => {
  const r = editing.value;
  return !!(r && r.id && form.value.kind && r.kind === form.value.kind && !allowedKinds.value.includes(form.value.kind));
});
const formDisabledKind = computed(() => !!(form.value.kind && !allowedKinds.value.includes(form.value.kind)));

async function load() {
  loading.value = true;
  try {
    const d = await call('/pointshub/admin/rewards', { admin: true });
    rows.value = d.items || [];
    if (Array.isArray(d.allowed_kinds) && d.allowed_kinds.length) allowedKinds.value = d.allowed_kinds;
  }
  catch (e) { rows.value = []; }
  finally { loading.value = false; }
}
onMounted(load);

function openCreate() { editing.value = {}; form.value = { name: '', kind: allowedKinds.value[0] || 'physical', cost: 10, stock: 10, image: '' }; }
function openEdit(r) { editing.value = r; form.value = { name: r.name, kind: r.kind, cost: r.cost, stock: r.stock, image: r.image || '' }; }
async function pickImage(e) {
  const original = e.target.files && e.target.files[0];
  if (!original) return;
  uploading.value = true;
  try {
    let prepared;
    try { prepared = await prepareGiftImage(original); }
    catch (err) { toastError((err && err.message) || '图片处理失败，请换一张图片重试'); return; }
    const fd = new FormData(); fd.append('file', prepared);
    try {
      const d = await upload('/pointshub/admin/uploads', fd, { admin: true });
      form.value.image = d.path;
      toast(prepared !== original ? '图片已压缩并上传' : '图片已上传');
    } catch (err) { /* upload 内部已 toastError */ }
  } finally { uploading.value = false; e.target.value = ''; }
}
async function save() {
  if (!form.value.name.trim()) return toastError('请填写名称');
  if (formDisabledKind.value && !keepDisabledKind.value) {
    const label = kindLabel[form.value.kind] || form.value.kind;
    return toastError('当前未启用「' + label + '」类型，请改选其他已启用类型，或先到「业务配置 → 权益类型」勾选启用');
  }
  busy.value = true;
  try {
    const stock = form.value.stock === '' || form.value.stock == null ? null : Number(form.value.stock);
    const body = { name: form.value.name, kind: form.value.kind, cost: Number(form.value.cost) || 0, stock, image: form.value.image };
    if (editing.value.id) await call('/pointshub/admin/rewards/' + editing.value.id, { method: 'PUT', body, admin: true });
    else await call('/pointshub/admin/rewards', { method: 'POST', body, admin: true });
    toast(editing.value.id ? '已保存' : '已上架');
    editing.value = null;
    load();
  } catch (e) { /* toast 已提示 */ } finally { busy.value = false; }
}
async function toggle(r) {
  await call('/pointshub/admin/rewards/' + r.id, { method: 'PUT', body: { name: r.name, kind: r.kind, image: r.image, cost: r.cost, stock: r.stock, active: !r.active }, admin: true });
  toast('已更新'); load();
}
async function del(r) {
  if (!(await confirmSheet('删除' + terms.value.reward, '存在兑换记录的' + terms.value.reward + '不可删除（只能下架），记录永久保存。', '尝试删除'))) return;
  try { await call('/pointshub/admin/rewards/' + r.id, { method: 'DELETE', admin: true }); toast('已删除'); load(); } catch (e) { /* toast 已提示 */ }
}
async function doAdjust() {
  if (!adjust.value) return;
  const d = Number(adjust.value.delta) || 0;
  if (!d) return toastError('请输入调整数量');
  const rid = adjust.value.row.id;
  try {
    await call('/pointshub/admin/rewards/' + rid + '/stock-adjust', { method: 'POST', body: { delta: d, note: adjust.value.note || '' }, admin: true });
    toast(d > 0 ? '已入库 ' + d : '已出库 ' + (-d));
    adjust.value = null;
    await load();
    if (detail.value && detail.value.reward.id === rid) await openDetail({ id: rid });
  } catch (e) { /* toast 已提示 */ }
}

function openAdjust(r, delta) { adjust.value = { row: r, delta, note: '' }; }

function fmtTime(t) {
  if (!t) return '—';
  const d = new Date(t);
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}/${p(d.getMonth() + 1)}/${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

async function openDetail(r) {
  try {
    detail.value = await call('/pointshub/admin/rewards/' + r.id, { admin: true });
  } catch (e) { /* toast 已提示 */ }
}
function editFromDetail() {
  const r = detail.value.reward;
  detail.value = null;
  openEdit(r);
}
function stockText(s) { return s == null ? '不限量' : s; }
const cols = computed(() => [
  { key: 'image', label: '封面', width: '140px', mobile: 'hide' },
  { key: 'name', label: terms.value.reward, role: 'title' },
  { key: 'kind', label: '类型', mobile: 'hide' },
  { key: 'cost', label: '所需' + terms.value.points, class: 'num', metric: true },
  { key: 'stock', label: '库存', class: 'num' },
  { key: 'status', label: '状态', role: 'status' },
  { key: 'actions', label: '操作', role: 'actions', align: 'center' },
]);
</script>

<template>
  <Shell>
    <div class="pane">
      <div class="pane-h"><h3>{{ terms.reward }}库</h3><button class="btn pri sm" @click="openCreate">＋ 新增{{ terms.reward }}</button></div>
      <DataList :columns="cols" :rows="rows" row-key="id" :loading="loading" :empty-text="'暂无' + terms.reward + '，点右上新增'">
        <template #cell-image="{ row: r }">
          <span class="gift-cover gift-thumb" :style="r.image ? '' : '--g1:#6366f1;--g2:#a855f7'" @click="openDetail(r)">
            <img v-if="r.image" :src="assetUrl(r.image)" :alt="r.name" loading="lazy" decoding="async" />
            <Icon v-else :name="r.kind === 'physical' ? 'cup' : r.kind === 'voucher' ? 'ticket' : 'shield'" style="width:30px;height:30px;color:#fff" />
          </span>
        </template>
        <template #mobile-cover="{ row: r }">
          <span class="gift-cover gift-thumb gift-cover-mobile" :style="r.image ? '' : '--g1:#6366f1;--g2:#a855f7'" @click="openDetail(r)">
            <img v-if="r.image" :src="assetUrl(r.image)" :alt="r.name" loading="lazy" decoding="async" />
            <Icon v-else :name="r.kind === 'physical' ? 'cup' : r.kind === 'voucher' ? 'ticket' : 'shield'" style="width:34px;height:34px;color:#fff" />
          </span>
        </template>
        <template #mobile-title="{ row: r }">
          <span class="dl-id gift-link" @click="openDetail(r)"><b>{{ r.name }}</b><span>{{ kindLabel[r.kind] || r.kind }}</span></span>
        </template>
        <template #cell-name="{ row: r }"><b class="gift-link" @click="openDetail(r)">{{ r.name }}</b></template>
        <template #cell-kind="{ row: r }"><span class="pill" :class="r.kind === 'physical' ? 'ok' : 'wait'">{{ kindLabel[r.kind] || r.kind }}</span></template>
        <template #cell-cost="{ row: r }"><b class="num" style="font-weight:800">{{ r.cost }}</b></template>
        <template #cell-stock="{ row: r }">{{ stockText(r.stock) }}</template>
        <template #cell-status="{ row: r }"><span class="pill" :class="r.active ? 'ok' : 'no'">{{ r.active ? '上架中' : '已下架' }}</span></template>
        <template #cell-actions="{ row: r }">
          <button class="btn gh sm" @click="openEdit(r)">编辑</button>
          <button v-if="r.stock != null" class="btn gh sm" @click="openAdjust(r, 10)">库存</button>
          <button class="btn gh sm" @click="toggle(r)">{{ r.active ? '下架' : '上架' }}</button>
          <button class="btn gh sm" @click="del(r)">删除</button>
        </template>
      </DataList>
    </div>

    <!-- 新增 / 编辑 -->
    <div v-if="editing" class="mask" @click.self="editing = null">
      <div class="sheet" style="max-height:90vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">{{ editing.id ? '编辑' : '新增' }}{{ terms.reward }}</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 14px">名称、图片、所需{{ terms.points }}、库存；图片将随备份一起迁移</div>
        <div class="fld"><label>名称</label><input v-model="form.name" placeholder="如 保温杯 500ml" /></div>
        <div class="imgpick">
          <div class="imgprev" :style="form.image ? '' : '--g1:#6366f1;--g2:#a855f7'">
            <img v-if="form.image" :src="assetUrl(form.image)" alt="礼品图片" />
            <Icon v-else name="cup" style="width:24px;height:24px;color:#fff" />
          </div>
          <div style="flex:1;min-width:0">
            <label class="btn gh sm" style="cursor:pointer">{{ uploading ? '处理中…' : (form.image ? '更换图片' : '上传图片') }}<input type="file" accept="image/*" style="display:none" @change="pickImage" /></label>
            <div class="kbadge" style="margin-top:6px">支持 jpg/png/gif/webp，单张最大 20MB，上传时自动压缩大图；不传则用类型默认图</div>
            <button v-if="form.image" class="btn sm" style="color:var(--bad);padding:4px 0;margin-top:4px" @click="form.image = ''">移除图片</button>
          </div>
        </div>
        <div style="display:flex;gap:10px">
          <div class="fld" style="flex:1"><label>类型</label><select v-model="form.kind"><option v-for="k in kinds" :key="k[0]" :value="k[0]">{{ k[1] }}{{ allowedKinds.includes(k[0]) ? '' : '（当前未启用，保留原类型可保存）' }}</option></select></div>
          <div class="fld" style="flex:1"><label>所需{{ terms.points }}</label><input v-model="form.cost" inputmode="numeric" /></div>
        </div>
        <div v-if="formDisabledKind" style="font-size:calc(11px * var(--font-scale, 1));line-height:1.65;background:color-mix(in srgb,var(--bad) 9%,var(--card));color:var(--bad);border-radius:10px;padding:9px 11px;margin:2px 0 10px">
          <template v-if="keepDisabledKind">当前未启用「{{ kindLabel[form.kind] || form.kind }}」类型：保留原类型仍可保存；如需新建该类型{{ terms.reward }}，请先到</template>
          <template v-else>当前未启用「{{ kindLabel[form.kind] || form.kind }}」类型，请改选其他已启用类型，或先到</template>
          <router-link to="/a/config" style="text-decoration:underline;font-weight:700" @click="editing = null">业务配置 → 权益类型</router-link> 中勾选启用。
        </div>
        <div class="fld"><label>库存（留空为不限量）</label><input v-model="form.stock" inputmode="numeric" placeholder="不限量" /></div>
        <button class="btn pri block" :disabled="busy" @click="save">{{ busy ? '保存中…' : '保存' }}</button>
        <button class="btn block" style="margin-top:8px;color:var(--muted)" @click="editing = null">取消</button>
      </div>
    </div>

    <!-- 礼品详情：库存与出入库明细 -->
    <div v-if="detail" class="mask" @click.self="detail = null">
      <div class="sheet gift-detail">
        <div class="grab" />
        <div class="gd-head">
          <span class="gd-thumb" :style="detail.reward.image ? '' : '--g1:#6366f1;--g2:#a855f7'">
            <img v-if="detail.reward.image" :src="assetUrl(detail.reward.image)" :alt="detail.reward.name" decoding="async" />
            <Icon v-else :name="detail.reward.kind === 'physical' ? 'cup' : detail.reward.kind === 'voucher' ? 'ticket' : 'shield'" style="width:24px;height:24px;color:#fff" />
          </span>
          <div class="gd-title">
            <b>{{ detail.reward.name }}</b>
            <div class="gd-pills">
              <span class="pill" :class="detail.reward.kind === 'physical' ? 'ok' : 'wait'">{{ kindLabel[detail.reward.kind] || detail.reward.kind }}</span>
              <span class="pill" :class="detail.reward.active ? 'ok' : 'no'">{{ detail.reward.active ? '上架中' : '已下架' }}</span>
              <span class="pill">{{ detail.reward.cost }} 分</span>
            </div>
          </div>
        </div>

        <div class="gd-stats">
          <div class="gd-stat"><b>{{ stockText(detail.reward.stock) }}</b><span>当前库存</span></div>
          <div class="gd-stat"><b class="in">{{ detail.summary.total_in }}</b><span>累计入库</span></div>
          <div class="gd-stat"><b class="out">{{ detail.summary.total_out }}</b><span>累计出库</span></div>
        </div>

        <div class="gd-actions">
          <button v-if="detail.reward.stock != null" class="btn pri sm" @click="openAdjust(detail.reward, 10)">入库</button>
          <button v-if="detail.reward.stock != null" class="btn gh sm" @click="openAdjust(detail.reward, -1)">出库</button>
          <button class="btn gh sm" @click="editFromDetail">编辑礼品</button>
        </div>

        <div class="gd-section"><span>出入库明细</span><em>最近 50 条</em></div>
        <div v-if="detail.logs.length" class="gd-logs">
          <div v-for="l in detail.logs" :key="l.id" class="gd-log">
            <span class="gd-tag" :class="l.delta > 0 ? 'in' : 'out'">{{ stockKindLabel[l.kind] || (l.delta > 0 ? '入库' : '出库') }}</span>
            <div class="gd-main">
              <b :title="l.note">{{ l.note || stockKindLabel[l.kind] || '库存变动' }}</b>
              <span>{{ l.operator_name || '系统' }} · {{ fmtTime(l.occurred_at) }}</span>
            </div>
            <div class="gd-num">
              <b :class="l.delta > 0 ? 'in' : 'out'">{{ l.delta > 0 ? '+' + l.delta : l.delta }}</b>
              <span>余 {{ l.balance }}</span>
            </div>
          </div>
        </div>
        <div v-else class="gd-empty">{{ detail.reward.stock == null ? '不限量礼品不记库存流水' : '暂无出入库记录' }}</div>

        <button class="btn gh block" style="margin-top:12px" @click="detail = null">关闭</button>
      </div>
    </div>

    <!-- 库存调整 -->
    <div v-if="adjust" class="mask" @click.self="adjust = null">
      <div class="sheet">
        <div class="grab" />
        <h3 style="font-weight:800">{{ Number(adjust.delta) >= 0 ? '入库' : '出库' }}</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 14px">{{ adjust.row.name }} · 当前库存 {{ adjust.row.stock }}</div>
        <div class="fld"><label>数量（正数入库、负数出库）</label><input v-model="adjust.delta" inputmode="numeric" /></div>
        <div class="fld"><label>备注（可选）</label><input v-model="adjust.note" maxlength="255" placeholder="如：采购入库 / 活动领用" /></div>
        <button class="btn pri block" @click="doAdjust">确认</button>
        <button class="btn block" style="margin-top:8px;color:var(--muted)" @click="adjust = null">取消</button>
      </div>
    </div>
  </Shell>
</template>

<style scoped>
.gift-link { cursor: pointer; }
.gift-link:hover { color: var(--b600); text-decoration: underline; }
.gift-thumb { cursor: pointer; }
.gift-cover { display: block; position: relative; width: 120px; height: 90px; border-radius: 12px; overflow: hidden; flex-shrink: 0; background: linear-gradient(140deg, var(--g1, #6366f1), var(--g2, #a855f7)); }
.gift-cover img { position: absolute; top: 0; left: 0; width: 100%; height: 100%; object-fit: cover; display: block; }
.gift-cover svg { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); }
.gift-cover-mobile { width: 100%; height: 0; padding-top: 75%; border-radius: 0; }
.gift-detail { max-width: 580px; max-height: 90vh; overflow-y: auto; }
.gd-head { display: flex; align-items: center; gap: 12px; }
.gd-thumb { width: 144px; height: 108px; border-radius: 14px; background: linear-gradient(135deg, var(--g1, #6366f1), var(--g2, #a855f7)); display: flex; align-items: center; justify-content: center; overflow: hidden; flex-shrink: 0; }
.gd-thumb img { width: 100%; height: 100%; object-fit: cover; }
.gd-title b { font-size: calc(16px * var(--font-scale, 1)); font-weight: 800; color: var(--ink); }
.gd-pills { display: flex; flex-wrap: wrap; gap: 5px; margin-top: 5px; }
.gd-stats { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; margin: 14px 0 12px; }
.gd-stat { border: 1px solid var(--line); background: var(--card2); border-radius: 12px; padding: 10px 6px; text-align: center; }
.gd-stat b { display: block; font-size: calc(20px * var(--font-scale, 1)); font-weight: 800; font-variant-numeric: tabular-nums; color: var(--ink); }
.gd-stat b.in { color: var(--ok); }
.gd-stat b.out { color: var(--bad); }
.gd-stat span { display: block; font-size: calc(10px * var(--font-scale, 1)); color: var(--muted); margin-top: 2px; }
.gd-actions { display: flex; gap: 8px; flex-wrap: wrap; }
.gd-section { display: flex; align-items: baseline; justify-content: space-between; margin: 16px 0 8px; }
.gd-section span { font-size: calc(12px * var(--font-scale, 1)); font-weight: 800; color: var(--ink); }
.gd-section em { font-style: normal; font-size: calc(10px * var(--font-scale, 1)); color: var(--muted); }
.gd-logs { border: 1px solid var(--line); border-radius: 12px; overflow: hidden; }
.gd-log { display: flex; align-items: center; gap: 10px; padding: 10px 12px; border-bottom: 1px solid var(--line2); }
.gd-log:last-child { border-bottom: 0; }
.gd-tag { flex-shrink: 0; font-size: calc(9.5px * var(--font-scale, 1)); font-weight: 700; padding: 2px 7px; border-radius: 999px; line-height: 1.6; }
.gd-tag.in { background: var(--okbg); color: var(--ok); }
.gd-tag.out { background: var(--badbg); color: var(--bad); }
.gd-main { flex: 1; min-width: 0; }
.gd-main b { display: block; font-size: calc(11.5px * var(--font-scale, 1)); font-weight: 700; color: var(--ink2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.gd-main span { font-size: calc(9.5px * var(--font-scale, 1)); color: var(--muted); }
.gd-num { flex-shrink: 0; text-align: right; }
.gd-num b { display: block; font-size: calc(13px * var(--font-scale, 1)); font-weight: 800; font-variant-numeric: tabular-nums; }
.gd-num b.in { color: var(--ok); }
.gd-num b.out { color: var(--bad); }
.gd-num span { font-size: calc(9.5px * var(--font-scale, 1)); color: var(--muted); }
.gd-empty { border: 1px dashed var(--line); border-radius: 12px; padding: 22px 12px; text-align: center; font-size: calc(11px * var(--font-scale, 1)); color: var(--muted); }
</style>
