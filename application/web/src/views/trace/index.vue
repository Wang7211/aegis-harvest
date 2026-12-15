<template>
  <div class="archive-page">
    <header>
      <RouterLink to="/batch" class="archive-brand">
        <FlowIcon name="Sprout" />
        AegisHarvest
      </RouterLink>
      <RouterLink to="/workspace/overview">进入协作空间</RouterLink>
    </header>
    <main>
      <div class="archive-intro">
        <span class="eyebrow">TRACEABILITY ARCHIVES</span>
        <h1>历史溯源档案</h1>
        <p>查阅原系统的来源与流转记录。新业务批次请使用批次溯源查询。</p>
        <RouterLink to="/batch" class="green-link">前往批次溯源</RouterLink>
      </div>
      <section class="panel panel-body">
        <form class="actions" @submit.prevent="search">
          <el-input v-model="code" placeholder="输入历史溯源码" clearable aria-label="历史溯源码" />
          <el-button type="primary" native-type="submit" :loading="loading">查询档案</el-button>
          <el-button @click="loadList">查看全部档案</el-button>
        </form>
        <el-alert
          v-if="!getToken() && !code"
          title="可直接输入历史溯源码查询；查看全部档案需要先登录。"
          type="info"
          :closable="false"
        />
        <el-alert v-if="error" :title="error" type="error" :closable="false" />
        <div v-loading="loading">
          <el-empty
            v-if="!rows.length && !loading"
            description="暂无历史档案，可使用批次溯源查询新业务"
          />
          <article
            v-for="(row, index) in rows.slice((page - 1) * 10, page * 10)"
            :key="row.traceability_code || index"
            class="archive-item"
          >
            <div class="archive-heading">
              <span class="archive-icon"><FlowIcon name="Box" /></span>
              <div>
                <h2>
                  {{
                    row.farmer_input?.fa_fruitName ||
                    row.factory_input?.fac_productName ||
                    '历史农产品档案'
                  }}
                </h2>
                <p class="mono">{{ row.traceability_code || '历史记录' }}</p>
              </div>
            </div>
            <el-collapse>
              <el-collapse-item
                v-for="(stage, i) in stages"
                :key="stage.id"
                :title="stage.name"
                :name="stage.id"
              >
                <el-descriptions :column="columns" border>
                  <el-descriptions-item
                    v-for="(label, key) in schemas[i].fields"
                    :key="key"
                    :label="label"
                  >
                    <span class="archive-value">
                      {{ row[schemas[i].key]?.[key] || '尚未记录' }}
                    </span>
                  </el-descriptions-item>
                </el-descriptions>
                <div v-if="row[schemas[i].key]?.[schemas[i].images]" class="archive-images">
                  <el-image
                    v-for="img in images(row[schemas[i].key][schemas[i].images])"
                    :key="img"
                    :src="img"
                    :preview-src-list="images(row[schemas[i].key][schemas[i].images])"
                    fit="cover"
                    preview-teleported
                  />
                </div>
              </el-collapse-item>
            </el-collapse>
          </article>
        </div>
        <el-pagination
          v-if="rows.length > 10"
          v-model:current-page="page"
          :total="rows.length"
          :page-size="10"
          layout="prev,pager,next,total"
        />
      </section>
    </main>
  </div>
</template>
<script setup>
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getFruitInfo, getAllFruitInfo } from '@/api/trace'
import { getToken } from '@/utils/auth'
import { apiBase } from '@/utils/config'
import { stages, errorMessage } from '@/utils/business'
import FlowIcon from '@/components/FlowIcon.vue'
const route = useRoute(),
  router = useRouter(),
  code = ref(route.params.traceability_code || ''),
  rows = ref([]),
  loading = ref(false),
  error = ref(''),
  page = ref(1),
  columns = ref(innerWidth < 760 ? 1 : 2)
