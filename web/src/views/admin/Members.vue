<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call, upload, downloadFile } from '../../api.js';
import { toast, toastError, confirmSheet, copyText as copyToClipboard, selectNodeText } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import QrCode from '../../components/QrCode.vue';
import DataList from '../../components/DataList.vue';
import { printCard } from '../../print.js';
import { terms } from '../../terms.js';
import { siteName } from '../../site.js';
import { appPublicBase } from '../../appBase.js';

const rows = ref([]);
const kw = ref('');
const neg = ref(false);
const showAdd = ref(false);
const moreOpen = ref(false);
const add = ref({ code: '', account: '', email: '', phone: '', name: '', group_name: '', password: '' });
const edit = ref(null);
const savingEdit = ref(false);
const busy = ref(false);
const page = ref(1);
const size = 10;
const total = ref(0);
const loading = ref(false);
const cols = computed(() => [
  { key: 'member', label: terms.value.member, role: 'title' },
  { key: 'account', label: '账号', mobile: 'hide' },
  { key: 'group_name', label: terms.value.group, mobile: 'hide' },
  { key: 'balance', label: '当前' + terms.value.points, class: 'num', metric: true },
  { key: 'status', label: '状态', role: 'status' },
  { key: 'credential', label: '查询码' },
  { key: 'actions', label: '操作', role: 'actions', align: 'center' },
]);

async function load() {
  loading.value = true;
  try {
    let url = `/pointshub/admin/members?page=${page.value}&size=${size}&q=` + encodeURIComponent(kw.value);
    if (neg.value) url += '&negative=1';
    const d = await call(url, { admin: true });
    rows.value = d.items || [];
    total.value = d.total || 0;
  } catch (e) { rows.value = []; total.value = 0; } finally { loading.value = false; }
}
// 轻入口方式：决定入口码形态与扫码后是否直登，所有二维码文案都跟随该配置。
const credMode = ref('query_code');
async function loadCredMode() {
  try {
    const cfg = await call('/business-configs', { admin: true, quiet: true });
    const row = (cfg.items || []).find((x) => x.key === 'credential_mode');
    credMode.value = row && row.value ? row.value : 'query_code';
  } catch (e) { /* 读取失败按统一码+查询码兜底 */ }
}
// 用条件返回而不是带接口键名的对象字面量：`account_password:` 这类键名会被脱敏扫描
// 误判成「口令字面量」，值其实只是页面提示文案。文案与按 credMode 选值的行为不变。
const qrHint = computed(() => {
  if (credMode.value === 'personal_qrcode') return '成员扫码即识别身份，直接进入成员端';
  if (credMode.value === 'query_code') return '成员扫码后进入查询页，需输入本人查询码，不会直接进入';
  return '此码仅供管理员扫码录分，成员端请用账号密码登录';
});
const qrHow = computed(() => {
  if (credMode.value === 'personal_qrcode') return '扫码直接进入成员端';
  if (credMode.value === 'query_code') return '成员扫码需输入本人查询码';
  return '仅供管理员扫码录分';
});

onMounted(() => { load(); loadCredMode(); });
function search() { page.value = 1; load(); }
function flip(n) { page.value = Math.max(1, Math.min(Math.ceil(total.value / size) || 1, page.value + n)); load(); }
// 余额按正负着色：正数绿色、负数红色、0 保持中性。
function balanceStyle(n) {
  if (n < 0) return 'color:var(--bad);font-weight:800';
  if (n > 0) return 'color:var(--ok);font-weight:800';
  return 'font-weight:800';
}

// 新凭证弹窗：常驻不自动关闭，方便复制或截图
const cred = ref(null);
const credCodeEl = ref(null);
const credUrlEl = ref(null);
const qrUrlEl = ref(null);
const qrCredEl = ref(null);
const entryUrlEl = ref(null);
function personalUrl(token) { return appPublicBase() + '/#/s/' + token; }
// 复制失败时自动选中对应文本节点，移动端长按即可复制。
async function copyText(text, label, node) {
  if (await copyToClipboard(text)) { toast(label + '已复制'); return; }
  if (selectNodeText(node)) toast('已自动选中，长按复制即可');
  else toastError('复制失败，请长按手动选择');
}
async function copyQrCredential() {
  if (!qrMember.value || !qrMember.value.credential) return;
  await copyText(qrMember.value.credential, '查询码', qrCredEl.value);
}

