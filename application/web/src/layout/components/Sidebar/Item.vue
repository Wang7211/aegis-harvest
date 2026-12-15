<template>
  <el-icon v-if="menuIcons[icon]" :class="[icon, 'sub-el-icon']"><component :is="menuIcons[icon]" /></el-icon>
  <svg-icon v-else-if="icon" :icon-class="icon" />
  <span v-if="title">{{ title }}</span>
</template>

<script setup>
import { menuIcons } from '@/icons'
defineProps({
  icon: { type: String, default: '' },
  title: { type: String, default: '' }
})
</script>
