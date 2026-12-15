<template>
  <div v-loading="busy" class="identity-page">
    <section class="identity-card">
      <span class="identity-symbol"><FlowIcon name="Key" /></span>
      <div>
        <span class="eyebrow">PERSONAL SIGNING IDENTITY</span>
        <h2>{{ state.me.name }}</h2>
        <p>
          {{
            ready
              ? '签名身份已解锁，可用于本账号具备权限的操作'
              : '签名身份尚未解锁，请解锁后继续业务操作'
          }}
        </p>
        <el-tag :type="ready ? 'success' : 'warning'">{{ ready ? '已解锁' : '待解锁' }}</el-tag>
      </div>
    </section>
    <el-alert
      v-if="state.me.recoveryId"
      title="原签名身份已锁定，等待企业与平台审批；审批完成后刷新并解锁新备份。"
      type="warning"
      :closable="false"
    />
    <section class="identity-tools">
      <article>
        <h3>日常签名</h3>
        <p>在当前浏览器解锁加密备份，用个人身份确认业务记录。</p>
        <el-button type="primary" :disabled="!!state.me.recoveryId" @click="unlock">
          解锁当前身份
        </el-button>
      </article>
      <article>
        <h3>主动更换密钥</h3>
        <p>保留历史记录的验签依据，使用新密钥继续后续业务。</p>
        <el-button :disabled="!ready || !!state.me.recoveryId" @click="replace(false)">
          更换签名密钥
        </el-button>
      </article>
      <article>
        <h3>遗失身份恢复</h3>
        <p>
          {{
            state.me.admin
              ? '平台根身份通过预先保管的加密备份恢复。'
              : '申请后立即锁定原密钥，由企业负责人和平台分别审批。'
          }}
        </p>
        <el-button
          v-if="!state.me.admin"
          :disabled="state.me.status !== 'active' || !!state.me.recoveryId"
          @click="replace(true)"
        >
          遗失密钥，申请恢复
        </el-button>
        <span v-else class="muted">请妥善保管离线备份</span>
      </article>
    </section>
    <el-collapse class="key-disclosure">
      <el-collapse-item title="查看公钥标识" name="public-key">
        <code class="mono">{{ state.me.publicKey || '尚未登记' }}</code>
      </el-collapse-item>
    </el-collapse>
    <div class="section-heading">
      <div>
        <h2>身份恢复审批</h2>
        <p>企业负责人本人遗失密钥时，由平台先转交负责人岗位，再由新负责人审核。</p>
      </div>
    </div>
    <el-table :data="state.recoveries || []" empty-text="暂无身份恢复申请">
      <el-table-column label="申请人 / 编号" min-width="210">
        <template #default="{ row }">
          <strong>{{ memberName(row.user) }}</strong>
          <div class="secondary mono">{{ row.id }}</div>
        </template>
      </el-table-column>
      <el-table-column prop="reason" label="申请原因" min-width="180" />
      <el-table-column label="审批进度" min-width="210">
        <template #default="{ row }">
          <div class="approval-line">
            <span>企业</span>
            <el-tag :type="row.managerApproved ? 'success' : 'warning'">
              {{ row.managerApproved ? '已批准' : '待审批' }}
            </el-tag>
          </div>
          <div class="approval-line">
            <span>平台</span>
            <el-tag :type="row.platformApproved ? 'success' : 'warning'">
              {{ row.platformApproved ? '已批准' : '待审批' }}
            </el-tag>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="有效期 / 状态" min-width="190">
        <template #default="{ row }">
          {{ timeLabel(row.expires) }}
          <div class="secondary">
            {{
              { pending: '等待审批', completed: '已完成', expired: '已过期', approved: '已批准' }[
                row.status
              ] || row.status
            }}
          </div>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="110">
        <template #default="{ row }">
          <el-button
            v-if="canApprove(row)"
            :disabled="!ready"
            link
            type="primary"
            @click="approve(row)"
          >
            签名批准
          </el-button>
          <span v-else class="muted">—</span>
        </template>
      </el-table-column>
    </el-table>
  </div>
</template>
<script setup>
import { ref } from 'vue'
import FlowIcon from '@/components/FlowIcon.vue'
import { timeLabel } from '@/utils/business'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as api from '@/api/workspace'
import { login } from '@/api/user'
import { sign, unlockIdentity, replacementIdentity } from '@/utils/client-crypto'
const props = defineProps({ state: Object, ready: Boolean }),
  emit = defineEmits(['changed', 'unlocked']),
  busy = ref(false)
