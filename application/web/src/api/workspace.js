import request from '@/utils/request'
const base = '/api/workspace'
export const workspace = () => request.get(base)
export const enroll = (data) => request.post(base + '/identity', data)
export const recoverIdentity = (data) =>
  request.post(base + '/identity/recover', data, { timeout: 180000 })
export const manage = (action, data) =>
  request.post(base + '/manage/' + action, data, {
    timeout: 180000,
    headers: { 'Idempotency-Key': crypto.randomUUID() }
  })
export const records = (kind, params) => request.get(base + '/records/' + kind, { params })
export const jobs = (params) => request.get(base + '/jobs', { params })
export const retryJob = (id) =>
  request.post(base + '/jobs/' + encodeURIComponent(id) + '/retry', {})
export const prepare = (action, data) =>
  request.post(base + '/prepare/' + action, data, { timeout: 180000 })
export const commit = (data) => request.post(base + '/commit', data, { timeout: 180000 })
export const reserve = (data) => request.post(base + '/documents/reserve', data)
export const upload = (data) => request.post(base + '/documents/upload', data, { timeout: 180000 })
export const bundle = (id) => request.get(base + '/documents/' + id + '/bundle', { timeout: 90000 })
export const tickets = (id) => request.get(base + '/documents/' + id + '/tickets')
export const audit = () => request.get(base + '/audit')
export const storage = () => request.get(base + '/storage')
export const metrics = () => request.get(base + '/metrics')
export const anchorVersion = (id, epoch) =>
  request.get(base + '/anchors/' + encodeURIComponent(id) + '/versions/' + epoch)
export const publicBatch = (id) => request.get('/api/public/batches/' + encodeURIComponent(id))
