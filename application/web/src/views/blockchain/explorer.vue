<template>
  <div class="explorer-page">
    <header class="explorer-header">
      <div class="explorer-header-inner">
        <RouterLink to="/blockchain-explorer" class="explorer-brand">
          <span class="explorer-mark"><FlowIcon name="Layers" /></span>
          <span>
            AegisHarvest
            <b>区块链浏览器</b>
            <small>VERIFIABLE LEDGER</small>
          </span>
        </RouterLink>
        <div class="explorer-public-links">
          <RouterLink to="/batch">产品溯源 ↗</RouterLink>
          <RouterLink to="/workspace/overview">进入协作空间 ↗</RouterLink>
        </div>
      </div>
      <nav class="explorer-nav" aria-label="区块链浏览器导航">
        <RouterLink
          v-for="tab in tabs"
          :key="tab.id"
          :to="tab.id === 'overview' ? '/blockchain-explorer' : '/blockchain-explorer/' + tab.id"
          :class="{ current: activeTab === tab.id }"
        >
          <FlowIcon :name="tab.icon" />
          {{ tab.label }}
        </RouterLink>
        <span class="explorer-network">
          <i />
          FABRIC · mychannel
        </span>
      </nav>
    </header>
    <main class="explorer-main">
      <section class="explorer-hero" :class="{ compact: section !== 'overview' }">
        <span class="explorer-eyebrow">PUBLIC LEDGER · 可查询，可核验</span>
        <h1>{{ heading }}</h1>
        <p>{{ description }}</p>
        <span class="explorer-hero-symbol" aria-hidden="true"><FlowIcon name="Layers" /></span>
        <form class="explorer-search" @submit.prevent="search">
          <FlowIcon name="Search" />
          <input
            v-model="query"
            aria-label="搜索链上记录"
            placeholder="搜索区块号 / 区块哈希 / 交易编号 / 业务批次 / 存储 BID"
          />
          <button :disabled="searching" type="submit">
            {{ searching ? '查询中…' : '查询记录' }}
            <span>→</span>
          </button>
        </form>
      </section>
      <div class="explorer-sync" role="status">
        <span class="sync-dot" :class="{ ready: summary.synced }" />
        <span>
          {{
            summary.synced ? '账本索引已同步' : summary.online ? '正在同步账本索引' : '正在连接账本'
          }}
        </span>
        <span class="sync-detail">
          已索引 {{ summary.indexedBlocks ?? 0 }} / {{ summary.height ?? '—' }} 个区块
          <span v-if="summary.checkedAt">· {{ ledgerTime(summary.checkedAt) }}</span>
        </span>
        <button class="explorer-text-button" :disabled="loading" @click="refresh">
          <FlowIcon name="Refresh" />
          刷新
        </button>
      </div>
      <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />
      <el-alert
        v-if="summary.syncMessage"
        :title="summary.syncMessage"
        type="warning"
        :closable="false"
      />
      <div v-loading="loading" class="explorer-body">
        <template v-if="section === 'overview'">
          <section class="explorer-metrics">
            <article v-for="metric in metrics" :key="metric.label">
              <span>{{ metric.label }}</span>
              <strong>{{ metric.value ?? '—' }}</strong>
              <small>{{ metric.note }}</small>
            </article>
          </section>
          <RouterLink
            v-if="consensus?.config"
            to="/blockchain-explorer/consensus"
            class="consensus-overview-link"
          >
            <FlowIcon name="ShieldCheck" />
            <strong>
              {{ consensus.config.type === 'mpbft' ? 'MP-PBFT' : consensus.config.type }}
            </strong>
            <span>
              {{ consensus.config.members.length }} 个排序节点 ·
              {{ consensus.config.quorum }} 票提交门槛
            </span>
            <b>查看共识网络 →</b>
          </RouterLink>
          <section class="explorer-section">
            <div class="explorer-section-title">
              <div>
                <span class="explorer-eyebrow">BUSINESS ON CHAIN</span>
                <h2>从原料到接收，每一步都有依据。</h2>
              </div>
              <span class="ledger-muted">各环节有效交易 · 已索引范围</span>
            </div>
            <div class="explorer-stages">
              <RouterLink
                v-for="stage in categories.slice(0, 5)"
                :key="stage.id"
                :to="{ path: '/blockchain-explorer/transactions', query: { category: stage.id } }"
              >
                <div>
                  <span>{{ stage.number }}</span>
                  <FlowIcon :name="stage.icon" />
                </div>
                <h3>{{ stage.name }}</h3>
                <p>
                  <strong>{{ summary.categories?.[stage.id] ?? 0 }}</strong>
                  笔记录
                  <span>↗</span>
                </p>
              </RouterLink>
            </div>
          </section>
          <section class="explorer-section explorer-panel">
            <div class="explorer-panel-heading">
              <h2>
                最近区块
                <small>RECENT BLOCKS</small>
              </h2>
              <RouterLink to="/blockchain-explorer/blocks">全部区块 →</RouterLink>
            </div>
            <div class="explorer-block-strip">
              <RouterLink
                v-for="b in blockRows"
                :key="b.blockNumber"
                :to="ledgerLink('block', b.blockNumber)"
              >
                <FlowIcon name="Box" />
                <strong>#{{ b.blockNumber }}</strong>
                <span>{{ b.txCount }} 笔交易</span>
                <small>{{ ledgerTime(b.timestamp) }}</small>
              </RouterLink>
              <p v-if="!blockRows.length" class="ledger-empty">等待账本索引，请稍后刷新。</p>
            </div>
          </section>
          <section class="explorer-section explorer-panel">
            <div class="explorer-panel-heading">
              <h2>
                最近交易
                <small>RECENT TRANSACTIONS</small>
              </h2>
              <RouterLink to="/blockchain-explorer/transactions">全部交易 →</RouterLink>
            </div>
            <TransactionTable :rows="transactionRows" />
          </section>
          <aside class="explorer-note">
            <FlowIcon name="ShieldCheck" />
            <p>
              公开的是链上凭证，资料内容按授权访问。存证核验用于确认数据与链上承诺的一致性，不能单独证明业务内容真实。
            </p>
            <RouterLink to="/blockchain-explorer/verify">核验存证 →</RouterLink>
          </aside>
        </template>
        <ConsensusPanel v-else-if="section === 'consensus'" :data="consensus" />
        <section
          v-else-if="['blocks', 'transactions', 'anchors', 'batch'].includes(section)"
          class="explorer-panel"
        >
          <div class="explorer-panel-heading">
            <h2>
              {{ heading }}
              <small>{{ total }} 条记录</small>
            </h2>
            <RouterLink v-if="section === 'batch'" :to="'/batch/' + encodeURIComponent(id)">
              查看产品溯源 →
            </RouterLink>
            <span v-else class="ledger-muted">
              {{ section === 'anchors' ? '每个存储 BID 的最新有效版本' : '按区块号倒序排列' }}
            </span>
          </div>
          <div v-if="section === 'transactions' || section === 'batch'" class="explorer-filters">
            <el-select
              :model-value="route.query.category || ''"
              aria-label="筛选业务环节"
              @change="setFilter('category', $event)"
            >
              <el-option label="全部业务环节" value="" />
              <el-option v-for="c in categories" :key="c.id" :label="c.name" :value="c.id" />
            </el-select>
            <el-select
              :model-value="route.query.status || ''"
              aria-label="筛选交易状态"
              @change="setFilter('status', $event)"
            >
              <el-option label="全部交易状态" value="" />
              <el-option label="有效交易" value="valid" />
              <el-option label="无效交易" value="invalid" />
            </el-select>
            <span v-if="section === 'batch'" class="ledger-mono">{{ id }}</span>
          </div>
          <div v-if="section === 'blocks'" class="ledger-table-scroll">
            <table class="ledger-table">
              <thead>
                <tr>
                  <th>区块号</th>
                  <th>区块哈希</th>
                  <th>交易数 / 有效</th>
                  <th>首笔提案时间 · 北京</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="b in items" :key="b.blockNumber">
                  <td>
                    <RouterLink :to="ledgerLink('block', b.blockNumber)">
                      #{{ b.blockNumber }}
                    </RouterLink>
                  </td>
                  <td>
                    <code class="full-id">{{ b.blockHash }}</code>
                  </td>
                  <td>{{ b.txCount }} / {{ b.validCount }}</td>
                  <td class="time-cell">{{ ledgerTime(b.timestamp) }}</td>
                </tr>
                <tr v-if="!items.length">
                  <td colspan="4" class="ledger-empty">暂无已索引区块。</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div v-else-if="section === 'anchors'" class="explorer-anchor-grid">
            <RouterLink
              v-for="t in items"
              :key="t.txId"
              :to="ledgerLink('anchor', t.anchor.id)"
              class="explorer-anchor-card"
            >
              <div>
                <FlowIcon name="Layers" />
                <span class="ledger-status">epoch {{ t.anchor.epoch }}</span>
              </div>
              <h3 class="ledger-mono">{{ t.anchor.id }}</h3>
              <p>{{ t.anchor.count }} 个聚合对象 · {{ t.anchor.owner }}</p>
              <small>MERKLE ROOT</small>
              <code>{{ t.anchor.root }}</code>
              <footer>
                <span>{{ ledgerTime(t.timestamp) }}</span>
                <span>查看版本 →</span>
              </footer>
            </RouterLink>
            <p v-if="!items.length" class="ledger-empty">暂无有效锚定记录。</p>
          </div>
          <TransactionTable v-else :rows="items" />
          <div class="explorer-pagination">
            <span>仅统计已索引记录</span>
            <el-pagination
              :current-page="page"
              :page-size="20"
              :total="total"
              layout="prev, pager, next"
              @current-change="setFilter('page', $event)"
            />
          </div>
        </section>
        <template v-else-if="record && ['block', 'transaction', 'anchor'].includes(section)">
          <div class="explorer-backline">
            <RouterLink
              :to="
                '/blockchain-explorer/' +
                (section === 'block' ? 'blocks' : section === 'anchor' ? 'anchors' : 'transactions')
              "
            >
              ← 返回列表
            </RouterLink>
            <span
              v-if="section === 'transaction'"
              class="ledger-status"
              :class="{ invalid: !record.valid, unknown: record.validation === 'UNKNOWN' }"
            >
              {{ transactionStatus(record) }} · {{ record.validation }}
            </span>
            <span v-if="section === 'anchor'" class="ledger-status">
              当前索引版本 · epoch {{ record.anchor.epoch }}
            </span>
          </div>
          <section class="explorer-panel">
            <div class="explorer-panel-heading">
              <h2>
                {{
                  section === 'block'
                    ? '区块 #' + record.blockNumber
                    : section === 'anchor'
                      ? '聚合锚定'
                      : actionLabel(record.action, record.derived)
                }}
              </h2>
              <button class="explorer-text-button" @click="copyLink">
                复制记录链接
                <FlowIcon name="Copy" />
              </button>
            </div>
            <dl class="explorer-facts">
              <div v-for="field in detailFields" :key="field.label">
                <dt>{{ field.label }}</dt>
                <dd>
                  <RouterLink v-if="field.to" class="ledger-mono" :to="field.to">
                    {{ field.value }}
                  </RouterLink>
                  <span v-else :class="{ 'ledger-mono': field.mono }">
                    {{ field.value ?? '—' }}
                  </span>
                  <button
                    v-if="field.mono && field.value"
                    class="copy-value"
                    :aria-label="'复制' + field.label"
                    @click="copy(field.value)"
                  >
                    <FlowIcon name="Copy" />
                  </button>
                </dd>
              </div>
            </dl>
          </section>
          <section v-if="section === 'block'" class="explorer-panel explorer-section">
            <div class="explorer-panel-heading">
              <h2>
                区块内交易
                <small>{{ record.txCount }} 笔</small>
              </h2>
            </div>
            <TransactionTable :rows="record.transactions" />
            <p class="explorer-detail-note">
              时间来自交易提案。进入区块不意味着业务生效，请以有效性校验结果为准。
            </p>
          </section>
          <template v-if="section === 'transaction'">
            <div class="explorer-related">
              <RouterLink :to="ledgerLink('block', record.blockNumber)">
                <FlowIcon name="Box" />
                <span>
                  所属区块
                  <strong>#{{ record.blockNumber }}</strong>
                </span>
                →
              </RouterLink>
              <RouterLink v-if="record.batchId" :to="ledgerLink('batch', record.batchId)">
                <FlowIcon name="Sprout" />
                <span>
                  业务批次
                  <strong>{{ record.batchId }}</strong>
                </span>
                →
              </RouterLink>
              <RouterLink
                v-if="record.anchor && record.valid"
                :to="ledgerLink('anchor', record.anchor.id)"
              >
                <FlowIcon name="Layers" />
                <span>
                  锚定记录
                  <strong>{{ record.anchor.id }}</strong>
                </span>
                →
              </RouterLink>
            </div>
            <p class="explorer-detail-note">
              提交 MSP 是 Fabric
              提交证书所属组织；业务企业编号来自签名业务事件。此页面不公开个人身份、原始参数和读写集。
            </p>
          </template>
          <template v-if="section === 'anchor'">
            <div class="explorer-note">
              <FlowIcon name="Layers" />
              <p>
                存储 BID 聚合多份加密资料，与农产品业务批次不同。epoch
                递增表示锚定版本更新，不单独证明发生了属性撤销。
              </p>
              <RouterLink :to="{ path: '/blockchain-explorer/verify', query: { tx: record.txId } }">
                核验此版本 →
              </RouterLink>
            </div>
            <section class="explorer-panel">
              <div class="explorer-panel-heading">
                <h2>
                  锚定版本历史
                  <small>{{ total }} 个有效版本</small>
                </h2>
              </div>
              <div class="ledger-table-scroll">
                <table class="ledger-table">
                  <thead>
                    <tr>
                      <th>版本</th>
                      <th>业务操作</th>
                      <th>Merkle 根</th>
                      <th>对象数</th>
                      <th>链上凭证</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="t in items" :key="t.txId">
                      <td>
                        <strong>epoch {{ t.anchor.epoch }}</strong>
                      </td>
                      <td>
                        {{ actionLabel(t.action) }}
                        <small>{{ ledgerTime(t.timestamp) }}</small>
                      </td>
                      <td>
                        <code class="full-id">{{ t.anchor.root }}</code>
                      </td>
                      <td>{{ t.anchor.count }}</td>
                      <td>
                        <RouterLink :to="ledgerLink('transaction', t.txId)">查看交易 →</RouterLink>
                        <RouterLink
                          :to="{ path: '/blockchain-explorer/verify', query: { tx: t.txId } }"
                        >
                          核验此版本 →
                        </RouterLink>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <div class="explorer-pagination">
                <span>历史版本保留，按交易顺序倒序展示</span>
                <el-pagination
                  :current-page="page"
                  :page-size="20"
                  :total="total"
                  layout="prev, pager, next"
                  @current-change="setFilter('page', $event)"
                />
              </div>
            </section>
          </template>
        </template>
        <section v-else-if="section === 'verify'" class="explorer-verify-layout">
          <article class="explorer-panel explorer-proof-form">
            <span class="explorer-eyebrow">MERKLE INCLUSION PROOF</span>
            <h2>核验一份链上存证</h2>
            <p>
              提供锚定交易编号、16 个对象字段和 Merkle
              路径。字段顺序与发布时保持一致，可使用已获授权的证明数据。
            </p>
            <label for="proof-input">证明数据 · JSON</label>
            <textarea
              id="proof-input"
              v-model="proofText"
              spellcheck="false"
              placeholder='{"txId":"锚定交易编号","fields":[16 个字符串],"proof":[{"hash":"兄弟节点哈希","left":false}]}'
              @input="verification = null"
            />
            <div class="proof-form-actions">
              <label class="proof-import">
                导入 JSON 文件
                <input type="file" accept=".json,application/json" @change="importProof" />
              </label>
              <button class="explorer-primary" :disabled="verifying" @click="verify">
                {{ verifying ? '正在核验…' : '核验链上承诺' }} →
              </button>
            </div>
            <p v-if="proofError" class="proof-error" role="alert">{{ proofError }}</p>
          </article>
          <aside class="explorer-proof-guide">
            <span class="proof-guide-icon"><FlowIcon name="ShieldCheck" /></span>
            <h2>证明与承诺，逐项对应。</h2>
            <ol>
              <li>从真实账本读取指定锚定交易</li>
              <li>确认交易校验有效</li>
              <li>按既有算法重算叶子和 Merkle 路径</li>
              <li>比对存储 BID 与该版本根承诺</li>
            </ol>
            <p>
              核验不需要解密私钥。提交的数据仅用于本次计算，不写入业务数据库。请勿提供解密密钥或文件明文。
            </p>
            <p>本项核验不校验文件正文或发布者签名，不判断业务真实性与当前访问权限。</p>
          </aside>
          <article
            v-if="verification"
            class="explorer-proof-result explorer-panel"
            :class="{ mismatch: !verification.matched }"
            role="status"
          >
            <FlowIcon :name="verification.matched ? 'ShieldCheck' : 'Alert'" />
            <div>
              <span class="explorer-eyebrow">VERIFICATION RESULT</span>
              <h2>{{ verification.matched ? '证明与链上根承诺一致' : '证明与指定版本不匹配' }}</h2>
              <p>{{ verification.scope }}</p>
              <dl>
                <dt>计算得到的根</dt>
                <dd class="ledger-mono">{{ verification.computedRoot }}</dd>
                <dt>指定链上版本</dt>
                <dd>{{ verification.anchor.id }} · epoch {{ verification.anchor.epoch }}</dd>
              </dl>
              <RouterLink :to="ledgerLink('transaction', verification.txId)">
                查看核验依据 →
              </RouterLink>
            </div>
          </article>
        </section>
      </div>
      <footer class="explorer-footer">
        <span>AegisHarvest · 农产品可信供应链</span>
        <span>Fabric 联盟链公开查询窗口 · 资料内容按授权访问</span>
      </footer>
    </main>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import * as api from '@/api/explorer'
