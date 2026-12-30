import { ref } from 'vue';
import { call, memberToken } from '../../api.js';

export const info = ref({ terms: {} });
// 当前成员信息（含积分余额）在成员端多个页面共享：兑换/审核等导致余额变化后，
// 更新这一份数据，左侧栏与页面上的余额就会同步刷新，不需要手动刷新浏览器。
export const memberMe = ref(null);
// 首页最近流水缓存：从其它底部标签切回首页时先显示上一次的内容，再后台刷新，避免闪空。
export const recentFlows = ref([]);

const ME_TTL = 30000;
const TEMPLATE_TTL = 5 * 60 * 1000;
let meToken = '';
let meAt = 0;
let meInflight = null;
let templateAt = 0;
let templateInflight = null;

export function resetMemberCache() {
  memberMe.value = null;
  recentFlows.value = [];
  meToken = '';
  meAt = 0;
  meInflight = null;
  templateAt = 0;
  templateInflight = null;
}

export async function loadMemberMe({ force = false } = {}) {
  const token = memberToken();
  if (meToken !== token) {
    memberMe.value = null;
    recentFlows.value = [];
    meToken = token;
    meAt = 0;
  }
  if (!force && memberMe.value && Date.now() - meAt < ME_TTL) return memberMe.value;
  if (meInflight) return meInflight;
  meInflight = call('/pointshub/me', { member: true }).then((me) => {
    memberMe.value = me;
    meAt = Date.now();
    return me;
  }).finally(() => { meInflight = null; });
  return meInflight;
}

export async function loadTemplate({ force = false } = {}) {
  if (!force && templateAt && Date.now() - templateAt < TEMPLATE_TTL) return info.value;
  if (templateInflight) return templateInflight;
  templateInflight = call('/pointshub/public/template').then((t) => {
    info.value = Object.assign({}, info.value, t);
    templateAt = Date.now();
    return t;
  }).finally(() => { templateInflight = null; });
  return templateInflight;
}
