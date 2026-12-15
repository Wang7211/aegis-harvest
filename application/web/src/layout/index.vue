<template>
  <div class="flow-shell">
    <aside class="flow-sidebar" :class="{ opened: mobileOpen }">
      <RouterLink to="/workspace/overview" class="flow-brand">
        <span class="brand-mark"><FlowIcon name="Sprout" /></span>
        <span>
          AegisHarvest
          <small>SECURE SUPPLY CHAIN</small>
        </span>
      </RouterLink>
      <div class="workspace-switch">
        <span class="workspace-emblem"><FlowIcon name="Layers" /></span>
        <div>
          <strong>供应链协作空间</strong>
          <small>农产品可信流转</small>
        </div>
      </div>
      <nav aria-label="主要导航">
        <p class="nav-caption">工作空间</p>
        <RouterLink
          to="/workspace/overview"
          class="nav-item"
          :class="{ active: section === 'overview' }"
          @click="mobileOpen = false"
        >
          <FlowIcon name="Grid" />
          业务总览
        </RouterLink>
        <p class="nav-caption">供应链业务</p>
        <RouterLink
          v-for="s in stages"
          :key="s.id"
          :to="'/workspace/' + s.id"
          class="nav-item"
          :class="{ active: section === s.id }"
          @click="mobileOpen = false"
        >
          <FlowIcon :name="s.icon" />
          {{ s.name }}
        </RouterLink>
        <p class="nav-caption">协作与管理</p>
        <RouterLink
          v-for="s in support"
          :key="s.id"
          :to="'/workspace/' + s.id"
          class="nav-item"
          :class="{ active: section === s.id }"
          @click="mobileOpen = false"
        >
          <FlowIcon :name="s.icon" />
          {{ s.name }}
        </RouterLink>
      </nav>
      <div class="sidebar-bottom">
        <RouterLink to="/batch" class="nav-item">
          <FlowIcon name="Search" />
          公开溯源查询
        </RouterLink>
        <div class="sidebar-note">
          <FlowIcon name="ShieldCheck" />
          <span>
            每一环节，有据可溯
            <small>Fabric · 加密共享</small>
          </span>
        </div>
      </div>
    </aside>
    <button
      v-if="mobileOpen"
      class="sidebar-scrim"
      aria-label="关闭导航"
      @click="mobileOpen = false"
    />
    <div class="flow-main">
      <header class="flow-topbar">
        <div class="topbar-location">
          <button class="icon-button mobile-only" aria-label="展开导航" @click="mobileOpen = true">
            <FlowIcon name="Menu" />
          </button>
          <span class="desktop-only">工作空间</span>
          <span class="breadcrumb-divider desktop-only">/</span>
          <strong>{{ title }}</strong>
        </div>
        <div class="topbar-right">
          <RouterLink to="/blockchain-explorer" class="desktop-only">区块链浏览器 ↗</RouterLink>
          <RouterLink to="/workspace/records" class="top-search desktop-only">
            <FlowIcon name="Search" />
            <span>检索业务记录</span>
          </RouterLink>
          <div class="account-avatar">{{ user.name?.slice(0, 1).toUpperCase() || 'H' }}</div>
          <el-dropdown trigger="click">
            <button class="account-button">
              {{ user.name || '协作账号' }}
              <span>⌄</span>
            </button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item @click="router.push('/workspace/identity')">
                  签名身份
                </el-dropdown-item>
                <el-dropdown-item divided @click="logout">退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>
      <main id="main-content"><router-view /></main>
      <footer class="flow-footer">
        <span>AegisHarvest · 农产品可信供应链</span>
        <span>来源有记录，流转有凭证</span>
      </footer>
    </div>
  </div>
</template>
<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useUserStore } from '@/store/modules/user'
import FlowIcon from '@/components/FlowIcon.vue'
import { stages } from '@/utils/business'
const route = useRoute(),
  router = useRouter(),
  user = useUserStore(),
  mobileOpen = ref(false)
const support = [
  { id: 'documents', name: '资料与共享', icon: 'File' },
  { id: 'cases', name: '异常与复核', icon: 'Alert' },
  { id: 'enterprises', name: '企业与成员', icon: 'Users' },
  { id: 'identity', name: '签名身份', icon: 'Key' },
  { id: 'operations', name: '运行与审计', icon: 'Activity' },
  { id: 'records', name: '记录检索', icon: 'Search' }
]
const section = computed(() => route.params.section || 'overview'),
  title = computed(
    () =>
      [...stages, ...support, { id: 'overview', name: '业务总览' }].find(
        (s) => s.id === section.value
      )?.name ||
      route.meta.title ||
      '工作空间'
  )
