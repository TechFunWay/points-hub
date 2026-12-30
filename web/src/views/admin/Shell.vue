<script setup>
import { computed, ref, onMounted, onUnmounted, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import Icon from '../../components/Icon.vue';
import SupportEntry from '../../components/SupportEntry.vue';
import UpdateDialog from '../../components/UpdateDialog.vue';
import { setAdminToken, call, serverLogout } from '../../api.js';
import { loadAdminProfile, getCachedAdminProfile, adminHasPerm, clearAdminProfileCache } from '../../utils/adminProfile.js';
import { getAdminShellCache, setAdminShellCache, clearAdminShellCache } from '../../utils/adminShellCache.js';
import { currentMode, setMode } from '../../theme.js';
import { siteName, applySiteName } from '../../site.js';
import { terms, applyTerms } from '../../terms.js';
import {
  currentVersion, latestVersion, hasUpdate, updateBannerVisible,
  openUpdateDialog, dismissUpdateBanner, refreshUpdate, loadAppVersion,
} from '../../updates.js';

const route = useRoute(); const r = useRouter();
const drawer = ref(false);
const pending = ref(0);
const cachedProfile = getCachedAdminProfile();
const me = ref(cachedProfile || { name: '管理员', username: 'admin', role: '', perms: [] });
const meReady = ref(!!cachedProfile);
const menuOpen = ref(false);
const userMenu = ref(null);
const mainEl = ref(null);

// 导航按当前管理员的权限格过滤：超管持 * 全可见，受限管理员只看得到授权页。
// 资料未就绪时不生成任何菜单项，避免没权限的菜单先闪现再消失；直接访问无权限地址由路由守卫拦截。
const nav = computed(() => {
  if (!meReady.value) return [];
  const t = terms.value;
  const all = [
    { g: '工作台' },
    { p: '/a/overview', n: '数据概览', i: 'chart' },
    { p: '/a/leaderboard', n: '积分排行榜', i: 'trophy', perm: 'member.view' },
    { p: '/a/members', n: t.member + '管理', i: 'users', perm: 'member.view' },
    { p: '/a/points', n: t.points + '录入', i: 'write', perm: 'ledger.write' },
    { p: '/a/audit', n: '兑换审核', i: 'check', count: pending.value, perm: 'redemption.review' },
    { p: '/a/gifts', n: t.reward + '管理', i: 'box', perm: 'reward.manage' },
    { g: '系统' },
    { p: '/a/system', n: '系统配置', i: 'sliders', perm: 'system.manage' },
    { p: '/a/config', n: '业务配置', i: 'gear', perm: 'config.edit' },
    { p: '/a/templates', n: '场景模板', i: 'spark', perm: 'config.edit' },
    { p: '/a/backup', n: '备份恢复', i: 'shield', superOnly: true },
    { p: '/a/users', n: '管理员权限', i: 'key', perm: 'system.manage' },
    { p: '/a/audit-logs', n: '审计记录', i: 'shield', perm: 'audit.view' },
    { p: '/a/migrate', n: '数据库迁移', i: 'db', perm: 'system.manage' },
  ];
  const allow = (item) => {
    if (item.superOnly && me.value.role !== 'super') return false;
    return adminHasPerm(me.value, item.perm);
  };
  const out = [];
  let pendingGroup = null;
  all.forEach((item) => {
    if (item.g) { pendingGroup = item; return; }
    if (!allow(item)) return;
    if (pendingGroup) { out.push(pendingGroup); pendingGroup = null; }
    out.push(item);
  });
  return out;
});
// 子路由（如 /a/points/batch）沿用父级导航的标题与高亮。
const title = computed(() => {
  const exact = nav.value.find((n) => n.p === route.path);
  if (exact) return exact.n;
  const parent = nav.value.find((n) => route.path.startsWith(n.p + '/'));
  return parent ? parent.n : '个人中心';
});
const roleName = computed(() => (me.value.role === 'super' ? '超级管理员' : '管理员'));
const initial = computed(() => String(me.value.name || '管').trim().charAt(0));

onMounted(async () => {
  // 路由守卫已缓存过资料：同步首帧渲染有权限菜单，不再等待网络。
  const cachedShell = getAdminShellCache();
  if (cachedShell) {
    pending.value = cachedShell.pending || 0;
    if (cachedShell.meta) { applySiteName(cachedShell.meta.site_name); applyTerms(cachedShell.meta.terms); }
  }
  try {
    const { status, profile } = await loadAdminProfile();
    if (status === 200 && profile) me.value = profile;
  } catch (e) {}
  meReady.value = true;
  if (!cachedShell) {
    const [pendingRes, configRes] = await Promise.all([
      call('/pointshub/admin/redemptions?status=pending&size=1', { admin: true, quiet: true }).catch(() => null),
      call('/pointshub/admin/system-configs', { admin: true, quiet: true }).catch(() => null),
    ]);
    if (pendingRes) pending.value = pendingRes.total || 0;
    if (configRes) {
      applySiteName(configRes.site_name);
      applyTerms(configRes.terms);
    }
    if (pendingRes || configRes) setAdminShellCache(pending.value, configRes);
  }
  loadAppVersion();
  refreshUpdate(false);
});
async function logout() {
  // 先让服务端清掉网关域会话 Cookie，再清本地令牌；顺序反了会把清除请求也丢掉。
  await serverLogout();
  clearAdminProfileCache();
  clearAdminShellCache();
  setAdminToken(''); r.replace('/a/login');
}
function close() { drawer.value = false; }

// 用户下拉：点页面其它地方自动收起。
function onDocClick(e) {
  if (menuOpen.value && userMenu.value && !userMenu.value.contains(e.target)) menuOpen.value = false;
}
onMounted(() => document.addEventListener('click', onDocClick));
onUnmounted(() => document.removeEventListener('click', onDocClick));

let updateTimer = 0;
onMounted(() => { updateTimer = window.setInterval(() => refreshUpdate(false), 30 * 60 * 1000); });
onUnmounted(() => clearInterval(updateTimer));

watch(() => route.path, () => { drawer.value = false; menuOpen.value = false; if (mainEl.value) mainEl.value.scrollTop = 0; });
</script>

<template>
  <div class="shell">
    <div v-if="drawer" class="nav-mask" @click="close"></div>
    <aside class="nav" :class="{ open: drawer }">
      <div class="nlogo"><div class="logo"><Icon name="cube" /></div><b>{{ siteName }}</b><button class="nav-x" @click="close"><Icon name="x" /></button></div>
      <template v-if="meReady">
        <template v-for="(n, i) in nav" :key="i">
          <div v-if="n.g" class="ngroup">{{ n.g }}</div>
          <router-link v-else :to="n.p" class="nitem" :class="{ on: route.path === n.p || route.path.startsWith(n.p + '/') }" @click="close"><Icon :name="n.i" /><span class="nlabel">{{ n.n }}</span><span v-if="n.count" class="nbadge">{{ n.count }}</span></router-link>
        </template>
      </template>
    </aside>
    <div class="bodycol">
      <header class="ahead">
        <div style="display:flex;align-items:center;gap:10px;min-width:0">
          <button class="burger" @click="drawer = true"><Icon name="list" /></button>
          <div class="crumb">管理后台 / {{ title }}<b>{{ title }}</b></div>
        </div>
        <div class="hright">
          <button class="verbtn" type="button" :class="{ has: hasUpdate }" :title="'当前版本 ' + currentVersion + (hasUpdate ? ' · 有新版本' : '')" @click="openUpdateDialog">
            <span class="num">{{ currentVersion || '—' }}</span>
            <span v-if="hasUpdate" class="verdot" aria-hidden="true"></span>
          </button>
          <button class="btn gh sm themebtn" @click="setMode(currentMode() === 'dark' ? 'light' : 'dark')" :title="currentMode() === 'dark' ? '切换到亮色' : '切换到暗色'">{{ currentMode() === 'dark' ? '☀️' : '🌙' }}</button>
          <div class="usermenu" ref="userMenu">
            <button class="auser" :class="{ open: menuOpen }" @click="menuOpen = !menuOpen" aria-haspopup="menu" :aria-expanded="menuOpen">
              <span class="ua">{{ initial }}</span>
              <span class="aname">{{ me.name }}</span>
              <span class="chev"><Icon name="back" /></span>
            </button>
            <transition name="um">
              <div v-if="menuOpen" class="um-pop" role="menu">
                <div class="um-head">
                  <span class="ua">{{ initial }}</span>
                  <div class="um-id"><b>{{ me.name }}</b><span>{{ me.username }} · {{ roleName }}</span></div>
                </div>
                <router-link class="um-item" to="/a/profile" role="menuitem" @click="menuOpen = false"><Icon name="user" />个人中心</router-link>
                <button class="um-item danger" role="menuitem" @click="logout"><Icon name="logout" />退出登录</button>
              </div>
            </transition>
          </div>
        </div>
      </header>
      <div ref="mainEl" class="main" data-kb-scroll>
        <div v-if="updateBannerVisible" class="upd-banner" role="status">
          <div class="upd-banner-tx"><span class="upd-tag">发现新版本</span><span><b>{{ latestVersion }}</b>（当前 {{ currentVersion }}）可更新，查看更新日志后由超级管理员手动更新。</span></div>
          <div class="upd-banner-acts">
            <button class="btn pri sm" type="button" @click="openUpdateDialog">查看更新</button>
            <button class="upd-banner-x" type="button" aria-label="关闭更新提示" @click="dismissUpdateBanner">×</button>
          </div>
        </div>
        <!-- 支持作者横幅只在首页（数据概览）渲染；仅首次注册的超级管理员可见，普通管理员与普通用户完全不可见 -->
        <SupportEntry v-if="me.role === 'super' && route.path === '/a/overview'" scope="admin" /><slot />
      </div>
    </div>
  </div>
  <UpdateDialog />
</template>