const schemas = [
  {
    key: 'farmer_input',
    images: 'fa_img',
    fields: {
      fa_fruitName: '原料名称',
      fa_origin: '产地',
      fa_plantTime: '种植日期',
      fa_pickingTime: '采摘日期',
      fa_farmerName: '供应方',
      fa_txid: '交易编号',
      fa_timestamp: '登记时间'
    }
  },
  {
    key: 'quality_input',
    images: 'qa_img',
    fields: {
      qa_reportID: '报告编号',
      qa_result: '检验结果',
      qa_inspector: '检验员',
      qa_agencyName: '质检机构',
      qa_txid: '交易编号',
      qa_timestamp: '登记时间'
    }
  },
  {
    key: 'factory_input',
    images: 'fac_img',
    fields: {
      fac_productName: '产品名称',
      fac_productionbatch: '生产批号',
      fac_productionTime: '生产日期',
      fac_factoryName: '加工企业',
      fac_contactNumber: '联系电话',
      fac_txid: '交易编号',
      fac_timestamp: '登记时间'
    }
  },
  {
    key: 'logistics_input',
    images: 'img',
    fields: {
      driverName: '司机',
      driverPhone: '联系电话',
      vehicleNumber: '车牌号',
      departureTime: '发运时间',
      arrivalTime: '到货时间',
      transportRoute: '运输路线',
      temperature: '运输温度',
      lo_txid: '交易编号',
      lo_timestamp: '登记时间'
    }
  },
  {
    key: 'shop_input',
    images: 'sh_img',
    fields: {
      sh_storeTime: '接收日期',
      sh_sellTime: '历史销售日期',
      sh_shopName: '销售企业',
      sh_shopAddress: '销售地址',
      sh_shopPhone: '联系电话',
      sh_txid: '交易编号',
      sh_timestamp: '登记时间'
    }
  }
]
const parse = (value) => (typeof value === 'string' ? JSON.parse(value) : value)
function images(value) {
  return String(value || '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
    .map((s) => apiBase + 'getImg/' + encodeURIComponent(s))
}
let sequence = 0
async function load(id) {
  if (!id && !getToken()) {
    rows.value = []
    error.value = ''
    return
  }
  const seq = ++sequence
  loading.value = true
  error.value = ''
  rows.value = []
  page.value = 1
  try {
    const data = new FormData()
    data.append('traceability_code', id)
    const res = id ? await getFruitInfo(data) : await getAllFruitInfo()
    if (seq !== sequence) return
    const value = parse(res.data)
    rows.value = id ? (value ? [value] : []) : Array.isArray(value) ? value : []
  } catch (e) {
    if (seq === sequence) error.value = errorMessage(e)
  } finally {
    if (seq === sequence) loading.value = false
  }
}
function search() {
  const id = code.value.trim()
  if (!id) return
  if (route.params.traceability_code === id) load(id)
  else router.push('/trace/' + encodeURIComponent(id))
}
function loadList() {
  if (!getToken()) {
    router.push('/login?redirect=/trace')
    return
  }
  if (route.params.traceability_code) router.push('/trace')
  else load('')
}
function resize() {
  columns.value = innerWidth < 760 ? 1 : 2
}
watch(
  () => route.params.traceability_code,
  (id) => {
    code.value = id || ''
    load(id || '')
  },
  { immediate: true }
)
onMounted(() => addEventListener('resize', resize))
onUnmounted(() => removeEventListener('resize', resize))
</script>
<style scoped>
.archive-page {
  min-height: 100vh;
  background: var(--canvas);
}
header {
  height: 76px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: white;
  border-bottom: 1px solid var(--border);
  padding: 0 6vw;
  font-size: 14px;
  color: var(--green);
}
.archive-brand {
  display: flex;
  gap: 10px;
  align-items: center;
  font-size: 20px;
  font-weight: 650;
}
.archive-brand svg {
  height: 32px;
  width: 32px;
}
main {
  max-width: 1080px;
  margin: auto;
  padding: 40px 24px;
}
.archive-intro {
  margin-bottom: 28px;
}
.archive-intro h1 {
  font-size: 30px;
  margin: 12px 0;
}
.archive-intro p {
  color: var(--text-secondary);
  font-size: 14px;
  line-height: 1.8;
  margin-bottom: 12px;
}
.green-link {
  color: var(--green);
  font-size: 14px;
}
.actions {
  margin-bottom: 20px;
}
.actions .el-input {
  max-width: 350px;
}
.archive-item {
  padding: 16px 0 25px;
  border-bottom: 1px solid var(--border);
}
.archive-heading {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 18px;
}
.archive-heading h2 {
  font-size: 21px;
}
.archive-heading p {
  font-size: 12px;
  color: var(--text-secondary);
  margin-top: 8px;
}
.archive-icon {
  width: 48px;
  height: 48px;
  display: grid;
  place-items: center;
  background: #e8f2ec;
  border-radius: 12px;
  color: var(--green);
}
.archive-icon svg {
  width: 25px;
  height: 25px;
}
.archive-value {
  overflow-wrap: anywhere;
  font-size: 14px;
}
.archive-images {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 14px;
}
.archive-images .el-image {
  height: 100px;
  width: 100px;
  border-radius: 8px;
}
@media (max-width: 760px) {
  main {
    padding: 28px 16px;
  }
  .archive-intro h1 {
    font-size: 25px;
  }
  .actions .el-input {
    max-width: none;
  }
  .archive-item :deep(.el-descriptions__table) {
    table-layout: fixed;
  }
  .archive-item :deep(.el-descriptions__label) {
    width: 105px;
  }
}
</style>
