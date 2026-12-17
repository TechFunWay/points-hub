import { ref } from 'vue';
import { call } from '../../api.js';
export const info = ref({ terms: {} });
// 当前成员信息（含积分余额）在成员端多个页面共享：兑换/审核等导致余额变化后，
// 更新这一份数据，左侧栏与页面上的余额就会同步刷新，不需要手动刷新浏览器。
export const memberMe = ref(null);
export async function loadMemberMe() {
  const me = await call('/pointshub/me', { member: true });
  memberMe.value = me;
  return me;
}
export async function loadTemplate() {
  try { info.value = Object.assign({}, info.value, await import('../../api.js').then((m) => m.call('/pointshub/public/template'))); } catch (e) {}
}