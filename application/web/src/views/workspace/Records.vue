<template>
  <div v-loading="loading">
    <div class="section-heading">
      <div>
        <h2>业务档案检索</h2>
        <p>按当前身份的可见范围检索，支持按记录类型与状态筛选。</p>
      </div>
    </div>
    <div class="filter-bar">
      <el-select v-model="kind" aria-label="记录类型" @change="reset">
        <el-option
          v-for="(label, value) in kinds"
          :key="value"
          :label="value === 'on_sale' ? label + '（历史记录）' : label"
          :value="value"
        />
      </el-select>
      <el-select
        v-model="status"
        aria-label="记录状态"
        placeholder="全部状态"
        clearable
        @change="apply"
      >
        <el-option
          v-for="(label, value) in statusOptions"
          :key="value"
          :label="label"
          :value="value"
        />
      </el-select>
      <el-button :loading="loading" @click="load">查询记录</el-button>
      <span class="filter-count">共 {{ total }} 条</span>
    </div>
    <el-table :data="items" empty-text="没有符合条件的记录">
      <el-table-column label="名称 / 用途" min-width="240">
        <template #default="{ row }">
          <strong>
            {{
              row.title ||
              row.name ||
              row.reason ||
              actions[row.action] ||
              row.action ||
              kinds[kind]
            }}
          </strong>
          <div class="secondary mono">{{ row.id }}</div>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="150">
        <template #default="{ row }">
          <el-tag :type="stateTone(row.status || row.state)">
            {{ allStatuses[row.status || row.state] || row.status || row.state || '—' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="登记时间" min-width="190">
        <template #default="{ row }">{{ timeLabel(row.created) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="120">
        <template #default="{ row }">
          <el-button link type="primary" @click="detail = row">查看档案</el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-pagination
      v-model:current-page="page"
      :page-size="20"
      :total="total"
      layout="prev,pager,next,total"
      @current-change="load"
    />
    <el-dialog
      append-to-body
      :model-value="!!detail"
      :title="kinds[kind] + '档案'"
      width="min(700px,94vw)"
      @close="detail = null"
    >
      <el-descriptions v-if="detail" :column="1" border>
        <el-descriptions-item
          v-for="(label, key) in fields"
          v-show="detail[key] !== undefined && detail[key] !== ''"
          :key="key"
          :label="label"
        >
          <span class="record-value">{{ display(key, detail[key]) }}</span>
        </el-descriptions-item>
      </el-descriptions>
      <template #footer>
        <el-button v-if="kind === 'batch'" type="primary" @click="openBatch">
          查看完整批次
        </el-button>
        <el-button @click="detail = null">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>
<script setup>
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { records } from '@/api/workspace'
import { actions, statuses, stateTone, timeLabel, roles, documentTypes } from '@/utils/business'
const props = defineProps({ enabled: Boolean, state: Object }),
  emit = defineEmits(['open'])
const kind = ref('document'),
  status = ref(''),
  page = ref(1),
  items = ref([]),
  total = ref(0),
  loading = ref(false),
  detail = ref(null)
const kinds = {
  document: '业务资料',
  batch: '协作批次',
  share: '访问申请',
  case: '异常复核',
  organization: '企业',
  member: '成员',
  command: '签名确认',
  recovery: '身份恢复'
}
const common = {
  pending: '待审批',
  active: '已生效',
  disabled: '已停用',
  suspended: '已暂停',
  exited: '已退出',
  approved: '已批准',
  rejected: '已拒绝',
  revoked: '已撤销',
  expired: '已过期',
  reserved: '待上传',
  stored: '待存证',
  anchored: '已存证',
  cancelled: '已取消',
  open: '待复核',
  resolved: '已复核',
  prepared: '待签名',
  submitted: '已提交',
  committed: '已确认',
  failed: '失败',
  completed: '已完成'
}
const allStatuses = { ...common, ...statuses },
  statusOptions = computed(() =>
    kind.value === 'batch'
      ? statuses
      : {
          document: {
            reserved: '待上传',
            stored: '待存证',
            anchored: '已存证',
            cancelled: '已取消'
          },
          share: {
            pending: '待审批',
            approved: '已批准',
            rejected: '已拒绝',
            revoked: '已撤销',
            expired: '已过期'
          },
          case: { open: '待复核', resolved: '已复核' },
          organization: {
            pending: '待审批',
            approved: '已审核',
            suspended: '已暂停',
            exited: '已退出'
          },
          member: { pending: '待审批', active: '已生效', disabled: '已停用' },
          recovery: { pending: '待审批', approved: '已批准', expired: '已过期' }
        }[kind.value] || {}
  )
const fields = {
  id: '记录编号',
  title: '批次名称',
  name: '名称',
  type: '资料 / 问题类型',
  status: '状态',
  state: '处理状态',
  action: '业务操作',
  batchId: '关联批次',
  org: '所属企业',
  user: '申请人',
  owner: '发布人',
  actor: '操作人',
  reason: '申请原因',
  resolution: '复核结论',
  quantity: '数量',
  unit: '计量单位',
  origin: '产地',
  lossQuantity: '加工损耗',
  previous: '上一版本资料',
  version: '内容版本',
  revision: '业务版本',
  expires: '有效期至',
  created: '登记时间'
}
function display(key, value) {
  if (['status', 'state'].includes(key)) return allStatuses[value] || value
  if (key === 'action') return actions[value] || value
  if (key === 'type') return documentTypes[value] || roles[value] || value
  if (['created', 'expires'].includes(key)) return timeLabel(value)
  if (key === 'org') return props.state?.organizations?.find((o) => o.id === value)?.name || value
  if (['user', 'owner', 'actor'].includes(key))
    return props.state?.members?.find((m) => m.id === value)?.name || value
  return value ?? '—'
}
function apply() {
  page.value = 1
  load()
}
function reset() {
  status.value = ''
  apply()
}
async function load() {
  loading.value = true
  try {
    const { data } = await records(kind.value, { page: page.value, size: 20, status: status.value })
    items.value = data.items
    total.value = data.total
  } catch (e) {
    ElMessage.error(e.response?.data?.message || e.message)
  } finally {
    loading.value = false
  }
}
function openBatch() {
  emit('open', detail.value)
  detail.value = null
}
watch(
  () => props.enabled,
  (v) => {
    if (v) load()
  },
  { immediate: true }
)
</script>
<style scoped>
.record-value {
  overflow-wrap: anywhere;
  font-size: 14px;
}
</style>
