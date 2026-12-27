<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call } from '../../api.js';
import { toast, toastError, confirmSheet } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import DataList from '../../components/DataList.vue';

const rows = ref([]);
const perms = ref([]);
const loading = ref(true);
const meRole = ref('');
// 管理员账号体系只允许超级管理员操作（后端同样硬校验），前端据此收起入口。
const isSuper = computed(() => meRole.value === 'super');
const editing = ref(null);   // null | {} 新增 | row 编辑
const form = ref({ username: '', name: '', password: '', perms: [] });
const busy = ref(false);
const pwUser = ref(null);
const newPw = ref('');

async function load() {
  loading.value = true;
  try {
    const d = await call('/pointshub/admin/users', { admin: true });
    rows.value = d.items || [];
    perms.value = d.perms || [];
    meRole.value = d.me_role || '';
  } catch (e) { rows.value = []; } finally { loading.value = false; }
}
onMounted(load);

function openCreate() {
  editing.value = {};
  form.value = { username: '', name: '', password: '', perms: ['member.view', 'ledger.write'] };
}
function openEdit(u) {
  if (u.role === 'super') return toastError('超管全权限，不可削减');
  editing.value = u;
  form.value = { username: u.username, name: u.name, password: '', perms: [...(u.perms || [])] };
}
function roleShort(u) { return u.role === 'super' ? '超管' : (u.role === 'user' ? '普通用户' : '管理员'); }
function roleLong(u) { return u.role === 'super' ? '超级管理员' : (u.role === 'user' ? '普通用户' : '管理员'); }
function togglePerm(k) {
  const i = form.value.perms.indexOf(k);
  if (i >= 0) form.value.perms.splice(i, 1); else form.value.perms.push(k);
}
async function save() {
  if (!editing.value.id && !form.value.username.trim()) return toastError('请填写登录账号');
  if (!editing.value.id && form.value.password.length < 8) return toastError('初始密码至少 8 位');
  if (!form.value.name.trim()) return toastError('请填写姓名');
  if (!form.value.perms.length) return toastError('至少勾选一项权限');
  busy.value = true;
  try {
    if (editing.value.id) {
      await call('/pointshub/admin/users/' + editing.value.id, { method: 'PATCH', body: { name: form.value.name, perms: form.value.perms }, admin: true });
      toast('已保存');
    } else {
      await call('/pointshub/admin/users', { method: 'POST', body: { username: form.value.username.trim(), name: form.value.name, password: form.value.password, role: 'admin', perms: form.value.perms }, admin: true });
      toast('账号已创建');
    }
    editing.value = null;
    load();
  } catch (e) { /* toast 已提示 */ } finally { busy.value = false; }
}
async function toggleStatus(u) {
  if (u.role === 'super') return toastError('超管账号不可停用');
  await call('/pointshub/admin/users/' + u.id, { method: 'PATCH', body: { status: u.status === 'active' ? 'disabled' : 'active' }, admin: true });
  toast('已更新'); load();
}
async function del(u) {
  if (u.role === 'super') return toastError('超管账号不可删除');
  if (!(await confirmSheet('删除管理员', '删除后该账号立即无法登录，历史操作记录保留。', '确认删除'))) return;
  await call('/pointshub/admin/users/' + u.id, { method: 'DELETE', admin: true });
  toast('已删除'); load();
}
async function resetPw() {
  if (newPw.value.length < 8) return toastError('新密码至少 8 位');
  await call('/pointshub/admin/users/' + pwUser.value.id + '/reset-password', { method: 'POST', body: { password: newPw.value }, admin: true });
  toast('密码已重置，请线下告知本人');
  pwUser.value = null; newPw.value = '';
}
function fmt(t) { return t ? new Date(t).toLocaleString('zh-CN', { hour12: false }) : '从未登录'; }
function fmtShort(t) {
  if (!t) return '从未登录';
  const d = new Date(t);
  const p = (n) => String(n).padStart(2, '0');
  return d.getFullYear() + '/' + p(d.getMonth() + 1) + '/' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
}
function permName(k) {
  if (k === '*') return '全部权限';
  const p = perms.value.find((x) => x.key === k);
  return p ? p.name : k;
}
const cols = computed(() => [
  { key: 'account', label: '账号', role: 'title' },
  { key: 'name', label: '姓名', mobile: 'hide' },
  { key: 'role', label: '角色' },
  { key: 'fnos_bound', label: '飞牛绑定' },
  { key: 'perms', label: '权限', mobile: 'hide', width: '320px' },
  { key: 'status', label: '状态', role: 'status' },
  { key: 'last_login_at', label: '最后登录' },
  { key: 'actions', label: '操作', role: 'actions', align: 'center' },
]);
</script>

