import { actions } from './business'
export const categories = [
  { id: 'supply', name: '原料供应', icon: 'Sprout', number: '01' },
  { id: 'quality', name: '质量检验', icon: 'ShieldCheck', number: '02' },
  { id: 'processing', name: '生产加工', icon: 'Factory', number: '03' },
  { id: 'logistics', name: '物流运输', icon: 'Truck', number: '04' },
  { id: 'sales', name: '销售接收', icon: 'Store', number: '05' },
  { id: 'anchoring', name: '资料锚定', icon: 'Layers' },
  { id: 'exception', name: '异常处置', icon: 'Alert' },
  { id: 'governance', name: '身份与治理', icon: 'Users' }
]
const labels = {
  ...actions,
  'anchor.update': '更新锚定版本',
  'organization.register': '登记企业链上身份',
  'identity.register': '登记链上签名身份',
  'workspace.initialize': '初始化协作账本',
  system: '通道配置 / 系统交易'
}
export const actionLabel = (v, derived = false) =>
  derived && v === 'batch.create' ? '登记加工产品批次' : labels[v] || '链码调用'
export const categoryLabel = (v) => categories.find((c) => c.id === v)?.name || '身份与治理'
export const ledgerTime = (v) =>
  v
    ? new Date(v).toLocaleString('zh-CN', { hour12: false, timeZone: 'Asia/Shanghai' })
    : '未提供时间'
export const ledgerLink = (kind, id) =>
  '/blockchain-explorer/' + kind + '/' + encodeURIComponent(id)
export const transactionStatus = (row) =>
  row.validation === 'UNKNOWN' ? '状态未知' : row.valid ? '有效' : '无效'