async function addOne() {
  busy.value = true;
  try {
    const d = await call('/pointshub/admin/members', { method: 'POST', body: add.value, admin: true });
    cred.value = { title: terms.value.member + '已创建', name: d.name, code: d.code, credential: d.credential, url: d.url || (d.personal_token ? personalUrl(d.personal_token) : ''), note: '请把查询码与个人码交给本人保管。' };
    add.value = { code: '', account: '', email: '', phone: '', name: '', group_name: '', password: '' };
    showAdd.value = false;
    load();
  } catch (e) { /* toast 已提示 */ } finally { busy.value = false; }
}
async function toggle(m) {
  if (m.status === 'active' && !(await confirmSheet('停用' + terms.value.member, '停用后不能再录积分与登录，历史流水保留。', '确认停用'))) return;
  await call('/pointshub/admin/members/' + m.id, { method: 'PATCH', body: { status: m.status === 'active' ? 'disabled' : 'active' }, admin: true });
  toast('已更新'); load();
}
async function reset(m) {
  if (!(await confirmSheet('重置凭证', '查询码与个人码都会重新生成，旧凭证立即失效。', '确认重置'))) return;
  const d = await call('/pointshub/admin/members/' + m.id + '/reset-credential', { method: 'POST', body: {}, admin: true });
  cred.value = { title: '凭证已重置', name: m.name, code: m.code, credential: d.credential, url: d.url || (d.personal_token ? personalUrl(d.personal_token) : ''), note: '旧查询码与个人码已立即失效。' };
  load();
}
// 删除成员必须二次确认并明确列出影响；弹窗不点遮罩关闭，避免误删。
const deleteTarget = ref(null);
const deleting = ref(false);
function askDelete(m) { deleteTarget.value = m; }
async function confirmDelete() {
  if (!deleteTarget.value || deleting.value) return;
  const m = deleteTarget.value;
  deleting.value = true;
  try {
    await call('/pointshub/admin/members/' + m.id, { method: 'DELETE', admin: true });
    toast(terms.value.member + '已删除');
    deleteTarget.value = null;
    if (rows.value.length === 1 && page.value > 1) page.value -= 1;
    load();
  } catch (e) { /* 错误提示由 api 层常驻展示，保留弹窗让管理员看清原因 */ } finally { deleting.value = false; }
}

// 成员流水抽屉
const detail = ref(null); const ledger = ref([]); const pw = ref(''); const showPw = ref(false);
async function openLedger(m) {
  detail.value = m; ledger.value = []; showPw.value = false; pw.value = '';
  const d = await call('/pointshub/admin/members/' + m.id + '/ledger?size=50', { admin: true });
  ledger.value = d.items || [];
}
function openEdit(m) { edit.value = { id: m.id, code: m.code || '', account: m.account || '', email: m.email || '', phone: m.phone || '', name: m.name || '', group_name: m.group_name || '', password: '' }; }
async function saveEdit() {
  if (!edit.value) return;
  if (!edit.value.code.trim() || !edit.value.name.trim()) return toastError('编号与姓名不能为空');
  if (edit.value.password && edit.value.password.length < 8) return toastError('密码至少 8 位');
  savingEdit.value = true;
  try {
    const body = { code: edit.value.code.trim(), account: edit.value.account.trim(), email: edit.value.email.trim(), phone: edit.value.phone.trim(), name: edit.value.name.trim(), group_name: edit.value.group_name.trim() };
    if (edit.value.password) body.password = edit.value.password;
    await call('/pointshub/admin/members/' + edit.value.id, { method: 'PATCH', body, admin: true });
    toast('已保存'); edit.value = null; load();
  } catch (e) {} finally { savingEdit.value = false; }
}
async function setPw() {
  if (!pw.value || pw.value.length < 8) return toastError('密码至少 8 位');
  await call('/pointshub/admin/members/' + detail.value.id + '/password', { method: 'POST', body: { password: pw.value }, admin: true });
  pw.value = ''; showPw.value = false; toast('密码已重置，请告知本人');
}