import FlowIcon from '@/components/FlowIcon.vue'
import TransactionTable from './TransactionTable.vue'
import ConsensusPanel from './ConsensusPanel.vue'
import {
  actionLabel,
  categories,
  categoryLabel,
  ledgerLink,
  ledgerTime,
  transactionStatus
} from '@/utils/explorer'
import './explorer.scss'
const route = useRoute(),
  router = useRouter()
const summary = ref({}),
  loading = ref(false),
  error = ref(''),
  query = ref(''),
  searching = ref(false)
const consensus = ref(null)
const items = ref([]),
  total = ref(0),
  record = ref(null),
  blockRows = ref([]),
  transactionRows = ref([])
const proofText = ref(''),
  proofError = ref(''),
  verification = ref(null),
  verifying = ref(false)
const section = computed(() => route.params.section || 'overview'),
  id = computed(() => route.params.id || '')
const page = computed(() => Math.max(1, Number(route.query.page) || 1))
const tabs = [
  { id: 'overview', label: '账本总览', icon: 'Grid' },
  { id: 'blocks', label: '区块', icon: 'Box' },
  { id: 'transactions', label: '业务交易', icon: 'Activity' },
  { id: 'anchors', label: '资料锚定', icon: 'Layers' },
  { id: 'consensus', label: '共识网络', icon: 'ShieldCheck' },
  { id: 'verify', label: '存证核验', icon: 'ShieldCheck' }
]
const activeTab = computed(
  () =>
    ({ block: 'blocks', transaction: 'transactions', batch: 'transactions', anchor: 'anchors' })[
      section.value
    ] || section.value
)
const heading = computed(
  () =>
    ({
      overview: '每一笔记录，都有链上依据。',
      consensus: '让共识的每一环，都有依据。',
      blocks: '区块记录',
      block: '区块详情',
      transactions: '业务交易',
      transaction: '交易详情',
      anchors: '资料锚定',
      anchor: '锚定详情',
      verify: '存证核验',
      batch: '批次链上记录'
    })[section.value] || '链上记录'
)
const description = computed(
  () =>
    ({
      overview: '连接原料供应、质量检验、生产加工、物流运输与销售接收，让可信流转清晰可见。',
      consensus: '从已提交的通道配置、认证节点观测与区块证书，了解当前排序网络如何达成一致。',
      blocks: '沿区块顺序查看账本记录，核对哈希关联与交易有效性。',
      transactions: '按业务环节检索真实交易，将供应链操作与链上凭证对应。',
      anchors: '查询聚合锚定的根承诺、清单 CID 与版本演进。',
      verify: '以真实账本为依据，确认对象证明是否属于指定的历史锚定版本。'
    })[section.value] || '核对链上事实、业务关联与存证版本。'
)
const metrics = computed(() => [
  { label: '区块高度', value: summary.value.height, note: '区块总数 · 编号从 0 开始' },
  { label: '链上交易', value: summary.value.totalTransactions, note: '已索引范围内的全部交易' },
  {
    label: '有效交易',
    value: summary.value.validTransactions,
    note: `${summary.value.invalidTransactions ?? 0} 笔无效 · ${summary.value.unknownTransactions ?? 0} 笔状态未知`
  },
  {
    label: '锚定版本',
    value: summary.value.anchorVersions,
    note: '有效发布与更新记录，包含历史版本'
  }
])
const detailFields = computed(() => {
  const r = record.value
  if (!r) return []
  const f = (label, value, mono = false, to = '') => ({ label, value, mono, to })
  if (section.value === 'block')
    return [
      f('区块号', '#' + r.blockNumber),
      f('区块哈希', r.blockHash, true),
      f('前一区块哈希', r.previousHash || '创世区块，无前一区块', true),
      f('交易数据哈希', r.dataHash, true),
      f('交易数量', `${r.txCount} 笔，其中 ${r.validCount} 笔有效`),
      f('首笔交易提案时间', ledgerTime(r.timestamp))
    ]
  if (section.value === 'anchor') {
    const a = r.anchor
    return [
      f('存储 BID', a.id, true),
      f('所属企业', a.owner, true),
      f('当前 epoch', a.epoch),
      f('聚合对象数', a.count),
      f('Merkle 根', a.root, true),
      f('清单 CID', a.manifestCID, true),
      f('属性版本摘要', a.versionDigest, true),
      f('最新有效交易', r.txId, true, ledgerLink('transaction', r.txId)),
      f('交易提案时间', ledgerTime(r.timestamp))
    ]
  }
  return [
    f('交易编号', r.txId, true),
    f('交易信封 SHA-256', r.txHash, true),
    f('所属区块', '#' + r.blockNumber, true, ledgerLink('block', r.blockNumber)),
    f('区块内位置', r.index),
    f('业务操作', actionLabel(r.action, r.derived) + ' · ' + r.action),
    f('业务环节', categoryLabel(r.category)),
    f('业务企业编号', r.organization, true),
    f('业务批次', r.batchId, true, r.batchId ? ledgerLink('batch', r.batchId) : ''),
    f('业务事件编号', r.eventId, true),
    f('提交 MSP', r.submitterMSP),
    f('背书 MSP', r.endorserMSPs?.join('、')),
    f('通道 / 链码', r.channel + ' / ' + (r.chaincode || '系统交易')),
    f('链码方法', r.function),
    f('Fabric 交易类型', r.type),
    f('交易提案时间', ledgerTime(r.timestamp)),
    ...(r.anchor
      ? [
          f('本次锚定版本', 'epoch ' + r.anchor.epoch),
          f('本次 Merkle 根', r.anchor.root, true),
          f('本次清单 CID', r.anchor.manifestCID, true),
          f('本次版本摘要', r.anchor.versionDigest, true)
        ]
      : [])
  ]
})
let generation = 0
async function refresh() {
  const current = ++generation
  loading.value = true
  error.value = ''
  record.value = null
  items.value = []
  total.value = 0
  const s = section.value,
    entity = id.value,
    params = {
      page: page.value,
      size: 20,
      category: route.query.category || '',
      status: route.query.status || ''
    }
  try {
    const sum = await api.summary()
    if (current !== generation) return
    summary.value = sum.data
    let result
    if (s === 'overview') {
      const [blocks, txs, network] = await Promise.all([
        api.blocks({ size: 6 }),
        api.transactions({ size: 8 }),
        api.consensus().catch(() => ({ data: null }))
      ])
      if (current !== generation) return
      blockRows.value = blocks.data.items
      transactionRows.value = txs.data.items
      consensus.value = network.data
    } else if (s === 'consensus') {
      const network = await api.consensus()
      if (current === generation) consensus.value = network.data
    } else if (s === 'blocks') result = (await api.blocks(params)).data
    else if (s === 'transactions' || s === 'batch')
      result = (await api.transactions({ ...params, batch: s === 'batch' ? entity : '' })).data
    else if (s === 'anchors') result = (await api.anchors(params)).data
    else if (s === 'block' || s === 'transaction') {
      const r = await api[s](entity)
      if (current === generation) record.value = r.data
    } else if (s === 'anchor') {
      const r = await api.anchor(entity, params)
      if (current === generation) {
        record.value = r.data.latest
        result = r.data.versions
      }
    }
    if (current === generation && result) {
      items.value = result.items
      total.value = result.total
    }
  } catch (e) {
    if (current === generation)
      error.value = e.response?.data?.message || e.message || '账本查询失败'
  } finally {
    if (current === generation) loading.value = false
  }
}
function setFilter(key, value) {
  const q = { ...route.query, [key]: value }
  if (key !== 'page') delete q.page
  if (!value) delete q[key]
  router.push({ path: route.path, query: q })
}
async function search() {
  if (!query.value.trim()) return
  searching.value = true
  try {
    const { data } = await api.search(query.value.trim())
    if (data.kind === 'batch') await router.push(ledgerLink('batch', data.batchId))
    else
      await router.push(
        ledgerLink(
          data.kind,
          data.kind === 'block'
            ? data.record.blockNumber
            : data.kind === 'anchor'
              ? data.record.anchor.id
              : data.record.txId
        )
      )
  } catch (e) {
    error.value = e.response?.data?.message || e.message
  } finally {
    searching.value = false
  }
}
async function copy(value) {
  try {
    await navigator.clipboard.writeText(String(value))
    ElMessage.success('已复制')
  } catch {
    ElMessage.warning('复制失败，请手动选择文本')
  }
}
const copyLink = () => copy(window.location.href)
async function importProof(event) {
  const file = event.target.files?.[0]
  if (!file) return
  proofError.value = ''
  verification.value = null
  if (file.size > 80 * 1024) {
    proofError.value = '证明文件不能超过 80 KB'
    return
  }
  try {
    proofText.value = await file.text()
  } catch {
    proofError.value = '无法读取证明文件'
  } finally {
    event.target.value = ''
  }
}
async function verify() {
  proofError.value = ''
  verification.value = null
  verifying.value = true
  try {
    const input = JSON.parse(proofText.value)
    verification.value = (
      await api.verify({ txId: input.txId, fields: input.fields, proof: input.proof })
    ).data
  } catch (e) {
    proofError.value =
      e instanceof SyntaxError
        ? '请输入有效的 JSON 证明数据'
        : e.response?.data?.message || e.message
  } finally {
    verifying.value = false
  }
}
watch(
  () => route.fullPath,
  () => {
    if (section.value === 'verify' && route.query.tx) {
      proofText.value = JSON.stringify({ txId: route.query.tx, fields: [], proof: [] }, null, 2)
      verification.value = null
    }
    refresh()
  },
  { immediate: true }
)
const timer = setInterval(async () => {
  if (document.hidden || loading.value) return
  try {
    summary.value = (await api.summary()).data
    if (section.value === 'consensus' || section.value === 'overview')
      consensus.value = (await api.consensus()).data
  } catch {
    /* Manual refresh displays query errors. */
  }
}, 15000)
onBeforeUnmount(() => {
  generation++
  clearInterval(timer)
})
</script>
