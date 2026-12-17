import { createRouter, createWebHashHistory } from 'vue-router';
import { memberToken, adminToken } from './api.js';
import MLogin from './views/member/Login.vue';
import MQuery from './views/member/Query.vue';
import MScanLanding from './views/member/ScanLanding.vue';
import MHome from './views/member/Home.vue';
import MLedger from './views/member/Ledger.vue';
import MShop from './views/member/Shop.vue';
import MRedemptions from './views/member/Redemptions.vue';
import MCode from './views/member/MyCode.vue';
import MMine from './views/member/Mine.vue';
import ALogin from './views/admin/Login.vue';
import AOverview from './views/admin/Overview.vue';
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
    { path: '/', redirect: '/a/login' },
    { path: '/login', component: MLogin },
    { path: '/q', component: MQuery },
    { path: '/login/query', redirect: '/q' },
    { path: '/s/:token', component: MScanLanding },
    { path: '/m', component: MHome, meta: { member: true } },
    { path: '/m/ledger', component: MLedger, meta: { member: true } },
    { path: '/m/shop', component: MShop, meta: { member: true } },
    { path: '/m/redemptions', component: MRedemptions, meta: { member: true } },
    { path: '/m/code', component: MCode, meta: { member: true } },
    { path: '/m/mine', component: MMine, meta: { member: true } },
    { path: '/a', redirect: '/a/overview' },
    { path: '/a/login', component: ALogin },
    { path: '/a/overview', component: AOverview, meta: { admin: true } },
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
    { path: '/:pathMatch(.*)*', redirect: '/a/login' },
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
  if (to.meta.admin && !adminToken()) return '/a/login';
});
