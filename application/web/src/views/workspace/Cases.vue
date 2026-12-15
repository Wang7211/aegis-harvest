<template>
  <div>
    <div class="toolbar">
      <div>
        <h2>异常处置</h2>
        <p>登记问题、保留证据，由指定质检机构复核并确认后续处置。</p>
      </div>
      <el-button type="primary" @click="dialog = true">反馈质量问题</el-button>
    </div>
    <div class="filter-bar" style="padding-left: 0; padding-right: 0">
      <el-input v-model="caseQuery" placeholder="搜索异常或批次号" clearable />
      <el-select v-model="caseStatus" placeholder="全部处理状态" clearable>
        <el-option label="待复核" value="open" />
        <el-option label="已复核" value="resolved" />
      </el-select>
      <span class="filter-count">{{ caseRows.length }} 条异常</span>
    </div>
    <el-table :data="caseRows.slice((casePage - 1) * 10, casePage * 10)">
      <el-table-column label="问题与证据" min-width="250">
        <template #default="{ row }">
          <el-tag :type="row.type === 'temperature' ? 'danger' : 'warning'">
            {{
              row.type === 'temperature'
                ? '冷链异常'
                : row.type === 'freeze'
                  ? '手动冻结'
                  : '质量反馈'
            }}
          </el-tag>
          <p>{{ row.reason }}</p>
          <small v-if="row.documentId">
            证据资料 {{ row.documentId }} · {{ row.min }} 至 {{ row.max }} ℃
          </small>
        </template>
      </el-table-column>
      <el-table-column label="关联批次" min-width="160">
        <template #default="{ row }">
          {{ batchName(row.batchId) }}
          <div class="secondary">{{ row.batchId }}</div>
        </template>
      </el-table-column>
      <el-table-column label="复核结果" min-width="200">
        <template #default="{ row }">
          <el-tag :type="row.status === 'open' ? 'warning' : 'success'">
            {{ row.status === 'open' ? '待复核' : '已复核' }}
          </el-tag>
          <p>{{ row.resolution || '等待指定质检机构处理' }}</p>
        </template>
      </el-table-column>
      <el-table-column label="操作" min-width="220">
        <template #default="{ row }">
          <el-button
            v-if="row.status === 'open' && canReview(row)"
            link
            type="primary"
            :disabled="busy || !ready"
            @click="review(row)"
          >
            登记复核结论
          </el-button>
          <el-button
            v-if="canFreeze(row)"
            link
            type="warning"
            :disabled="busy || !ready"
            @click="dispose(row, 'freeze')"
          >
            冻结批次
          </el-button>
          <el-button
            v-if="quality(row) && row.status === 'resolved' && batch(row)?.status === 'frozen'"
            link
            type="primary"
            :disabled="busy || !ready"
            @click="dispose(row, 'release')"
          >
            复核解冻
          </el-button>
          <el-button
            v-if="quality(row) && batch(row)?.status !== 'recalled'"
            link
            type="danger"
            :disabled="busy || !ready"
            @click="dispose(row, 'recall')"
          >
            确认召回
          </el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-pagination
      v-model:current-page="casePage"
      :page-size="10"
      :total="caseRows.length"
      layout="prev,pager,next,total"
    />
    <div class="toolbar">
      <div>
        <h2>操作与访问审计</h2>
        <p>
          {{
            state.me.admin ? '显示平台最近 200 条记录。' : '显示本账号最近 200 条记录。'
          }}密文下载和密钥票据发放均留有记录。
        </p>
      </div>
      <el-button :loading="auditLoading" @click="loadAudit">刷新审计</el-button>
    </div>
    <el-input
      v-model="filter"
      placeholder="筛选操作、对象或用户"
      clearable
      class="filter"
      @input="page = 1"
    />
    <el-table :data="filtered.slice((page - 1) * 20, page * 20)" stripe>
      <el-table-column label="时间（北京时间）" width="180">
        <template #default="{ row }">{{ timeLabel(row.created) }}</template>
      </el-table-column>
      <el-table-column label="操作账号" min-width="180">
        <template #default="{ row }">
          {{ state.members.find((m) => m.id === row.actor)?.name || row.actor }}
        </template>
      </el-table-column>
      <el-table-column label="操作" min-width="180">
        <template #default="{ row }">{{ labels[row.action] || row.action }}</template>
      </el-table-column>
      <el-table-column prop="objectId" label="对象" min-width="200" />
      <el-table-column label="详情" width="85">
        <template #default="{ row }">
          <el-button link @click="selected = row">查看</el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-pagination
      v-model:current-page="page"
      :page-size="20"
      :total="filtered.length"
      layout="prev,pager,next,total"
      class="pagination"
    />
    <p class="secondary">
      审计记录反映系统发放密文或访问票据的行为。用户取得资料后进行的离线解密无法完整追踪。
    </p>
    <el-dialog append-to-body v-model="reviewDialog" title="登记复核结论" width="min(600px,94vw)">
      <el-alert
        title="选择本次异常的已存证复核报告，或在此直接上传新报告。"
        type="info"
        :closable="false"
      />
      <el-form label-position="top">
        <el-form-item label="已锚定复核报告">
          <el-button
            type="primary"
            plain
            style="margin-bottom: 16px"
            @click="
              emit('upload', {
                batchId: reviewCase.batchId,
                type: 'review_report',
                caseId: reviewCase.id
              })
            "
          >
            上传并存证复核报告
          </el-button>
          <el-select v-model="reviewForm.documentId" style="width: 100%">
            <el-option
              v-for="d in state.documents.filter(
                (d) =>
                  d.caseId === reviewCase?.id &&
                  d.type === 'review_report' &&
                  d.state === 'anchored' &&
                  d.org === state.me.org
              )"
              :key="d.id"
              :value="d.id"
              :label="d.name"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="复核结论">
          <el-input v-model="reviewForm.resolution" type="textarea" :rows="4" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button
          type="primary"
          :loading="busy"
          :disabled="!reviewForm.documentId || reviewForm.resolution.trim().length < 3"
          @click="submitReview"
        >
          签名并提交复核
        </el-button>
      </template>
    </el-dialog>
    <el-dialog append-to-body v-model="dialog" title="反馈质量问题" width="min(560px,94vw)">
      <el-form label-position="top">
        <el-form-item label="批次溯源码">
          <el-input v-model="form.id" placeholder="填写包装或溯源页上的批次编号" />
        </el-form-item>
        <el-form-item label="问题描述">
          <el-input
            v-model="form.reason"
            type="textarea"
            :rows="4"
            maxlength="1000"
            show-word-limit
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="busy" @click="report">提交反馈</el-button>
      </template>
    </el-dialog>
    <el-dialog
      append-to-body
      :model-value="!!selected"
      title="审计详情"
      width="min(800px,94vw)"
      @close="selected = null"
    >
      <pre>{{ JSON.stringify(selected, null, 2) }}</pre>
    </el-dialog>
  </div>
