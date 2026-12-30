<script setup>
import { ref, onMounted, computed } from 'vue';
import { call } from '../../api.js';
import Icon from '../../components/Icon.vue';
import MemberLayout from './MemberLayout.vue';
import { toast } from '../../ui.js';
import { info, memberMe, loadMemberMe } from './store.js';
import { assetUrl } from '../../utils/assetUrl.js';
const items = ref([]); const balance = ref(memberMe.value ? memberMe.value.balance : 0); const sel = ref(null); const qty = ref(1); const remark = ref(''); const busy = ref(false);
const kw = ref(''); const kind = ref('all');
const kinds = [['all', '全部'], ['physical', '实物'], ['voucher', '券码'], ['entitlement', '权益']];
const shown = computed(() => items.value.filter((r) => (kind.value === 'all' || r.kind === kind.value) && (!kw.value.trim() || r.name.includes(kw.value.trim()))));
onMounted(async () => {
  const [d, me] = await Promise.all([call('/pointshub/me/rewards', { member: true }), loadMemberMe()]);
  items.value = d.items || []; balance.value = me.balance;
});
const thumbs = { physical: ['cup', '#6366f1', '#a855f7'], voucher: ['ticket', '#0d9488', '#06b6d4'], entitlement: ['shield', '#7c3aed', '#a78bfa'] };
function thumb(r) { return thumbs[r.kind] || thumbs.physical; }
const total = computed(() => (sel.value ? sel.value.cost * qty.value : 0));
const left = computed(() => balance.value - total.value);
const stockLimited = computed(() => sel.value != null && sel.value.stock != null);
const stockLow = computed(() => stockLimited.value && sel.value.stock <= 5);
const qtyMaxed = computed(() => stockLimited.value && qty.value >= sel.value.stock);
function open(r) { if (!r.can_redeem) return; sel.value = r; qty.value = 1; remark.value = ''; }
function incQty() { if (qtyMaxed.value) return; qty.value++; }
async function submit() {
  busy.value = true;
  try {
    const d = await call('/pointshub/me/redemptions', { method: 'POST', body: { reward_id: sel.value.id, quantity: qty.value, remark: remark.value }, member: true });
    sel.value = null;
    // 提交成功要停久一点，让成员看清"积分已冻结、等审核"这件事。
    if (d.status === 'approved') toast('兑换成功，积分与库存已扣减', 4200);
    else toast('申请已提交，积分已冻结；到「我的兑换」打开兑换二维码给管理员扫码确认，驳回会自动返还', 5000);
    const [x, me] = await Promise.all([call('/pointshub/me/rewards', { member: true }), loadMemberMe({ force: true })]);
    items.value = x.items || []; balance.value = me.balance;
  } catch (e) { /* toast 已提示 */ } finally { busy.value = false; }
}
</script>
<template>
  <MemberLayout>
    <div class="hero slim m-hero"><div class="hrow"><div><div class="hname">兑换商城</div><div class="hsub">用{{ info.terms.points || '积分' }}兑换好质量</div></div><span class="havatar"><Icon name="gift" style="width:20px;height:20px" /></span></div></div>
    <div style="padding:14px 16px 6px;display:flex;align-items:center;justify-content:space-between;gap:8px">
      <span class="chip" style="cursor:default">我的余额 <b class="num">{{ balance }}</b> 分</span>
      <router-link class="more" to="/m/redemptions">我的兑换 ›</router-link>
    </div>
    <div class="pad" style="padding-bottom:10px"><label class="search"><Icon name="search" style="width:16px;height:16px" /><input v-model="kw" placeholder="搜索礼品" /></label></div>
    <div class="chips"><button v-for="k in kinds" :key="k[0]" class="chip" :class="{ on: kind === k[0] }" @click="kind = k[0]">{{ k[1] }}</button></div>
    <div class="pad ggrid">
      <button class="gift" v-for="r in shown" :key="r.id" @click="open(r)" :disabled="!r.can_redeem">
        <div class="gthumb" :style="'--g1:' + thumb(r)[1] + ';--g2:' + thumb(r)[2]">
          <img v-if="r.image" class="gimg" :src="assetUrl(r.image)" :alt="r.name" loading="lazy" decoding="async" />
          <template v-else><Icon :name="thumb(r)[0]" style="width:42px;height:42px;color:#fff" /></template>
        </div>
        <div class="gbody">
          <div class="gmeta">
            <span class="gtag">{{ r.kind === 'voucher' ? '券码' : (r.kind === 'entitlement' ? '权益' : '实物') }}</span>
            <span class="gtag">{{ r.stock == null ? '不限量' : ('库存 ' + r.stock) }}</span>
          </div>
          <b>{{ r.name }}</b><div class="gcost num">{{ r.cost }}<small>积分</small></div>
          <span class="btn block sm" :class="r.can_redeem ? 'pri' : ''" :style="r.can_redeem ? '' : 'width:100%;background:var(--card2);color:var(--muted);font-size:calc(11px * var(--font-scale, 1));font-weight:700'" style="width:100%">{{ r.stock === 0 ? '已兑完' : (r.can_redeem ? '立即兑换' : '积分不足') }}</span>
        </div>
      </button>
      <div v-if="!shown.length" style="grid-column:1/-1;padding:40px;text-align:center;color:var(--muted);font-size:calc(12px * var(--font-scale, 1))">没有符合条件的礼品</div>
    </div>
    <div style="height:16px"></div>