async function logout() {
  try {
    await user.logout()
  } finally {
    user.resetToken()
    router.replace('/login')
  }
}
</script>
<style scoped>
.flow-shell {
  min-height: 100vh;
}
.flow-sidebar {
  position: fixed;
  inset: 0 auto 0 0;
  width: 238px;
  background: #123d31;
  color: #a9beb2;
  display: flex;
  flex-direction: column;
  z-index: 110;
  overflow-y: auto;
}
.flow-brand {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 29px 25px 26px;
  color: #fff;
  font-size: 19px;
  font-weight: 650;
  letter-spacing: 0.2px;
}
.brand-mark {
  flex-shrink: 0;
  background: #b6d7ab;
  border-radius: 11px;
  width: 37px;
  height: 41px;
  display: grid;
  place-items: center;
  color: #153f2b;
}
.brand-mark svg {
  width: 26px;
  height: 26px;
}
.flow-brand small {
  display: block;
  font-size: 9px;
  letter-spacing: 2px;
  color: #a7bdb0;
  margin-top: 3px;
  font-weight: 500;
}
.workspace-switch {
  margin: 0 17px 17px;
  padding: 13px 11px;
  background: #ffffff08;
  border: 1px solid #ffffff12;
  border-radius: 9px;
  display: flex;
  align-items: center;
  gap: 10px;
}
.workspace-emblem {
  height: 32px;
  width: 32px;
  border-radius: 7px;
  background: #ffffff12;
  color: #c3d7c9;
  display: grid;
  place-items: center;
}
.workspace-emblem svg {
  width: 18px;
  height: 18px;
}
.workspace-switch strong {
  font-size: 12px;
  color: #dae6dd;
  font-weight: 500;
  display: block;
}
.workspace-switch small {
  font-size: 11px;
  display: block;
  margin-top: 4px;
  color: #8ba996;
}
.workspace-chevron {
  margin-left: auto;
  font-size: 17px;
}
nav {
  padding: 0 13px 15px;
}
.nav-caption {
  font-size: 11px;
  letter-spacing: 0.8px;
  padding: 19px 15px 10px;
  color: #6f9481;
}
.nav-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 11px 15px;
  border-radius: 7px;
  font-size: 14px;
  margin: 3px 0;
  transition:
    background 0.18s,
    color 0.18s;
}
.nav-item svg {
  width: 18px;
  height: 18px;
  color: #8eb09b;
}
.nav-item:hover {
  background: #ffffff08;
  color: white;
}
.nav-item.active {
  background: #d5e9d5;
  color: #1a4932;
  font-weight: 650;
}
.nav-item.active svg {
  color: #2d6844;
}
.sidebar-bottom {
  margin-top: auto;
  padding: 15px 13px 20px;
}
.sidebar-note {
  display: flex;
  gap: 10px;
  align-items: center;
  border-top: 1px solid #ffffff12;
  margin-top: 16px;
  padding: 20px 14px 0;
  font-size: 12px;
  color: #b0c6b6;
}
.sidebar-note svg {
  width: 20px;
  height: 20px;
  color: #89ad94;
}
.sidebar-note small {
  display: block;
  font-size: 10px;
  color: #759481;
  margin-top: 5px;
  letter-spacing: 0.5px;
}
.flow-main {
  margin-left: 238px;
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}
.flow-topbar {
  height: 74px;
  background: #fff;
  border-bottom: 1px solid #e7ece8;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 36px;
  gap: 15px;
}
.topbar-location {
  display: flex;
  align-items: center;
  gap: 16px;
  font-size: 13px;
  color: #8a978e;
}
.topbar-location strong {
  font-weight: 500;
  color: #435e4c;
}
.breadcrumb-divider {
  color: #c2cec5;
}
.topbar-right {
  display: flex;
  align-items: center;
  gap: 12px;
}
.top-search {
  display: flex;
  align-items: center;
  gap: 9px;
  color: #a0ada4;
  font-size: 12px;
  margin-right: 16px;
}
.top-search svg {
  width: 16px;
  height: 16px;
}
.top-search kbd {
  font-size: 16px;
  line-height: 20px;
  border: 1px solid #e7ece8;
  padding: 0 5px;
  border-radius: 4px;
  margin-left: 15px;
  color: #a3b0a6;
}
.account-avatar {
  width: 33px;
  height: 33px;
  border-radius: 50%;
  background: #e9f1e8;
  color: #49734e;
  display: grid;
  place-items: center;
  font-size: 14px;
  font-weight: 600;
}
.account-button {
  border: 0;
  background: none;
  padding: 8px 0;
  cursor: pointer;
  font-size: 13px;
  color: #4e6555;
  max-width: 170px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.account-button span {
  margin-left: 6px;
  color: #94a69a;
}
#main-content {
  flex: 1;
  min-width: 0;
}
.flow-footer {
  padding: 20px 36px;
  display: flex;
  justify-content: space-between;
  color: #9ba99e;
  font-size: 11px;
  border-top: 1px solid #e5ece6;
  margin-top: 20px;
  letter-spacing: 0.2px;
}
.icon-button {
  border: 0;
  background: none;
  color: #2b6346;
  padding: 7px;
  cursor: pointer;
}
.icon-button svg {
  width: 22px;
  height: 22px;
}
.sidebar-scrim {
  display: none;
}
@media (max-width: 1100px) {
  .flow-sidebar {
    width: 214px;
  }
  .flow-main {
    margin-left: 214px;
  }
  .flow-topbar {
    padding: 0 24px;
  }
  .top-search {
    display: none !important;
  }
}
@media (max-width: 760px) {
  .flow-sidebar {
    transform: translateX(-100%);
    transition: transform 0.2s;
    width: 248px;
  }
  .flow-sidebar.opened {
    transform: translateX(0);
  }
  .flow-main {
    margin: 0;
  }
  .flow-topbar {
    height: 61px;
    padding: 0 15px;
  }
  .topbar-location {
    gap: 8px;
  }
  .account-button {
    max-width: 112px;
  }
  .topbar-right {
    gap: 8px;
  }
  .sidebar-scrim {
    display: block;
    position: fixed;
    inset: 0;
    background: #102b2266;
    border: 0;
    z-index: 100;
  }
  .flow-footer {
    padding: 20px 16px;
    font-size: 10px;
    gap: 15px;
  }
  .flow-brand {
    padding-top: 24px;
  }
}
</style>
