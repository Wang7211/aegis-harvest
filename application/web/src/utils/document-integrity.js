import { measurementValues } from './measurement'
const from64 = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0))
const utf8 = (s) => new TextEncoder().encode(s)
const digest = async (bytes) =>
  Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)), (b) =>
    b.toString(16).padStart(2, '0')
  ).join('')
export async function verifyBundle(value) {
  const { document: d, anchor, encrypted, keyBytes, ownerPublicKey } = value
  const aadContext = JSON.parse(new TextDecoder().decode(from64(d.aad)))
  if (
    d.fields.length !== 16 ||
    ![9, 10].includes(aadContext.length) ||
    encrypted.nonce !== d.nonce ||
    d.fields[12] !== anchor.id ||
    d.fields[13] !== d.owner ||
    d.fields[14] !== (await digest(from64(d.ownerSignature))) ||
    d.fields[15] !== d.nonce ||
    d.anchorId !== anchor.id ||
    aadContext[0] !== d.id ||
    aadContext[1] !== anchor.id ||
    aadContext[2] !== d.batchId ||
    aadContext[3] !== d.type ||
    aadContext[4] !== d.policyDigest ||
    aadContext[5] !== String(d.size) ||
    aadContext[6] !== String(d.version) ||
    aadContext[7] !== d.previous ||
    aadContext[8] !== d.owner
  )
    throw new Error('资料与业务批次、锚定批次或发布者不一致')
  if (aadContext.length === 10) {
    const expected = d.measurement
      ? await digest(utf8(JSON.stringify(measurementValues(d.measurement))))
      : await digest(utf8(JSON.stringify(['case', d.caseId, d.batchId])))
    if (d.contextDigest !== expected || aadContext[9] !== expected)
      throw new Error('签名测量摘要或异常关联校验失败')
  }
  const dataHash = await digest(from64(encrypted.cipher))
  const keyHash = await digest(from64(keyBytes))
  const aadHash = await digest(from64(d.aad))
  if (
    dataHash !== d.dataHash ||
    keyHash !== d.keyHash ||
    d.fields[3] !== d.dataCID ||
    d.fields[4] !== d.keyCID ||
    d.fields[5] !== dataHash ||
    d.fields[6] !== keyHash ||
    d.fields[8] !== aadHash ||
    d.fields[9] !== d.policyDigest ||
    d.fields[0] !== d.id ||
    d.fields[1] !== d.batchId ||
    d.fields[2] !== d.type ||
    d.fields[10] !== String(d.version) ||
    d.fields[11] !== d.previous ||
    from64(encrypted.cipher).length !== d.size + 16
  )
    throw new Error('文件、对象归属或版本绑定核验失败')
  let root = await digest(utf8('leaf:' + JSON.stringify(d.fields)))
  for (const p of d.proof || [])
    root = await digest(utf8('node:' + (p.left ? p.hash + root : root + p.hash)))
  if (root !== anchor.root) throw new Error('Merkle 证明与当前链上根不匹配')
  const publicKey = await crypto.subtle.importKey('raw', from64(ownerPublicKey), 'Ed25519', false, [
    'verify'
  ])
  if (
    !(await crypto.subtle.verify(
      'Ed25519',
      publicKey,
      from64(d.ownerSignature),
      utf8('DOC|' + d.id + '|' + dataHash + '|' + aadHash + '|' + d.policyDigest + '|' + d.nonce)
    ))
  )
    throw new Error('资料发布者签名核验失败')
  const header = JSON.parse(new TextDecoder().decode(from64(keyBytes)))
  if (d.fields[7] !== JSON.stringify(Object.keys(header.components).sort()))
    throw new Error('密钥封装属性版本与链上承诺不一致')
  if ((await digest(utf8(header.policy.replace(/:v\d+/g, '')))) !== d.policyDigest)
    throw new Error('访问策略摘要不匹配')
  return { ...encrypted, header }
}
