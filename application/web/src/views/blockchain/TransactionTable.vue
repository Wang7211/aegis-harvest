<template>
  <div class="ledger-table-scroll">
    <table class="ledger-table transactions-table">
      <thead>
        <tr>
          <th>业务操作</th>
          <th>交易编号</th>
          <th>状态</th>
          <th>区块</th>
          <th>提案时间 · 北京</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.blockNumber + ':' + row.index">
          <td>
            <strong>{{ actionLabel(row.action, row.derived) }}</strong>
            <small>{{ categoryLabel(row.category) }}</small>
          </td>
          <td>
            <RouterLink
              v-if="row.txId"
              class="ledger-mono full-id"
              :to="ledgerLink('transaction', row.txId)"
            >
              {{ row.txId }}
            </RouterLink>
            <span v-else>配置交易无交易编号</span>
          </td>
          <td>
            <span
              class="ledger-status"
              :class="{ invalid: !row.valid, unknown: row.validation === 'UNKNOWN' }"
            >
              {{ transactionStatus(row) }}
            </span>
          </td>
          <td>
            <RouterLink class="ledger-mono" :to="ledgerLink('block', row.blockNumber)">
              #{{ row.blockNumber }}
            </RouterLink>
          </td>
          <td class="time-cell">{{ ledgerTime(row.timestamp) }}</td>
        </tr>
        <tr v-if="!rows.length">
          <td colspan="5" class="ledger-empty">当前查询范围内没有交易记录。</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
<script setup>
import {
  actionLabel,
  categoryLabel,
  ledgerTime,
  ledgerLink,
  transactionStatus
} from '@/utils/explorer'
defineProps({ rows: { type: Array, default: () => [] } })
</script>