</template>
<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as api from '@/api/workspace'
import { sign } from '@/utils/client-crypto'
import { actions, timeLabel } from '@/utils/business'
const props = defineProps({
  state: { type: Object, required: true },
  active: Boolean,
  ready: Boolean,
  batchFilter: String,
  feedback: Boolean
})
const emit = defineEmits(['changed', 'upload', 'open'])
const busy = ref(false),
  dialog = ref(false),
  auditLoading = ref(false),
  records = ref([]),
  selected = ref(null),
  filter = ref(''),
  page = ref(1)
const form = reactive({ id: '', reason: '' })
watch(
  () => [props.feedback, props.batchFilter],
  ([feedback, batch]) => {
    if (feedback && batch) {
      form.id = batch
      dialog.value = true
    }
  },
  { immediate: true }
)
const labels = {
  ...actions,
  'access.bundle': '发放加密资料',
  'access.ticket': '发放属性访问票据',
  'case.create': '登记异常',
  'case.resolve': '登记复核结论',
  'anchor.publish': '发布批量存证',
  'share.approve': '批准资料访问',
  'share.revoke': '撤销资料访问',
  'member.disable': '停用企业成员',
  freeze: '冻结批次',
  release: '复核解冻',
  recall: '召回批次'
}
const filtered = computed(() =>
  records.value.filter(
    (r) =>
      !filter.value ||
      [r.action, labels[r.action], r.objectId, r.actor]
        .join(' ')
        .toLowerCase()
        .includes(filter.value.toLowerCase())
  )
)
const batch = (r) => props.state.batches.find((b) => b.id === r.batchId)
const batchName = (id) => props.state.batches.find((b) => b.id === id)?.title || '公众质量反馈'
const ownKind = computed(
  () => props.state.organizations.find((o) => o.id === props.state.me.org)?.kind
)
const quality = (r) => props.active && batch(r)?.participants.quality === props.state.me.org
const canReview = (r) => quality(r)
const canFreeze = (r) =>
  props.active &&
  batch(r) &&
  Object.values(batch(r).participants).includes(props.state.me.org) &&
  ownKind.value !== 'shop' &&
  !['frozen', 'recalled'].includes(batch(r).status)
