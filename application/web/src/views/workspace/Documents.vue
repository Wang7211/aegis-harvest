<template>
  <div v-loading="busy" class="document-center">
    <div class="section-toolbar">
      <div>
        <h2>业务凭证与加密资料</h2>
        <p>围绕批次管理资料，确认存证后再用于业务办理。</p>
      </div>
      <el-button v-if="active" type="primary" :disabled="!identityReady" @click="openUpload({})">
        <FlowIcon name="Plus" />
        上传业务资料
      </el-button>
    </div>
    <el-alert v-if="progressText" :title="progressText" type="info" :closable="false" show-icon />
    <el-tabs v-model="documentTab">
      <el-tab-pane label="业务资料" name="files">
        <div class="filter-bar doc-filter">
          <el-input v-model="query" placeholder="搜索资料名称或批次号" clearable />
          <el-select v-model="typeFilter" placeholder="全部资料类型" clearable>
            <el-option v-for="(label, value) in types" :key="value" :label="label" :value="value" />
          </el-select>
          <span class="filter-count">{{ filteredDocuments.length }} 份资料</span>
        </div>
        <el-table :data="pagedDocuments" row-key="id" @selection-change="selected = $event">
          <el-table-column
            type="selection"
            width="45"
            :selectable="(d) => d.state === 'stored' && d.org === state.me.org"
          />
          <el-table-column label="资料名称" min-width="230">
            <template #default="{ row }">
              <div class="document-title">
                <span class="doc-icon"><FlowIcon name="File" /></span>
                <div>
                  <strong class="data-title">{{ row.name }}</strong>
                  <p class="data-sub">
                    {{ types[row.type] }} · v{{ row.version }} · {{ formatBytes(row.size) }}
                  </p>
                </div>
              </div>
            </template>
          </el-table-column>
          <el-table-column label="所属批次" min-width="180">
            <template #default="{ row }">
              <span>{{ batchName(row.batchId) }}</span>
              <p class="data-sub mono">{{ row.batchId }}</p>
            </template>
          </el-table-column>
          <el-table-column label="发布企业" min-width="145">
            <template #default="{ row }">{{ orgName(row.org) }}</template>
          </el-table-column>
          <el-table-column label="状态" width="105">
            <template #default="{ row }">
              <el-tag
                :type="
                  row.state === 'anchored'
                    ? 'success'
                    : row.state === 'cancelled'
                      ? 'info'
                      : 'warning'
                "
              >
                {{ states[row.state] }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" min-width="220">
            <template #default="{ row }">
              <el-button
                v-if="row.state === 'anchored' && hasGrant(row)"
                link
                type="primary"
                @click="download(row)"
              >
                {{ row.accessScope === 'verify' ? '核验证据' : '核验并解密' }}
              </el-button>
              <el-button
                v-else-if="active && row.state === 'anchored' && row.owner !== state.me.id"
                link
                type="primary"
                :disabled="requested(row)"
                @click="requestAccess(row)"
              >
                {{ requested(row) ? '申请待处理' : '申请访问' }}
              </el-button>
              <el-button link @click="detail = row">存证详情</el-button>
              <el-button
                v-if="row.state === 'anchored' && hasGrant(row)"
                link
                type="primary"
                @click="exportProof(row)"
              >
                导出核验证明
              </el-button>
              <el-dropdown trigger="click">
                <el-button link aria-label="更多资料操作">更多</el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item
                      v-if="active && row.org === state.me.org && row.state === 'anchored'"
                      @click="revise(row)"
                    >
                      上传新版本
                    </el-dropdown-item>
                    <el-dropdown-item
                      v-if="row.owner === state.me.id && ['stored', 'reserved'].includes(row.state)"
                      @click="action(() => api.manage('document.cancel', { id: row.id }))"
                    >
                      取消草稿
                    </el-dropdown-item>
                    <el-dropdown-item v-if="row.state === 'anchored'" @click="detail = row">
                      查看存证信息
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </template>
          </el-table-column>
        </el-table>
        <div class="panel-footer">
          <el-button
            :disabled="!selected.length || busy || !identityReady"
            @click="publishSelected"
          >
            存证所选资料
          </el-button>
          <el-pagination
            v-model:current-page="filePage"
            :page-size="10"
            :total="filteredDocuments.length"
            layout="prev,pager,next,total"
          />
        </div>
      </el-tab-pane>
      <el-tab-pane name="shares">
        <template #label>
          访问申请
          <span class="tab-count" v-if="state.shares.filter((r) => r.status === 'pending').length">
            {{ state.shares.filter((r) => r.status === 'pending').length }}
          </span>
        </template>
        <div class="info-strip">
          <FlowIcon name="Key" />
          <span>授权仅核验或阅读解密，默认 7 天，到期后需重新申请。撤销会更新当前密钥封装。</span>
        </div>
        <div class="filter-bar doc-filter">
          <el-input v-model="shareQuery" placeholder="搜索访问申请用途或资料名称" clearable />
          <el-select v-model="shareStatus" placeholder="全部申请状态" clearable>
            <el-option
              v-for="(label, value) in shareStates"
              :key="value"
              :label="label"
              :value="value"
            />
          </el-select>
        </div>
        <el-table
          :data="shareRows.slice((sharePage - 1) * 10, sharePage * 10)"
          empty-text="暂无访问申请"
        >
          <el-table-column label="申请资料" min-width="190">
            <template #default="{ row }">
              <strong class="data-title">{{ documentName(row.documentId) }}</strong>
              <p class="data-sub">{{ row.reason }}</p>
            </template>
          </el-table-column>
          <el-table-column label="申请人" min-width="160">
            <template #default="{ row }">
              {{ row.requesterName || memberName(row.user) }}
              <p class="data-sub">{{ row.requesterOrgName || '' }}</p>
            </template>
          </el-table-column>
          <el-table-column label="授权范围" width="115">
            <template #default="{ row }">
              {{ row.scope === 'verify' ? '仅核验' : '阅读解密' }}
            </template>
          </el-table-column>
          <el-table-column label="有效期" min-width="175">
            <template #default="{ row }">{{ timeLabel(row.expiresAt) }}</template>
          </el-table-column>
          <el-table-column label="状态" width="105">
            <template #default="{ row }">
              <el-tag
                :type="
                  row.status === 'approved'
                    ? 'success'
                    : row.status === 'pending'
                      ? 'warning'
                      : 'info'
                "
              >
                {{ shareStates[row.status] }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" min-width="180">
            <template #default="{ row }">
              <template v-if="canReview(row)">
                <el-button
                  v-if="row.status === 'pending'"
                  link
                  type="primary"
                  @click="review(row, 'share.approve')"
                >
                  批准访问
                </el-button>
                <el-button
                  v-if="row.status === 'pending'"
                  link
                  type="danger"
                  @click="review(row, 'share.reject')"
                >
                  拒绝申请
                </el-button>
                <el-button v-if="row.status === 'approved'" link type="danger" @click="revoke(row)">
                  撤销访问
                </el-button>
              </template>
              <span v-else class="muted">由发布方审核</span>
            </template>
          </el-table-column>
        </el-table>
        <el-pagination
          v-model:current-page="sharePage"
          :page-size="10"
          :total="shareRows.length"
          layout="prev,pager,next,total"
        />
      </el-tab-pane>
    </el-tabs>
    <el-dialog
      append-to-body
      v-model="uploadDialog"
      :title="uploadForm.previous ? '上传资料新版本' : '上传业务资料'"
      width="min(620px,94vw)"
      :close-on-click-modal="!busy"
      :show-close="!busy"
    >
      <el-form label-position="top">
        <el-form-item label="关联批次">
          <el-select
            v-model="uploadForm.batchId"
            :disabled="!!uploadForm.previous || busy"
            style="width: 100%"
          >
            <el-option
              v-for="b in state.batches.filter((b) =>
                Object.values(b.participants).includes(state.me.org)
              )"
              :key="b.id"
              :label="b.title + ' · ' + b.id"
              :value="b.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="资料类型">
          <el-select v-model="uploadForm.type" :disabled="!!uploadForm.previous || busy">
            <el-option
              v-for="type in allowedTypes"
              :key="type"
              :label="types[type]"
              :value="type"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="uploadForm.type === 'review_report'" label="关联待复核异常">
          <el-select v-model="uploadForm.caseId" style="width: 100%">
            <el-option
              v-for="item in state.cases.filter(
                (c) => c.batchId === uploadForm.batchId && c.status === 'open'
              )"
              :key="item.id"
              :value="item.id"
              :label="item.reason + ' · ' + item.id"
            />
          </el-select>
        </el-form-item>
        <el-alert
          v-if="uploadForm.previous"
          :title="'关联上一版本：' + documentName(uploadForm.previous)"
          :closable="false"
        />
        <el-alert
          v-if="uploadForm.type === 'temperature_csv'"
          title="CSV 需包含 temperature 或 温度 列。测量摘要随资料签名并锚定后，后台自动登记异常、冻结越界在途批次；关闭页面不影响后续处置。"
          type="info"
          :closable="false"
        />
        <el-form-item label="选择文件（每份不超过 32 MiB）">
          <input
            ref="fileInput"
            type="file"
            :multiple="!uploadForm.previous"
            :disabled="busy"
            @change="files = Array.from($event.target.files)"
          />
        </el-form-item>
        <p class="secondary">{{ files.map((f) => f.name).join('、') || '尚未选择文件' }}</p>
      </el-form>
      <template #footer>
        <el-button :disabled="busy" @click="uploadDialog = false">取消</el-button>
        <el-button
          type="primary"
          :loading="busy"
          :disabled="!files.length || !uploadForm.batchId || !uploadForm.type || !identityReady"
          @click="uploadFiles"
        >
          加密上传并存证
        </el-button>
      </template>
    </el-dialog>
    <el-dialog
      append-to-body
      :model-value="!!detail"
      title="资料存证详情"
      width="min(760px,94vw)"
      @close="detail = null"
    >
      <template v-if="detail">
        <el-descriptions :column="1" border>
          <el-descriptions-item label="文档 ID">{{ detail.id }}</el-descriptions-item>
          <el-descriptions-item label="农业批次">{{ detail.batchId }}</el-descriptions-item>
          <el-descriptions-item label="锚定批次">{{ detail.anchorId }}</el-descriptions-item>
          <el-descriptions-item label="版本">
            v{{ detail.version }}
            <span v-if="detail.previous">· 上一文档 {{ detail.previous }}</span>
          </el-descriptions-item>
          <el-descriptions-item label="数据对象 CID">
            <span class="hash">{{ detail.dataCID || '待上传' }}</span>
          </el-descriptions-item>
          <el-descriptions-item label="密钥封装 CID">
            <span class="hash">{{ detail.keyCID || '待上传' }}</span>
          </el-descriptions-item>
          <el-descriptions-item label="数据密文摘要">
            <span class="hash">{{ detail.dataHash || '待上传' }}</span>
          </el-descriptions-item>
          <el-descriptions-item label="存储确认">
            {{ detail.replicas ? '发布前已确认至少 ' + detail.replicas + ' 个副本' : '待确认' }}
          </el-descriptions-item>
        </el-descriptions>
        <p class="secondary">存证核验确认内容与发布记录一致；检测结论由签发机构负责。</p>
      </template>
    </el-dialog>
    <el-dialog append-to-body v-model="accessDialog" title="申请资料访问" width="min(540px,94vw)">
      <p class="secondary">{{ accessDocument?.name }}</p>
      <el-form label-position="top">
        <el-form-item label="业务用途" required>
          <el-input
            v-model="accessForm.reason"
            type="textarea"
            :rows="3"
            placeholder="说明使用这份资料的业务目的"
            maxlength="500"
            show-word-limit
          />
        </el-form-item>
        <el-form-item label="访问权限">
          <el-radio-group v-model="accessForm.scope">
            <el-radio value="read">阅读与下载</el-radio>
            <el-radio value="verify">仅核验存证</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="授权有效天数">
          <el-input-number v-model="accessForm.days" :min="1" :max="90" :precision="0" />
          <span style="margin-left: 10px" class="secondary">天，到期后需重新申请</span>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="accessDialog = false">取消</el-button>
        <el-button
          type="primary"
          :loading="busy"
          :disabled="!accessForm.reason.trim() || !accessForm.days"
          @click="submitAccess"
        >
          提交访问申请
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as api from '@/api/workspace'
import FlowIcon from '@/components/FlowIcon.vue'
import { documentTypes, timeLabel } from '@/utils/business'
import {
  cryptography,
  digest,
  from64,
  sign,
  temperatureRange,
  to64,
  verifyBundle
} from '@/utils/client-crypto'
const props = defineProps({
  state: { type: Object, required: true },
  active: Boolean,
  identityReady: Boolean
})
const emit = defineEmits(['changed', 'uploaded'])
const busy = ref(false),
  progressText = ref(''),
  uploadDialog = ref(false),
  files = ref([]),
  selected = ref([]),
  detail = ref(null),
  fileInput = ref(null)
