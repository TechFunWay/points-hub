<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import DataList from '../../components/DataList.vue';
import { call } from '../../api.js';
import { toast, toastError } from '../../ui.js';
import { applySiteName } from '../../site.js';
import { terms, applyTerms, normalizeTerms, presetOf, LANG_PRESETS, TERM_FIELDS } from '../../terms.js';
import { BRAND_LIST, FONT_SCALE_OPTIONS, loadTheme } from '../../theme.js';
import { versionWithV } from '../../updates.js';

// 系统配置管「系统本身」：站点、文案语言包、外观、安全、运维、关于。
// 一条配置一行，点「修改」在弹窗里改值；业务规则（积分、兑换）在业务配置里。
const f = ref({ site_name: '积分管家', admin_session_hours: 12, admin_password_min_length: 6, log_level: 'info', login_captcha_required: true, allow_register: false, audit_retention_days: 30, audit_retention_count: 0, display_mode: 'auto', font_scale: '1', brand_color: 'ink' });
const lang = ref({ ...terms.value });
const langPreset = ref('custom');
const loading = ref(true);
const busy = ref(false);
const editing = ref(null);
const draft = ref(null);
const langDraft = ref({ ...terms.value });
const presetDraft = ref('custom');

const LEVELS = [['error', '错误'], ['warn', '警告'], ['info', '信息'], ['debug', '调试']];
const MODES = [['auto', '跟随系统'], ['light', '亮色'], ['dark', '暗色']];
const BOOL_OPTIONS = [[true, '需要验证码'], [false, '不需要验证码']];

const cols = computed(() => [
  { key: 'name', label: '配置项', role: 'title' },
  { key: 'group', label: '分组', width: '88px', mobile: 'hide' },
  { key: 'value', label: '当前值', metric: true },
  { key: 'actions', label: '操作', role: 'actions', align: 'center', width: '92px' },
]);

function levelLabel() { return (LEVELS.find((x) => x[0] === f.value.log_level) || LEVELS[2])[1]; }
function modeLabel() { return (MODES.find((x) => x[0] === (f.value.display_mode || 'auto')) || MODES[0])[1]; }
function brandLabel() { const b = BRAND_LIST.find((x) => x[0] === (f.value.brand_color || 'ink')); return b ? b[1] : (f.value.brand_color || 'ink'); }
function fontScaleLabel() { const hit = FONT_SCALE_OPTIONS.find((x) => Number(x[0]) === Number(f.value.font_scale || 1)); return hit ? hit[1] : '标准'; }
function langSummary() {
  const p = LANG_PRESETS.find((x) => x.key === langPreset.value);
  return (p ? p.name : '自定义') + ' · ' + [lang.value.member, lang.value.group, lang.value.points, lang.value.reward].join('/');
}

const rows = computed(() => [
  { key: 'site_name', group: '站点', name: '站点名称', desc: '显示在侧栏左上角与浏览器标签页', type: 'text', value: f.value.site_name },
  { key: 'terms', group: '站点', name: '文案语言包', desc: '成员 / 分组 / 积分 / 权益称谓与用户端副标题', type: 'terms', value: langSummary() },
  { key: 'display_mode', group: '外观', name: '显示模式', desc: '系统默认显示模式；未在个人中心单独设置的用户跟随此值', type: 'mode', value: modeLabel() },
  { key: 'font_scale', group: '外观', name: '界面字号', desc: '系统默认字号，全站统一；未单独设置的用户跟随此值，可在个人中心覆盖', type: 'fontsize', value: fontScaleLabel() },
  { key: 'brand_color', group: '外观', name: '品牌主题色', desc: '系统默认主题色，同步影响用户端；未单独设置的用户跟随此值', type: 'brand', value: brandLabel() },
  { key: 'admin_session_hours', group: '安全', name: '管理员登录有效期', desc: '超过时长需重新登录，单位小时', type: 'number', value: f.value.admin_session_hours + ' 小时', min: 1, max: 720 },
  { key: 'admin_password_min_length', group: '安全', name: '管理员密码最小长度', desc: '新建或修改管理员密码时校验', type: 'number', value: f.value.admin_password_min_length + ' 位', min: 6, max: 32 },
  { key: 'login_captcha_required', group: '安全', name: '登录需要验证码', desc: '关闭后管理员、成员与查询码登录都不再校验图形验证码；失败锁定与限流仍然生效', type: 'bool', value: f.value.login_captcha_required === false ? '不需要' : '需要' },
  { key: 'allow_register', group: '安全', name: '是否允许注册', desc: '允许后，未绑定应用账号的飞牛账号可创建新账号；关闭时只能绑定已有账号，会提示未开放注册功能', type: 'bool', labels: [[true, '允许'], [false, '不允许']], value: f.value.allow_register === true ? '允许' : '不允许' },
  { key: 'audit_retention_days', group: '审计', name: '审计记录保留天数', desc: '系统启动时及每日自动清理超过该天数的审计记录；保存后立即生效并清理一次，填 0 表示永久保留', type: 'number', unit: '天', value: Number(f.value.audit_retention_days) > 0 ? f.value.audit_retention_days + ' 天' : '永久保留', min: 0, max: 36500 },
  { key: 'audit_retention_count', group: '审计', name: '审计记录保留条数', desc: '系统只保留最新指定条数的审计记录，超出部分自动删除；保存后立即生效并清理一次，填 0 表示不限制；与保留天数同时设置时两项都生效', type: 'number', unit: '条', value: Number(f.value.audit_retention_count) > 0 ? f.value.audit_retention_count + ' 条' : '不限制', min: 0, max: 100000000 },
  { key: 'log_level', group: '运维', name: '日志级别', desc: '排查问题时可临时调成调试', type: 'level', value: levelLabel() },
  { key: 'data_dir', group: '运维', name: '数据目录', desc: 'SQLite 数据库与备份所在位置', value: f.value.data_dir || './data' },
  { key: 'timezone', group: '运维', name: '时区', desc: '流水与报表按此时区统计', value: f.value.timezone || 'Asia/Shanghai' },
  { key: 'version', group: '关于', name: '版本', desc: '当前应用版本', value: versionWithV(f.value.version || '0.1.0') },
  { key: 'port', group: '关于', name: '监听端口', desc: '当前实例实际监听端口', value: String(f.value.port || 8915) },
]);

