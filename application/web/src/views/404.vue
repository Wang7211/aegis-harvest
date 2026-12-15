<template>
  <main class="not-found">
    <FlowIcon name="Search" />
    <span class="eyebrow">PAGE NOT FOUND</span>
    <h1>这个页面暂时找不到了</h1>
    <p>请检查访问地址，或返回协作空间继续办理业务。</p>
    <div>
      <RouterLink to="/workspace/overview">
        <el-button type="primary">返回协作空间</el-button>
      </RouterLink>
      <RouterLink to="/batch"><el-button>查询批次溯源</el-button></RouterLink>
    </div>
  </main>
</template>
<script setup>
import FlowIcon from '@/components/FlowIcon.vue'
</script>
<style scoped>
.not-found {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  text-align: center;
  padding: 30px;
  gap: 20px;
  background: var(--canvas);
}
.not-found > svg {
  height: 60px;
  width: 60px;
  color: var(--green);
  margin-bottom: 15px;
}
.not-found h1 {
  font-size: 28px;
}
.not-found p {
  color: var(--text-secondary);
  font-size: 15px;
  line-height: 1.8;
}
.not-found > div {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 14px;
  margin-top: 12px;
}
</style>