const uploadForm = reactive({ batchId: '', type: '', previous: '', caseId: '' })
const types = documentTypes
const states = {
  reserved: '待上传',
  uploading: '上传中',
  stored: '待存证',
  anchored: '已存证',
  cancelled: '已取消'
}
const shareStates = {
  pending: '待审批',
  approved: '已授权',
  rejected: '已拒绝',
  revoked: '已撤销',
  expired: '已到期'
}
const ownOrg = computed(() => props.state.organizations.find((o) => o.id === props.state.me.org))
const allowedTypes = computed(
  () =>
    ({
      farmer: ['planting_record', 'allocation_statement'],
      quality: ['inspection_report', 'review_report'],
      factory: ['processing_record', 'allocation_statement'],
      logistics: ['temperature_csv', 'shipping_record', 'handover_record'],
      shop: ['handover_record']
    })[ownOrg.value?.kind] || []
)
watch(
  allowedTypes,
  (options) => {
    if (!options.includes(uploadForm.type)) uploadForm.type = options[0] || ''
  },
  { immediate: true }
)
const orgName = (id) => props.state.organizations.find((o) => o.id === id)?.name || id
const memberName = (id) => props.state.members.find((m) => m.id === id)?.name || id
const batchName = (id) => props.state.batches.find((b) => b.id === id)?.title || id
const documentName = (id) => props.state.documents.find((d) => d.id === id)?.name || id
const hasGrant = (d) => !!d.grants[props.state.me.id]
const requested = (d) =>
  props.state.shares.some(
    (r) =>
      r.documentId === d.id &&
      r.user === props.state.me.id &&
      ['pending', 'approved'].includes(r.status) &&
      (!r.expiresAt || Date.parse(r.expiresAt) > Date.now())
  )
