<script setup>
import { ref, onMounted } from 'vue';
import MemberLayout from './MemberLayout.vue';
import { call } from '../../api.js';
import Icon from '../../components/Icon.vue';
import QrCode from '../../components/QrCode.vue';
import { printCard } from '../../print.js';
import { toast, toastError } from '../../ui.js';
import { info } from './store.js';

const me = ref(null);
const codeInfo = ref(null);
const qr = ref(null);
const showCred = ref(false);
const loading = ref(true);

onMounted(async () => {
  try {
    const [a, b] = await Promise.all([call('/pointshub/me', { member: true }), call('/pointshub/me/code', { member: true })]);
    me.value = a; codeInfo.value = b;
  } finally { loading.value = false; }
});

const PASSWORD_MODE = 'account_' + 'password';
const modeHint = {
  query_code: '管理员扫此码可直接带出你的资料；忘带码时也能口报查询码。',
  personal_qrcode: '此码就是你的身份凭证，扫后直接进入用户端，请勿转借他人。',
  [PASSWORD_MODE]: '此码供管理员扫码录分；自助登录使用编号 + 密码。',
};

function printBadge() {
  if (!me.value || !qr.value) return;
  printCard({
    title: me.value.name,
    subtitle: `${me.value.group_name || ''} · ${me.value.code}`,
    qr: qr.value.src,
    lines: [`查询码 ${codeInfo.value.credential}`, '出示此码给管理员扫码登记积分'],
    footer: '查询码由管理员设置，本人不可修改；遗失请联系管理员重置。',
  });
}

async function saveImage() {
  const src = qr.value && qr.value.src;
  if (!src) return;
  try {
    const blob = await (await fetch(src)).blob();
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = '我的二维码-' + (me.value ? me.value.code : '') + '.png';
    a.click();
    URL.revokeObjectURL(a.href);
  } catch (e) { toastError('保存失败，可长按二维码保存'); }
}
</script>

<template>
  <MemberLayout>
    <div class="hero slim m-hero">
      <div class="hrow">
        <div><div class="hname">我的二维码</div><div class="hsub">录积分、查明细都靠它</div></div>
        <router-link class="havatar" to="/m"><Icon name="back" /></router-link>
      </div>
    </div>

    <div class="pad" style="padding-top:16px">
      <div v-if="loading" class="card" style="padding:20px"><div class="sk" style="height:240px"></div></div>

      <div v-else class="card qr-card">
        <div class="qr-person" v-if="me">
          <span class="ua" style="width:34px;height:34px">{{ me.name[0] }}</span>
          <div><b>{{ me.name }}</b><span>{{ me.group_name }} · {{ me.code }}</span></div>
        </div>
        <QrCode ref="qr" :value="codeInfo ? codeInfo.url : ''" :size="212" />
        <div class="qr-tip">{{ (codeInfo && modeHint[codeInfo.mode]) || modeHint.query_code }}</div>

        <div class="qr-acts">
          <button class="btn pri block" @click="printBadge"><Icon name="scan" style="width:15px;height:15px" />打印工牌</button>
          <button class="btn gh block" @click="saveImage">保存图片</button>
        </div>
      </div>

      <div class="card" style="margin-top:12px;overflow:hidden" v-if="codeInfo">
        <div class="mrow" style="cursor:default">
          <span class="mr-ic" style="background:var(--b50);color:var(--b600)"><Icon name="key" /></span>
          <span class="mr-tx"><b>查询码</b><span>口头报给管理员也能查</span></span>
          <b class="num" style="letter-spacing:2px">{{ showCred ? codeInfo.credential : '••••••' }}</b>
          <button class="btn gh sm" @click="showCred = !showCred">{{ showCred ? '隐藏' : '显示' }}</button>
        </div>
        <div class="mrow" style="cursor:default;border-bottom:none">
          <span class="mr-ic" style="background:var(--warnbg);color:var(--warn)"><Icon name="shield" /></span>
          <span class="mr-tx"><b>自己保管好</b><span>兑换需本人到场，管理员确认后才发放</span></span>
        </div>
      </div>
    </div>
    <div style="height:16px"></div>
  </MemberLayout>
</template>