async function run(fn) {
  busy.value = true
  try {
    await fn()
    emit('changed')
    await loadAudit()
    return true
  } catch (e) {
    ElMessage.error(e.response?.data?.message || e.message)
    emit('changed')
    return false
  } finally {
    busy.value = false
  }
}
async function report() {
  if (
    await run(() =>
      api.manage('case.create', {
        id: form.id.trim(),
        reason: form.reason.trim(),
        kind: 'complaint'
      })
    )
  ) {
    dialog.value = false
    form.reason = ''
    ElMessage.success('问题已登记，等待质检复核')
  }
}
const reviewDialog = ref(false),
  reviewCase = ref(null),
  reviewForm = reactive({ documentId: '', resolution: '' })
function review(row) {
  reviewCase.value = row
  reviewForm.documentId = ''
  reviewForm.resolution = ''
  reviewDialog.value = true
}
async function submitReview() {
  if (
    await run(async () => {
      const { data } = await api.prepare('case.review', {
        caseId: reviewCase.value.id,
        ...reviewForm
      })
      await api.commit({ commandId: data.commandId, signature: await sign(data.payload) })
    })
  )
    reviewDialog.value = false
}
async function dispose(row, action) {
  try {
    const { value } = await ElMessageBox.prompt(
      action === 'recall'
        ? '召回将同时影响关联下游批次。请填写召回依据。'
        : '请填写处置依据或复核结论。',
      { freeze: '冻结批次', release: '复核解冻', recall: '确认召回' }[action],
      {
        inputValue: row.resolution || row.reason,
        inputValidator: (s) => s?.trim().length >= 3 || '至少填写三个字符'
      }
    )
    await run(async () => {
      const { data } = await api.prepare(action, { batchId: row.batchId, reason: value })
      await api.commit({ commandId: data.commandId, signature: await sign(data.payload) })
    })
  } catch {
    /*cancelled*/
  }
}
async function loadAudit() {
  auditLoading.value = true
  try {
    records.value = (await api.audit()).data
  } catch (e) {
    ElMessage.error(e.response?.data?.message || e.message)
  } finally {
    auditLoading.value = false
  }
}
watch(
  () => props.state.me.id,
  (id) => {
    if (id) loadAudit()
  },
  { immediate: true }
)

const caseQuery = ref(''),
  caseStatus = ref(''),
  casePage = ref(1)
const caseRows = computed(() =>
  props.state.cases
    .filter(
      (c) =>
        (!props.batchFilter || c.batchId === props.batchFilter) &&
        (!caseStatus.value || c.status === caseStatus.value) &&
        (!caseQuery.value || [c.reason, c.batchId].join(' ').includes(caseQuery.value))
    )
    .sort((a, b) => Number(b.status === 'open') - Number(a.status === 'open'))
)
watch([caseQuery, caseStatus, () => props.batchFilter], () => {
  casePage.value = 1
})
function chooseDocument(ids) {
  const d = props.state.documents.find(
    (d) => ids.includes(d.id) && d.caseId === reviewCase.value?.id
  )
  if (d) reviewForm.documentId = d.id
}
defineExpose({ chooseDocument })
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
small,
.secondary {
  font-size: 13px;
  color: #667085;
  overflow-wrap: anywhere;
}
.filter {
  max-width: 360px;
  margin-bottom: 16px;
}
.pagination {
  margin-top: 18px;
}
pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 12px;
  max-height: 65vh;
  overflow: auto;
}
@media (max-width: 700px) {
  .toolbar {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