const canReview = (r) => {
  const d = props.state.documents.find((d) => d.id === r.documentId)
  return (
    d &&
    (props.state.me.admin ||
      (props.active &&
        (d.owner === props.state.me.id ||
          (d.org === props.state.me.org && props.state.me.role === 'manager'))))
  )
}
const formatBytes = (n) =>
  n < 1048576 ? (n / 1024).toFixed(1) + ' KiB' : (n / 1048576).toFixed(1) + ' MiB'
async function signedCommand(action, input) {
  const { data } = await api.prepare(action, input)
  return api.commit({ commandId: data.commandId, signature: await sign(data.payload) })
}
async function action(fn) {
  busy.value = true
  try {
    await fn()
    emit('changed')
    return true
  } catch (e) {
    ElMessage.error(e.response?.data?.message || e.message)
    emit('changed')
    return false
  } finally {
    busy.value = false
    progressText.value = ''
  }
}
async function uploadFiles() {
  await action(async () => {
    if (files.value.some((f) => f.size < 1 || f.size > 32 * 1048576))
      throw new Error('请选择非空文件，每份不超过 32 MiB')
    if (files.value.length > 20) throw new Error('一次最多上传 20 份资料')
    const temperatures = []
    if (uploadForm.type === 'temperature_csv')
      for (const file of files.value) temperatures.push(temperatureRange(await file.text()))
    const ids = []
    let storageBatch = ''
    for (let i = 0; i < files.value.length; i++) {
      const file = files.value[i]
      const plain = new Uint8Array(await file.arrayBuffer())
      const measurement = temperatures.length
        ? {
            source: 'manual-csv',
            actor: props.state.me.id,
            ...temperatures[i],
            plainHash: await digest(plain)
          }
        : undefined
      progressText.value = `正在本机加密 ${i + 1}/${files.value.length}：${file.name}`
      const { data } = await api.reserve({
        batchId: uploadForm.batchId,
        name: file.name,
        type: uploadForm.type,
        previous: uploadForm.previous,
        size: file.size,
        storageBatch,
        measurement,
        caseId: uploadForm.caseId
      })
      const d = data.document
      storageBatch = d.anchorId
      const encrypted = await cryptography({
        op: 'encrypt',
        plain: to64(plain),
        aad: d.aad,
        policy: d.policy,
        public: data.public
      })
      const hash = await digest(from64(encrypted.cipher))
      const aadHash = await digest(from64(d.aad))
      const ownerSignature = await sign(
        'DOC|' + d.id + '|' + hash + '|' + aadHash + '|' + d.policyDigest + '|' + encrypted.nonce
      )
      progressText.value = `正在保存密文副本 ${i + 1}/${files.value.length}：${file.name}`
      await api.upload({ id: d.id, encrypted, ownerSignature })
      ids.push(d.id)
    }
    progressText.value = '正在确认批量存证'
    await signedCommand('anchor.publish', { documents: ids })
    if (temperatures.length) {
      const batch = props.state.batches.find((b) => b.id === uploadForm.batchId)
      if (temperatures.some((r) => r.min < batch.minTemp || r.max > batch.maxTemp)) {
        for (let attempt = 0; attempt < 30; attempt++) {
          const current = (await api.workspace()).data.batches.find((b) => b.id === batch.id)
          if (['frozen', 'recalled'].includes(current?.status)) break
          await new Promise((resolve) => setTimeout(resolve, 1000))
        }
      }
    }
    emit('uploaded', ids)
    uploadDialog.value = false
    files.value = []
    uploadForm.previous = ''
    if (fileInput.value) fileInput.value.value = ''
    ElMessage.success('资料已加密保存并完成存证')
  })
}
async function publishSelected() {
  await action(async () => {
    const groups = new Map()
    for (const d of selected.value) {
      if (!groups.has(d.anchorId)) groups.set(d.anchorId, [])
      groups.get(d.anchorId).push(d.id)
    }
    for (const documents of groups.values()) await signedCommand('anchor.publish', { documents })
    ElMessage.success('所选资料已完成存证')
  })
}
const accessDialog = ref(false),
  accessDocument = ref(null),
  accessForm = reactive({ reason: '', scope: 'read', days: 7 })
