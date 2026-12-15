<template>
  <div class="operations-page">
    <h2>业务同步任务</h2>
    <p>查看执行次数、错误和下一次重试时间。重试仍会重新校验业务权限。</p>
    <el-table :data="tasks.items" stripe>
      <el-table-column label="业务动作" min-width="190">
        <template #default="{ row }">{{ actionLabel(row.action) }}</template>
      </el-table-column>
      <el-table-column label="状态" width="110">
        <template #default="{ row }">
          <el-tag :type="stateTone(row.state)">{{ taskStates[row.state] || row.state }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="attempts" label="执行次数" width="100" />
      <el-table-column prop="error" label="最近错误" min-width="200" show-overflow-tooltip />
      <el-table-column label="下次重试" min-width="180">
        <template #default="{ row }">{{ timeLabel(row.nextRetry) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="90">
        <template #default="{ row }">
          <el-button
            v-if="!row.running && ['failed', 'retry', 'pending'].includes(row.state)"
            :disabled="row.running"
            link
            type="primary"
            @click="retry(row)"
          >
            立即重试
          </el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-pagination
      v-model:current-page="taskPage"
      :page-size="20"
      :total="tasks.total"
      layout="prev,pager,next,total"
      @current-change="loadTasks"
    />
    <div class="toolbar">
      <div>
        <h2>分布式存储状态</h2>
        <p>
          实时检查各 IPFS 节点和私网连接。文档发布前需确认至少
          {{ storage?.requiredReplicas || 2 }} 个副本。
        </p>
      </div>
      <el-button :loading="loading" @click="refresh">检查运行状态</el-button>
    </div>
    <el-alert v-if="error" :title="error" type="error" :closable="false" />
    <el-alert
      v-if="storage && online < storage.requiredReplicas"
      title="可用存储节点不足，新的文档无法完成副本确认。请恢复节点后重试。"
      type="error"
      :closable="false"
    />
    <div class="nodes">
      <article v-for="node in storage?.nodes || []" :key="node.name">
        <div>
          <strong>{{ node.name }}</strong>
          <el-tag :type="node.online ? 'success' : 'danger'">
            {{ node.online ? '在线' : '离线' }}
          </el-tag>
        </div>
        <p>私网连接 {{ node.connections }} 个节点</p>
        <small>{{ node.peerId || '暂时无法读取节点标识' }}</small>
      </article>
    </div>
    <template v-if="state.me.admin && metrics">
      <div class="toolbar">
        <div>
          <h2>实际运行统计</h2>
          <p>
            最近 {{ metrics.window }} 次工作台请求，最多保留
            {{ metrics.windowLimit }} 次；服务重启后重新累计。
          </p>
        </div>
      </div>
      <div class="stat-grid">
        <article>
          <span>已锚定资料</span>
          <strong>{{ metrics.anchoredDocuments }}</strong>
        </article>
        <article>
          <span>存证批次</span>
          <strong>{{ metrics.anchors }}</strong>
        </article>
        <article>
          <span>数据密文总量</span>
          <strong>{{ (metrics.cipherBytes / 1048576).toFixed(2) }} MiB</strong>
        </article>
        <article>
          <span>待同步撤销任务</span>
          <strong>{{ metrics.pendingRevocations }}</strong>
        </article>
      </div>
      <el-table :data="metrics.routes" stripe>
        <el-table-column prop="route" label="接口" min-width="280" />
        <el-table-column prop="count" label="请求数" width="90" />
        <el-table-column prop="failures" label="失败数" width="90" />
        <el-table-column label="平均耗时" width="120">
          <template #default="{ row }">{{ row.averageMs.toFixed(1) }} ms</template>
        </el-table-column>
        <el-table-column label="P95 耗时" width="120">
          <template #default="{ row }">{{ row.p95Ms.toFixed(1) }} ms</template>
        </el-table-column>
      </el-table>
      <p class="secondary">
        以上为本实例实际接口耗时，包含网络与业务等待。数据密文总量按单份对象计算，不含 IPFS
        元数据和副本开销。
      </p>
      <h2>已提交的业务载荷</h2>
      <el-table :data="metrics.ledger" stripe>
        <el-table-column prop="action" label="业务动作" min-width="200" />
        <el-table-column prop="count" label="提交次数" width="110" />
        <el-table-column label="平均载荷大小" width="160">
          <template #default="{ row }">{{ row.averagePayloadBytes.toFixed(0) }} B</template>
        </el-table-column>
        <el-table-column prop="objects" label="已锚定对象数" width="140" />
      </el-table>
      <p class="secondary">
        统计已记录载荷大小的确认事件，不包含 Fabric
        交易封套、背书和区块开销。历史版本中未记录的指标不计入。
      </p>
    </template>
    <div class="toolbar">
      <div>
        <h2>链上存证版本</h2>
        <p>查询当前或历史根承诺，核对更新交易和清单地址。</p>
        <RouterLink to="/blockchain-explorer">
          <el-button text type="primary">查看区块链记录</el-button>
        </RouterLink>
      </div>
    </div>
    <el-table :data="state.anchors.filter((a) => a.epoch > 0)" stripe class="anchors-table">
      <el-table-column prop="id" label="存证批次" min-width="220" />
      <el-table-column prop="epoch" label="当前版本" width="100" />
      <el-table-column prop="count" label="对象数" width="90" />
      <el-table-column label="根承诺" min-width="220">
        <template #default="{ row }">
          <span class="hash">{{ row.root }}</span>
        </template>
      </el-table-column>
      <el-table-column label="核对" width="100">
        <template #default="{ row }">
          <el-button link type="primary" @click="openAnchor(row)">查看版本</el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-dialog append-to-body v-model="dialog" title="核对存证版本" width="min(800px,94vw)">
      <p class="hash">{{ selected?.id }}</p>
      <div class="toolbar">
        <el-input-number v-model="epoch" :min="1" :max="selected?.epoch || 1" />
        <el-button :loading="querying" @click="queryAnchor">从链上查询</el-button>
      </div>
      <el-descriptions v-if="version" :column="1" border>
        <el-descriptions-item label="版本">{{ version.epoch }}</el-descriptions-item>
        <el-descriptions-item label="对象数">{{ version.count }}</el-descriptions-item>
        <el-descriptions-item
          v-for="(label, key) in {
            root: '根承诺',
            manifestCID: '清单 CID',
            versionDigest: '属性版本摘要',
            txId: '交易编号'
          }"
          :key="key"
          :label="label"
        >
          <span class="hash">{{ version[key] }}</span>
        </el-descriptions-item>
      </el-descriptions>
    </el-dialog>
  </div>
