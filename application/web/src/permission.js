import { useUserStore } from '@/store/modules/user'
import router from './router'
import pinia from './store'
import { ElMessage as Message } from 'element-plus'
import NProgress from 'nprogress' // progress bar
import 'nprogress/nprogress.css' // progress bar style
import { getToken } from '@/utils/auth' // get token from cookie
import getPageTitle from '@/utils/get-page-title'

NProgress.configure({ showSpinner: false }) // NProgress Configuration

// 免登录白名单，支持子路径匹配
const whiteList = [
  '/login',
  '/register',
  '/trace',
  '/m/trace',
  '/batch',
  '/blockchain-explorer',
  '/blockchain'
]

router.beforeEach(async (to, from, next) => {
  const user = useUserStore(pinia)
  // start progress bar
  NProgress.start()

  // Public ledger pages remain available even when a previous login expired.
  if (
    to.path === '/blockchain' ||
    to.path === '/blockchain-explorer' ||
    to.path.startsWith('/blockchain-explorer/')
  ) {
    next()
    return
  }

  // set page title
  document.title = getPageTitle(to.meta.title)

  // determine whether the user has logged in
  const hasToken = getToken()

  if (hasToken) {
    if (to.path === '/login') {
      // if logged in, redirect to home page
      next({ path: '/' })
      NProgress.done()
    } else {
      const hasGetUserInfo = user.name
      if (hasGetUserInfo) {
        next()
      } else {
        try {
          await user.getInfo()
          next()
        } catch (error) {
          await user.resetToken()
          Message.error(error?.message || 'Login required')
          next({ path: '/login', query: { redirect: to.fullPath } })
          NProgress.done()
        }
      }
    }
  } else {
    // no token
    // 检查是否在白名单内（支持子路径匹配）
    if (whiteList.some((path) => to.path.startsWith(path))) {
      next()
    } else {
      next({ path: '/login', query: { redirect: to.fullPath } })
      NProgress.done()
    }
  }
})

router.afterEach(() => {
  // finish progress bar
  NProgress.done()
})