async function load() {
  loading.value = true;
  try {
    const d = await call('/pointshub/admin/system-configs', { admin: true });
    Object.assign(f.value, d || {});
    lang.value = normalizeTerms(d.terms || terms.value);
    langPreset.value = presetOf(lang.value);
  } catch (e) { /* 权限不足时保持默认展示 */ } finally { loading.value = false; }
}
onMounted(load);

function open(row) {
  if (!row.type) return;
  editing.value = row;
  if (row.type === 'text') draft.value = f.value.site_name;
  else if (row.type === 'number') draft.value = Number(f.value[row.key]);
  else if (row.type === 'level') draft.value = f.value.log_level;
  else if (row.type === 'bool') draft.value = f.value[row.key] !== false;
  else if (row.type === 'mode') draft.value = f.value.display_mode || 'auto';
  else if (row.type === 'brand') draft.value = f.value.brand_color || 'ink';
  else if (row.type === 'fontsize') draft.value = String(f.value.font_scale || '1');
  else if (row.type === 'terms') {
    langDraft.value = normalizeTerms(lang.value);
    presetDraft.value = langPreset.value;
  }
}
function usePreset(p) { presetDraft.value = p.key; langDraft.value = { ...p.terms }; }
function markLangCustom() { presetDraft.value = 'custom'; }

async function put(items) {
  const d = await call('/pointshub/admin/system-configs', { method: 'PUT', admin: true, body: { items } });
  Object.assign(f.value, d || {});
  return d;
}

async function save() {
  if (!editing.value) return;
  const t = editing.value.type;
  busy.value = true;
  try {
    if (t === 'mode') {
      await put([{ key: 'display_mode', value: draft.value }]);
      await loadTheme(true);
      toast('系统默认显示模式已保存');
    } else if (t === 'brand') {
      await put([{ key: 'brand_color', value: draft.value }]);
      await loadTheme(true);
      toast('系统默认品牌主题色已保存');
    } else if (t === 'fontsize') {
      await put([{ key: 'font_scale', value: String(draft.value) }]);
      await loadTheme(true);
      toast('系统默认界面字号已保存');
    } else if (t === 'terms') {
      const next = normalizeTerms(langDraft.value);
      const d = await put([
        { key: 'lang_preset', value: presetDraft.value },
        { key: 'terms', value: next },
      ]);
      lang.value = normalizeTerms(d.terms || next);
      langPreset.value = presetOf(lang.value);
      applyTerms(lang.value);
      toast('文案语言包已保存，页面文案已同步');
    } else if (t === 'text') {
      const name = String(draft.value || '').trim();
      if (!name) return toastError('站点名称不能为空');
      await put([{ key: 'site_name', value: name }]);
      applySiteName(name);
      toast('站点名称已保存');
    } else if (t === 'number') {
      const n = Number(draft.value);
      if (!Number.isFinite(n) || !Number.isInteger(n) || n < editing.value.min || n > editing.value.max) {
        return toastError(editing.value.name + '需为 ' + editing.value.min + '-' + editing.value.max + ' 之间的整数');
      }
      await put([{ key: editing.value.key, value: n }]);
      const autoClean = ['audit_retention_days', 'audit_retention_count'].includes(editing.value.key);
      toast(editing.value.name + '已保存' + (autoClean ? '，超出保留范围的审计记录已自动清理' : ''));
    } else if (t === 'level') {
      await put([{ key: 'log_level', value: draft.value }]);
      toast('日志级别已保存');
    } else if (t === 'bool') {
      await put([{ key: editing.value.key, value: !!draft.value }]);
      toast(editing.value.name + (draft.value ? '已开启' : '已关闭'));
    }
    editing.value = null;
  } catch (e) { /* toast 已提示 */ } finally { busy.value = false; }
}
</script>

