<template>
  <div class="page workspace" v-loading="loading">
    <header class="page-heading">
      <div>
        <span class="eyebrow">
          {{ section === 'overview' ? 'SUPPLY CHAIN WORKSPACE' : sectionInfo.eyebrow }}
        </span>
        <h1>{{ sectionInfo.name }}</h1>
        <p>{{ sectionInfo.description }}</p>
      </div>
      <div class="actions">
        <span class="role-pill">
          <FlowIcon :name="state.me.admin ? 'ShieldCheck' : 'Users'" />
          {{ state.me.admin ? '平台管理员' : ownOrg?.name || '待入驻账号' }}
        </span>
        <el-button :loading="refreshing" @click="refresh">
          <FlowIcon name="Refresh" />
          刷新
        </el-button>
        <el-button v-if="canCreate" type="primary" :disabled="!identityReady" @click="openBatch">
          <FlowIcon name="Plus" />
          {{ ownOrg?.kind === 'factory' ? '登记加工产品' : '登记原料批次' }}
        </el-button>
      </div>
    </header>
    <el-alert v-if="identityError" :title="identityError" type="error" :closable="false" show-icon>
      <template #default>
        <RouterLink to="/workspace/identity" class="text-link">
          前往签名身份解锁或申请恢复
        </RouterLink>
      </template>
    </el-alert>
    <div v-if="!active && !state.me.admin && state.me.org" class="info-strip">
      <FlowIcon name="Clock" />
      <span>
        {{
          state.me.recoveryId
            ? '签名身份恢复中，请等待独立审批。'
            : '企业或成员尚未具备业务资格，可在企业与成员中查看审核及资质状态。'
        }}
      </span>
      <el-button link type="primary" @click="go('enterprises')">查看企业状态</el-button>
    </div>
    <Overview
      v-if="section === 'overview'"
      :state="state"
      :ready="identityReady"
      @perform="perform"
      @open="openDetail"
    />
    <template v-if="stages.some((s) => s.id === section)">
      <div class="info-strip">
        <FlowIcon :name="sectionInfo.icon" />
        <span>{{ stageHelp[section] }}</span>
        <el-button link type="primary" @click="go('documents')">查看关联资料</el-button>
      </div>
      <BatchBoard
        :state="state"
        :section="section"
        :ready="identityReady"
        :busy="busy"
        @open="openDetail"
        @perform="perform"
        @cases="openCases"
      />
    </template>
    <section v-if="section === 'enterprises'" class="panel panel-body organization-panel">
      <div class="section-toolbar">
        <div>
          <h2>企业目录</h2>
          <p>各企业独立管理人员，平台审核入驻资质。</p>
        </div>
        <div class="actions">
          <el-button
            v-if="!state.me.org && !state.me.admin"
            type="primary"
            @click="orgDialog = true"
          >
            申请企业入驻
          </el-button>
          <el-button v-if="!state.me.org && !state.me.admin" @click="joinDialog = true">
            加入已有企业
          </el-button>
        </div>
      </div>
      <div class="filter-bar" style="padding-left: 0; padding-right: 0">
        <el-input v-model="orgQuery" placeholder="搜索企业名称或资质编号" clearable />
        <el-select v-model="orgStatus" placeholder="全部企业状态" clearable>
          <el-option label="待审核" value="pending" />
          <el-option label="已审核" value="approved" />
          <el-option label="已暂停" value="suspended" />
          <el-option label="已退出" value="exited" />
        </el-select>
        <span class="filter-count">{{ filteredOrgs.length }} 家企业</span>
      </div>
      <el-table :data="filteredOrgs.slice((orgPage - 1) * 8, orgPage * 8)" stripe>
        <el-table-column prop="name" label="企业名称" min-width="180" />
        <el-table-column label="业务类型" width="130">
          <template #default="{ row }">{{ kindLabel(row.kind) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag :type="row.status === 'approved' ? 'success' : 'warning'">
              {{ organizationStatus(row) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="license" label="资质编号" min-width="140" />
        <el-table-column prop="validUntil" label="资质有效期" width="130" />
        <el-table-column label="操作" min-width="190">
          <template #default="{ row }">
            <el-button
              v-if="state.me.admin && row.status === 'pending'"
              link
              type="primary"
              :loading="busy"
              @click="management('organization.approve', { id: row.id })"
            >
              审核通过
            </el-button>
            <el-button
              v-if="state.me.admin && row.status === 'pending'"
              link
              type="danger"
              @click="rejectReview('organization.reject', { id: row.id }, '退回企业申请')"
            >
              审核退回
            </el-button>
            <el-button
              v-if="state.me.admin && row.status === 'approved'"
              link
              type="primary"
              @click="openRenewal(row)"
            >
              更新资质
            </el-button>
            <el-button
              v-if="state.me.admin && row.status === 'approved'"
              link
              type="warning"
              @click="rejectReview('organization.suspend', { id: row.id }, '暂停企业')"
            >
              暂停企业
            </el-button>
            <el-button
              v-if="state.me.admin && row.status === 'suspended'"
              link
              type="primary"
              @click="rejectReview('organization.resume', { id: row.id }, '恢复企业')"
            >
              恢复企业
            </el-button>
            <el-button
              v-if="state.me.admin && ['approved', 'suspended'].includes(row.status)"
              link
              type="danger"
              @click="rejectReview('organization.exit', { id: row.id }, '企业退出')"
            >
              企业退出
            </el-button>
            <span v-if="!state.me.admin">
              {{ row.id === state.me.org ? '所属企业' : row.reviewNote || '—' }}
            </span>
          </template>
        </el-table-column>
      </el-table>
      <el-pagination
        v-model:current-page="orgPage"
        :total="filteredOrgs.length"
        :page-size="8"
        layout="prev,pager,next,total"
      />
      <div class="section-toolbar">
        <div>
          <h2>企业成员</h2>
          <p>审批决定业务归属，停用成员后同步撤销其资料访问权限。</p>
        </div>
      </div>
      <div class="filter-bar" style="padding-left: 0; padding-right: 0">
        <el-input v-model="memberQuery" placeholder="搜索成员账号" clearable />
        <span class="filter-count">{{ filteredMembers.length }} 位成员</span>
      </div>
      <el-table :data="filteredMembers.slice((memberPage - 1) * 10, memberPage * 10)" stripe>
        <el-table-column prop="name" label="账号" />
        <el-table-column label="所属企业">
          <template #default="{ row }">{{ orgName(row.org) }}</template>
        </el-table-column>
        <el-table-column label="岗位">
          <template #default="{ row }">
            {{ row.admin ? '平台管理员' : row.role === 'manager' ? '企业管理员' : '企业成员' }}
          </template>
        </el-table-column>
        <el-table-column label="状态">
          <template #default="{ row }">{{ memberLabel(row.status) }}</template>
        </el-table-column>
        <el-table-column label="操作" min-width="160">
          <template #default="{ row }">
            <template v-if="canManageOrg(row.org) && row.id !== state.me.id && !row.admin">
              <el-button
                v-if="row.status === 'pending'"
                link
                type="primary"
                @click="management('member.approve', { user: row.id })"
              >
                批准加入
              </el-button>
              <el-button
                v-if="row.status === 'pending'"
                link
                type="danger"
                @click="rejectReview('member.reject', { user: row.id }, '退回成员申请')"
              >
                退回申请
              </el-button>
              <el-button
                v-if="row.status === 'active'"
                link
                type="danger"
                @click="disableMember(row)"
              >
                停用成员
              </el-button>
              <el-button
                v-if="row.status === 'disabled'"
                link
                type="primary"
                @click="management('member.restore', { user: row.id })"
              >
                恢复成员
              </el-button>
              <el-button
                v-if="
                  row.status === 'active' &&
                  state.organizations.find((o) => o.id === row.org)?.owner !== row.id
                "
                link
                type="primary"
                @click="
                  rejectReview(
                    'organization.transfer',
                    { id: row.org, user: row.id },
                    '转交企业负责人'
                  )
                "
              >
                转交负责人
              </el-button>
            </template>
            <span v-else>—</span>
          </template>
        </el-table-column>
      </el-table>
      <el-pagination
        v-model:current-page="memberPage"
        :total="filteredMembers.length"
        :page-size="10"
        layout="prev,pager,next,total"
      />
    </section>
    <section v-show="section === 'documents'" class="panel panel-body">
      <Documents
        ref="documentsRef"
        :state="state"
        :active="active"
        :identity-ready="identityReady"
        @changed="refresh"
        @uploaded="onUploaded"
      />
    </section>
    <section v-if="section === 'cases'" class="panel panel-body">
      <Cases
        ref="casesRef"
        :state="state"
        :active="active"
        :ready="identityReady"
        :batch-filter="route.query.batch || ''"
        :feedback="route.query.feedback === '1'"
        @changed="refresh"
        @upload="openUpload"
        @open="openDetail"
      />
    </section>
    <section v-if="section === 'identity'" class="panel panel-body">
      <Identity
        :state="state"
        :ready="identityReady"
        @changed="refresh"
        @unlocked="onIdentityUnlocked"
      />
    </section>
    <section v-if="section === 'operations'" class="panel panel-body">
      <Operations :state="state" :enabled="true" />
    </section>
    <section v-if="section === 'records'" class="panel panel-body">
      <Records :enabled="true" :state="state" @open="openDetail" />
    </section>
    <el-drawer
      v-model="detailOpen"
      :title="detail?.title || '批次详情'"
      size="min(900px,100vw)"
      destroy-on-close
    >
      <template v-if="detail">
        <div class="detail-title">
          <span class="mono">{{ detail.id }}</span>
          <el-tag :type="stateTone(detail.status)">{{ statusLabels[detail.status] }}</el-tag>
        </div>
        <BusinessSteps :batch="detail" />
        <dl class="detail-grid">
          <div>
            <dt>登记类型</dt>
            <dd>{{ detail.parents?.length ? '加工产品批次' : '原料批次' }}</dd>
          </div>
          <div>
            <dt>产地</dt>
            <dd>{{ detail.origin || '未填写' }}</dd>
          </div>
          <div>
            <dt>批次数量</dt>
            <dd>{{ detail.quantity }} {{ detail.unit }}</dd>
          </div>
          <div>
            <dt>已分配 / 可用</dt>
            <dd>
              {{ detail.allocatedQuantity || 0 }} /
              {{ detail.availableQuantity ?? detail.quantity }} {{ detail.unit }}
            </dd>
          </div>
          <div>
            <dt>冷链温度范围</dt>
            <dd>{{ detail.minTemp }} 至 {{ detail.maxTemp }} ℃</dd>
          </div>
          <div>
            <dt>投入 / 损耗</dt>
            <dd>
              {{ detail.inputQuantity || 0 }} / {{ detail.lossQuantity || 0 }} {{ detail.unit }}
            </dd>
          </div>
        </dl>
        <el-alert
          v-if="detail.status === 'recalled'"
          title="该批次涉及召回，请停止流转并联系责任企业。"
          type="error"
          :closable="false"
        />
        <el-alert
          v-if="detail.status === 'frozen'"
          title="批次已冻结，需指定质检机构完成签名复核后处理。"
          type="warning"
          :closable="false"
        />
        <div class="actions detail-actions">
          <el-button
            v-for="a in availableActions(detail)"
            :key="a"
            :type="a.includes('fail') ? 'danger' : 'primary'"
            :plain="a.includes('fail')"
            :disabled="!identityReady || busy"
            @click="perform(detail, a)"
          >
            {{ actionLabels[a] }}
          </el-button>
          <el-button
            v-if="active"
            :disabled="!identityReady"
            @click="openUpload({ batchId: detail.id })"
          >
            上传业务资料
          </el-button>
          <el-button @click="showTrace(detail)">溯源与二维码</el-button>
          <el-dropdown
            v-if="active && Object.values(detail.participants).includes(state.me.org)"
            trigger="click"
          >
            <el-button>异常处置</el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item
                  v-if="ownOrg?.kind !== 'shop' && !['frozen', 'recalled'].includes(detail.status)"
                  @click="perform(detail, 'freeze')"
                >
                  冻结批次
                </el-dropdown-item>
                <el-dropdown-item
                  v-if="ownOrg?.kind === 'quality' && detail.status === 'frozen'"
                  @click="perform(detail, 'release')"
                >
                  复核解冻
                </el-dropdown-item>
                <el-dropdown-item
                  v-if="
                    ['farmer', 'quality', 'factory'].includes(ownOrg?.kind) &&
                    detail.status !== 'recalled'
                  "
                  @click="perform(detail, 'recall')"
                >
                  召回批次
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
        <el-tabs v-model="detailTab">
          <el-tab-pane label="流转记录" name="history">
            <el-timeline class="detail-timeline">
              <el-timeline-item
                v-for="event in [...detail.events].reverse()"
                :key="event.id"
                :timestamp="timeLabel(event.time)"
                :type="event.action === 'recall' ? 'danger' : 'primary'"
                hollow
              >
                <strong>{{ actionLabels[event.action] || event.action }}</strong>
                <p class="muted">{{ orgName(event.org) }}</p>
                <small class="data-sub mono">{{ event.id }}</small>
              </el-timeline-item>
            </el-timeline>
          </el-tab-pane>
          <el-tab-pane label="关联凭证" name="evidence">
            <el-table :data="state.documents.filter((d) => d.batchId === detail.id)">
              <el-table-column prop="name" label="资料名称" min-width="180" />
              <el-table-column label="类型" min-width="140">
                <template #default="{ row }">{{ documentTypes[row.type] || row.type }}</template>
              </el-table-column>
              <el-table-column label="状态">
                <template #default="{ row }">
                  <el-tag :type="row.state === 'anchored' ? 'success' : 'info'">
                    {{
                      row.state === 'anchored'
                        ? '已存证'
                        : row.state === 'stored'
                          ? '待存证'
                          : row.state === 'cancelled'
                            ? '已取消'
                            : '待上传'
                    }}
                  </el-tag>
                </template>
              </el-table-column>
            </el-table>
            <el-button class="section-space" @click="openDocuments">进入资料与共享</el-button>
          </el-tab-pane>
          <el-tab-pane label="参与企业与来源" name="participants">
            <div class="participant-row" v-for="(name, kind) in kindLabels" :key="kind">
              <span class="icon-tile">
                <FlowIcon :name="stages.find((s) => s.role === kind)?.icon" />
              </span>
              <div>
                <small class="muted">{{ name }}</small>
                <p>{{ orgName(detail.participants[kind]) }}</p>
              </div>
            </div>
            <div class="section-space">
              <h3>关联上游批次</h3>
              <div v-if="detail.parents?.length" class="lineage-links">
                <button
                  v-for="id in detail.parents"
                  :key="id"
                  class="text-link mono"
                  @click="openParent(id)"
                >
                  {{ id }}
                </button>
              </div>
              <p v-else class="muted">该批次为来源批次，无关联上游。</p>
            </div>
          </el-tab-pane>
        </el-tabs>
        <el-alert
          v-if="detail.accountingStatus === 'review_required'"
          class="section-space"
          title="历史投入明细待核定。来源企业签发台账后，由平台复核期初用量。"
          type="warning"
          :closable="false"
        />
        <el-button
          v-if="state.me.admin && detail.accountingStatus === 'review_required'"
          @click="openBalance(detail)"
        >
          复核期初台账
        </el-button>
      </template>
    </el-drawer>
    <el-dialog append-to-body v-model="orgDialog" title="申请企业入驻" width="min(520px, 94vw)">
      <el-form label-position="top">
        <el-form-item label="企业名称">
          <el-input v-model="orgForm.name" maxlength="100" />
        </el-form-item>
        <el-form-item label="业务类型">
          <el-select v-model="orgForm.kind">
            <el-option
              v-for="(label, kind) in kindLabels"
              :key="kind"
              :label="label"
              :value="kind"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="资质编号">
          <el-input v-model="orgForm.license" maxlength="100" />
        </el-form-item>
        <el-form-item label="资质有效至（留空默认一年）">
          <el-date-picker v-model="orgForm.validUntil" type="date" value-format="YYYY-MM-DD" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="orgDialog = false">取消</el-button>
        <el-button type="primary" :loading="busy" @click="createOrganization">提交审核</el-button>
      </template>
    </el-dialog>
    <el-dialog append-to-body v-model="renewalDialog" title="审核更新资质" width="min(500px,94vw)">
      <el-form label-position="top">
        <el-form-item label="核验后的资质编号">
          <el-input v-model="renewalForm.license" />
        </el-form-item>
        <el-form-item label="资质有效至">
          <el-date-picker v-model="renewalForm.validUntil" type="date" value-format="YYYY-MM-DD" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button type="primary" :loading="busy" @click="renewOrganization">确认更新</el-button>
      </template>
    </el-dialog>
    <el-dialog append-to-body v-model="joinDialog" title="申请加入企业" width="min(500px,94vw)">
      <el-select v-model="joinOrg" placeholder="选择已审核企业" style="width: 100%">
        <el-option
          v-for="o in state.organizations.filter((o) => o.status === 'approved')"
          :key="o.id"
          :label="o.name"
          :value="o.id"
        />
      </el-select>
      <template #footer>
        <el-button type="primary" :loading="busy" @click="joinEnterprise">提交加入申请</el-button>
      </template>
    </el-dialog>
    <el-dialog
      append-to-body
      v-model="batchDialog"
      :title="ownOrg?.kind === 'factory' ? '登记加工产品批次' : '登记原料批次'"
      width="min(640px,94vw)"
    >
      <el-form label-position="top">
        <el-form-item label="批次名称">
          <el-input v-model="batchForm.title" maxlength="100" />
        </el-form-item>
        <div class="form-grid">
          <el-form-item label="产地"><el-input v-model="batchForm.origin" /></el-form-item>
          <el-form-item label="数量">
            <el-input-number
              v-model="batchForm.quantity"
              :min="0.000001"
              :max="1e9"
              :precision="6"
            />
          </el-form-item>
          <el-form-item label="单位"><el-input v-model="batchForm.unit" /></el-form-item>
          <el-form-item label="冷链温度范围（℃）">
            <div class="actions">
              <el-input-number v-model="batchForm.minTemp" :min="-80" :max="100" />
              <span>至</span>
              <el-input-number v-model="batchForm.maxTemp" :min="-80" :max="100" />
            </div>
          </el-form-item>
        </div>
        <el-form-item v-for="(label, kind) in kindLabels" :key="kind" :label="label">
          <el-select
            v-model="batchForm.participants[kind]"
            :disabled="kind === ownOrg?.kind"
            style="width: 100%"
          >
            <el-option
              v-for="o in state.organizations.filter(
                (o) => o.kind === kind && o.status === 'approved'
              )"
              :key="o.id"
              :label="o.name"
              :value="o.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="ownOrg?.kind === 'factory'" label="关联上游原料或产品批次" required>
          <el-select v-model="batchForm.parents" multiple style="width: 100%">
            <el-option
              v-for="b in state.batches.filter(
                (b) =>
                  b.accountingStatus !== 'review_required' &&
                  !['frozen', 'recalled'].includes(b.status) &&
                  (b.availableQuantity ?? b.quantity) > 0
              )"
              :key="b.id"
              :label="
                b.title +
                ' · 可用 ' +
                (b.availableQuantity ?? b.quantity) +
                ' ' +
                b.unit +
                ' · ' +
                b.id
              "
              :value="b.id"
            />
          </el-select>
        </el-form-item>
        <template v-if="batchForm.parents.length">
          <el-form-item
            v-for="input in batchForm.inputs"
            :key="input.batchId"
            :label="'上游投入：' + input.batchId"
          >
            <el-input-number v-model="input.quantity" :min="0.000001" :max="1e9" :precision="6" />
            <span>{{ batchForm.unit }}</span>
          </el-form-item>
          <el-form-item label="加工损耗">
            <el-input-number v-model="batchForm.lossQuantity" :min="0" :max="1e9" :precision="6" />
            <span>{{ batchForm.unit }}</span>
          </el-form-item>
          <el-alert
            :title="
              '投入总量 ' +
              batchForm.inputs.reduce((n, i) => n + (i.quantity || 0), 0).toFixed(6) +
              ' = 产出 ' +
              batchForm.quantity +
              ' + 损耗 ' +
              batchForm.lossQuantity +
              '（' +
              batchForm.unit +
              '）'
            "
            type="info"
            :closable="false"
          />
        </template>
      </el-form>
      <template #footer>
        <el-button @click="batchDialog = false">取消</el-button>
        <el-button type="primary" :loading="busy" @click="createBatch">确认登记批次</el-button>
      </template>
    </el-dialog>
    <el-dialog
      append-to-body
      v-model="inspectionDialog"
      :title="selectedAction.startsWith('inspect.') ? '确认质检结论' : '确认环节凭证'"
      width="min(560px,94vw)"
    >
      <el-alert
        :title="
          '请选择本企业签发且已锚定的' + requiredEvidenceLabel + '，凭证证明将随操作一并提交。'
        "
        :closable="false"
      />
      <el-button
        class="section-space"
        :disabled="!identityReady"
        @click="
          openUpload({
            batchId: selectedBatch.id,
            type: requiredEvidenceType,
            previous: selectedAction.startsWith('inspect.re') ? selectedBatch.lastReport : ''
          })
        "
      >
        <FlowIcon name="Plus" />
        上传并存证新凭证
      </el-button>
      <el-select
        v-model="selectedReport"
        style="width: 100%; margin-top: 20px"
        :placeholder="'选择当前批次的' + requiredEvidenceLabel"
      >
        <el-option
          v-for="d in state.documents.filter(
            (d) =>
              d.batchId === selectedBatch?.id &&
              d.type === requiredEvidenceType &&
              d.org === state.me.org &&
              d.state === 'anchored' &&
              (!selectedAction.startsWith('inspect.re') ||
                (d.previous === selectedBatch.lastReport &&
                  d.version > selectedBatch.reportVersion))
          )"
          :key="d.id"
          :label="d.name + ' · v' + d.version"
          :value="d.id"
        />
      </el-select>
      <template #footer>
        <el-button
          type="primary"
          :disabled="!selectedReport"
          :loading="busy"
          @click="submitInspection"
        >
          签名并提交结论
        </el-button>
      </template>
    </el-dialog>
    <el-dialog append-to-body v-model="balanceDialog" title="复核期初台账" width="min(600px,94vw)">
      <p>{{ balanceBatch?.title }} · {{ balanceBatch?.id }}</p>
      <el-form label-position="top">
        <el-form-item label="已用数量">
          <el-input-number
            v-model="balanceForm.usedQuantity"
            :min="balanceBatch?.legacyMinimumUsed || 0"
            :max="balanceBatch?.quantity || 0"
            :precision="6"
          />
        </el-form-item>
        <el-form-item label="来源企业签发的已锚定台账">
          <el-select v-model="balanceForm.documentId" style="width: 100%">
            <el-option
              v-for="d in state.documents.filter(
                (d) =>
                  d.batchId === balanceBatch?.id &&
                  d.org === balanceBatch?.owner &&
                  d.type === 'allocation_statement' &&
                  d.state === 'anchored'
              )"
              :key="d.id"
              :value="d.id"
              :label="d.name"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="核对说明">
          <el-input v-model="balanceForm.reason" type="textarea" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button
          type="primary"
          :loading="busy"
          :disabled="!balanceForm.documentId || balanceForm.reason.trim().length < 3"
          @click="submitBalance"
        >
          签名并确认期初用量
        </el-button>
      </template>
    </el-dialog>
    <el-dialog append-to-body v-model="traceDialog" title="公开溯源" width="min(440px,94vw)">
      <div class="qr-panel">
        <img :src="traceQR" alt="批次溯源二维码" />
        <p>{{ selectedBatch?.title }}</p>
        <el-link :href="traceURL" target="_blank" type="primary">打开消费者溯源页</el-link>
      </div>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Overview from './Overview.vue'