function requestAccess(d) {
  accessDocument.value = d
  Object.assign(accessForm, { reason: '', scope: 'read', days: 7 })
  accessDialog.value = true
}
async function submitAccess() {
  if (!accessForm.reason.trim()) return
  const ok = await action(() =>
    api.manage('share.request', {
      documentId: accessDocument.value.id,
      reason: accessForm.reason.trim(),
      scope: accessForm.scope,
      expiresAt: new Date(Date.now() + accessForm.days * 86400000).toISOString()
    })
  )
  if (ok) {
    accessDialog.value = false
    ElMessage.success('访问申请已提交，等待资料所有者审批')
  }
}
async function review(r, operation) {
  await action(() => api.manage(operation, { id: r.id }))
}
async function revoke(r) {
  try {
    await ElMessageBox.confirm(
      '将更新相关密钥封装与存证版本。已获得的历史明文或旧密钥副本无法收回。',
      '撤销资料访问',
      { type: 'warning' }
    )
    await review(r, 'share.revoke')
  } catch {
    /*cancelled*/
  }
}
function revise(d) {
  uploadForm.batchId = d.batchId
  uploadForm.type = d.type
  uploadForm.previous = d.id
  files.value = []
  if (fileInput.value) fileInput.value.value = ''
  uploadDialog.value = true
}
async function exportProof(d) {
  await action(async () => {
    progressText.value = '正在核验并导出对象证明'
    const { data: value } = await api.bundle(d.id)
    await verifyBundle(value)
    const proof = {
      txId: value.anchor.txId,
      fields: value.document.fields,
      proof: value.document.proof
    }
    const url = URL.createObjectURL(
      new Blob([JSON.stringify(proof, null, 2)], { type: 'application/json' })
    )
    const link = document.createElement('a')
    link.href = url
    link.download = d.id + '-proof.json'
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 30000)
    ElMessage.success('证明已导出，可在区块链浏览器核验；请按资料授权范围保管')
  })
}
async function download(d) {
  await action(async () => {
    progressText.value = '正在核验资料完整性与发布者签名'
    const { data: value } = await api.bundle(d.id)
    const encrypted = await verifyBundle(value)
    if (value.accessScope === 'verify') {
      ElMessage.success('存证、密文摘要与发布者签名核验通过')
      return
    }
    const { data: permissions } = await api.tickets(d.id)
    const responses = await Promise.all(
      permissions.map(async (t) => {
        const r = await fetch(t.url, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ claims: t.claims, signature: t.signature })
        })
        if (!r.ok) throw new Error('权限版本已更新或属性权威暂不可用，请刷新后重试')
        return r.json()
      })
    )
    progressText.value = '正在本机解密资料'
    const result = await cryptography({
      op: 'decrypt',
      encrypted,
      aad: d.aad,
      keys: responses.flatMap((r) => r.keys)
    })
    if (value.document.measurement) {
      const actual = from64(result.plain),
        m = value.document.measurement,
        range = temperatureRange(new TextDecoder().decode(actual))
      if (
        (await digest(actual)) !== m.plainHash ||
        range.min !== m.min ||
        range.max !== m.max ||
        range.count !== m.count
      )
        throw new Error('签名测量摘要与 CSV 原始内容不一致，请登记质量问题')
    }
    const url = URL.createObjectURL(
      new Blob([from64(result.plain)], { type: 'application/octet-stream' })
    )
    const a = document.createElement('a')
    a.href = url
    a.download = d.name
    a.click()
    setTimeout(() => URL.revokeObjectURL(url), 30000)
    ElMessage.success('核验通过，资料已在本机解密')
  })
}

