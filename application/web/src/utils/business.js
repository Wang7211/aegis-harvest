export const stages = [
  {
    id: 'supply',
    name: '原料供应',
    role: 'farmer',
    description: '登记来源，建立原料批次',
    icon: 'Sprout'
  },
  {
    id: 'quality',
    name: '质量检验',
    role: 'quality',
    description: '检验、复检与报告确认',
    icon: 'ShieldCheck'
  },
  {
    id: 'processing',
    name: '生产加工',
    role: 'factory',
    description: '关联投入，登记产出与损耗',
    icon: 'Factory'
  },
  {
    id: 'logistics',
    name: '物流运输',
    role: 'logistics',
    description: '发运与冷链运输记录',
    icon: 'Truck'
  },
  {
    id: 'sales',
    name: '销售接收',
    role: 'shop',
    description: '到货签收，完成销售接收',
    icon: 'Store'
  }
]
export const roles = {
  farmer: '原料供应方',
  quality: '质检机构',
  factory: '加工企业',
  logistics: '物流企业',
  shop: '销售企业'
}
export const statuses = {
  pending_inspection: '待检验',
  inspection_passed: '检验合格',
  inspection_failed: '检验不合格',
  processed: '加工完成',
  in_transit: '运输中',
  received: '销售接收完成',
  on_sale: '销售接收完成',
  frozen: '已冻结',
  recalled: '已召回'
}
export const actions = {
  'identity.enroll': '登记签名身份',
  'identity.rotate': '更换签名密钥',
  'identity.recover.request': '申请身份恢复',
  'identity.recover.approve': '批准身份恢复',
  'organization.create': '申请企业入驻',
  'organization.approve': '审核企业通过',
  'organization.reject': '退回企业申请',
  'organization.renew': '更新企业资质',
  'organization.suspend': '暂停企业',
  'organization.resume': '恢复企业',
  'organization.exit': '企业退出',
  'organization.transfer': '转交企业负责人',
  'member.join': '申请加入企业',
  'member.approve': '批准企业成员',
  'member.reject': '退回成员申请',
  'member.disable': '停用企业成员',
  'member.restore': '恢复企业成员',
  'share.request': '申请资料访问',
  'share.approve': '批准资料访问',
  'share.reject': '拒绝资料访问',
  'share.revoke': '撤销资料访问',
  'share.expire': '资料授权到期',
  'anchor.publish': '发布批量存证',
  'document.reserve': '登记资料草稿',
  'document.upload': '上传加密资料',
  'document.cancel': '取消资料草稿',
  'access.bundle': '发放加密资料',
  'access.ticket': '发放访问票据',
  'access.denied': '拒绝资料访问',
  'case.create': '登记质量反馈',
  'batch.create': '登记批次',
  'inspect.pass': '检验合格',
  'inspect.fail': '检验不合格',
  'inspect.repass': '复检合格',
  'inspect.refail': '复检不合格',
  process: '确认加工',
  dispatch: '确认发运',
  receive: '确认销售接收',
  sell: '历史销售确认',
  freeze: '冻结批次',
  release: '复核解冻',
  recall: '召回批次',
  'temperature.alert': '冷链异常冻结',
  'case.review': '签名复核',
  'batch.balance.open': '核定期初台账'
}
export const evidenceTypes = {
  process: 'processing_record',
  dispatch: 'shipping_record',
  receive: 'handover_record'
}
export const documentTypes = {
  planting_record: '原料生产记录',
  inspection_report: '检验报告',
  processing_record: '加工记录',
  shipping_record: '发运凭证',
  handover_record: '销售接收凭证',
  temperature_csv: '冷链温度记录',
  review_report: '异常复核报告',
  allocation_statement: '期初用量台账',
  sales_record: '历史销售记录'
}
export const stateTone = (s) =>
  ['frozen', 'recalled', 'inspection_failed'].includes(s)
    ? 'danger'
    : ['received', 'on_sale', 'inspection_passed', 'approved', 'anchored', 'done'].includes(s)
      ? 'success'
      : ['pending_inspection', 'pending', 'reserved'].includes(s)
        ? 'warning'
        : 'info'
export function normalStatus(b) {
  if (!['frozen', 'recalled'].includes(b.status)) return b.status
  if (b.status === 'frozen' && b.beforeFreeze) return b.beforeFreeze
  const last = [...(b.events || [])]
    .reverse()
    .find((e) =>
      [
        'receive',
        'sell',
        'dispatch',
        'process',
        'inspect.pass',
        'inspect.repass',
        'inspect.fail',
        'inspect.refail',
        'batch.create'
      ].includes(e.action)
    )
  return (
    {
      receive: 'received',
      sell: 'on_sale',
      dispatch: 'in_transit',
      process: 'processed',
      'inspect.pass': 'inspection_passed',
      'inspect.repass': 'inspection_passed',
      'inspect.fail': 'inspection_failed',
      'inspect.refail': 'inspection_failed',
      'batch.create': 'pending_inspection'
    }[last?.action] ||
    b.beforeFreeze ||
    'pending_inspection'
  )
}
export function stageIndex(b) {
  return (
    {
      pending_inspection: 1,
      inspection_failed: 1,
      inspection_passed: 2,
      processed: 3,
      in_transit: 3,
      received: 4,
      on_sale: 4
    }[normalStatus(b)] ?? 0
  )
}
export function stepState(b, index) {
  const current = stageIndex(b)
  if (index < current || (index === 4 && ['received', 'on_sale'].includes(normalStatus(b))))
    return 'done'
  return index === current ? 'current' : 'waiting'
}
export function businessActions(b, me, org, eligible) {
  if (
    !eligible ||
    !org ||
    b.participants?.[org.kind] !== me.org ||
    ['recalled', 'frozen'].includes(b.status)
  )
    return []
  if (org.kind === 'quality' && ['pending_inspection', 'inspection_failed'].includes(b.status))
    return b.status === 'inspection_failed'
      ? ['inspect.repass', 'inspect.refail']
      : ['inspect.pass', 'inspect.fail']
  return org.kind === 'factory' && b.status === 'inspection_passed'
    ? ['process']
    : org.kind === 'logistics' && b.status === 'processed'
      ? ['dispatch']
      : org.kind === 'shop' && b.status === 'in_transit'
        ? ['receive']
        : []
}
// Workspace audit timestamps without an offset come from the UTC MySQL session.
export const timeLabel = (value) => {
  if (!value) return '—'
  const normalized =
    typeof value === 'string' && /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)?$/.test(value)
      ? value.replace(' ', 'T') + 'Z'
      : value
  const date = new Date(normalized)
  return Number.isNaN(date.getTime())
    ? '—'
    : date.toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false })
}
export const actionLabel = (value) =>
  actions[String(value || '').replace(/^manage:/, '')] || value || '—'
export const shortId = (id = '', length = 12) =>
  id.length > length ? id.slice(0, 6) + '…' + id.slice(-4) : id
export const errorMessage = (e) => e?.response?.data?.message || e?.message || '操作未完成，请重试'