import BatchBoard from './BatchBoard.vue'
import FlowIcon from '@/components/FlowIcon.vue'
import BusinessSteps from '@/components/BusinessSteps.vue'
import {
  stages,
  roles,
  statuses,
  actions,
  documentTypes,
  businessActions,
  stateTone,
  timeLabel,
  errorMessage
} from '@/utils/business'

import { ElMessage, ElMessageBox } from 'element-plus'
import QRCode from 'qrcode'
import Documents from './Documents.vue'
import Cases from './Cases.vue'
import Operations from './Operations.vue'
import Identity from './Identity.vue'
import Records from './Records.vue'
import * as api from '@/api/workspace'
import { sign, unlockIdentity } from '@/utils/client-crypto'
const state = reactive({
  eligible: false,
  me: {},
  organizations: [],
  members: [],
  batches: [],
  documents: [],
  shares: [],
  cases: [],
  anchors: [],
  commands: []
})
const loading = ref(true),
  busy = ref(false),
  identityError = ref('')
const ownOrg = computed(() => state.organizations.find((o) => o.id === state.me.org))
const active = computed(() => state.eligible)
const kindLabels = roles,
  statusLabels = statuses,
  actionLabels = actions
const kindLabel = (kind) => kindLabels[kind]
const organizationStatus = (o) =>
  o.status === 'suspended'
    ? '已暂停'
    : o.status === 'exited'
      ? '已退出'
      : o.status === 'rejected'
        ? '已退回'
        : o.status !== 'approved'
          ? '待审核'
          : o.validUntil && Date.parse(o.validUntil + 'T23:59:59+08:00') < Date.now()
            ? '资质到期'
            : '已审核'
