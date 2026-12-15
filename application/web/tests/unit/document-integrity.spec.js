import { describe, it, expect, vi } from 'vitest'
import { webcrypto, generateKeyPairSync, sign, createHash } from 'node:crypto'
import { verifyBundle } from '@/utils/document-integrity'
const digest = (b) => createHash('sha256').update(b).digest('hex')
const encoded = (b) => Buffer.from(b).toString('base64')
function sample() {
  const pair = generateKeyPairSync('ed25519')
  const header = {
    policy: 'enterprise:A:v1 AND collaboration:R:v1',
    components: { 'enterprise:A:v1': {}, 'collaboration:R:v1': {} }
  }
  const policyDigest = digest(header.policy.replace(/:v\d+/g, ''))
  const d = {
    id: 'R',
    batchId: 'crop',
    anchorId: 'storage',
    type: 'inspection_report',
    owner: 'alice',
    size: 32,
    version: 2,
    previous: 'old',
    policyDigest,
    nonce: encoded(Buffer.alloc(12)),
    dataCID: 'data',
    keyCID: 'key',
    proof: []
  }
  d.aad = encoded(
    JSON.stringify([d.id, d.anchorId, d.batchId, d.type, policyDigest, '32', '2', 'old', 'alice'])
  )
  const encrypted = {
    cipher: encoded(Buffer.alloc(48)),
    nonce: d.nonce,
    header: { untrusted: true }
  }
  const keyBytes = encoded(JSON.stringify(header))
  d.dataHash = digest(Buffer.from(encrypted.cipher, 'base64'))
  d.keyHash = digest(Buffer.from(keyBytes, 'base64'))
  const aadHash = digest(Buffer.from(d.aad, 'base64'))
  d.ownerSignature = encoded(
    sign(
      null,
      Buffer.from('DOC|R|' + d.dataHash + '|' + aadHash + '|' + policyDigest + '|' + d.nonce),
      pair.privateKey
    )
  )
  d.fields = [
    d.id,
    d.batchId,
    d.type,
    d.dataCID,
    d.keyCID,
    d.dataHash,
    d.keyHash,
    JSON.stringify(Object.keys(header.components).sort()),
    aadHash,
    policyDigest,
    '2',
    'old',
    'storage',
    'alice',
    digest(Buffer.from(d.ownerSignature, 'base64')),
    d.nonce
  ]
  const anchor = { id: 'storage', root: digest('leaf:' + JSON.stringify(d.fields)) }
  return {
    document: d,
    anchor,
    encrypted,
    keyBytes,
    ownerPublicKey: encoded(Buffer.from(pair.publicKey.export({ format: 'jwk' }).x, 'base64url'))
  }
}
describe('client verifies ciphertext against the current commitment before decryption', () => {
  vi.stubGlobal('crypto', webcrypto)
  it('uses verified IPFS capsule bytes rather than the separate header object', async () => {
    const v = sample()
    const result = await verifyBundle(v)
    expect(result.header.policy).toBe('enterprise:A:v1 AND collaboration:R:v1')
    expect(result.header.untrusted).toBeUndefined()
  })
  it.each(['batchId', 'owner', 'version', 'previous', 'nonce', 'type', 'size'])(
    'rejects changed %s metadata',
    async (key) => {
      const v = sample()
      v.document[key] = typeof v.document[key] === 'number' ? 99 : 'substituted'
      await expect(verifyBundle(v)).rejects.toThrow()
    }
  )
  it.each([2, 7, 10, 11, 12, 13, 14, 15])(
    'rejects inconsistent committed context field %s',
    async (i) => {
      const v = sample()
      v.document.fields[i] = 'substituted'
      v.anchor.root = digest('leaf:' + JSON.stringify(v.document.fields))
      await expect(verifyBundle(v)).rejects.toThrow()
    }
  )
  it('rejects ciphertext alteration and stale membership proofs', async () => {
    const v = sample()
    v.encrypted.cipher = encoded(Buffer.alloc(48, 1))
    await expect(verifyBundle(v)).rejects.toThrow()
    const old = sample()
    old.anchor.root = 'f'.repeat(64)
    await expect(verifyBundle(old)).rejects.toThrow(/Merkle/)
  })
})
