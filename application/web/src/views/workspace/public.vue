<template>
  <div class="public-trace">
    <header class="public-nav">
      <RouterLink to="/batch" class="public-logo">
        <FlowIcon name="Sprout" />
        <span>
          AegisHarvest
          <small>可信溯源</small>
        </span>
      </RouterLink>
      <div>
        <RouterLink to="/blockchain-explorer">区块链浏览器</RouterLink>
        <RouterLink to="/trace">历史档案</RouterLink>
        <RouterLink to="/workspace/overview" class="workspace-link">进入协作空间</RouterLink>
      </div>
    </header>
    <main class="public-content">
      <div class="public-intro">
        <span class="eyebrow">FROM ORIGIN TO YOUR HANDS</span>
        <h1>每一份来源，都有迹可循。</h1>
        <p>查询农产品批次，了解来源、流转记录和当前处置状态。</p>
      </div>
      <form class="trace-search" @submit.prevent="search">
        <FlowIcon name="Search" />
        <el-input v-model="code" placeholder="请输入批次溯源码" clearable aria-label="批次溯源码" />
        <el-button type="primary" native-type="submit" :loading="loading">查询溯源</el-button>
      </form>
      <el-alert v-if="error" :title="error" type="error" :closable="false" />
      <article v-if="batch" class="panel public-product" v-loading="loading">
        <div class="product-heading">
          <span class="product-icon"><FlowIcon name="Box" /></span>
          <div>
            <span class="eyebrow">PRODUCT BATCH</span>
            <h2>{{ batch.title }}</h2>
            <p class="mono">{{ batch.id }}</p>
          </div>
          <el-tag :type="stateTone(batch.status)">
            {{ statuses[batch.status] || batch.status }}
          </el-tag>
        </div>
        <el-alert
          v-if="batch.status === 'recalled'"
          title="此批次涉及召回，请联系销售方处理。"
          type="error"
          :closable="false"
        />
        <el-alert
          v-if="batch.status === 'frozen'"
          title="该批次处于冻结复核中，请关注后续处置结果。"
          type="warning"
          :closable="false"
        />
        <p v-if="batch.recallSource" class="recall-source">
          受上游召回影响：
          <RouterLink :to="'/batch/' + batch.recallSource">{{ batch.recallSource }}</RouterLink>
        </p>
        <dl class="public-facts">
          <div>
            <dt>产品产地</dt>
            <dd>{{ batch.origin || '见来源记录' }}</dd>
          </div>
          <div>
            <dt>批次数量</dt>
            <dd>{{ batch.quantity }} {{ batch.unit }}</dd>
          </div>
          <div>
            <dt>批次类型</dt>
            <dd>{{ batch.parents?.length ? '加工产品批次' : '原料批次' }}</dd>
          </div>
        </dl>
        <BusinessSteps :batch="batch" />
        <div class="public-history">
          <h3>流转确认记录</h3>
          <p>以下为该批次已记录的业务确认。</p>
          <el-timeline>
            <el-timeline-item
              v-for="event in batch.events"
              :key="event.id"
              :timestamp="timeLabel(event.time)"
              :type="['recall', 'temperature.alert'].includes(event.action) ? 'danger' : 'primary'"
              hollow
            >
              <strong>{{ actions[event.action] || event.action }}</strong>
              <p class="mono event-id">确认编号 {{ event.id }}</p>
            </el-timeline-item>
          </el-timeline>
        </div>
        <div v-if="batch.parents?.length" class="public-parents">
          <h3>查看原料来源</h3>
          <RouterLink v-for="id in batch.parents" :key="id" :to="'/batch/' + id">
            <FlowIcon name="Link" />
            <span class="mono">{{ id }}</span>
            <FlowIcon name="Chevron" />
          </RouterLink>
        </div>
        <div class="public-feedback">
          <FlowIcon name="ShieldCheck" />
          <div>
            <strong>对产品质量有疑问？</strong>
            <p>登录后可提交质量反馈，由指定机构复核处理。</p>
          </div>
          <el-button plain @click="feedback">反馈质量问题</el-button>
        </div>
      </article>
      <section v-else-if="!loading" class="trace-empty">
        <div class="trace-empty-icon"><FlowIcon name="Sprout" /></div>
        <h2>从一个批次号，了解完整来源</h2>
        <p>输入批次溯源码，或扫描产品上的溯源二维码。</p>
        <div class="trace-empty-stages">
          <span v-for="s in stages" :key="s.id">
            <FlowIcon :name="s.icon" />
            {{ s.name }}
          </span>
        </div>
      </section>
      <footer class="public-footer">
        <FlowIcon name="ShieldCheck" />
        业务摘要公开可查 · 敏感资料按授权共享
      </footer>
    </main>
  </div>
