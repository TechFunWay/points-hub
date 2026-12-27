<script setup>
import { ref, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call } from '../../api.js';
import { toast, toastError, confirmSheet } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import { applyTerms } from '../../terms.js';

const items = ref([]);
const busy = ref('');
const busyImport = ref(false);
const preview = ref(null);      // 待导入的模板 JSON
const previewError = ref('');

async function load() {
  try { items.value = (await call('/pointshub/admin/templates', { admin: true })).items || []; }
  catch (e) { items.value = []; }
}
onMounted(load);
const modeLabel = { query_code: '统一码+查询码', personal_qrcode: '个人唯一码', account_password: '不发入口码' };
const loginLabel = { query_code: '查询码', account_password: '账号密码', employee_password: '工号密码' };
const kindLabel = { physical: '实物', voucher: '券码', entitlement: '权益' };
function diff(t) {
  const c = t.configs;
  return [
    '登录：' + (loginLabel[c.member_login_mode] || '账号密码') + ' · 入口：' + (modeLabel[c.credential_mode] || c.credential_mode),
    '负分：' + (c.allow_negative ? '允许' : '不允许'),
    '审核：' + (c.approval_enabled ? (c.approval_timing === 'on_submit' ? '提交即系统审核' : '管理员发放确认') : '无需审核') + (c.insufficient_policy === 'lenient' ? '（不足仍放行）' : ''),
    '权益：' + (c.reward_kinds || []).map((k) => kindLabel[k] || k).join(' / '),
    '库存：' + (c.stock_enabled ? '启用' : '关闭'),
  ];
}
async function apply(t) {
  let hasRedeem = false;
  try { const r = await call('/pointshub/admin/redemptions?size=1', { admin: true, quiet: true }); hasRedeem = (r.total || 0) > 0; } catch (e) {}
  const tip = hasRedeem
    ? '已有兑换记录。套用只影响新数据与展示，历史流水与兑换记录不改写；术语切换后历史单据按快照显示。'
    : '套用后术语、扫码方式、积分规则、兑换流程立即生效（业务配置批量写入，一次事务）。';
  if (!(await confirmSheet('套用「' + t.name + '」模板', tip, '确认套用'))) return;
  busy.value = t.id;
  try {
    const payload = Object.entries(t.configs).map(([key, value]) => ({ key, value }));
    payload.push({ key: 'terms', value: t.terms });
    await call('/pointshub/admin/business-configs', { method: 'PUT', body: { items: payload }, admin: true });
    applyTerms(t.terms);
    toast('已套用：' + t.name);
    load();
  } catch (e) { toastError(e.message || '套用失败'); } finally { busy.value = ''; }
}

function download(obj, filename) {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([JSON.stringify(obj, null, 2)], { type: 'application/json' }));
  a.download = filename; a.click(); URL.revokeObjectURL(a.href);
}
function exportTemplate(t) {
  download({ name: t.name, desc: t.desc, terms: t.terms, configs: t.configs }, '模板-' + t.name + '.json');
}
async function exportCurrent() {
  const d = await call('/business-configs', { admin: true });
  const configs = {};
  (d.items || []).forEach((x) => { configs[x.key] = x.value; });
  download({ name: '当前配置', desc: '从业务配置导出的快照，可导入为自定义模板', terms: configs.terms, configs }, '模板-当前配置.json');
}

function pickFile(e) {
  const f = e.target.files && e.target.files[0];
  if (!f) return;
  previewError.value = '';
  const reader = new FileReader();
  reader.onload = () => {
    try {
      const t = JSON.parse(String(reader.result || '{}'));
      if (!t.name || !t.terms || !t.configs) throw new Error('缺少 name / terms / configs');
      preview.value = t;
    } catch (err) {
      previewError.value = '解析失败：' + (err.message || '不是合法 JSON');
      toastError(previewError.value);
    }
  };
  reader.readAsText(f);
  e.target.value = '';
}
async function saveTemplate(alsoApply) {
  busyImport.value = true;
  try {
    const d = await call('/pointshub/admin/templates/import', { method: 'POST', body: { template: preview.value }, admin: true });
    if (alsoApply) {
      const payload = Object.entries(preview.value.configs).map(([key, value]) => ({ key, value }));
      payload.push({ key: 'terms', value: preview.value.terms });
      await call('/pointshub/admin/business-configs', { method: 'PUT', body: { items: payload }, admin: true });
      applyTerms(preview.value.terms);
      toast('已导入并套用：' + preview.value.name);
    } else {
      toast('已保存为自定义模板：' + (d.item ? d.item.name : preview.value.name));
    }
    preview.value = null;
    load();
  } catch (e) { toastError(e.message || '导入失败'); } finally { busyImport.value = false; }
}
</script>

