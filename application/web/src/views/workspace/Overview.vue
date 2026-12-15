<template>
  <section>
    <div class="metric-grid">
      <article v-for="item in metrics" :key="item.label" class="metric-card">
        <div class="metric-top">
          <span>{{ item.label }}</span>
          <FlowIcon :name="item.icon" />
        </div>
        <strong>{{ item.value }}</strong>
        <small>{{ item.hint }}</small>
      </article>
    </div>
    <section class="panel flow-overview">
      <div class="panel-header">
        <div>
          <h2>供应链业务全景</h2>
          <p>以批次为线索，连接从来源到销售的每一次确认</p>
        </div>
        <span class="badge">五个业务环节</span>
      </div>
      <div class="stage-overview-grid">
        <button v-for="(stage, i) in stages" :key="stage.id" @click="navigate(stage.id)">
          <span class="stage-icon"><FlowIcon :name="stage.icon" /></span>
          <span class="stage-label">{{ stage.name }}</span>
          <span class="stage-description">{{ stage.description }}</span>
          <span class="stage-number">
            {{ counts[i] }}
            <small>{{ countLabels[i] }}</small>
          </span>
          <span class="stage-open">
            查看业务
            <FlowIcon name="Chevron" />
          </span>
        </button>
      </div>
    </section>
    <div class="split-grid section-space">
      <section class="panel">
        <div class="panel-header">
          <div>
            <h2>我的待办</h2>
            <p>依据企业角色与批次状态分配办理事项</p>
          </div>
          <span class="badge warning" v-if="todos.length">{{ todos.length }} 项待办</span>
        </div>
        <div class="task-list">
          <div v-for="task in todos.slice(0, 5)" :key="task.batch.id" class="task-row">
            <span class="task-icon"><FlowIcon :name="task.icon" /></span>
            <div class="task-copy">
              <strong>{{ task.batch.title }}</strong>
              <small>{{ task.description }} · {{ shortId(task.batch.id) }}</small>
            </div>
            <el-button
              type="primary"
              plain
              size="small"
              :disabled="!ready"
              @click="$emit('perform', task.batch, task.action)"
            >
              {{ actions[task.action] }}
            </el-button>
          </div>
          <div class="empty-note" v-if="!todos.length">
            <FlowIcon name="Check" />
            <p>
              {{
                state.me.admin
                  ? '平台账号负责企业准入与运行监督，业务由参与企业签名办理。'
                  : state.eligible
                    ? '当前没有需要你确认的流转任务'
                    : '完成企业入驻或成员审批后，即可办理协作任务。'
              }}
            </p>
            <el-button
              v-if="!state.eligible && !state.me.admin"
              type="primary"
              plain
              @click="navigate('enterprises')"
            >
              办理企业入驻
            </el-button>
          </div>
        </div>
        <div class="panel-footer">
          <span>仅展示当前可由你办理的操作</span>
          <button class="text-link" @click="navigate(roleStage)">进入业务列表</button>
        </div>
      </section>
      <section class="panel">
        <div class="panel-header">
          <div>
            <h2>{{ state.me.admin ? '协作管理' : '需要关注' }}</h2>
            <p>
              {{ state.me.admin ? '组织准入与业务异常一处处理' : '关注异常、共享申请与身份状态' }}
            </p>
          </div>
        </div>
        <div class="attention-list">
          <button v-if="state.me.admin" @click="navigate('enterprises')">
            <span class="attention-icon amber"><FlowIcon name="Users" /></span>
            <span>
              <strong>企业入驻审核</strong>
              <small>核验资质，开通业务身份</small>
            </span>
            <b>{{ pendingOrganizations }}</b>
            <FlowIcon name="Chevron" />
          </button>
          <button @click="navigate('cases')">
            <span class="attention-icon red"><FlowIcon name="Alert" /></span>
            <span>
              <strong>待复核异常</strong>
              <small>冷链越界与质量反馈</small>
            </span>
            <b>{{ openCases }}</b>
            <FlowIcon name="Chevron" />
          </button>
          <button @click="navigate('documents')">
            <span class="attention-icon"><FlowIcon name="File" /></span>
            <span>
              <strong>资料访问申请</strong>
              <small>按用途审核共享范围</small>
            </span>
            <b>{{ pendingShares }}</b>
            <FlowIcon name="Chevron" />
          </button>
          <button @click="navigate('identity')">
            <span class="attention-icon"><FlowIcon name="Key" /></span>
            <span>
              <strong>签名身份</strong>
              <small>{{ ready ? '已解锁，可签名办理业务' : '等待解锁或身份恢复' }}</small>
            </span>
            <FlowIcon name="Chevron" />
          </button>
        </div>
      </section>
    </div>
    <section class="panel section-space">
      <div class="panel-header">
        <div>
          <h2>最近流转动态</h2>
          <p>最近发生业务确认的关联批次</p>
        </div>
        <button class="text-link" @click="navigate('records')">检索全部记录</button>
      </div>
      <el-table :data="recent" empty-text="暂无流转记录">
        <el-table-column label="产品批次" min-width="210">
          <template #default="{ row }">
            <button class="text-link data-title" @click="$emit('open', row)">
              {{ row.title }}
            </button>
            <p class="data-sub mono">{{ row.id }}</p>
          </template>
        </el-table-column>
        <el-table-column label="当前状态" width="150">
          <template #default="{ row }">
            <el-tag :type="stateTone(row.status)">{{ statuses[row.status] }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="最近操作" min-width="160">
          <template #default="{ row }">
            {{ actions[row.events?.at(-1)?.action] || '登记批次' }}
          </template>
        </el-table-column>
        <el-table-column label="确认时间" min-width="185">
          <template #default="{ row }">
            <span class="muted">{{ timeLabel(row.events?.at(-1)?.time) }}</span>
          </template>
        </el-table-column>
        <el-table-column width="90">
          <template #default="{ row }">
            <el-button link type="primary" @click="$emit('open', row)">查看</el-button>
          </template>
        </el-table-column>
      </el-table>
    </section>
  </section>
</template>
<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import FlowIcon from '@/components/FlowIcon.vue'
import {
  stages,
  actions,
  statuses,
  stateTone,
  shortId,
  timeLabel,
  businessActions,
  normalStatus
} from '@/utils/business'
const props = defineProps({ state: Object, ready: Boolean }),
  emit = defineEmits(['perform', 'open']),
  router = useRouter()
const ownOrg = computed(() => props.state.organizations.find((o) => o.id === props.state.me.org))
const navigate = (id) => router.push('/workspace/' + id)
const roleStage = computed(() =>
  props.state.me.admin
    ? 'enterprises'
    : stages.find((s) => s.role === ownOrg.value?.kind)?.id || 'supply'
)
const todos = computed(() =>
  props.state.batches.flatMap((batch) => {
    const action = businessActions(batch, props.state.me, ownOrg.value, props.state.eligible)[0]
    return action
      ? [
          {
            batch,
            action,
            icon: stages.find((s) => s.role === ownOrg.value.kind)?.icon,
            description: statuses[batch.status]
          }
        ]
      : []
  })
)
const openCases = computed(() => props.state.cases.filter((c) => c.status === 'open').length)
const pendingOrganizations = computed(
  () => props.state.organizations.filter((o) => o.status === 'pending').length
)
const pendingShares = computed(
  () =>
    props.state.shares.filter(
      (r) =>
        r.status === 'pending' &&
        (props.state.me.admin ||
          props.state.documents.find((d) => d.id === r.documentId)?.org === props.state.me.org)
    ).length
)
const metrics = computed(() => [
  {
    label: props.state.me.admin ? '平台批次' : '参与批次',
    value: props.state.batches.length,
    icon: 'Layers',
    hint: props.state.me.admin ? '平台可见的业务批次' : '与你的企业关联的业务批次'
  },
  {
    label: props.state.me.admin ? '待审核企业' : '待办理任务',
    value: props.state.me.admin ? pendingOrganizations.value : todos.value.length,
    icon: 'Clock',
    hint: props.state.me.admin ? '等待平台核验资质的企业' : '当前可由你确认的环节'
  },
  {
    label: '已存证资料',
    value: props.state.documents.filter((d) => d.state === 'anchored').length,
    icon: 'ShieldCheck',
    hint: '已完成加密存储与链上存证'
  },
  { label: '待复核异常', value: openCases.value, icon: 'Alert', hint: '尚未完成签名复核的问题' }
])
const counts = computed(() => [
  props.state.batches.filter((b) => !b.parents?.length).length,
  props.state.batches.filter((b) => ['pending_inspection', 'inspection_failed'].includes(b.status))
    .length,
  props.state.batches.filter((b) => b.status === 'inspection_passed').length,
  props.state.batches.filter((b) => normalStatus(b) === 'in_transit').length,
  props.state.batches.filter((b) => ['received', 'on_sale'].includes(b.status)).length
])
const countLabels = ['原料批次', '待检批次', '待加工', '运输批次', '已接收']
const recent = computed(() =>
  [...props.state.batches]
    .sort((a, b) => new Date(b.events?.at(-1)?.time || 0) - new Date(a.events?.at(-1)?.time || 0))
    .slice(0, 5)
)
void emit
</script>
<style scoped>
.stage-overview-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  padding: 24px;
  gap: 14px;
}
.stage-overview-grid button {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  background: #f8fbf8;
  border: 1px solid #e3ece5;
  border-radius: 10px;
  padding: 20px;
  cursor: pointer;
  text-align: left;
  transition:
    transform 0.15s,
    border-color 0.15s;
}
.stage-overview-grid button:hover {
  transform: translateY(-3px);
  border-color: #80b091;
}
.stage-icon {
  width: 38px;
  height: 38px;
  display: grid;
  place-items: center;
  color: #448363;
  margin-bottom: 14px;
  background: #eaf3eb;
  border-radius: 9px;
}
.stage-icon svg {
  width: 21px;
  height: 21px;
}
.stage-label {
  font-weight: 600;
  font-size: 15px;
  color: #335d43;
}
.stage-description {
  font-size: 11px;
  color: #8da291;
  margin: 8px 0 20px;
  line-height: 1.7;
}
.stage-number {
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.7px;
  color: #2b513a;
}
.stage-number small {
  font-size: 11px;
  font-weight: 400;
  margin-left: 4px;
  color: #8b9e8e;
  letter-spacing: 0;
}
.stage-open {
  font-size: 11px;
  color: #769982;
  display: flex;
  align-items: center;
  gap: 5px;
  margin-top: 16px;
}
.stage-open svg {
  width: 11px;
  height: 11px;
}
.task-list {
  padding: 7px 24px;
}
.task-row {
  display: flex;
  align-items: center;
  gap: 13px;
  padding: 19px 0;
  border-bottom: 1px solid #eff3ef;
}
.task-row:last-child {
  border: 0;
}
.task-icon {
  width: 37px;
  height: 37px;
  display: grid;
  place-items: center;
  border-radius: 8px;
  background: #f0f5ee;
  color: #679175;
  flex-shrink: 0;
}
.task-icon svg {
  height: 19px;
  width: 19px;
}
.task-copy {
  flex: 1;
  min-width: 0;
}
.task-copy strong {
  font-size: 14px;
  font-weight: 550;
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.task-copy small {
  display: block;
  font-size: 12px;
  color: #8b9b8e;
  margin-top: 6px;
}
.empty-note svg {
  width: 32px;
  height: 32px;
  margin-bottom: 8px;
  color: #8aaf95;
}
.empty-note p {
  margin-bottom: 14px;
  font-size: 14px;
}
.attention-list {
  padding: 14px 24px 16px;
}
.attention-list button {
  width: 100%;
  display: flex;
  align-items: center;
  text-align: left;
  gap: 12px;
  border: 0;
  border-bottom: 1px solid #edf2ec;
  background: white;
  padding: 16px 0;
  cursor: pointer;
  color: #4b6551;
}
.attention-list button:last-child {
  border: 0;
}
.attention-icon {
  width: 35px;
  height: 35px;
  display: grid;
  place-items: center;
  background: #edf4ef;
  border-radius: 8px;
  color: #6d9377;
}
.attention-icon.amber {
  color: #bd8e40;
  background: #fcf5e8;
}
.attention-icon.red {
  color: #bf8171;
  background: #faf0ed;
}
.attention-icon svg {
  width: 18px;
  height: 18px;
}
.attention-list button > span:nth-child(2) {
  flex: 1;
}
.attention-list strong {
  display: block;
  font-weight: 500;
  font-size: 13px;
}
.attention-list small {
  display: block;
  color: #9ba99c;
  margin-top: 5px;
  font-size: 11px;
}
.attention-list b {
  font-size: 18px;
  font-weight: 550;
}
.attention-list button > svg {
  width: 14px;
  height: 14px;
  color: #c0cdc0;
}
@media (max-width: 1100px) {
  .stage-overview-grid {
    padding: 20px;
    gap: 8px;
  }
  .stage-overview-grid button {
    padding: 15px;
  }
  .stage-description {
    min-height: 36px;
  }
}
@media (max-width: 760px) {
  .stage-overview-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    padding: 16px;
    gap: 10px;
  }
  .stage-overview-grid button:last-child {
    grid-column: 1/-1;
    display: grid;
    grid-template-columns: 42px 1fr auto;
    gap: 6px 12px;
    align-items: center;
  }
  .stage-overview-grid button:last-child .stage-icon {
    grid-row: 1/3;
    margin: 0;
  }
  .stage-overview-grid button:last-child .stage-description {
    margin: 0;
    min-height: 0;
    grid-column: 2;
  }
  .stage-overview-grid button:last-child .stage-number {
    grid-row: 1/3;
    grid-column: 3;
  }
  .stage-overview-grid button:last-child .stage-open {
    display: none;
  }
  .stage-description {
    font-size: 12px;
    margin-bottom: 10px;
    min-height: 0;
  }
  .stage-open {
    margin-top: 10px;
  }
  .stage-overview-grid button:not(:last-child) .stage-icon {
    margin-bottom: 10px;
  }
  .task-list {
    padding: 4px 16px;
  }
  .task-row {
    gap: 10px;
  }
  .task-row .el-button {
    padding: 6px 10px;
  }
  .attention-list {
    padding: 10px 16px;
  }
  .stage-number small {
    font-size: 12px;
  }
}
</style>
