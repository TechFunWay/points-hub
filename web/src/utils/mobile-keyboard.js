/**
 * Fungo 手机端软键盘标准（2026-12-27）
 *
 * 目标：输入框聚焦、键盘弹起时像原生 App 一样稳定——页面壳不跟着重排、顶栏不跳，
 * 只有滚动内容区在需要时为输入框让出键盘高度；键盘收起后回到原位置。
 *
 * 做法：
 * 1. 页面壳固定为布局视口高度（--app-height，只在键盘关闭时更新），键盘弹起时
 *    不缩短壳、不重排整页、不隐藏品牌区；键盘只是盖在可视区底部。
 * 2. visualViewport 识别键盘高度，写到根元素 CSS 变量：
 *    --kb-height（键盘盖住的高度）、--kb-view-height（键盘上方可视高度）、
 *    --kb-top（浏览器把可视视口往下推的距离，用来抵消整页平移）。
 * 3. 找到当前输入框最近的滚动容器（优先 [data-kb-scroll] / overflow-y:auto|scroll），
 *    临时补一段 padding-bottom = 键盘高度 + 16px，让最后一行也能滚到键盘上方；
 *    再只把该容器滚到「输入框刚好完整可见」的最小距离，不碰整页。
 * 4. 键盘收起时还原临时 padding 与 CSS 变量，保留用户当前的滚动位置。
 *
 * 约束：应用壳必须把纵向滚动放在一个明确的滚动容器里（给该元素加 data-kb-scroll，
 * 或保证它 overflow-y:auto），不要让 body 滚动；输入框字号 >= 16px。
 */

const DEFAULTS = {
  maxWidth: 900,
  minGap: 120,
  margin: 12,
  settleDelay: 180,
  padExtra: 16,
};

const NON_TEXT_INPUT_TYPES = new Set([
  'button', 'checkbox', 'color', 'file', 'hidden', 'image',
  'radio', 'range', 'reset', 'submit',
]);

/** 是否是会唤起软键盘的输入控件。 */
export function isEditableElement(el) {
  if (!el || typeof el !== 'object') return false;
  if (el.isContentEditable) return true;
  const tag = String(el.tagName || '').toUpperCase();
  if (tag === 'TEXTAREA') return !el.disabled && !el.readOnly;
  if (tag === 'INPUT') {
    const type = String(el.type || 'text').toLowerCase();
    return !NON_TEXT_INPUT_TYPES.has(type) && !el.disabled && !el.readOnly;
  }
  return false;
}

/** 根据可视高度与基准高度判断键盘是否弹起，并返回键盘高度。 */
export function computeKeyboardState({
  focusedEditable,
  viewportWidth,
  baseHeight,
  viewportHeight,
  minGap = DEFAULTS.minGap,
  maxWidth = DEFAULTS.maxWidth,
} = {}) {
  const height = Number(viewportHeight) || 0;
  const base = Number(baseHeight) || 0;
  const width = Number(viewportWidth) || 0;
  if (!focusedEditable || width > maxWidth || base <= 0 || height <= 0) {
    return { open: false, height: 0 };
  }
  const gap = Math.round(base - height);
  if (gap <= minGap) return { open: false, height: 0 };
  return { open: true, height: gap };
}

/**
 * 计算滚动容器需要滚动的最小距离。
 * rect / viewport 都用相对可视视口的坐标（top/bottom）。
 * 返回正数表示向下滚（内容上移），负数表示向上滚。
 */
export function pickScrollDelta(rect, viewport, margin = DEFAULTS.margin) {
  if (!rect || !viewport) return 0;
  const visibleTop = Number(viewport.top) + margin;
  const visibleBottom = Number(viewport.bottom) - margin;
  if (visibleBottom <= visibleTop) return 0;
  const height = rect.bottom - rect.top;
  const visibleHeight = visibleBottom - visibleTop;
  if (height >= visibleHeight) {
    return Math.round(rect.top - visibleTop);
  }
  if (rect.bottom > visibleBottom) {
    return Math.round(rect.bottom - visibleBottom);
  }
  if (rect.top < visibleTop) {
    return Math.round(rect.top - visibleTop);
  }
  return 0;
}

function findScrollContainer(el) {
  if (!el || typeof window === 'undefined') return null;
  let designated = null;
  let node = el.parentElement;
  while (node && node !== document.body && node !== document.documentElement) {
    if (!designated && node.hasAttribute && node.hasAttribute('data-kb-scroll')) {
      designated = node;
    }
    const style = window.getComputedStyle(node);
    const oy = style.overflowY;
    if ((oy === 'auto' || oy === 'scroll') && node.clientHeight > 0) {
      return node;
    }
    node = node.parentElement;
  }
  if (designated) return designated;
  return document.querySelector('[data-kb-scroll]');
}

/**
 * 安装手机端软键盘管理器（纯 DOM、零框架依赖，在应用入口调用一次）。
 * 返回控制器：{ sync, refresh, close, isOpen, destroy }。
 */
