<template>
  <div class="business-steps" :class="{ compact }">
    <div
      v-for="(stage, i) in stages"
      :key="stage.id"
      class="business-step"
      :class="stepState(batch, i)"
    >
      <span class="step-marker">
        <FlowIcon :name="stepState(batch, i) === 'done' ? 'Check' : stage.icon" />
      </span>
      <div>
        <strong>{{ stage.name }}</strong>
        <small v-if="!compact">
          {{
            i === 4 && ['received', 'on_sale'].includes(normalStatus(batch))
              ? '已完成'
              : stepState(batch, i) === 'current'
                ? batch.status === 'frozen'
                  ? '已暂停'
                  : batch.status === 'recalled'
                    ? '已终止'
                    : '当前环节'
                : stepState(batch, i) === 'done'
                  ? '已完成'
                  : '待办理'
          }}
        </small>
      </div>
    </div>
  </div>
</template>
<script setup>
import FlowIcon from './FlowIcon.vue'
import { stages, stepState, normalStatus } from '@/utils/business'
defineProps({ batch: { type: Object, required: true }, compact: Boolean })
</script>