</template>
<script setup>
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { publicBatch } from '@/api/workspace'
import { stages, statuses, actions, stateTone, timeLabel, errorMessage } from '@/utils/business'
import FlowIcon from '@/components/FlowIcon.vue'
import BusinessSteps from '@/components/BusinessSteps.vue'
const route = useRoute(),
  router = useRouter(),
  code = ref(route.params.id || ''),
  batch = ref(null),
  loading = ref(false),
  error = ref('')
let sequence = 0
async function load(id) {
  const request = ++sequence
  loading.value = true
  error.value = ''
  batch.value = null
  try {
    const { data } = await publicBatch(id)
    if (request === sequence) batch.value = data
  } catch (e) {
    if (request === sequence)
      error.value = e.response?.status === 400 ? '未找到该批次，请核对溯源码。' : errorMessage(e)
  } finally {
    if (request === sequence) loading.value = false
  }
}
async function search() {
  const id = code.value.trim()
  if (!id) return
  if (route.params.id === id) {
    await load(id)
  } else {
    await router.push('/batch/' + encodeURIComponent(id))
  }
}
function feedback() {
  router.push({ path: '/workspace/cases', query: { batch: batch.value.id, feedback: '1' } })
}
watch(
  () => route.params.id,
  (id) => {
    code.value = id || ''
    if (id) load(id)
    else {
      sequence++
      batch.value = null
      error.value = ''
      loading.value = false
    }
  },
  { immediate: true }
)
</script>
<style scoped>
.public-trace {
  min-height: 100vh;
  background: #f4f7f4;
}
.public-nav {
  height: 80px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 6vw;
  background: white;
  border-bottom: 1px solid #e4ebe4;
}
.public-logo {
  display: flex;
  align-items: center;
  gap: 10px;
  color: #275e3e;
  font-size: 19px;
  font-weight: 650;
  letter-spacing: 0.2px;
}
.public-logo > svg {
  height: 34px;
  width: 30px;
}
.public-logo small {
  display: block;
  font-size: 12px;
  font-weight: 400;
  letter-spacing: 0;
  color: #93a092;
  margin-top: 3px;
}
.public-nav > div {
  display: flex;
  gap: 28px;
  font-size: 13px;
  color: #748b7a;
}
.workspace-link {
  color: #286b49;
}
.public-content {
  max-width: 950px;
  margin: auto;
  padding: 46px 30px 30px;
}
.public-intro {
  text-align: center;
}
.public-intro h1 {
  font-size: 31px;
  margin: 12px 0;
}
.public-intro p {
  font-size: 14px;
  color: #91a093;
  line-height: 1.8;
}
.trace-search {
  max-width: 680px;
  margin: 30px auto 35px;
  display: flex;
  align-items: center;
  gap: 12px;
  background: white;
  padding: 8px 8px 8px 20px;
  border: 1px solid #dbe5dc;
  border-radius: 10px;
  box-shadow: 0 5px 16px #294b2c04;
}
.trace-search > svg {
  width: 20px;
  height: 20px;
  color: #a1b3a1;
}
.trace-search :deep(.el-input__wrapper) {
  box-shadow: none !important;
}
.trace-search .el-button {
  height: 42px;
  padding: 0 26px;
}
.public-product {
  padding: 30px;
}
.product-heading {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 25px;
}
.product-heading > div {
  flex: 1;
  min-width: 0;
}
.product-heading h2 {
  font-size: 24px;
  overflow-wrap: anywhere;
  margin: 5px 0 7px;
}
.product-heading p {
  color: #94a592;
}
.product-heading .el-tag {
  flex-shrink: 0;
}
.product-icon {
  width: 55px;
  height: 60px;
  display: grid;
  place-items: center;
  border-radius: 12px;
  background: #e9f1e6;
  color: #6e976c;
  flex-shrink: 0;
}
.product-icon svg {
  width: 30px;
  height: 30px;
}
.public-facts {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  border-top: 1px solid #edf1eb;
  border-bottom: 1px solid #edf1eb;
  padding: 21px 0;
  gap: 20px;
}
.public-facts dt {
  font-size: 12px;
  color: #93a38e;
  margin-bottom: 8px;
}
.public-facts dd {
  font-size: 15px;
  font-weight: 500;
  margin: 0;
  overflow-wrap: anywhere;
}
.public-history {
  border-top: 1px solid #edf1eb;
  padding-top: 24px;
}
.public-history > p {
  font-size: 13px;
  color: #93a08e;
  margin: 7px 0 25px;
}
.public-history .el-timeline {
  padding-left: 9px;
}
.public-history :deep(.el-timeline-item__timestamp) {
  font-size: 12px;
  color: #9aa894;
}
.public-history strong {
  font-size: 14px;
  font-weight: 550;
}
.event-id {
  font-size: 11px;
  overflow-wrap: anywhere;
  color: #b0bdae;
  margin-top: 8px;
}
.public-parents {
  border-top: 1px solid #edf1eb;
  padding: 20px 0;
}
.public-parents > a {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 14px;
  color: #507d52;
  margin-top: 15px;
  overflow-wrap: anywhere;
}
.public-parents svg {
  width: 16px;
  height: 16px;
}
.public-feedback {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-top: 18px;
  padding: 20px;
  background: #f5f8f2;
  border-radius: 9px;
  color: #789775;
}
.public-feedback > svg {
  width: 25px;
  height: 25px;
}
.public-feedback > div {
  flex: 1;
}
.public-feedback strong {
  font-size: 13px;
  color: #587553;
  font-weight: 550;
}
.public-feedback p {
  font-size: 12px;
  color: #99a78f;
  line-height: 1.8;
  margin-top: 5px;
}
.public-footer {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  font-size: 12px;
  color: #a2b09b;
  padding: 35px 0 0;
}
.public-footer svg {
  width: 15px;
  height: 15px;
}
.trace-empty {
  text-align: center;
  padding: 30px 0 55px;
}
.trace-empty-icon {
  width: 68px;
  height: 68px;
  border-radius: 20px;
  background: #e7f0e3;
  color: #97b28f;
  display: grid;
  place-items: center;
  margin: 0 auto 22px;
}
.trace-empty-icon svg {
  width: 38px;
  height: 38px;
}
.trace-empty h2 {
  font-size: 20px;
  color: #6b8665;
}
.trace-empty > p {
  font-size: 14px;
  line-height: 1.8;
  color: #9aac92;
  margin-top: 12px;
}
.trace-empty-stages {
  display: flex;
  justify-content: center;
  gap: 24px;
  flex-wrap: wrap;
  margin-top: 35px;
}
.trace-empty-stages span {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 12px;
  color: #8da087;
}
.trace-empty-stages svg {
  height: 16px;
  width: 16px;
}
.recall-source {
  font-size: 13px;
  color: #b86d60;
  overflow-wrap: anywhere;
  margin: 14px 0;
}
.recall-source a {
  text-decoration: underline;
}
@media (max-width: 760px) {
  .public-nav {
    min-height: 65px;
    height: auto;
    padding: 14px 18px;
    flex-wrap: wrap;
    gap: 14px;
  }
  .public-logo small {
    display: none;
  }
  .public-nav > div {
    flex-wrap: wrap;
    gap: 18px;
    font-size: 12px;
  }
  .public-content {
    padding: 30px 16px 20px;
  }
  .public-intro h1 {
    font-size: 24px;
  }
  .public-intro p {
    font-size: 13px;
  }
  .public-intro .eyebrow {
    font-size: 10px;
    letter-spacing: 1px;
  }
  .trace-search {
    margin: 25px 0;
  }
  .trace-search .el-button {
    padding: 0 16px;
  }
  .public-product {
    padding: 20px 16px;
  }
  .product-heading {
    gap: 12px;
    flex-wrap: wrap;
  }
  .product-heading h2 {
    font-size: 21px;
  }
  .product-heading > div {
    min-width: 150px;
  }
  .product-icon {
    height: 48px;
    width: 44px;
  }
  .product-heading .el-tag {
    margin-left: auto;
  }
  .public-facts {
    gap: 10px;
  }
  .public-facts dd {
    font-size: 13px;
  }
  .public-feedback {
    padding: 15px;
    flex-wrap: wrap;
  }
  .public-feedback > div {
    min-width: 200px;
  }
  .public-feedback .el-button {
    margin-left: 39px;
  }
  .public-footer {
    font-size: 11px;
  }
  .trace-empty-stages {
    gap: 16px;
  }
  .trace-empty {
    padding-top: 20px;
  }
  .trace-empty h2 {
    font-size: 18px;
  }
}
</style>
