import { createRouter, createWebHashHistory } from 'vue-router';
import { memberToken, adminToken } from './api.js';
import { saveAdminAfterLogin } from './utils/afterLogin.js';
import { loadTheme, theme } from './theme.js';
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
import AGifts from './views/admin/Gifts.vue';
import AConfig from './views/admin/Config.vue';
import ASysConfig from './views/admin/SysConfig.vue';
import ATemplates from './views/admin/Templates.vue';
import ABackup from './views/admin/Backup.vue';
import AMembers from './views/admin/Members.vue';
import AUsers from './views/admin/Users.vue';
import AMigrate from './views/admin/Migrate.vue';
import AProfile from './views/admin/Profile.vue';
export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    // 默认进入管理员登录：成员使用方式设为查询码时，用户端 /login 会跳到 /q，
    // 若根路径仍指向 /login，打开 IP:端口 就只剩查询码页、找不到管理员入口。
    { path: '/', redirect: '/login' },
    { path: '/login', component: MLogin },
    { path: '/q', component: MQuery },
    { path: '/forgot', component: MForgot },
    { path: '/login/query', redirect: '/q' },
    { path: '/s/:token', component: MScanLanding },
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
    { path: '/a/login', redirect: '/login' },
    { path: '/a/pending', component: APending, meta: { admin: true } },
    { path: '/a/overview', component: AOverview, meta: { admin: true } },
    { path: '/a/leaderboard', component: ALeaderboard, meta: { admin: true } },
    { path: '/a/points', component: APoints, meta: { admin: true } },
    { path: '/a/points/batch', component: APointsBatch, meta: { admin: true } },
    { path: '/a/audit', component: AAudit, meta: { admin: true } },
    { path: '/a/members', component: AMembers, meta: { admin: true } },
    { path: '/a/gifts', component: AGifts, meta: { admin: true } },
    { path: '/a/system', component: ASysConfig, meta: { admin: true } },
    { path: '/a/config', component: AConfig, meta: { admin: true } },
    { path: '/a/templates', component: ATemplates, meta: { admin: true } },
    { path: '/a/backup', component: ABackup, meta: { admin: true } },
    { path: '/a/users', component: AUsers, meta: { admin: true } },
    { path: '/a/migrate', component: AMigrate, meta: { admin: true } },
    { path: '/a/profile', component: AProfile, meta: { admin: true } },
    { path: '/:pathMatch(.*)*', redirect: '/login' },
  ],
  // SPA 换页浏览器会保留上一页的 scrollY：从长流水切到内容少的短页时会卡在页面中间。
  // 新导航回到顶部；浏览器给出历史滚动位置时按 savedPosition 还原，没有就回顶。
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition;
    return { top: 0, left: 0 };
  },
});
router.beforeEach((to) => {
  if (to.meta.member && !memberToken()) return '/login';
  if (to.meta.admin && !adminToken()) { saveAdminAfterLogin(to.fullPath); return '/login'; }
});
// 外观偏好跟登录账号走：进入成员端/管理端时按对应身份重新解析主题；回到登录页时清掉上一位用户的个人偏好。
router.afterEach((to) => {
  if (to.meta.member && theme.scope !== 'member') { loadTheme(true); return; }
  if (to.meta.admin && theme.scope !== 'admin') { loadTheme(true); return; }
  if ((to.path === '/login' || to.path === '/' || to.path === '/forgot') && (theme.hasPersonal || theme.scope)) loadTheme(true);
});
