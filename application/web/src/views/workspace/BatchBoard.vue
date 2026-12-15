<template>
  <section class="panel">
    <div class="filter-bar">
      <el-input v-model="query" placeholder="搜索产品名称、产地或批次号" clearable>
        <template #prefix><FlowIcon name="Search" style="width: 16px; height: 16px" /></template>
      </el-input>
      <el-select v-model="status" placeholder="全部状态" clearable>
        <el-option
          v-for="(label, value) in statuses"
          :key="value"
          :label="value === 'on_sale' ? label + '（历史记录）' : label"
          :value="value"
        />
      </el-select>
      <el-checkbox v-model="onlyMine">只看我的待办</el-checkbox>
      <span class="filter-count">共 {{ filtered.length }} 个批次</span>
    </div>
    <el-table :data="paged" row-key="id" empty-text="暂无符合条件的关联批次">
      <el-table-column label="产品批次" min-width="240">
        <template #default="{ row }">
          <button class="text-link data-title" @click="$emit('open', row)">{{ row.title }}</button>
          <p class="data-sub mono">{{ row.id }}</p>
          <span class="data-sub">
            {{ row.origin || '产地未填写' }} ·
            {{ row.parents?.length ? '加工产品批次' : '原料批次' }}
          </span>
        </template>
      </el-table-column>
      <el-table-column label="数量" min-width="155">
        <template #default="{ row }">
          <div class="data-title">
            {{ row.quantity }}
            <span class="muted">{{ row.unit }}</span>
          </div>
          <p class="data-sub">可用 {{ row.availableQuantity ?? row.quantity }} {{ row.unit }}</p>
        </template>
      </el-table-column>
      <el-table-column label="流转进度" min-width="190">
        <template #default="{ row }">
          <div style="max-width: 170px"><BusinessSteps :batch="row" compact /></div>
          <p class="data-sub">{{ stageNames[stageIndex(row)] }}</p>
        </template>
      </el-table-column>
      <el-table-column label="业务状态" min-width="145">
        <template #default="{ row }">
          <el-tag :type="stateTone(row.status)">{{ statuses[row.status] || row.status }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="业务办理" min-width="235">
        <template #default="{ row }">
          <div class="actions">
            <el-button
              v-for="a in available(row)"
              :key="a"
              :disabled="!ready || busy"
              :type="a.includes('fail') ? 'danger' : 'primary'"
              :plain="a.includes('fail')"
              size="small"
              @click="$emit('perform', row, a)"
            >
              {{ actions[a] }}
            </el-button>
            <el-button
              v-if="row.status === 'frozen'"
              type="warning"
              plain
              size="small"
              @click="$emit('cases', row)"
            >
              查看异常
            </el-button>
            <el-button link type="primary" @click="$emit('open', row)">详情</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>
    <div class="panel-footer">
      <span>业务凭证与确认记录共同组成批次溯源档案</span>
      <el-pagination
        v-model:current-page="page"
        :total="filtered.length"
        :page-size="10"
        layout="prev,pager,next"
      />
    </div>
  </section>
</template>
<script setup>
import { computed, ref, watch } from 'vue'
import FlowIcon from '@/components/FlowIcon.vue'
import BusinessSteps from '@/components/BusinessSteps.vue'
import {
  stages,
  statuses,
  actions,
  stateTone,
  stageIndex,
  businessActions,
  normalStatus
} from '@/utils/business'
const props = defineProps({ state: Object, section: String, ready: Boolean, busy: Boolean }),
  query = ref(''),
  status = ref(''),
  page = ref(1),
  onlyMine = ref(false)
defineEmits(['open', 'perform', 'cases'])
const stageNames = stages.map((s) => s.name),
  ownOrg = computed(() => props.state.organizations.find((o) => o.id === props.state.me.org))
const available = (b) => businessActions(b, props.state.me, ownOrg.value, props.state.eligible)
const filtered = computed(() =>
  props.state.batches
    .filter((b) => {
      const s = normalStatus(b),
        q = query.value.trim().toLowerCase()
      if (props.section === 'supply' && b.parents?.length) return false
      if (
        props.section === 'logistics' &&
        !['processed', 'in_transit', 'received', 'on_sale'].includes(s)
      )
        return false
      if (props.section === 'sales' && !['in_transit', 'received', 'on_sale'].includes(s))
        return false
      if (status.value && b.status !== status.value) return false
      if (onlyMine.value && !available(b).length) return false
      return !q || [b.title, b.id, b.origin].join(' ').toLowerCase().includes(q)
    })
    .sort(
      (a, b) =>
        Number(!!available(b).length) - Number(!!available(a).length) ||
        String(b.id).localeCompare(String(a.id))
    )
)
const paged = computed(() => filtered.value.slice((page.value - 1) * 10, page.value * 10))
watch([query, status, onlyMine, () => props.section], () => {
  page.value = 1
})
</script>