<template>
  <Shell>
    <div class="pane" style="padding:16px 18px;display:flex;gap:10px;align-items:flex-start">
      <Icon name="spark" style="color:var(--b600)" />
      <div style="flex:1;font-size:calc(11.5px * var(--font-scale, 1));color:var(--ink2);line-height:1.8"><b style="color:var(--ink)">场景模板 = 一组业务配置的预设值。</b>套用后术语、扫码方式、积分规则、兑换流程一起变；只影响新数据与展示，历史流水与兑换记录不改写。之后仍可在「业务配置」逐项微调。</div>
      <div style="display:flex;gap:8px;flex-wrap:wrap">
        <label class="btn gh sm" style="cursor:pointer">导入模板 JSON<input type="file" accept=".json" style="display:none" @change="pickFile" /></label>
        <button class="btn gh sm" @click="exportCurrent">导出当前配置</button>
      </div>
    </div>

    <div class="kpis" style="grid-template-columns:repeat(auto-fit,minmax(280px,1fr))">
      <div v-for="t in items" :key="t.id" class="pane" style="margin:0">
        <div class="pane-h"><h3>{{ t.name }}</h3><span v-if="t.active" class="pill ok">当前</span><span v-else-if="!t.builtin" class="pill wait">自定义</span></div>
        <div style="padding:0 18px 14px;font-size:calc(11.5px * var(--font-scale, 1));color:var(--muted);line-height:1.7">{{ t.desc }}</div>
        <div style="padding:0 18px 14px"><div v-for="line in diff(t)" :key="line" class="srow" style="font-size:calc(11.5px * var(--font-scale, 1))">{{ line }}</div></div>
        <div style="padding:0 18px 18px;display:flex;gap:8px">
          <button class="btn pri block sm" style="flex:1" :disabled="busy === t.id" @click="apply(t)">{{ busy === t.id ? '套用中…' : (t.active ? '重新套用' : '套用此模板') }}</button>
          <button class="btn gh sm" style="flex:0 0 auto;white-space:nowrap" @click="exportTemplate(t)">导出</button>
        </div>
      </div>
    </div>

    <div class="pane" style="padding:14px 18px;font-size:calc(11px * var(--font-scale, 1));color:var(--muted);line-height:1.8">
      班级德育、社群贡献等场景可复制最接近的模板后改值：导出 JSON → 改文案与规则 → 导入保存 → 套用。不写代码、不发版。
    </div>

    <!-- 导入预览 -->
    <div v-if="preview" class="mask" @click.self="preview = null">
      <div class="sheet" style="max-height:88vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">导入模板：{{ preview.name }}</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 12px">{{ preview.desc || '未填写说明' }}</div>
        <div class="srow"><span>成员称谓</span><b>{{ preview.terms.member }}</b></div>
        <div class="srow"><span>积分称谓</span><b>{{ preview.terms.points }}</b></div>
        <div class="srow"><span>权益称谓</span><b>{{ preview.terms.reward }}</b></div>
        <div class="srow"><span>配置项</span><b class="num">{{ Object.keys(preview.configs).length }} 项</b></div>
        <div class="rdnote" style="margin-top:12px">保存后出现在模板列表，可随时套用；套用会批量写入业务配置。</div>
        <button class="btn pri block" style="margin-top:14px" :disabled="busyImport" @click="saveTemplate(true)">保存并立即套用</button>
        <button class="btn gh block" style="margin-top:8px" :disabled="busyImport" @click="saveTemplate(false)">仅保存为模板</button>
        <button class="btn block" style="margin-top:6px;color:var(--muted)" @click="preview = null">取消</button>
      </div>
    </div>
  </Shell>
</template>