// 个人二维码抽屉
const qrMember = ref(null);
async function openQr(m) {
  qrMember.value = await call('/pointshub/admin/members/' + m.id + '/qrcode', { admin: true });
}
function printQr() {
  const q = qrMember.value;
  if (!q) return;
  printCard({ title: q.name, subtitle: `${q.group_name || ''} · ${q.code}`, qr: q.url, lines: [`查询码 ${q.credential}`, qrHow.value], footer: siteName.value + ' · 个人码请本人保管，遗失可在后台重置' });
}
async function copyLink() {
  await copyText(qrMember.value.url, '链接', qrUrlEl.value);
}

// 统一入口码：二维码内容固定指向 /#/q，扫码后由用户端按当前「成员使用方式」决定显示查询页还是登录页。
const entry = ref(null); const showEntry = ref(false); const entryMode = ref('account_password');
const entryCopy = computed(() => {
  if (entryMode.value === 'query_code') {
    return {
      title: '扫码查我的' + terms.value.points,
      sub: '全员扫同一个码，输入各自的查询码查看' + terms.value.points,
      lines: ['第一步：手机扫码打开查询页', '第二步：输入本人查询码', '第三步：查看' + terms.value.points + '明细与兑换商城'],
      footer: '查询码由管理员发放，请本人保管；兑换需管理员确认后发放',
    };
  }
  const label = entryMode.value === 'employee_password' ? '工号' : '账号';
  return {
    title: '扫码登录' + siteName.value,
    sub: '全员扫同一个码，打开' + label + '密码登录页',
    lines: ['第一步：手机扫码打开登录页', '第二步：输入' + label + '和密码', '第三步：查看' + terms.value.points + '明细与兑换商城'],
    footer: label + '和密码由管理员发放，请本人保管',
  };
});
async function openEntry() {
  try {
    const cfg = await call('/business-configs', { admin: true, quiet: true });
    const row = (cfg.items || []).find((x) => x.key === 'member_login_mode');
    entryMode.value = row ? row.value : 'account_password';
  } catch (e) { entryMode.value = 'account_password'; }
  entry.value = await call('/pointshub/admin/entry-code', { admin: true });
  showEntry.value = true;
}
function printEntry() {
  if (!entry.value) return;
  const c = entryCopy.value;
  printCard({ title: c.title, subtitle: c.sub, qr: entry.value.url, lines: c.lines, footer: c.footer });
}

// CSV 导入
const importResult = ref(null);
async function csv(e) {
  const f = e.target.files && e.target.files[0];
  if (!f) return;
  const fd = new FormData(); fd.append('file', f);
  try {
    const d = await upload('/pointshub/admin/members/import', fd, { admin: true });
    importResult.value = d;
    toast(`导入成功 ${d.success} 条，失败 ${d.failed} 条`);
    load();
  } catch (err) { /* toast 已提示 */ } finally { e.target.value = ''; }
}
function downloadTemplate() {
  const content = '\uFEFF' + '编号,姓名,' + terms.value.group + '\r\nW0101,张三,冲压车间\r\nW0102,李四,质检部';
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }));
  a.download = terms.value.member + '导入模板.csv'; a.click(); URL.revokeObjectURL(a.href);
}
</script>