const memberLabel = (status) =>
  ({ active: '已启用', pending: '待审批', disabled: '已停用', unaffiliated: '未加入企业' })[
    status
  ] || status
const orgName = (id) =>
  state.organizations.find((o) => o.id === id)?.name || (id === 'platform' ? '平台' : '—')
const canManageOrg = (org) =>
  state.me.admin || (active.value && state.me.org === org && state.me.role === 'manager')
async function refresh() {
  refreshing.value = true
  try {
    Object.assign(state, (await api.workspace()).data)
  } finally {
    refreshing.value = false
  }
}
async function run(fn) {
  busy.value = true
  try {
    await fn()
    await refresh()
    ElMessage.success('操作已确认')
    return true
  } catch (e) {
    ElMessage.error(e.response?.data?.message || e.message)
    return false
  } finally {
    busy.value = false
  }
}
async function management(action, input) {
  return run(() => api.manage(action, input))
}
async function command(action, input) {
  const { data } = await api.prepare(action, input)
  return api.commit({ commandId: data.commandId, signature: await sign(data.payload) })
}
const orgDialog = ref(false),
  joinDialog = ref(false),
  joinOrg = ref('')
const orgForm = reactive({ name: '', kind: 'farmer', license: '', validUntil: '' })
const renewalDialog = ref(false),
  renewalForm = reactive({ id: '', license: '', validUntil: '' })