</template>
<script setup>
import { computed, ref, watch } from 'vue'
import * as api from '@/api/workspace'
import { ElMessage } from 'element-plus'
import { actionLabel, stateTone, timeLabel } from '@/utils/business'
const taskStates = {
  pending: '等待执行',
  running: '执行中',
  retry: '等待重试',
  failed: '执行失败',
  done: '已完成'
}
const props = defineProps({ state: { type: Object, required: true }, enabled: Boolean })
const loading = ref(false),
  error = ref(''),
  storage = ref(null),
  metrics = ref(null),
  dialog = ref(false),
  selected = ref(null),
  epoch = ref(1),
  version = ref(null),
  querying = ref(false)
const online = computed(() => storage.value?.nodes.filter((n) => n.online).length || 0)
const tasks = ref({ items: [], total: 0 }),
  taskPage = ref(1)
async function loadTasks() {
  try {
    tasks.value = (await api.jobs({ page: taskPage.value, size: 20 })).data
  } catch (e) {
    ElMessage.error(e.message)
  }
}
async function retry(row) {
  try {
    await api.retryJob(row.id)
    ElMessage.success('已安排重试')
    await loadTasks()
  } catch (e) {
    ElMessage.error(e.response?.data?.message || e.message)
  }
}
async function refresh() {
  await loadTasks()
  if (!props.enabled) return
  loading.value = true
  error.value = ''
  try {
    storage.value = (await api.storage()).data
    if (props.state.me.admin) metrics.value = (await api.metrics()).data
  } catch (e) {
    error.value = e.response?.data?.message || e.message
  } finally {
    loading.value = false
  }
}
async function openAnchor(row) {
  selected.value = row
  epoch.value = row.epoch
  version.value = null
  dialog.value = true
  await queryAnchor()
}
async function queryAnchor() {
  querying.value = true
  try {
    version.value = (await api.anchorVersion(selected.value.id, epoch.value)).data
  } catch (e) {
    ElMessage.error(e.response?.data?.message || e.message)
  } finally {
    querying.value = false
  }
}
watch(
  () => props.enabled,
  (value) => {
    if (value) refresh()
  },
  { immediate: true }
)
</script>
<style scoped>
.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin: 22px 0;
}
h2 {
  font-size: 18px;
  margin: 0 0 7px;
}
p,
.secondary {
  font-size: 13px;
  color: #738276;
}
.nodes,
.stat-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
  margin: 20px 0;
}
.stat-grid {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}
article {
  padding: 20px;
  border: 1px solid #e2e9e3;
  border-radius: 12px;
  background: #f5f9f6;
}
article > div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
small,
.hash {
  font-size: 12px;
  overflow-wrap: anywhere;
  white-space: normal;
}
article > span {
  font-size: 13px;
  color: #738276;
}
article > strong {
  display: block;
  font-size: 24px;
  margin-top: 10px;
}
@media (max-width: 800px) {
  .nodes,
  .stat-grid {
    grid-template-columns: 1fr;
  }
  .toolbar {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
