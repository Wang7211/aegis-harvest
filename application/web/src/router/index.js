import { createRouter, createWebHashHistory } from 'vue-router'

/* Layout */
import Layout from '@/layout'

/**
 * Note: sub-menu only appear when route children.length >= 1
 * Detail see: https://panjiachen.github.io/vue-element-admin-site/guide/essentials/router-and-nav.html
 *
 * hidden: true                   if set true, item will not show in the sidebar(default is false)
 * alwaysShow: true               if set true, will always show the root menu
 *                                if not set alwaysShow, when item has more than one children route,
 *                                it will becomes nested mode, otherwise not show the root menu
 * redirect: noRedirect           if set noRedirect will no redirect in the breadcrumb
 * name:'router-name'             the name is used by <keep-alive> (must set!!!)
 * meta : {
    roles: ['admin','editor']    control the page roles (you can set multiple roles)
    title: 'title'               the name show in sidebar and breadcrumb (recommend set)
    icon: 'svg-name'/'el-icon-x' the icon show in the sidebar
    breadcrumb: false            if set false, the item will hidden in breadcrumb(default is true)
    activeMenu: '/example/list'  if set path, the sidebar will highlight the path you set
  }
 */

/**
 * constantRoutes
 * a base page that does not have permission requirements
 * all roles can be accessed
 */
export const constantRoutes = [
  {
    path: '/login',
    component: () => import('@/views/login/index'),
    hidden: true
  },

  {
    path: '/register',
    component: () => import('@/views/register/index'),
    hidden: true
  },

  {
    path: '/404',
    component: () => import('@/views/404'),
    hidden: true
  },

  {
    path: '/',
    component: Layout,
    redirect: '/workspace/overview',
    hidden: true,
    children: [
      {
        path: 'uplink',
        name: 'Uplink',
        redirect: '/workspace/supply'
      }
    ]
  },
  {
    path: '/workspace',
    component: Layout,
    children: [
      {
        path: ':section(overview|supply|quality|processing|logistics|sales|documents|cases|enterprises|identity|operations|records)?',
        name: 'Workspace',
        component: () => import('@/views/workspace/index.vue'),
        meta: { title: '协作工作台', icon: 'el-icon-office-building' }
      }
    ]
  },
  {
    path: '/batch/:id?',
    name: 'PublicBatch',
    component: () => import('@/views/workspace/public.vue'),
    hidden: true,
    meta: { title: '批次溯源' }
  },
  {
    path: '/trace/:traceability_code?',
    name: 'Trace',
    component: () => import('@/views/trace/index.vue'),
    hidden: true
  },
  { path: '/blockchain', redirect: '/blockchain-explorer', hidden: true },

  // 独立的区块链浏览器全屏页面
  {
    path: '/blockchain-explorer/:section(blocks|block|transactions|transaction|anchors|anchor|verify|batch|consensus)?/:id?',
    component: () => import('@/views/blockchain/explorer'),
    hidden: true,
    meta: { title: '区块链浏览器' }
  },

  // 移动端溯源查询页面（无布局框架，用于扫码访问）
  {
    path: '/m/trace/:traceability_code',
    component: () => import('@/views/trace/index.vue'),
    hidden: true,
    meta: { title: '农产品溯源信息' }
  },

  // 404 page must be placed at the end !!!
  { path: '/:pathMatch(.*)*', redirect: '/404', hidden: true }
]

const router = createRouter({
  history: createWebHashHistory(),
  scrollBehavior: () => ({ top: 0 }),
  routes: constantRoutes
})
export default router
