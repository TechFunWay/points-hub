import { ref } from 'vue';
export const info = ref({ terms: {} });
export async function loadTemplate() {
  try { info.value = Object.assign({}, info.value, await import('../../api.js').then((m) => m.call('/pointshub/public/template'))); } catch (e) {}
}