function openRenewal(o) {
  Object.assign(renewalForm, { id: o.id, license: o.license, validUntil: o.validUntil || '' })
  renewalDialog.value = true
}
async function renewOrganization() {
  if (await management('organization.renew', { ...renewalForm })) renewalDialog.value = false
}
async function rejectReview(action, input, title) {
  try {
    const { value } = await ElMessageBox.prompt('请填写本次操作的具体依据或原因。', title, {
      inputValidator: (s) => s?.trim().length >= 3 || '至少填写三个字符'
    })
    await management(action, { ...input, reason: value })
  } catch {
    /* cancelled */
  }
}
async function createOrganization() {
  if (await management('organization.create', { ...orgForm })) orgDialog.value = false
}
async function joinEnterprise() {
  if (await management('member.join', { org: joinOrg.value })) joinDialog.value = false
}
async function disableMember(member) {
  try {
    await ElMessageBox.confirm(
      '停用后，该成员将无法办理任务或取得新的资料访问密钥。',
      '停用 ' + member.name,
      { type: 'warning' }
    )
    await management('member.disable', { user: member.id })
  } catch {
    /* cancelled */
  }
}
const batchDialog = ref(false)
const batchForm = reactive({
  title: '',
  origin: '',
  quantity: 100,
  unit: 'kg',
  minTemp: 0,
  maxTemp: 8,
  participants: {},
  parents: [],
  inputs: [],
  lossQuantity: 0
})
watch(
  () => batchForm.parents.slice(),
  (ids) => {
    batchForm.inputs = ids.map(
      (batchId) => batchForm.inputs.find((i) => i.batchId === batchId) || { batchId, quantity: 0 }
    )
    if (ids.length)
      batchForm.unit = state.batches.find((b) => b.id === ids[0])?.unit || batchForm.unit
  }
)
function openBatch() {
  Object.assign(batchForm, {
    title: '',
    origin: '',
    quantity: 100,
    unit: 'kg',
    minTemp: 0,
    maxTemp: 8,
    participants: { [ownOrg.value.kind]: ownOrg.value.id },
    parents: [],
    inputs: [],
    lossQuantity: 0
  })
  batchDialog.value = true
}
async function createBatch() {
  if (await run(() => command('batch.create', { ...batchForm }))) batchDialog.value = false
}
function availableActions(batch) {
  return businessActions(batch, state.me, ownOrg.value, active.value)
}
const inspectionDialog = ref(false),
  selectedBatch = ref(null),
  selectedAction = ref(''),
  selectedReport = ref('')