<template>
  <Shell>
    <div class="pane">
      <div class="pane-h">
        <h3>{{ terms.member }}管理</h3>
        <div class="mh-actions" :class="{ open: moreOpen }">
          <button class="btn pri sm m-add" @click="showAdd = true">＋ 新增{{ terms.member }}</button>
          <button class="btn gh sm m-more" @click="moreOpen = !moreOpen">{{ moreOpen ? '收起' : '更多' }}</button>
          <div class="m-extra">
            <button v-if="credMode === 'query_code'" class="btn gh sm" @click="openEntry"><Icon name="scan" style="width:14px;height:14px" />入口码</button>
            <button class="btn gh sm" @click="downloadFile('/pointshub/admin/export/members', terms.member + '台账.csv')">导出 CSV</button>
            <label class="btn gh sm" style="cursor:pointer"><Icon name="box" style="width:14px;height:14px" />CSV 导入<input type="file" accept=".csv" style="display:none" @change="csv" /></label>
            <button class="btn gh sm" @click="downloadTemplate">下载模板</button>
          </div>
        </div>
      </div>
      <div class="toolrow">
        <div class="msearch">
          <Icon name="search" />
          <input v-model="kw" :placeholder="'搜索编号 / 账号 / 姓名 / ' + terms.group" @keyup.enter="search" />
          <button type="button" class="mfilter" :class="{ on: neg }" @click="neg = !neg; search()">负分筛选</button>
        </div>
        <span class="tcount">共 {{ total }} 位{{ terms.member }}</span>
      </div>
      <DataList class="members-dl" :columns="cols" :rows="rows" row-key="id" :loading="loading" :empty-text="'暂无' + terms.member + '，点右上新增或 CSV 导入'">
        <template #cell-member="{ row: m }">
          <span class="who"><span class="ua">{{ m.name[0] }}</span><span><b>{{ m.name }}</b><span>{{ m.code }}<template v-if="m.account"> · {{ m.account }}</template></span></span></span>
        </template>
        <template #cell-account="{ row: m }">{{ m.account || '—' }}</template>
        <template #mobile-title="{ row: m }">
          <span class="ua">{{ m.name[0] }}</span>
          <span class="dl-id"><b>{{ m.name }}</b><span>{{ m.code }}<template v-if="m.account"> · {{ m.account }}</template> · {{ m.group_name || '未分组' }}</span></span>
        </template>
        <template #cell-balance="{ row: m }">
          <b class="num" :style="balanceStyle(m.balance)">{{ m.balance }}</b>
        </template>
        <template #cell-status="{ row: m }">
          <span class="pill" :class="m.status === 'active' ? 'ok' : 'no'">{{ m.status === 'active' ? '正常' : '停用' }}</span>
        </template>
        <template #cell-credential="{ row: m }">
          <span class="kbadge">{{ m.status === 'active' ? '******' : '—' }}</span>
        </template>
        <template #cell-actions="{ row: m }">
          <button class="btn gh sm" @click="openEdit(m)">编辑</button>
          <button class="btn gh sm" @click="openLedger(m)">流水</button>
          <button class="btn gh sm" @click="openQr(m)">二维码</button>
          <button class="btn gh sm" @click="toggle(m)">{{ m.status === 'active' ? '停用' : '启用' }}</button>
          <button class="btn gh sm" @click="reset(m)">重置凭证</button>
          <button class="btn gh sm undo-btn del-btn" @click="askDelete(m)">删除</button>
        </template>
      </DataList>
      <div class="pager" v-if="total > size">
        <span>共 {{ total }} 人 · 第 {{ page }} / {{ Math.ceil(total / size) }} 页</span>
        <div style="display:flex;gap:6px">
          <button class="btn gh sm" :disabled="page <= 1" @click="flip(-1)">上一页</button>
          <button class="btn gh sm" :disabled="page >= Math.ceil(total / size)" @click="flip(1)">下一页</button>
        </div>
      </div>
    </div>

    <!-- 成员流水 -->
    <div v-if="detail" class="mask" @click.self="detail = null">
      <div class="sheet" style="max-height:88vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">{{ detail.name }} · {{ detail.code }}</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 12px">{{ detail.group_name }} · 当前余额 {{ detail.balance }}</div>
        <div style="display:flex;gap:8px;margin-bottom:12px;flex-wrap:wrap">
          <button class="btn gh sm" @click="showPw = !showPw">设置密码</button>
          <button class="btn gh sm" @click="downloadFile('/pointshub/admin/export/ledger?member_id=' + detail.id, terms.points + '流水_' + detail.code + '.csv')">导出此流水</button>
        </div>
        <div v-if="showPw" class="fld"><label>新密码（至少 8 位，账号密码 / 工号密码模式使用）</label><div style="display:flex;gap:8px"><input v-model="pw" type="password" placeholder="新密码" autocomplete="new-password" /><button class="btn pri sm" @click="setPw">保存</button></div></div>
        <div style="max-height:44vh;overflow-y:auto">
          <div v-for="l in ledger" :key="l.id" class="srow"><span style="flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ l.reason || l.category }}</span><b class="num" :style="l.delta >= 0 ? 'color:var(--ok)' : 'color:var(--bad)'">{{ l.delta > 0 ? '+' + l.delta : l.delta }}</b></div>
          <div v-if="!ledger.length" style="text-align:center;padding:20px;color:var(--muted);font-size:calc(12px * var(--font-scale, 1))">暂无流水</div>
        </div>
        <button class="btn gh block" style="margin-top:12px" @click="detail = null">关闭</button>
      </div>
    </div>

    <!-- 新增成员 -->
    <div v-if="showAdd" class="mask add-member-mask">
      <div class="sheet add-member-sheet"><div class="grab" /><h3 style="font-weight:800">新增{{ terms.member }}</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 14px">查询码与个人码自动生成；账号/工号密码登录请同时设置账号与密码</div>
        <div class="fld"><label>编号（工号，必填）</label><input v-model="add.code" placeholder="如 A001" /></div>
        <div class="fld"><label>姓名（必填）</label><input v-model="add.name" /></div>
        <div class="fld"><label>{{ terms.group }}（选填）</label><input v-model="add.group_name" /></div>
        <div class="fld"><label>账号（选填，账号密码登录用）</label><input v-model="add.account" placeholder="如 zhangsan；留空时可用编号登录" autocomplete="off" /></div>
        <div class="fld"><label>密码（选填，至少 8 位，账号/工号密码登录用）</label><input v-model="add.password" type="password" placeholder="留空可稍后设置" autocomplete="new-password" /></div>
        <div class="fld"><label>邮箱（选填，登录名）</label><input v-model="add.email" placeholder="如 zhangsan@example.com" autocomplete="off" /></div>
        <div class="fld"><label>手机号（选填，登录名）</label><input v-model="add.phone" placeholder="如 13800138000" autocomplete="off" /></div>
        <button class="btn pri block" :disabled="busy || !add.code || !add.name" @click="addOne">确认新增</button>
        <button class="btn block" style="margin-top:8px;color:var(--muted)" @click="showAdd = false">取消</button>
      </div>
    </div>

    <!-- 编辑成员：表单弹窗不因点遮罩/空白关闭，防止拖动选字时误关丢失内容；必须点取消/保存 -->
    <div v-if="edit" class="mask">
      <div class="sheet" style="max-height:90vh;overflow-y:auto"><div class="grab" /><h3 style="font-weight:800">编辑{{ terms.member }}</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 14px">{{ edit.name }} · {{ edit.code }}</div>
        <div class="fld"><label>编号（工号，必填）</label><input v-model="edit.code" /></div>
        <div class="fld"><label>姓名（必填）</label><input v-model="edit.name" /></div>
        <div class="fld"><label>{{ terms.group }}（选填）</label><input v-model="edit.group_name" /></div>
        <div class="fld"><label>账号（选填，账号密码登录用）</label><input v-model="edit.account" placeholder="如 zhangsan；留空时用编号登录" autocomplete="off" /></div>
        <div class="fld"><label>新密码（选填，留空不修改，至少 8 位）</label><input v-model="edit.password" type="password" placeholder="留空则保持原密码" autocomplete="new-password" /></div>
        <div class="fld"><label>邮箱（选填，登录名）</label><input v-model="edit.email" placeholder="如 zhangsan@example.com" autocomplete="off" /></div>
        <div class="fld"><label>手机号（选填，登录名）</label><input v-model="edit.phone" placeholder="如 13800138000" autocomplete="off" /></div>
        <button class="btn pri block" :disabled="savingEdit || !edit.code || !edit.name" @click="saveEdit">{{ savingEdit ? '保存中…' : '保存修改' }}</button>
        <button class="btn block" style="margin-top:8px;color:var(--muted)" @click="edit = null">取消</button>
      </div>
    </div>

    <!-- 个人二维码 -->
    <div v-if="qrMember" class="mask" @click.self="qrMember = null">
      <div class="sheet" style="max-height:90vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">{{ qrMember.name }} · {{ qrMember.code }}</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 8px">{{ qrMember.group_name }}</div>
        <div v-if="qrMember.credential" class="qr-cred-box"><span class="qr-cred-label">查询码</span><b ref="qrCredEl" class="qr-cred-code num">{{ qrMember.credential }}</b><button type="button" class="qr-cred-copy" @click="copyQrCredential">复制</button></div>
        <div v-if="qrHint" class="entry-note" style="margin:0 0 12px">{{ qrHint }}</div>
        <div style="display:flex;justify-content:center;padding:6px 0 2px"><QrCode :value="qrMember.url" :size="196" /></div>
        <div ref="qrUrlEl" class="kbadge" style="word-break:break-all;margin:8px 0 14px;user-select:all;-webkit-user-select:all">{{ qrMember.url }}</div>
        <div style="display:flex;gap:8px;margin-bottom:8px">
          <button class="btn pri block" @click="printQr">打印工牌</button>
          <button class="btn gh block" @click="copyLink">复制链接</button>
        </div>
        <button class="btn gh block" @click="qrMember = null">关闭</button>
      </div>
    </div>

    <!-- 统一入口码 -->
    <div v-if="showEntry" class="mask" @click.self="showEntry = false">
      <div class="sheet" style="max-height:90vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">统一入口码</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 12px">{{ entryCopy.sub }}</div>
        <div style="display:flex;justify-content:center;padding:6px 0"><QrCode v-if="entry" :value="entry.url" :size="200" /></div>
        <div ref="entryUrlEl" class="kbadge" style="word-break:break-all;margin:8px 0 6px;user-select:all;-webkit-user-select:all">{{ entry ? entry.url : '' }}</div>
        <div class="entry-note">二维码链接固定不变，扫码后按当前「成员使用方式」显示查询页或登录页。</div>
        <button class="btn pri block" @click="printEntry">打印公示海报</button>
        <button v-if="entry" class="btn gh block" style="margin-top:8px" @click="copyText(entry.url, '入口码链接', entryUrlEl)">复制链接</button>
        <button class="btn gh block" style="margin-top:8px" @click="showEntry = false">关闭</button>
      </div>
    </div>

    <!-- 新凭证：常驻弹窗，点「我已保存，关闭」才消失 -->
    <div v-if="cred" class="mask cred-mask">
      <div class="sheet cred-sheet" role="dialog" aria-modal="true" style="max-height:92vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">{{ cred.title }}</h3>
        <div class="cred-warn">{{ cred.note }}</div>
        <div class="cred-box">
          <div class="cred-who">{{ cred.name }} · {{ cred.code }}</div>
          <div class="cred-label">查询码</div>
          <div class="cred-code" ref="credCodeEl" style="user-select:all;-webkit-user-select:all">{{ cred.credential }}</div>
        </div>
        <div v-if="cred.url" style="display:flex;justify-content:center;padding:10px 0 2px"><QrCode :value="cred.url" :size="176" /></div>
        <div v-if="cred.url" ref="credUrlEl" class="kbadge" style="word-break:break-all;margin:8px 0 12px;user-select:all;-webkit-user-select:all">{{ cred.url }}</div>
        <div class="cred-tip">关闭后无法再次查看，请先复制或截图保存。</div>
        <div style="display:flex;gap:8px;margin-bottom:8px">
          <button class="btn pri block" @click="copyText(cred.credential, '查询码', credCodeEl)">复制查询码</button>
          <button v-if="cred.url" class="btn gh block" @click="copyText(cred.url, '个人码链接', credUrlEl)">复制链接</button>
        </div>
        <button class="btn gh block" @click="cred = null">我已保存，关闭</button>
      </div>
    </div>

    <!-- 删除成员：二次确认并说明影响，点取消或确认才关闭 -->
    <div v-if="deleteTarget" class="mask">
      <div class="sheet del-sheet" role="dialog" aria-modal="true" aria-labelledby="del-member-title">
        <div class="grab" />
        <h3 id="del-member-title" style="font-weight:800">删除{{ terms.member }}</h3>
        <div class="del-target">{{ deleteTarget.name }} · {{ deleteTarget.code }}<template v-if="deleteTarget.group_name"> · {{ deleteTarget.group_name }}</template></div>
        <div class="del-warn">
          <b>删除后会产生以下影响：</b>
          <ul>
            <li>该{{ terms.member }}的账号登录、查询码与个人码立即失效，不能再登录、查积分或兑换；</li>
            <li>当前积分与全部积分流水会一并删除，并从排行榜、统计中移除，删除后不可恢复；</li>
            <li>历史兑换记录与礼品出入库明细会保留作存档；</li>
            <li>若还有待审核的兑换申请，需先到「兑换审核」处理后再删除。</li>
          </ul>
        </div>
        <div class="del-actions">
          <button class="btn gh block" :disabled="deleting" @click="deleteTarget = null">取消</button>
          <button class="btn block del-confirm" :disabled="deleting" @click="confirmDelete">{{ deleting ? '删除中…' : '确认删除' }}</button>
        </div>
      </div>
    </div>

    <!-- 导入结果 -->
    <div v-if="importResult" class="mask" @click.self="importResult = null">
      <div class="sheet" style="max-height:86vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">导入结果</h3>
        <div class="stat-band" style="display:flex;margin:12px 0;padding:12px 0;border:1px solid var(--line);border-radius:12px">
          <div style="flex:1;text-align:center"><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted)">成功</div><b class="num" style="font-size:calc(20px * var(--font-scale, 1));color:var(--ok)">{{ importResult.success }}</b></div>
          <div style="width:1px;background:var(--line2)"></div>
          <div style="flex:1;text-align:center"><div style="font-size:calc(10px * var(--font-scale, 1));color:var(--muted)">失败</div><b class="num" style="font-size:calc(20px * var(--font-scale, 1));color:var(--bad)">{{ importResult.failed }}</b></div>
        </div>
        <div v-if="importResult.errors && importResult.errors.length" style="max-height:40vh;overflow-y:auto">
          <div v-for="(e, i) in importResult.errors" :key="i" class="srow"><span>第 {{ e.line }} 行</span><span style="color:var(--bad);font-size:calc(11px * var(--font-scale, 1))">{{ e.message }}</span></div>
        </div>
        <div v-else style="font-size:calc(11.5px * var(--font-scale, 1));color:var(--muted);text-align:center;padding:8px 0">全部行导入成功</div>
        <button class="btn pri block" style="margin-top:12px" @click="importResult = null">知道了</button>
      </div>
    </div>
  </Shell>