export function installMobileKeyboard(options = {}) {
  if (typeof window === 'undefined' || typeof document === 'undefined') return null;
  if (window.__fungoMobileKeyboard) return window.__fungoMobileKeyboard;

  const opts = { ...DEFAULTS, ...options };
  const root = document.documentElement;
  const padded = new Map();
  const lastReveal = { el: null, at: 0 };

  let baseHeight = 0;
  let kbOpen = false;
  let kbHeight = 0;
  let paddedHeight = -1;
  let lastEditable = null;
  let revealTimer = 0;
  let focusTimer = 0;
  let blurTimer = 0;

  function measureBaseHeight() {
    const vv = window.visualViewport;
    const inner = window.innerHeight || 0;
    const visual = vv ? vv.height || 0 : 0;
    return Math.max(inner, visual) || 0;
  }

  function applyAppHeight() {
    if (baseHeight > 0) root.style.setProperty('--app-height', `${Math.round(baseHeight)}px`);
  }

  function updateTrackedPadding() {
    if (paddedHeight === kbHeight) return;
    paddedHeight = kbHeight;
    const extra = kbHeight > 0 ? kbHeight + opts.padExtra : 0;
    for (const [el, state] of padded) {
      if (extra > 0) {
        el.style.setProperty('padding-bottom', `${state.base + extra}px`, 'important');
      } else if (state.inline) {
        el.style.setProperty('padding-bottom', state.inline, state.priority);
      } else {
        el.style.removeProperty('padding-bottom');
      }
    }
  }

  function padContainer(container) {
    if (!container || padded.has(container)) return;
    // 弹窗/底部抽屉已由 html.kb-open .mask 整体抬到键盘上方，再补键盘高度会多出一大截空白
    if (container.closest && container.closest('.mask')) return;
    const inline = container.style.getPropertyValue('padding-bottom');
    const priority = container.style.getPropertyPriority('padding-bottom');
    const base = parseFloat(window.getComputedStyle(container).paddingBottom) || 0;
    padded.set(container, { inline, priority, base });
  }

  function restorePadding() {
    for (const [el, state] of padded) {
      if (state.inline) el.style.setProperty('padding-bottom', state.inline, state.priority);
      else el.style.removeProperty('padding-bottom');
    }
    padded.clear();
    paddedHeight = -1;
  }

  function revealActive(smooth = true) {
    if (!kbOpen) return;
    const el = document.activeElement;
    if (!isEditableElement(el)) return;
    const container = findScrollContainer(el);
    if (!container) return;
    padContainer(container);
    updateTrackedPadding();

    const vv = window.visualViewport;
    const viewportHeight = vv ? vv.height : window.innerHeight;
    const offsetTop = vv ? vv.offsetTop : 0;
    const rect = el.getBoundingClientRect();
    const delta = pickScrollDelta(
      { top: rect.top - offsetTop, bottom: rect.bottom - offsetTop },
      { top: 0, bottom: viewportHeight },
      opts.margin,
    );
    if (!delta) return;

    const now = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
    if (lastReveal.el === el && now - lastReveal.at < 450) return;
    lastReveal.el = el;
    lastReveal.at = now;

    const reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    container.scrollBy({ top: delta, behavior: smooth && !reduce ? 'smooth' : 'auto' });
  }

  function scheduleReveal(delay = opts.settleDelay) {
    clearTimeout(revealTimer);
    revealTimer = setTimeout(() => {
      const run = () => scheduleAnimation(() => revealActive(true));
      run();
    }, delay);
  }

  function scheduleAnimation(fn) {
    if (typeof window.requestAnimationFrame === 'function') window.requestAnimationFrame(fn);
    else fn();
  }

  function openKeyboard(vh, offsetTop) {
    kbOpen = true;
    kbHeight = Math.max(0, Math.round(baseHeight - vh));
    paddedHeight = -1;
    root.classList.add('kb-open');
    root.style.setProperty('--kb-height', `${kbHeight}px`);
    root.style.setProperty('--kb-view-height', `${Math.max(0, Math.round(vh))}px`);
    root.style.setProperty('--kb-top', `${Math.max(0, Math.round(offsetTop))}px`);
    const el = isEditableElement(document.activeElement) ? document.activeElement : lastEditable;
    if (el) padContainer(findScrollContainer(el));
    updateTrackedPadding();
    scheduleReveal();
  }

  function closeKeyboard() {
    if (!kbOpen) return;
    kbOpen = false;
    kbHeight = 0;
    root.classList.remove('kb-open');
    root.style.removeProperty('--kb-height');
    root.style.removeProperty('--kb-view-height');
    root.style.removeProperty('--kb-top');
    clearTimeout(revealTimer);
    restorePadding();
    lastReveal.el = null;
    lastReveal.at = 0;
    const h = measureBaseHeight();
    if (h > 0) baseHeight = h;
    applyAppHeight();
  }

  function syncViewport() {
    const vv = window.visualViewport;
    const vw = vv && vv.width ? vv.width : window.innerWidth;
    const vh = vv ? vv.height : window.innerHeight;
    const offsetTop = vv ? vv.offsetTop : 0;
    const active = document.activeElement;
    const focusedEditable = isEditableElement(active);

    if (kbOpen) {
      const state = vv
        ? computeKeyboardState({
          focusedEditable,
          viewportWidth: vw,
          baseHeight,
          viewportHeight: vh,
          minGap: opts.minGap,
          maxWidth: opts.maxWidth,
        })
        : { open: false, height: 0 };
      if (!state.open) {
        closeKeyboard();
        return;
      }
      const heightChanged = Math.abs(state.height - kbHeight) > 1;
      kbHeight = state.height;
      root.style.setProperty('--kb-height', `${kbHeight}px`);
      root.style.setProperty('--kb-view-height', `${Math.max(0, Math.round(vh))}px`);
      root.style.setProperty('--kb-top', `${Math.max(0, Math.round(offsetTop))}px`);
      if (heightChanged) {
        updateTrackedPadding();
        scheduleReveal();
      }
      return;
    }

    // 键盘未弹起时维护布局基准高度：只在没有输入框聚焦时跟随窗口/地址栏变化，
    // 避免安卓浏览器把窗口高度一起缩掉时把基准高度改小，导致键盘状态判断失灵。
    if (!focusedEditable) {
      const h = measureBaseHeight();
      if (h > 0 && Math.abs(h - baseHeight) > 1) baseHeight = h;
    } else if (baseHeight <= 0) {
      baseHeight = measureBaseHeight();
    }
    applyAppHeight();

    const state = vv
      ? computeKeyboardState({
        focusedEditable,
        viewportWidth: vw,
        baseHeight,
        viewportHeight: vh,
        minGap: opts.minGap,
        maxWidth: opts.maxWidth,
      })
      : { open: false, height: 0 };
    if (state.open) openKeyboard(vh, offsetTop);
  }

  function onFocusIn(e) {
    if (!isEditableElement(e.target)) return;
    lastEditable = e.target;
    clearTimeout(blurTimer);
    clearTimeout(focusTimer);
    if (!kbOpen) {
      const h = measureBaseHeight();
      if (baseHeight <= 0 || baseHeight - h <= opts.minGap) baseHeight = h;
      applyAppHeight();
    }
    // 键盘已经弹起时切换输入框：立即等一帧检查是否需要滚动；
    // 刚聚焦时等键盘动画结束的 resize 事件统一触发一次，避免滚动两次。
    if (kbOpen) scheduleReveal(30);
    else {
      syncViewport();
      if (kbOpen) scheduleReveal(30);
      focusTimer = setTimeout(syncViewport, 320);
    }
  }

  function onFocusOut() {
    clearTimeout(blurTimer);
    blurTimer = setTimeout(() => {
      if (isEditableElement(document.activeElement)) return;
      lastEditable = null;
      clearTimeout(focusTimer);
      syncViewport();
    }, 80);
  }

  function onViewportResize() {
    syncViewport();
  }

  function onViewportScroll() {
    if (!kbOpen) return;
    const vv = window.visualViewport;
    if (!vv) return;
    root.style.setProperty('--kb-top', `${Math.max(0, Math.round(vv.offsetTop))}px`);
  }

  function onWindowResize() {
    syncViewport();
  }

  function onOrientationChange() {
    setTimeout(() => {
      if (!kbOpen) {
        baseHeight = measureBaseHeight();
        applyAppHeight();
      }
      syncViewport();
    }, 120);
  }

  function onPageShow() {
    syncViewport();
  }

  const vv = window.visualViewport;
  if (vv) {
    vv.addEventListener('resize', onViewportResize);
    vv.addEventListener('scroll', onViewportScroll);
  }
  window.addEventListener('resize', onWindowResize);
  window.addEventListener('orientationchange', onOrientationChange);
  window.addEventListener('pageshow', onPageShow);
  document.addEventListener('focusin', onFocusIn);
  document.addEventListener('focusout', onFocusOut);

  root.classList.add('kb-ready');
  baseHeight = measureBaseHeight();
  applyAppHeight();
  syncViewport();

  const controller = {
    sync: syncViewport,
    refresh() {
      if (!kbOpen) baseHeight = measureBaseHeight();
      applyAppHeight();
      syncViewport();
    },
    close: closeKeyboard,
    isOpen: () => kbOpen,
    destroy() {
      if (vv) {
        vv.removeEventListener('resize', onViewportResize);
        vv.removeEventListener('scroll', onViewportScroll);
      }
      window.removeEventListener('resize', onWindowResize);
      window.removeEventListener('orientationchange', onOrientationChange);
      window.removeEventListener('pageshow', onPageShow);
      document.removeEventListener('focusin', onFocusIn);
      document.removeEventListener('focusout', onFocusOut);
      clearTimeout(revealTimer);
      clearTimeout(focusTimer);
      clearTimeout(blurTimer);
      closeKeyboard();
      root.classList.remove('kb-ready', 'kb-open');
      root.style.removeProperty('--app-height');
      delete window.__fungoMobileKeyboard;
    },
  };
  window.__fungoMobileKeyboard = controller;
  return controller;
}