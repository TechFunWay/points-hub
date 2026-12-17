<script setup>
import { ref, computed, onMounted } from 'vue';
import Shell from './Shell.vue';
import { call, downloadFile } from '../../api.js';
import { toast } from '../../ui.js';
import Icon from '../../components/Icon.vue';
import DataList from '../../components/DataList.vue';
import { terms } from '../../terms.js';

const rows = ref([]);
const tab = ref('pending');
const loading = ref(false);
const cur = ref(null);
const rejectRemark = ref('');
const busy = ref(false);

async function load() {
  loading.value = true;
  try {
    const d = await call('/pointshub/admin/redemptions?status=' + tab.value + '&size=50', { admin: true });
    rows.value = d.items || [];
  } catch (e) { rows.value = []; } finally { loading.value = false; }
}
onMounted(load);
function pick(t) { tab.value = t; cur.value = null; load(); }
function open(r) { cur.value = r; rejectRemark.value = ''; }

async function approve() {
  busy.value = true;
  try {
    await call('/pointshub/admin/redemptions/' + cur.value.id + '/approve', { method: 'POST', body: {}, admin: true });
    toast('已发放并扣减积分与库存');
    cur.value = null; load();
  } catch (e) { load(); } finally { busy.value = false; }
}
async function reject() {
  if (!rejectRemark.value.trim()) return toast('请填写驳回原因，' + terms.value.member + '在「我的兑换」能看到');
  busy.value = true;
  try {
    await call('/pointshub/admin/redemptions/' + cur.value.id + '/reject', { method: 'POST', body: { remark: rejectRemark.value.trim() }, admin: true });
    toast('已驳回'); cur.value = null; load();
  } catch (e) { /* toast 已提示 */ } finally { busy.value = false; }
}
function fmt(t) { return t ? new Date(t).toLocaleString('zh-CN', { hour12: false }) : '—'; }
const st = { pending: ['待审核', 'wait'], approved: ['已发放', 'ok'], rejected: ['已驳回', 'no'] };
const cols = computed(() => [
  { key: 'member', label: terms.value.member, role: 'title' },
  { key: 'reward_name', label: '兑换' + terms.value.reward },
  { key: 'quantity', label: '数量', class: 'num' },
  { key: 'total_cost', label: '所需', class: 'num', metric: true },
  { key: 'member_balance', label: '提交时余额', class: 'num' },
  { key: 'created_at', label: '提交时间', mobile: 'hide' },
  { key: 'actions', label: '操作', role: 'actions', align: 'right' },
]);
</script>

<template>
  <Shell>
    <div class="pane">
      <div class="pane-h">
        <h3>兑换审核</h3>
        <div class="pills">
          <button v-for="t in [['pending', '待审核'], ['approved', '已通过'], ['rejected', '已驳回']]" :key="t[0]" class="btn sm" :class="tab === t[0] ? 'pri' : 'gh'" @click="pick(t[0])">{{ t[1] }}</button>
          <button class="btn gh sm" @click="downloadFile('/pointshub/admin/export/redemptions', '兑换记录.csv')">导出 CSV</button>
        </div>
      </div>
      <DataList :columns="cols" :rows="rows" row-key="id" :loading="loading" empty-text="暂无数据">
        <template #cell-member="{ row: r }">
          <span class="who"><span class="ua">{{ r.member_name[0] }}</span><span><b>{{ r.member_name }}</b><span>{{ r.member_code }}</span></span></span>
        </template>
        <template #mobile-title="{ row: r }">
          <span class="ua">{{ r.member_name[0] }}</span>
          <span class="dl-id"><b>{{ r.member_name }}</b><span>{{ r.member_code }}</span></span>
        </template>
        <template #mobile-badge="{ row: r }">
          <span class="pill" :class="st[r.status][1]">{{ st[r.status][0] }}</span>
        </template>
        <template #cell-reward_name="{ row: r }"><b style="color:var(--ink)">{{ r.reward_name }}</b></template>
        <template #cell-member_balance="{ row: r }">
          <span :style="r.member_balance < r.total_cost ? 'color:var(--bad)' : 'color:var(--ok)'">{{ r.member_balance }}</span>
        </template>
        <template #cell-created_at="{ row: r }"><span class="kbadge">{{ fmt(r.created_at) }}</span></template>
        <template #cell-actions="{ row: r, mobile }">
          <button v-if="r.status === 'pending'" class="btn pri sm" @click="open(r)">审核</button>
          <span v-else-if="!mobile" class="pill" :class="st[r.status][1]">{{ st[r.status][0] }}<template v-if="r.decided_by_name"> · {{ r.decided_by_name }}</template></span>
        </template>
      </DataList>
    </div>

    <div class="pane" style="padding:16px 18px;display:flex;gap:10px">
      <Icon name="shield" style="color:var(--b600)" />
      <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--ink2);line-height:1.7">strict 审核策略：提交时已冻结积分，点「通过并发放」时再实时校验库存，不足即拒绝、不发实物；通过后单事务扣库存并留审核人。驳回会把冻结的积分原额返还。</div>
    </div>

    <!-- 审核详情 -->
    <div v-if="cur" class="mask" @click.self="cur = null">
      <div class="sheet" style="max-height:90vh;overflow-y:auto">
        <div class="grab" />
        <h3 style="font-weight:800">审核兑换</h3>
        <div style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 14px">单号 #{{ cur.id }} · 提交于 {{ fmt(cur.created_at) }}</div>

        <div class="audit-who">
          <span class="ua" style="width:36px;height:36px">{{ cur.member_name[0] }}</span>
          <div style="flex:1;min-width:0"><b class="audit-name">{{ cur.member_name }} · {{ cur.member_code }}</b><span class="audit-sub">提交时余额 <b class="num">{{ cur.member_balance }}</b> 分</span></div>
        </div>

        <div class="srow"><span>兑换{{ terms.reward }}</span><b>{{ cur.reward_name }}</b></div>
        <div class="srow"><span>数量</span><b class="num">×{{ cur.quantity }}</b></div>
        <div class="srow"><span>消耗积分</span><b class="num">{{ cur.total_cost }}</b></div>
        <div class="srow"><span>当前余额</span><b class="num" :style="cur.member_balance < cur.total_cost ? 'color:var(--bad)' : 'color:var(--ok)'">{{ cur.member_balance }}</b></div>
        <div v-if="cur.applicant_remark" class="rdnote" style="margin-top:10px">{{ terms.member }}备注：{{ cur.applicant_remark }}</div>
        <div v-if="cur.member_balance < cur.total_cost" class="rdnote bad" style="margin-top:10px">余额不足：strict 策略下无法发放，请先驳回或让{{ terms.member }}补足{{ terms.points }}</div>

        <div class="fld" style="margin-top:14px"><label>驳回原因（驳回时必填，{{ terms.member }}可见）</label><textarea v-model="rejectRemark" rows="3" maxlength="200" placeholder="如：积分不足 / 非本人领取，可多行说明" style="resize:vertical;line-height:1.6"></textarea></div>

        <button class="btn pri block" :disabled="busy || cur.member_balance < cur.total_cost" @click="approve">{{ busy ? '处理中…' : '通过并发放' }}</button>
        <button class="btn gh block" style="margin-top:8px;color:var(--bad)" :disabled="busy" @click="reject">驳回申请</button>
        <button class="btn block" style="margin-top:6px;color:var(--muted)" @click="cur = null">取消</button>
      </div>
    </div>
  </Shell>
</template>