function memberName(id) {
  return props.state.members.find((m) => m.id === id)?.name || id
}
function canApprove(row) {
  return (
    row.user !== props.state.me.id &&
    row.status === 'pending' &&
    (props.state.me.admin
      ? !row.platformApproved
      : props.state.me.role === 'manager' &&
        props.state.members.some((m) => m.id === row.user && m.org === props.state.me.org) &&
        !row.managerApproved)
  )
}
async function task(fn) {
  busy.value = true
  try {
    await fn()
    emit('changed')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(e.message || '操作失败')
  } finally {
    busy.value = false
  }
}
async function replace(recovery) {
  await task(async () => {
    const { value: password } = await ElMessageBox.prompt(
      '输入当前登录密码，用于验证账号并加密新密钥备份。',
      '验证账号',
      { inputType: 'password' }
    )
    await login({ username: props.state.me.name, password })
    const next = await replacementIdentity(props.state.me, password)
    if (recovery) {
      const { value: reason } = await ElMessageBox.prompt(
        '说明密钥遗失原因。申请后原身份立即锁定。',
        '申请恢复',
        { inputValidator: (v) => v?.trim().length >= 3 || '至少填写三个字' }
      )
      const id = 'recovery_' + crypto.randomUUID().replaceAll('-', '')
      await api.recoverIdentity({
        id,
        reason,
        publicKey: next.publicKey,
        wallet: next.wallet,
        newSignature: await next.proof(
          'RECOVER|' + id + '|' + props.state.me.id + '|' + next.publicKey + '|' + next.walletDigest
        )
      })
      ElMessage.success('已锁定原身份，等待两方审批')
    } else {
      const data = {
        publicKey: next.publicKey,
        wallet: next.wallet,
        newSignature: await next.proof(
          'ROTATE|' + props.state.me.id + '|' + next.publicKey + '|' + next.walletDigest
        )
      }
      const { data: p } = await api.prepare('identity.rotate', data)
      await api.commit({ commandId: p.commandId, signature: await sign(p.payload) })
      await next.install()
      emit('unlocked')
      ElMessage.success('签名密钥已更换')
    }
  })
}
async function approve(r) {
  await task(async () => {
    await ElMessageBox.confirm('确认已独立核验申请人身份及恢复原因？', '签名批准')
    const { data: p } = await api.prepare('identity.recover.approve', { requestId: r.id })
    await api.commit({ commandId: p.commandId, signature: await sign(p.payload) })
    ElMessage.success('审批已记录')
  })
}
async function unlock() {
  await task(async () => {
    const { data: st } = await api.workspace()
    await unlockIdentity(st.me)
    emit('unlocked')
    ElMessage.success('身份已解锁')
  })
}
</script>

<style scoped>
.identity-card {
  display: flex;
  align-items: center;
  gap: 24px;
  padding: 10px 0 30px;
}
.identity-symbol {
  display: grid;
  place-items: center;
  background: #e8f2ec;
  width: 80px;
  height: 80px;
  border-radius: 20px;
  color: #26744f;
}
.identity-symbol svg {
  width: 34px;
  height: 34px;
}
.identity-card > div {
  min-width: 0;
}
.identity-card h2 {
  overflow-wrap: anywhere;
  margin: 8px 0;
  font-size: 24px;
}
.identity-card p {
  margin: 0 0 12px;
  color: var(--text-secondary);
  font-size: 14px;
}
.identity-tools {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 18px;
  margin: 24px 0;
}
.identity-tools article {
  padding: 24px;
  border: 1px solid var(--border);
  border-radius: 12px;
}
.identity-tools p {
  min-height: 55px;
  line-height: 1.8;
  font-size: 14px;
  color: var(--text-secondary);
  margin: 12px 0 18px;
}
.key-disclosure {
  margin-bottom: 30px;
}
.key-disclosure code {
  overflow-wrap: anywhere;
  font-size: 13px;
}
.approval-line {
  display: flex;
  gap: 12px;
  align-items: center;
  margin: 5px 0;
}
@media (max-width: 900px) {
  .identity-tools {
    grid-template-columns: 1fr;
  }
  .identity-tools p {
    min-height: 0;
  }
  .identity-card {
    gap: 16px;
  }
  .identity-symbol {
    height: 65px;
    width: 65px;
    flex-shrink: 0;
  }
}
</style>