const shareQuery = ref(''),
  shareStatus = ref('')
const shareRows = computed(() =>
  props.state.shares
    .filter(
      (r) =>
        (!shareStatus.value || r.status === shareStatus.value) &&
        (!shareQuery.value ||
          [r.reason, documentName(r.documentId)]
            .join(' ')
            .toLowerCase()
            .includes(shareQuery.value.toLowerCase()))
    )
    .sort((a, b) => String(b.created || b.id).localeCompare(String(a.created || a.id)))
)
watch([shareQuery, shareStatus], () => {
  sharePage.value = 1
})
const documentTab = ref('files'),
  query = ref(''),
  typeFilter = ref(''),
  filePage = ref(1),
  sharePage = ref(1)
const filteredDocuments = computed(() =>
  props.state.documents.filter(
    (d) =>
      (!typeFilter.value || d.type === typeFilter.value) &&
      (!query.value ||
        [d.name, d.batchId].join(' ').toLowerCase().includes(query.value.toLowerCase()))
  )
)
const pagedDocuments = computed(() =>
  filteredDocuments.value.slice((filePage.value - 1) * 10, filePage.value * 10)
)
watch([query, typeFilter], () => {
  filePage.value = 1
})
function openUpload(options = {}) {
  if (!props.active || !props.identityReady) {
    ElMessage.warning('请先完成企业准入并解锁签名身份')
    return
  }
  Object.assign(uploadForm, {
    batchId: options.batchId || '',
    type: options.type || allowedTypes.value[0] || '',
    previous: options.previous || '',
    caseId: options.caseId || ''
  })
  files.value = []
  if (fileInput.value) fileInput.value.value = ''
  uploadDialog.value = true
}
defineExpose({ openUpload })
</script>
<style scoped>
.document-title {
  display: flex;
  gap: 12px;
  align-items: center;
}
.doc-icon {
  height: 37px;
  width: 33px;
  display: grid;
  place-items: center;
  background: #eef4ec;
  border: 1px solid #e2ebde;
  border-radius: 7px;
  color: #6d9770;
  flex-shrink: 0;
}
.doc-icon svg {
  width: 19px;
  height: 19px;
}
.doc-filter {
  padding: 10px 0 18px;
  border: 0;
}
.tab-count {
  font-size: 11px;
  padding: 1px 5px;
  background: #ecf3e8;
  border-radius: 4px;
  margin-left: 6px;
  color: #719064;
}
.el-dialog :deep(pre) {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 12px;
  max-height: 55vh;
  overflow: auto;
}
.document-center :deep(.el-form-item) {
  margin-bottom: 22px;
}
.document-center :deep(.el-input-number) {
  max-width: 150px;
}
.table-footer {
  display: flex;
  align-items: center;
  gap: 15px;
  margin-top: 18px;
}
.file-list {
  margin-top: 15px;
  line-height: 1.8;
  font-size: 14px;
}
.file-list li {
  overflow-wrap: anywhere;
}
</style>