const requiredEvidenceType = computed(
  () =>
    ({
      process: 'processing_record',
      dispatch: 'shipping_record',
      receive: 'handover_record'
    })[selectedAction.value] || 'inspection_report'
)
const requiredEvidenceLabel = computed(
  () =>
    ({
      processing_record: '加工记录',
      shipping_record: '发运单',
      handover_record: '销售接收凭证',
      sales_record: '上架记录',
      inspection_report: '质检报告'
    })[requiredEvidenceType.value]
)
async function perform(batch, action) {
  selectedBatch.value = batch
  selectedAction.value = action
  if (action.startsWith('inspect.') || ['process', 'dispatch', 'receive'].includes(action)) {
    selectedReport.value = ''
    inspectionDialog.value = true
    return
  }
  let reason = ''
  if (['freeze', 'release', 'recall'].includes(action)) {
    try {
      reason = (
        await ElMessageBox.prompt('请填写具体原因或复核结论', actionLabels[action], {
          inputValidator: (s) => s?.trim().length >= 3 || '至少填写三个字符'
        })
      ).value
    } catch {
      return
    }
  }
  await run(() => command(action, { batchId: batch.id, reason }))
}
async function submitInspection() {
  if (
    await run(() =>
      command(selectedAction.value, {
        batchId: selectedBatch.value.id,
        reportId: selectedReport.value,
        documentId: selectedReport.value
      })
    )
  )
    inspectionDialog.value = false
}
const traceDialog = ref(false),
  traceQR = ref(''),
  traceURL = ref('')
