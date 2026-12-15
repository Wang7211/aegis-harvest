<template>
  <div class="navbar">
    <hamburger :is-active="sidebar.opened" class="hamburger-container" @toggleClick="toggleSideBar" />

    <div class="right-menu">
      <el-dropdown class="avatar-container" trigger="click">
        <div class="avatar-wrapper">
          <img :src="userAvatar" class="user-avatar">
          <el-icon class="el-icon-caret-bottom"><CaretBottom /></el-icon>
        </div>
        <template #dropdown><el-dropdown-menu class="user-dropdown">
          <el-dropdown-item @click="logout">
            <span style="display:block;">登出</span>
          </el-dropdown-item>
        </el-dropdown-menu></template>
      </el-dropdown>
    </div>
  </div>
</template>

<script>
import logoImage from '@/assets/logo/logo.png'
import { useUserStore } from '@/store/modules/user'

import { useAppStore } from '@/store/modules/app'

import { mapState } from 'pinia'
import Hamburger from '@/components/Hamburger'
import logo from '@/layout/components/Sidebar/Logo.vue'

export default {
  components: {
    Hamburger
  },
  data() {
    return {
      userAvatar: logoImage
    }
  },
  computed: {
    logo() {
      return logo
    },
    ...mapState(useAppStore, ['sidebar']),
    ...mapState(useUserStore, ['avatar'])
  },
  methods: {
    toggleSideBar() {
      useAppStore().toggleSideBar()
    },
    async logout() {
      await useUserStore().logout()
      this.$router.push(`/login?redirect=${this.$route.fullPath}`)
    }
  }
}
</script>

<style lang="scss" scoped>
.navbar {
  height: 50px;
  overflow: hidden;
  position: relative;
  background: #fff;
  box-shadow: 0 1px 4px rgba(0,21,41,.08);

  .hamburger-container {
    line-height: 46px;
    height: 100%;
    float: left;
    cursor: pointer;
    transition: background .3s;
    -webkit-tap-highlight-color:transparent;

    &:hover {
      background: rgba(0, 0, 0, .025)
    }
  }

  .right-menu {
    float: right;
    height: 100%;
    line-height: 50px;

    &:focus {
      outline: none;
    }

    .right-menu-item {
      display: inline-block;
      padding: 0 8px;
      height: 100%;
      font-size: 22px;
      color: #5a5e66;
      vertical-align: text-bottom;

      &.hover-effect {
        cursor: pointer;
        transition: background .3s;

        &:hover {
          background: rgba(0, 0, 0, .025)
        }
      }
    }

    .avatar-container {
      margin-right: 30px;

      .avatar-wrapper {
        margin-top: 5px;
        position: relative;

        .user-avatar {
          cursor: pointer;
          width: 40px;
          height: 40px;
          border-radius: 50%;
          object-fit: cover;
        }

        .el-icon-caret-bottom {
          cursor: pointer;
          position: absolute;
          right: -20px;
          top: 25px;
          font-size: 16px;
        }
      }
    }
  }
}
</style>
