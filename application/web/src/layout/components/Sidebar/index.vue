<template>
  <div>
    <el-scrollbar wrap-class="scrollbar-wrapper">
      <el-menu
        :default-active="activeMenu"
        :collapse="isCollapse"
        :background-color="variables.menuBg"
        :text-color="variables.menuText"
        :unique-opened="false"
        :active-text-color="variables.menuActiveText"
        :collapse-transition="false"
        mode="vertical"
      >
        <sidebar-item v-for="route in routes" :key="route.path" :item="route" :base-path="route.path" />
      </el-menu>
    </el-scrollbar>
  </div>
</template>

<script>
import { useUserStore } from '@/store/modules/user'

import { useAppStore } from '@/store/modules/app'

import { mapState } from 'pinia'
import SidebarItem from './SidebarItem'
import variables from '@/styles/sidebar-colors.module.scss'

export default {
  components: { SidebarItem },
  computed: {
    ...mapState(useAppStore, ['sidebar']),
    ...mapState(useUserStore, ['userType']),
    routes() {
      const allRoutes = this.$router.options.routes
      // 如果是消费者用户，过滤掉"溯源信息录入"菜单
      if (this.userType === '消费者') {
        return allRoutes.filter(route => {
          // 过滤掉 /uplink 路由（溯源信息录入）
          if (route.path === '/' && route.redirect === '/uplink') {
            return false
          }
          return true
        })
      }
      return allRoutes
    },
    activeMenu() {
      const route = this.$route
      const { meta, path } = route
      // if set path, the sidebar will highlight the path you set
      if (meta.activeMenu) {
        return meta.activeMenu
      }
      return path
    },
    variables() {
      return variables
    },
    isCollapse() {
      return !this.sidebar.opened
    }
  }
}
</script>