<template>
  <Shell>
    <div class="pane" style="padding:16px 18px;display:flex;gap:10px;align-items:flex-start">
      <Icon name="shield" style="color:var(--b600)" />
      <div style="flex:1;font-size:calc(11.5px * var(--font-scale, 1));color:var(--ink2);line-height:1.8">
        <b style="color:var(--ink)">超管只有一个，全权限不可削减、不可删除。</b>飞牛授权新建的账号默认是普通用户（没有后台权限）；超级管理员在下方点「权限」勾选后即成为管理员。
      </div>
      <button v-if="isSuper" class="btn pri sm" @click="openCreate">＋ 新增管理员</button>
    </div>

    <div class="pane">
      <div class="pane-h"><h3>后台账号</h3><span class="kbadge">共 {{ rows.length }} 个</span></div>
      <DataList :columns="cols" :rows="rows" row-key="id" :loading="loading" empty-text="暂无管理员">
        <template #cell-account="{ row: u }">
          <span class="who"><span class="ua">{{ u.name[0] }}</span><span><b>{{ u.username }}</b><span>{{ roleShort(u) }}</span></span></span>
        </template>
        <template #mobile-title="{ row: u }">
          <span class="ua">{{ u.name[0] }}</span>
          <span class="dl-id"><b>{{ u.name }}</b><span>{{ u.username }} · {{ roleLong(u) }}</span></span>
        </template>
        <template #cell-name="{ row: u }">{{ u.name }}</template>
        <template #cell-role="{ row: u }"><span class="pill" :class="u.role === 'super' ? 'wait' : (u.role === 'user' ? 'no' : 'ok')">{{ roleShort(u) }}</span></template>
        <template #cell-fnos_bound="{ row: u }"><span class="pill" :class="u.fnos_bound ? 'ok' : 'no'">{{ u.fnos_bound ? '已绑定' : '未绑定' }}</span></template>
        <template #cell-perms="{ row: u }"><span class="kbadge" style="line-height:1.7">{{ (u.perms || []).length ? (u.perms || []).map(permName).join(' · ') : '未授予后台权限' }}</span></template>
        <template #cell-status="{ row: u }"><span class="pill" :class="u.status === 'active' ? 'ok' : 'no'">{{ u.status === 'active' ? '正常' : '已停用' }}</span></template>
        <template #cell-last_login_at="{ row: u, mobile }"><span class="kbadge">{{ mobile ? fmtShort(u.last_login_at) : fmt(u.last_login_at) }}</span></template>
        <template #cell-actions="{ row: u }">
          <button class="btn gh sm" :disabled="u.role === 'super'" @click="openEdit(u)">权限</button>
          <button class="btn gh sm" @click="pwUser = u; newPw = ''">重置密码</button>
          <button class="btn gh sm" :disabled="u.role === 'super'" @click="toggleStatus(u)">{{ u.status === 'active' ? '停用' : '启用' }}</button>
          <button class="btn gh sm" :disabled="u.role === 'super'" @click="del(u)">删除</button>
        </template>
      </DataList>
    </div>

    <!-- 新增/编辑 -->
    <div v-if="editing" class="mask" @click.self="editing = null">
      <div class="sheet" style="max-height:90vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">{{ editing.id ? '调整权限' : '新增管理员' }}</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 14px">{{ editing.id ? '权限修改后下次请求立即生效' : '账号用于登录后台，请线下告知本人并督促首次登录后改密' }}</div>
        <div class="fld"><label>登录账号</label><input v-model="form.username" :disabled="!!editing.id" placeholder="字母开头，3-20 位" /></div>
        <div class="fld"><label>姓名 / 备注</label><input v-model="form.name" placeholder="如 张云（行政）" /></div>
        <div v-if="!editing.id" class="fld"><label>初始密码（至少 8 位）</label><input v-model="form.password" type="password" placeholder="初始密码" autocomplete="new-password" /></div>
        <div class="fld"><label>权限</label>
          <div class="permgrid">
            <button v-for="p in perms" :key="p.key" type="button" class="perm" :class="{ on: form.perms.includes(p.key) }" @click="togglePerm(p.key)">
              <span class="msel-tick">{{ form.perms.includes(p.key) ? '✓' : '' }}</span>{{ p.name }}
            </button>
          </div>
        </div>
        <button class="btn pri block" :disabled="busy" @click="save">{{ busy ? '保存中…' : '保存' }}</button>
        <button class="btn block" style="margin-top:8px;color:var(--muted)" @click="editing = null">取消</button>
      </div>
    </div>

    <!-- 重置密码 -->
    <div v-if="pwUser" class="mask" @click.self="pwUser = null">
      <div class="sheet">
        <div class="grab" />
        <h3 style="font-weight:800">重置 {{ pwUser.name }} 的密码</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 14px">重置后旧密码立即失效，请线下告知本人</div>
        <div class="fld"><label>新密码（至少 8 位）</label><input v-model="newPw" type="password" autocomplete="new-password" /></div>
        <button class="btn pri block" @click="resetPw">确认重置</button>
      </div>
    </div>
  </Shell>
</template>
