import { createRouter, createWebHashHistory } from 'vue-router';
import { memberToken, adminToken, setAdminToken } from './api.js';
import { saveAdminAfterLogin } from './utils/afterLogin.js';
import { loadTheme, theme } from './theme.js';
import { loadAdminProfile, adminHasPerm, adminProfileStale, clearAdminProfileCache } from './utils/adminProfile.js';
import MLogin from './views/member/Login.vue';
import MQuery from './views/member/Query.vue';
import MForgot from './views/member/Forgot.vue';
import MScanLanding from './views/member/ScanLanding.vue';
import MHome from './views/member/Home.vue';
import MLedger from './views/member/Ledger.vue';
import MShop from './views/member/Shop.vue';
import MRedemptions from './views/member/Redemptions.vue';
import MCode from './views/member/MyCode.vue';
import MMine from './views/member/Mine.vue';
import MAccount from './views/member/Account.vue';
import APending from './views/admin/Pending.vue';
import AOverview from './views/admin/Overview.vue';
import ALeaderboard from './views/admin/Leaderboard.vue';
import APoints from './views/admin/Points.vue';
import APointsBatch from './views/admin/PointsBatch.vue';
import AAudit from './views/admin/Audit.vue';
import AAuditLogs from './views/admin/AuditLogs.vue';
import AGifts from './views/admin/Gifts.vue';
import AConfig from './views/admin/Config.vue';
import ASysConfig from './views/admin/SysConfig.vue';
import ATemplates from './views/admin/Templates.vue';
import ABackup from './views/admin/Backup.vue';
import AMembers from './views/admin/Members.vue';
import AUsers from './views/admin/Users.vue';
import AMigrate from './views/admin/Migrate.vue';
import AProfile from './views/admin/Profile.vue';
import BigScreen from './views/BigScreen.vue';
export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    // 三种入口：默认 / 是成员端（账号密码/工号密码登录，查询码模式下转到 /q）；
    // 管理端统一在 /a（/a/login 登录）；查询码查询在 /q。不再保留旧 /login 等兼容路由。
    { path: '/', component: MLogin },
    { path: '/q', component: MQuery },
    { path: '/forgot', component: MForgot },
    { path: '/s/:token', component: MScanLanding },
    // 排行榜大屏：独立全屏只读页面，凭管理后台生成的大屏令牌访问，不需要登录。
    { path: '/bigscreen', component: BigScreen },
    { path: '/m', component: MHome, meta: { member: true } },
    { path: '/m/ledger', component: MLedger, meta: { member: true } },
    { path: '/m/shop', component: MShop, meta: { member: true } },
    { path: '/m/redemptions', component: MRedemptions, meta: { member: true } },
    { path: '/m/code', component: MCode, meta: { member: true } },
    { path: '/m/mine', component: MMine, meta: { member: true } },
    { path: '/m/account', component: MAccount, meta: { member: true } },
    // 兑换二维码里的链接：管理端扫码后直接按兑换码打开兑换审核页，识别后可确认/驳回。
    { path: '/r/:token', redirect: (to) => ({ path: '/a/audit', query: { scan: to.params.token } }) },
    { path: '/a', redirect: '/a/overview' },
    { path: '/a/login', component: MLogin },
    { path: '/a/pending', component: APending, meta: { admin: true } },
    { path: '/a/overview', component: AOverview, meta: { admin: true } },
    { path: '/a/leaderboard', component: ALeaderboard, meta: { admin: true, perm: 'member.view' } },
    { path: '/a/points', component: APoints, meta: { admin: true, perm: 'ledger.write' } },
    { path: '/a/points/batch', component: APointsBatch, meta: { admin: true, perm: 'ledger.write' } },
    { path: '/a/audit', component: AAudit, meta: { admin: true, perm: 'redemption.review' } },
    { path: '/a/audit-logs', component: AAuditLogs, meta: { admin: true, perm: 'audit.view' } },
    { path: '/a/members', component: AMembers, meta: { admin: true, perm: 'member.view' } },
    { path: '/a/gifts', component: AGifts, meta: { admin: true, perm: 'reward.manage' } },
    { path: '/a/system', component: ASysConfig, meta: { admin: true, perm: 'system.manage' } },
    { path: '/a/config', component: AConfig, meta: { admin: true, perm: 'config.edit' } },
    { path: '/a/templates', component: ATemplates, meta: { admin: true, perm: 'config.edit' } },
    { path: '/a/backup', component: ABackup, meta: { admin: true, superOnly: true } },
    { path: '/a/users', component: AUsers, meta: { admin: true, perm: 'system.manage' } },
    { path: '/a/migrate', component: AMigrate, meta: { admin: true, perm: 'system.manage' } },
    { path: '/a/profile', component: AProfile, meta: { admin: true } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  // SPA 换页浏览器会保留上一页的 scrollY：从长流水切到内容少的短页时会卡在页面中间。
  // 新导航回到顶部；浏览器给出历史滚动位置时按 savedPosition 还原，没有就回顶。
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition;
    return { top: 0, left: 0 };
  },
});
router.beforeEach(async (to) => {
  if (to.meta.member && !memberToken()) return '/';
  if (to.meta.admin && !adminToken()) { saveAdminAfterLogin(to.fullPath); return '/a/login'; }
  // 所有管理页进入前先校验权限：无权限账号不渲染目标页面；知道地址直接访问也一律送回数据概览，
  // 无任何后台权限的账号送回等待授权页。资料同时供外壳菜单首帧渲染，避免菜单闪现。
  // 切页只读当前 token 的内存缓存，避免每次点菜单都等一次 /admin/profile 网络请求；
  // 首次进入或缓存过期时后台刷新，权限变更在下一次导航/刷新生效（接口侧仍逐次校验）。
  if (to.meta.admin) {
    const { status, profile } = await loadAdminProfile();
    if (status === 401) {
      setAdminToken('');
      clearAdminProfileCache();
      saveAdminAfterLogin(to.fullPath);
      return '/a/login';
    }
    if (!profile) {
      if (to.path === '/a/pending') return true;
      return '/a/pending';
    }
    if (to.path === '/a/pending') return '/a/overview';
    if (to.meta.superOnly && profile.role !== 'super') return '/a/overview';
    if (to.meta.perm && !adminHasPerm(profile, to.meta.perm)) return '/a/overview';
    if (adminProfileStale()) {
      loadAdminProfile({ force: true }).then((res) => {
        if (res.status === 401) {
          setAdminToken('');
          clearAdminProfileCache();
        }
      }).catch(() => {});
    }
  }
});
// 外观偏好跟登录账号走：进入成员端/管理端时按对应身份重新解析主题；回到登录页时清掉上一位用户的个人偏好。
router.afterEach((to) => {
  if (to.meta.member && theme.scope !== 'member') { loadTheme(true); return; }
  if (to.meta.admin && theme.scope !== 'admin') { loadTheme(true); return; }
  if ((to.path === '/' || to.path === '/a/login' || to.path === '/forgot') && (theme.hasPersonal || theme.scope)) loadTheme(true);
});