const balanceDialog = ref(false),
  balanceBatch = ref(null),
  balanceForm = reactive({ usedQuantity: 0, documentId: '', reason: '' })
function openBalance(batch) {
  balanceBatch.value = batch
  Object.assign(balanceForm, {
    usedQuantity: batch.legacyMinimumUsed || 0,
    documentId: '',
    reason: ''
  })
  balanceDialog.value = true
}
async function submitBalance() {
  if (
    await run(() =>
      command('batch.balance.open', { batchId: balanceBatch.value.id, ...balanceForm })
    )
  )
    balanceDialog.value = false
}
async function showTrace(batch) {
  selectedBatch.value = batch
  traceURL.value = location.origin + '/#/batch/' + batch.id
  traceQR.value = await QRCode.toDataURL(traceURL.value, { width: 260, margin: 2 })
  traceDialog.value = true
}
onMounted(async () => {
  loading.value = true
  try {
    await refresh()
    await unlockIdentity(state.me)
    await refresh()
    unlockedKey.value = state.me.publicKey
  } catch (e) {
    identityError.value = typeof e === 'string' ? '业务签名身份未解锁' : errorMessage(e)
  } finally {
    loading.value = false
  }
})

const route = useRoute(),
  router = useRouter(),
  refreshing = ref(false),
  unlockedKey = ref(''),
  documentsRef = ref(null),
  casesRef = ref(null)