</template>

<style scoped>
.del-sheet { max-width: 430px; }
.del-target { font-size: calc(12px * var(--font-scale, 1)); color: var(--ink2); margin: 4px 0 12px; overflow-wrap: anywhere; }
.del-warn { border: 1px solid color-mix(in srgb, var(--bad) 28%, var(--line)); background: color-mix(in srgb, var(--bad) 7%, var(--card)); border-radius: 12px; padding: 11px 12px; margin-bottom: 14px; font-size: calc(11.5px * var(--font-scale, 1)); line-height: 1.65; color: var(--ink2); }
.del-warn b { display: block; color: var(--bad); margin-bottom: 4px; }
.del-warn ul { margin: 0; padding-left: 18px; }
.del-warn li + li { margin-top: 3px; }
.del-actions { display: flex; gap: 8px; }
.del-confirm { background: var(--bad); border-color: var(--bad); color: #fff; }
.del-confirm:hover:not(:disabled) { background: color-mix(in srgb, var(--bad) 88%, #000); }
.members-dl :deep(.dl-actions .btn.del-btn) { color: var(--bad); }
@media (max-width: 767px) {
  .members-dl :deep(.dl-actions) { flex-wrap: wrap; }
  .members-dl :deep(.dl-actions .btn) { flex: 1 1 calc(33.333% - 4px); }
}
</style>
