import { ref } from 'vue';

// 站点名称：侧栏左上角与浏览器标签页标题共用，登录后台后按系统配置刷新。
export const siteName = ref('积分管家');

export function applySiteName(name) {
  const v = String(name || '').trim() || '积分管家';
  siteName.value = v;
  document.title = v;
}