const supportSections = {
  overview: { name: '业务总览', description: '你好，查看协作进展，开始今天的业务办理。' },
  documents: {
    name: '资料与共享',
    eyebrow: 'DOCUMENT COLLABORATION',
    description: '加密保存业务凭证，按需共享，确认每一次访问。'
  },
  cases: {
    name: '异常与复核',
    eyebrow: 'QUALITY & REVIEW',
    description: '从异常发现到签名复核，保留每一步处置依据。'
  },
  enterprises: {
    name: '企业与成员',
    eyebrow: 'ORGANIZATION & PEOPLE',
    description: '管理企业准入、资质和成员，明确协作责任。'
  },
  identity: {
    name: '签名身份',
    eyebrow: 'IDENTITY & TRUST',
    description: '管理个人业务签名身份与恢复审批。'
  },
  operations: {
    name: '运行与审计',
    eyebrow: 'OPERATIONS',
    description: '查看业务同步任务、存储副本和链上确认状态。'
  },
  records: {
    name: '记录检索',
    eyebrow: 'BUSINESS RECORDS',
    description: '在权限范围内查找批次、凭证和协作记录。'
  }
}
const section = computed(() => {
  const key = route.params.section || 'overview'
  return stages.some((s) => s.id === key) || supportSections[key] ? key : 'overview'
})
const sectionInfo = computed(
  () => stages.find((s) => s.id === section.value) || supportSections[section.value]
)
const identityReady = computed(
  () =>
    !!state.me.publicKey &&
    unlockedKey.value === state.me.publicKey &&
    !identityError.value &&
    !loading.value &&
    !state.me.recoveryId
)
const canCreate = computed(
  () =>
    active.value &&
    ((section.value === 'supply' && ownOrg.value?.kind === 'farmer') ||
      (section.value === 'processing' && ownOrg.value?.kind === 'factory') ||
      (section.value === 'overview' && ['farmer', 'factory'].includes(ownOrg.value?.kind)))
)
const stageHelp = {
  supply: '由原料供应方登记来源批次，资料和检验均与批次关联。',
  quality: '选择已存证检验报告确认结论；不合格批次需新报告完成复检。',
  processing: '在检验合格后确认加工，派生产品记录原料投入、产出与损耗。',
  logistics: '选择发运凭证启动运输，冷链记录越界时后台自动创建异常。',
  sales: '由销售方凭到货接收凭证签名收货，一次完成销售接收。'
}
const detailOpen = ref(false),
  detailId = ref(''),
  detailTab = ref('history'),
  detail = computed(() => state.batches.find((b) => b.id === detailId.value))