<div v-if="sel" class="mask" @click.self="sel = null">
      <div class="sheet"><div class="grab"></div><h3 style="font-size:calc(16px * var(--font-scale, 1));font-weight:800">{{ sel.name }}</h3><div class="sdesc" style="font-size:calc(11px * var(--font-scale, 1));color:var(--muted);margin:4px 0 10px">提交后积分立即冻结，管理员通过后发放；被驳回自动返还</div>
        <div class="srow stock-row" role="status">
          <span class="stock-row-label">当前库存 <em v-if="stockLow" class="stock-low-tag">库存紧张</em></span>
          <b class="num stock-val" :class="!stockLimited ? 'is-open' : (stockLow ? 'is-low' : 'is-limited')">{{ stockLimited ? sel.stock : '不限量' }}<small v-if="stockLimited">件</small></b>
        </div>
        <div class="srow"><span>兑换数量</span><span style="display:flex;align-items:center;gap:2px;border:1.5px solid var(--line);border-radius:11px;overflow:hidden"><button class="btn sm" style="width:32px;height:32px;padding:0" @click="qty = qty > 1 ? qty - 1 : 1">−</button><b class="num" style="min-width:38px;text-align:center">{{ qty }}</b><button class="btn sm" style="width:32px;height:32px;padding:0" :disabled="qtyMaxed" @click="incQty">＋</button></span></div>
        <div class="srow"><span>所需积分</span><b class="num">{{ total }}</b></div>
        <div class="srow"><span>我的余额</span><b class="num" style="color:var(--ok)">{{ balance }}</b></div>
        <div class="fld" style="margin-top:10px"><label>备注（可选）</label><input v-model="remark" placeholder="如代领人、期望领取时间" /></div>
        <div class="sumrow"><span>兑换后剩余</span><b class="num" :style="left < 0 ? 'color:var(--bad)' : ''">{{ left }}</b></div>
        <button class="btn pri block" :disabled="busy || left < 0" @click="submit">{{ busy ? '提交中…' : '提交兑换申请' }}</button>
        <button class="btn block" style="margin-top:8px;color:var(--muted);font-weight:600" @click="sel = null">取消</button>
      </div>
    </div>
  </MemberLayout>
</template>

<style scoped>
.stock-row-label{display:inline-flex;align-items:center;gap:6px}
.stock-low-tag{font-style:normal;padding:2px 6px;border-radius:999px;background:var(--badbg);color:var(--bad);font-size:calc(10px * var(--font-scale,1));font-weight:800;white-space:nowrap}
.stock-val{font-size:calc(16px * var(--font-scale,1));font-weight:800;line-height:1.1;font-variant-numeric:tabular-nums;white-space:nowrap}
.stock-val small{margin-left:2px;font-size:calc(11px * var(--font-scale,1));font-weight:700}
.stock-val.is-limited{color:var(--warn)}
.stock-val.is-low{color:var(--bad)}
.stock-val.is-open{color:var(--ok)}
</style>