<template>
  <Shell>
    <div class="pane">
      <div class="pane-h"><h3>系统配置</h3><span class="pill ok">{{ rows.length }} 项 · 一条配置一行</span></div>
      <div class="hintline">外观三项是<strong>系统默认值</strong>：成员与管理员都能在各自「个人中心 → 外观偏好」按账号单独设置并覆盖，未设置时自动继承这里；文案语言包与安全运维也在这里统一维护；审计记录保留天数与条数保存后由系统自动清理，无需手动清理。积分、兑换等业务规则请到 <router-link to="/a/config">业务配置</router-link>。</div>
      <DataList :columns="cols" :rows="rows" row-key="key" :loading="loading" empty-text="暂无系统配置">
        <template #cell-name="{ row: r }">
          <b style="color:var(--ink)">{{ r.name }}</b>
          <div class="cfg-desc">{{ r.desc }}</div>
        </template>
        <template #mobile-title="{ row: r }">
          <div class="dl-title"><b>{{ r.name }}</b><span>{{ r.group }}</span></div>
        </template>
        <template #cell-group="{ row: r }"><span class="kbadge">{{ r.group }}</span></template>
        <template #cell-value="{ row: r }"><span class="cfg-val">{{ r.value }}</span></template>
        <template #cell-actions="{ row: r }">
          <button v-if="r.type" class="btn gh sm" @click="open(r)">修改</button>
        </template>
      </DataList>
    </div>

    <div v-if="editing" class="mask" @click.self="editing = null">
      <div class="sheet" style="max-height:90vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">{{ editing.name }}</h3>
        <div style="font-size:calc(10.5px * var(--font-scale, 1));color:var(--muted);margin:4px 0 14px">{{ editing.desc }}</div>

        <template v-if="editing.type === 'text'">
          <div class="fld"><label>站点名称</label><input v-model="draft" maxlength="20" placeholder="积分管家" /></div>
        </template>

        <template v-else-if="editing.type === 'number'">
          <div class="fld"><label>{{ editing.unit ? editing.name + '（' + editing.min + '-' + editing.max + ' ' + editing.unit + '）' : '数值（' + editing.min + '-' + editing.max + '）' }}</label><input v-model="draft" inputmode="numeric" /></div>
        </template>

        <template v-else-if="editing.type === 'level'">
          <div class="msel">
            <button v-for="l in LEVELS" :key="l[0]" :class="{ on: draft === l[0] }" @click="draft = l[0]">{{ l[1] }}</button>
          </div>
        </template>

        <template v-else-if="editing.type === 'mode'">
          <div class="msel">
            <button v-for="m in MODES" :key="m[0]" :class="{ on: draft === m[0] }" @click="draft = m[0]">{{ m[1] }}</button>
          </div>
        </template>

        <template v-else-if="editing.type === 'brand'">
          <div class="msel">
            <button v-for="b in BRAND_LIST" :key="b[0]" :class="{ on: draft === b[0] }" @click="draft = b[0]">{{ b[1] }}</button>
          </div>
        </template>

        <template v-else-if="editing.type === 'bool'">
          <div class="msel">
            <button v-for="o in (editing.labels || BOOL_OPTIONS)" :key="String(o[0])" :class="{ on: draft === o[0] }" @click="draft = o[0]">{{ o[1] }}</button>
          </div>
        </template>

        <template v-else-if="editing.type === 'fontsize'">
          <div class="msel">
            <button v-for="o in FONT_SCALE_OPTIONS" :key="o[0]" :class="{ on: String(draft) === o[0] }" @click="draft = o[0]">{{ o[1] }}</button>
          </div>
          <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin-top:8px">保存为系统默认字号；没有单独设置个人字号的账号跟随此值，可在个人中心覆盖。</div>
        </template>

        <template v-else-if="editing.type === 'terms'">
          <div class="langpicks" style="margin-bottom:12px">
            <button v-for="p in LANG_PRESETS" :key="p.key" type="button" class="langpick" :class="{ on: presetDraft === p.key }" @click="usePreset(p)">
              <b>{{ p.name }}</b><span>{{ p.desc }}</span>
            </button>
            <div v-if="presetDraft === 'custom'" class="langpick custom"><b>自定义</b><span>已逐项修改</span></div>
          </div>
          <div class="fld" v-for="tf in TERM_FIELDS" :key="tf.key">
            <label>{{ tf.label }}</label>
            <input v-model="langDraft[tf.key]" maxlength="20" :placeholder="tf.placeholder" @input="markLangCustom" />
          </div>
          <div class="langpreview" style="margin:0 0 12px">
            侧栏将显示：<b>{{ langDraft.member }}管理</b> · <b>{{ langDraft.points }}录入</b> · <b>{{ langDraft.reward }}管理</b>
            <span>用户端副标题：{{ langDraft.subtitle || '—' }}</span>
          </div>
        </template>

        <button class="btn pri block" :disabled="busy" @click="save">{{ busy ? '保存中…' : '保存并立即生效' }}</button>
        <button class="btn block" style="margin-top:8px;color:var(--muted)" @click="editing = null">取消</button>
      </div>
    </div>
  </Shell>
</template>
