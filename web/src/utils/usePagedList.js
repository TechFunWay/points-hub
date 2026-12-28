import { computed, ref } from 'vue';

/**
 * 列表分页的局部刷新状态：请求期间保留旧行，成功后一次性替换行数据与页码，
 * 失败时停留在原页原数据，避免刷新页面或把列表清空造成高度跳动。
 */
export function usePagedList({ size, fetchPage }) {
  const rows = ref([]);
  const total = ref(0);
  const page = ref(1);
  const loading = ref(false);
  const pages = computed(() => Math.max(1, Math.ceil(total.value / size)));
  let requestSeq = 0;

  async function load(targetPage = page.value) {
    const seq = ++requestSeq;
    loading.value = true;
    try {
      const data = await fetchPage(targetPage);
      if (seq !== requestSeq) return false;
      rows.value = data.items || [];
      total.value = data.total || 0;
      page.value = targetPage;
      return true;
    } catch (e) {
      // 具体错误提示由 call() 统一 toast；翻页失败保留当前页数据，不抖动。
      return false;
    } finally {
      if (seq === requestSeq) loading.value = false;
    }
  }

  function flip(step) {
    if (loading.value) return Promise.resolve(false);
    const next = Math.max(1, Math.min(pages.value, page.value + step));
    if (next === page.value) return Promise.resolve(false);
    return load(next);
  }

  return { rows, total, page, loading, pages, load, flip };
}