import { createRouter, createWebHistory } from 'vue-router'
import { useSession } from '@/modules/identity/application/session'
import AppLayout from './layouts/AppLayout.vue'
import { savePosition, prepareRestore } from '@/shared/lib/scroll'
export const router = createRouter({
  history: createWebHistory(),
  scrollBehavior(to, from, saved) {
    if (saved) return saved
    if (to.path === from.path) return false
    return { top: 0 }
  },
  routes: [
    {
      path: '/login',
      component: () => import('@/modules/identity/pages/LoginPage.vue'),
      meta: { public: true, title: '登录' },
    },
    {
      path: '/',
      component: AppLayout,
      children: [
        { path: '', redirect: '/accounts' },
        {
          path: 'accounts',
          component: () => import('@/modules/douyin-account/pages/AccountsPage.vue'),
          meta: { title: '抖音号' },
        },
        {
          path: 'accounts/add',
          component: () => import('@/modules/douyin-account/pages/AddAccountPage.vue'),
          meta: { title: '添加抖音号' },
        },
        {
          path: 'accounts/:uid',
          component: () => import('@/modules/automation-settings/pages/SettingsPage.vue'),
          meta: { title: '抖音号设置' },
        },
        {
          path: 'runs',
          component: () => import('@/modules/run-history/pages/RunsPage.vue'),
          meta: { title: '运行记录' },
        },
        {
          path: 'runs/:id',
          component: () => import('@/modules/run-history/pages/RunDetailPage.vue'),
          meta: { title: '运行详情' },
        },
        {
          path: 'queue',
          component: () => import('@/modules/scheduler/pages/QueuePage.vue'),
          meta: { title: '任务队列' },
        },
        {
          path: 'me',
          component: () => import('@/modules/identity/pages/ProfilePage.vue'),
          meta: { title: '我的' },
        },
        {
          path: 'me/cancel',
          component: () => import('@/modules/identity/pages/CancelPage.vue'),
          meta: { title: '注销账号' },
        },
        {
          path: 'subscription',
          component: () => import('@/modules/subscription/pages/SubscriptionPage.vue'),
          meta: { title: '我的套餐' },
        },
        {
          path: 'admin',
          component: () => import('@/modules/admin/pages/AdminHome.vue'),
          meta: { admin: true, title: '管理中心' },
        },
        {
          path: 'admin/runs',
          component: () => import('@/modules/run-history/pages/RunsPage.vue'),
          meta: { admin: true, adminSection: 'runs', title: '全部运行记录' },
        },
        {
          path: 'admin/runs/:id',
          component: () => import('@/modules/run-history/pages/RunDetailPage.vue'),
          meta: { admin: true, adminSection: 'runs', title: '全局运行详情' },
        },
        {
          path: 'admin/accounts/:uid',
          component: () => import('@/modules/automation-settings/pages/SettingsPage.vue'),
          meta: { admin: true, adminSection: 'accounts', title: '协助管理' },
        },
        {
          path: 'admin/queue',
          component: () => import('@/modules/scheduler/pages/QueuePage.vue'),
          meta: { admin: true, adminSection: 'runs', title: '全局队列' },
        },
        {
          path: 'admin/users',
          component: () => import('@/modules/admin/pages/UsersPage.vue'),
          meta: { admin: true, adminSection: 'accounts', title: '平台账号' },
        },
        {
          path: 'admin/accounts',
          component: () => import('@/modules/admin/pages/ManagedAccountsPage.vue'),
          meta: { admin: true, adminSection: 'accounts', title: '全部抖音号' },
        },
        {
          path: 'admin/bindings',
          component: () => import('@/modules/admin/pages/BindingsPage.vue'),
          meta: { admin: true, adminSection: 'accounts', title: '归属历史' },
        },
        {
          path: 'admin/login-attempts',
          component: () => import('@/modules/admin/pages/LoginAttemptsPage.vue'),
          meta: { admin: true, adminSection: 'accounts', title: '添加抖音号记录' },
        },
        {
          path: 'admin/audit',
          component: () => import('@/modules/admin/pages/AuditPage.vue'),
          meta: { admin: true, title: '操作审计' },
        },
        {
          path: 'admin/packages',
          component: () => import('@/modules/admin/pages/PackagesPage.vue'),
          meta: { admin: true, adminSection: 'benefits', title: '套餐管理' },
        },
        {
          path: 'admin/packages/:id',
          component: () => import('@/modules/admin/pages/PackageOfferDetailPage.vue'),
          meta: { admin: true, adminSection: 'benefits', title: '领取活动详情' },
        },
        {
          path: 'admin/codes',
          component: () => import('@/modules/admin/pages/CodesPage.vue'),
          meta: { admin: true, adminSection: 'benefits', title: '卡密管理' },
        },
        {
          path: 'admin/contacts',
          component: () => import('@/modules/admin/pages/ContactsPage.vue'),
          meta: { admin: true, title: '联系方式管理' },
        },
        {
          path: 'admin/hub-redemptions',
          component: () => import('@/modules/admin/pages/HubRedemptionsPage.vue'),
          meta: { admin: true, adminSection: 'benefits', title: '中枢兑换记录' },
        },
        {
          path: 'admin/quota',
          component: () => import('@/modules/admin/pages/QuotaPage.vue'),
          meta: { admin: true, adminSection: 'benefits', title: '额度管理' },
        },
        {
          path: 'admin/quota-codes',
          component: () => import('@/modules/admin/pages/QuotaCodesPage.vue'),
          meta: { admin: true, adminSection: 'benefits', title: '卡密管理' },
        },
        {
          path: 'admin/authorization',
          component: () => import('@/modules/admin/pages/AuthorizationPage.vue'),
          meta: { admin: true, adminSection: 'benefits', title: '长期授权' },
        },
        {
          path: ':pathMatch(.*)*',
          component: () => import('./pages/NotFound.vue'),
          meta: { title: '页面不存在' },
        },
      ],
    },
  ],
})
router.beforeEach(async (to, from) => {
  savePosition(from.fullPath)
  if (to.path !== from.path) prepareRestore(to.fullPath)
  const session = useSession()
  await session.restore()
  if (!to.meta.public && !session.user) return { path: '/login', query: { redirect: to.fullPath } }
  if (to.meta.admin && !session.isAdmin) return '/accounts'
  if (to.path === '/runs' && !to.query.douyin_uid) return '/accounts'
  if (to.path === '/login' && session.user) return '/accounts'
  const title =
    to.path === '/admin/runs' && to.query.scope === 'account'
      ? '账号运行记录'
      : to.meta.title || '抖音助手'
  document.title = title + ' · Sparkpilot'
})
