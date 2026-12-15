<template>
  <div v-if="data?.config" class="consensus-panel">
    <section class="consensus-intro explorer-panel">
      <div>
        <span class="explorer-eyebrow">ORDERING CONSENSUS</span>
        <h2>MP-PBFT</h2>
        <p>
          <span v-if="snapshot" class="consensus-live-dot" />
          配置模式：{{ config.state === 'STATE_NORMAL' ? '正常' : '维护' }}
          <span class="ledger-muted">· {{ config.channel }}</span>
        </p>
      </div>
      <div class="consensus-config-note">
        <span>已提交的通道配置</span>
        <RouterLink :to="ledgerLink('block', config.configBlock)">
          区块 #{{ config.configBlock }} ↗
        </RouterLink>
        <small>配置来自真实账本，节点观测独立刷新。</small>
      </div>
    </section>

    <section class="explorer-metrics consensus-metrics">
      <article>
        <span>排序节点</span>
        <strong>{{ config.members.length }}</strong>
        <small>{{ observation.online ?? 0 }} 个节点可观测</small>
      </article>
      <article>
        <span>共识分组</span>
        <strong>{{ config.groups?.length ?? '—' }}</strong>
        <small>当前 epoch {{ config.epoch ?? '—' }} · 固定分组</small>
      </article>
      <article>
        <span>全局提交门槛</span>
        <strong>
          {{ config.quorum }}
          <i>/ {{ config.members.length }}</i>
        </strong>
        <small>按不同节点身份计票</small>
      </article>
      <article>
        <span>拜占庭故障预算</span>
        <strong>{{ config.faults }}</strong>
        <small>不改变全局提交门槛</small>
      </article>
    </section>

    <section v-if="native" class="consensus-mechanisms">
      <article>
        <span>01 · REPUTATION</span>
        <h3>多维信誉评分</h3>
        <p>历史提交、共识参与、诚实记录与交易处理，以已认证证据更新。缺席不直接记为作恶。</p>
        <small>
          工程权重 {{ weights.history }} / {{ weights.participation }} / {{ weights.honesty }} /
          {{ weights.transactions }}
        </small>
      </article>
      <article>
        <span>02 · ELECTION</span>
        <h3>信誉加权概率选举</h3>
        <p>使用任期冻结的信誉快照计算选举权重；异常时通过带准备证明的换主继续共识。</p>
        <small>
          组长 {{ config.groupInterval }} 个区块 · 主节点 {{ config.primaryInterval }} 个区块
        </small>
      </article>
      <article>
        <span>03 · GROUP CONSENSUS</span>
        <h3>节点分组共识</h3>
        <p>
          组内汇聚、组间交换，全局达到
          {{ config.quorum }} 票才提交；组长故障时可直接传播签名票恢复。
        </p>
        <small>组内证书不代替全局证书</small>
      </article>
    </section>

    <section v-if="native" class="explorer-section">
      <div class="explorer-section-title">
        <div>
          <span class="explorer-eyebrow">LIVE CONSENSUS</span>
          <h2>分组与当前角色</h2>
        </div>
        <span class="ledger-muted">{{ observation.agreeing?.length ?? 0 }} 个认证节点状态一致</span>
      </div>
      <p v-if="observation.message" class="consensus-observation-note">{{ observation.message }}</p>
      <div v-if="snapshot" class="consensus-round">
        <span>
          下一共识区块
          <b>#{{ snapshot.election.sequence }}</b>
        </span>
        <span>
          视图
          <b>{{ snapshot.view }}</b>
        </span>
        <span>
          主节点
          <b>N{{ snapshot.election.primary }}</b>
        </span>
        <span class="ledger-muted">{{ ledgerTime(data.checkedAt) }}</span>
      </div>
      <div class="consensus-groups">
        <article
          v-for="(group, index) in groups"
          :key="index"
          class="explorer-panel consensus-group"
        >
          <header>
            <span>GROUP {{ String(index + 1).padStart(2, '0') }}</span>
            <small>{{ group.length }} 个节点</small>
          </header>
          <div
            v-for="id in group"
            :key="id"
            class="consensus-node"
            :class="{ primary: snapshot?.election.primary === id }"
          >
            <span class="consensus-node-id">
              <i :class="{ online: node(id)?.online }" />
              N{{ id }}
            </span>
            <span class="consensus-node-role">{{ role(id, index) }}</span>
            <span class="consensus-node-score">
              {{ score(id)?.score ?? '—' }}
              <small>信誉</small>
            </span>
          </div>
        </article>
      </div>
      <p class="consensus-observation-note">
        主节点按其任期起点的组长集合选出；组长中途轮换不会强制结束主节点任期。分组在当前 epoch
        内固定。
      </p>
    </section>

    <section v-if="data.proof" class="explorer-panel consensus-proof">
      <div class="consensus-proof-icon"><FlowIcon name="ShieldCheck" /></div>
      <div class="consensus-proof-body">
        <span class="explorer-eyebrow">VERIFIED ORDERING EVIDENCE</span>
        <h3>{{ data.proof.verified ? '最新已提交区块证书已核验' : '共识证书待核验' }}</h3>
        <p>区块数据承诺、节点身份签名与 BLS 门限证书使用同一份账本数据独立核验。</p>
        <div class="consensus-proof-facts">
          <RouterLink :to="ledgerLink('block', data.proof.number)">
            区块 #{{ data.proof.number }} ↗
          </RouterLink>
          <span>{{ data.proof.voters.length }} 个有效节点签名</span>
          <span>{{ data.proof.blsBytes }} 字节 BLS 聚合签名</span>
        </div>
        <code class="consensus-hash">{{ data.proof.hash }}</code>
      </div>
    </section>

    <section v-if="snapshot" class="explorer-section explorer-panel">
      <div class="explorer-panel-heading">
        <h2>
          节点信誉
          <small>CERTIFIED PARTICIPATION</small>
        </h2>
        <span class="ledger-muted">
          初始 {{ data.scoring?.initial }} · 上限 {{ data.scoring?.maximum }}
        </span>
      </div>
      <div class="ledger-table-scroll">
        <table class="ledger-table consensus-score-table">
          <thead>
            <tr>
              <th>节点</th>
              <th>累计信誉</th>
              <th>历史提交</th>
              <th>共识参与</th>
              <th>诚实记录</th>
              <th>交易处理</th>
              <th>任期选举权重</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in snapshot.scores" :key="row.id">
              <td>N{{ row.id }}</td>
              <td>
                <b>{{ row.score }}</b>
              </td>
              <td>{{ dimension(row.id, 'history') }}</td>
              <td>{{ dimension(row.id, 'participation') }}</td>
              <td>{{ dimension(row.id, 'honesty') }}</td>
              <td>{{ dimension(row.id, 'transactions') }}</td>
              <td>{{ snapshot.electionWeights?.[row.id] ?? '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="consensus-table-note">
        维度值为
        0–100，反映证书可确认的参与情况。任期选举权重来自冻结快照，不等同于当前累计信誉或完整在线率。
      </p>
    </section>
  </div>
  <p v-else class="ledger-empty">正在读取通道共识配置。</p>
</template>

<script setup>
import { computed } from 'vue'
import FlowIcon from '@/components/FlowIcon.vue'
import { ledgerLink, ledgerTime } from '@/utils/explorer'
const props = defineProps({ data: { type: Object, default: null } })
const config = computed(() => props.data?.config || {})
const native = computed(() => config.value.type === 'mpbft')
const observation = computed(() => props.data?.observation || {})
const snapshot = computed(() => observation.value.snapshot)
const groups = computed(() => snapshot.value?.election.groups || config.value.groups || [])
const weights = computed(() => props.data?.scoring?.weights || {})
const score = (id) => snapshot.value?.scores.find((row) => row.id === id)
const node = (id) => observation.value.nodes?.find((row) => row.id === id)
const dimension = (id, key) => snapshot.value?.dimensions?.[id]?.[key] ?? '—'
function role(id, group) {
  if (snapshot.value?.election.primary === id) return '主节点'
  if (snapshot.value?.election.leaders[group] === id) return '组长'
  return snapshot.value ? '组成员' : '等待观测'
}
</script>