function go(id) {
  router.push('/workspace/' + id)
}
function openDetail(b) {
  detailId.value = b.id
  detailTab.value = 'history'
  detailOpen.value = true
}
function openParent(id) {
  const b = state.batches.find((b) => b.id === id)
  if (b) openDetail(b)
  else window.open('/#/batch/' + id, '_blank', 'noopener')
}
function openCases(b) {
  detailOpen.value = false
  router.push({ path: '/workspace/cases', query: { batch: b.id } })
}
function openUpload(options) {
  documentsRef.value?.openUpload(options)
}
function openDocuments() {
  detailOpen.value = false
  go('documents')
}
async function onUploaded(ids) {
  await refresh()
  if (inspectionDialog.value) {
    const d = state.documents.find(
      (d) =>
        ids.includes(d.id) &&
        d.type === requiredEvidenceType.value &&
        d.batchId === selectedBatch.value?.id
    )
    if (d) selectedReport.value = d.id
  }
  casesRef.value?.chooseDocument(ids)
}
async function onIdentityUnlocked() {
  await refresh()
  unlockedKey.value = state.me.publicKey
  identityError.value = ''
}

const orgQuery = ref(''),
  orgStatus = ref(''),
  orgPage = ref(1),
  memberQuery = ref(''),
  memberPage = ref(1)
const filteredOrgs = computed(() =>
  state.organizations
    .filter(
      (o) =>
        (!orgStatus.value || o.status === orgStatus.value) &&
        (!orgQuery.value || [o.name, o.license].join(' ').includes(orgQuery.value))
    )
    .sort((a, b) => Number(b.status === 'pending') - Number(a.status === 'pending'))
)
const filteredMembers = computed(() =>
  state.members.filter((m) => !memberQuery.value || m.name.includes(memberQuery.value))
)
watch([orgQuery, orgStatus], () => {
  orgPage.value = 1
})
watch(memberQuery, () => {
  memberPage.value = 1
})
</script>

<style scoped>
.role-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 12px;
  color: #72897b;
  padding: 7px 11px;
  border: 1px solid #dfe8e0;
  border-radius: 7px;
  background: #fff;
}
.role-pill svg {
  width: 16px;
  height: 16px;
}
.detail-title {
  display: flex;
  gap: 15px;
  justify-content: space-between;
  align-items: center;
  color: #83948a;
}
.detail-actions {
  margin: 22px 0 28px;
}
.detail-timeline {
  padding: 24px 0 0 12px;
}
.detail-timeline strong {
  font-size: 14px;
}
.participant-row {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 18px 0;
  border-bottom: 1px solid #edf2ed;
}
.participant-row p {
  font-size: 14px;
  margin-top: 4px;
}
.lineage-links {
  display: flex;
  gap: 15px;
  flex-wrap: wrap;
  margin: 15px 0;
}
.organization-panel :deep(.el-table) {
  margin: 18px 0 28px;
}
.organization-panel :deep(.el-table .cell) {
  overflow-wrap: anywhere;
}
.organization-panel :deep(.el-table__cell .el-button) {
  font-size: 13px;
}
.qr-panel {
  text-align: center;
}
.qr-panel img {
  max-width: 100%;
}
.qr-panel p {
  margin-bottom: 12px;
}
.workspace :deep(.el-input-number) {
  max-width: 150px;
}
.workspace :deep(.el-select) {
  min-width: 0;
}
</style>
