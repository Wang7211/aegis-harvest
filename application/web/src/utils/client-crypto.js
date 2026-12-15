import { ElMessageBox } from 'element-plus'
import { useUserStore } from '@/store/modules/user'
import { enroll } from '@/api/workspace'
export const from64 = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0))
export const to64 = (bytes) => {
  let s = ''
  for (let i = 0; i < bytes.length; i += 16384)
    s += String.fromCharCode(...bytes.subarray(i, i + 16384))
  return btoa(s)
}
const utf8 = (s) => new TextEncoder().encode(s)
export const digest = async (bytes) =>
  Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)), (b) =>
    b.toString(16).padStart(2, '0')
  ).join('')
const keyDB = () =>
  new Promise((resolve, reject) => {
    const req = indexedDB.open('fabric-trace-client-identity', 1)
    req.onupgradeneeded = () => req.result.createObjectStore('keys')
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
async function storedKey(id, value) {
  const db = await keyDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction('keys', value ? 'readwrite' : 'readonly')
    const r = value ? tx.objectStore('keys').put(value, id) : tx.objectStore('keys').get(id)
    let result
    r.onsuccess = () => {
      result = r.result
    }
    r.onerror = () => reject(r.error)
    tx.oncomplete = () => {
      db.close()
      resolve(result)
    }
    tx.onabort = () => reject(tx.error || new Error('业务密钥保存失败'))
  })
}
async function walletKey(password, salt) {
  const base = await crypto.subtle.importKey('raw', utf8(password), 'PBKDF2', false, ['deriveKey'])
  return crypto.subtle.deriveKey(
    { name: 'PBKDF2', salt, iterations: 600000, hash: 'SHA-256' },
    base,
    { name: 'AES-GCM', length: 256 },
    false,
    ['encrypt', 'decrypt']
  )
}
let current
export async function unlockIdentity(me) {
  const user = useUserStore()
  let pair = await storedKey(me.id)
  if (
    pair &&
    (!me.publicKey ||
      to64(new Uint8Array(await crypto.subtle.exportKey('raw', pair.publicKey))) === me.publicKey)
  ) {
    current = pair
    user.walletPassword = ''
    return
  }
  let password = user.walletPassword
  if (!password)
    password = (
      await ElMessageBox.prompt(
        '请输入登录密码以解锁业务签名密钥。密钥备份在本机加解密。',
        '解锁业务身份',
        { inputType: 'password', closeOnClickModal: false }
      )
    ).value
  try {
    if (me.wallet) {
      const key = await walletKey(password, from64(me.wallet.salt))
      const raw = await crypto.subtle.decrypt(
        { name: 'AES-GCM', iv: from64(me.wallet.nonce), additionalData: utf8(me.id) },
        key,
        from64(me.wallet.cipher)
      )
      pair = {
        privateKey: await crypto.subtle.importKey('pkcs8', raw, 'Ed25519', false, ['sign']),
        publicKey: await crypto.subtle.importKey('raw', from64(me.publicKey), 'Ed25519', true, [
          'verify'
        ])
      }
    } else {
      if (me.publicKey) throw new Error('此账号已有业务密钥，请使用原浏览器中的身份密钥')
      const generated = await crypto.subtle.generateKey('Ed25519', true, ['sign', 'verify'])
      const raw = await crypto.subtle.exportKey('pkcs8', generated.privateKey)
      const publicKey = to64(
        new Uint8Array(await crypto.subtle.exportKey('raw', generated.publicKey))
      )
      const salt = crypto.getRandomValues(new Uint8Array(16))
      const nonce = crypto.getRandomValues(new Uint8Array(12))
      const key = await walletKey(password, salt)
      const cipher = await crypto.subtle.encrypt(
        { name: 'AES-GCM', iv: nonce, additionalData: utf8(me.id) },
        key,
        raw
      )
      await enroll({
        publicKey,
        wallet: {
          version: 1,
          salt: to64(salt),
          nonce: to64(nonce),
          cipher: to64(new Uint8Array(cipher))
        }
      })
      pair = {
        privateKey: await crypto.subtle.importKey('pkcs8', raw, 'Ed25519', false, ['sign']),
        publicKey: generated.publicKey
      }
    }
    await storedKey(me.id, pair)
    current = pair
  } catch (e) {
    throw new Error('业务身份解锁失败，请检查登录密码或密钥备份：' + e.message, { cause: e })
  } finally {
    user.walletPassword = ''
  }
}
export async function sign(payload) {
  if (!current) throw new Error('业务身份尚未解锁')
  return to64(
    new Uint8Array(await crypto.subtle.sign('Ed25519', current.privateKey, utf8(payload)))
  )
}

export async function replacementIdentity(me, password) {
  const generated = await crypto.subtle.generateKey('Ed25519', true, ['sign', 'verify'])
  const raw = await crypto.subtle.exportKey('pkcs8', generated.privateKey)
  const publicKey = to64(new Uint8Array(await crypto.subtle.exportKey('raw', generated.publicKey)))
  const salt = crypto.getRandomValues(new Uint8Array(16)),
    nonce = crypto.getRandomValues(new Uint8Array(12))
  const cipher = await crypto.subtle.encrypt(
    { name: 'AES-GCM', iv: nonce, additionalData: utf8(me.id) },
    await walletKey(password, salt),
    raw
  )
  const wallet = {
    version: 1,
    salt: to64(salt),
    nonce: to64(nonce),
    cipher: to64(new Uint8Array(cipher))
  }
  const walletDigest = await digest(
    utf8(JSON.stringify(['1', wallet.salt, wallet.nonce, wallet.cipher]))
  )
  return {
    publicKey,
    wallet,
    walletDigest,
    proof: async (message) =>
      to64(
        new Uint8Array(await crypto.subtle.sign('Ed25519', generated.privateKey, utf8(message)))
      ),
    install: async () => {
      const pair = {
        privateKey: await crypto.subtle.importKey('pkcs8', raw, 'Ed25519', false, ['sign']),
        publicKey: generated.publicKey
      }
      await storedKey(me.id, pair)
      current = pair
    }
  }
}
let worker,
  sequence = 0
const waiting = new Map()
export function cryptography(input) {
  if (!worker) {
    worker = new Worker('/crypto/worker.js')
    worker.onmessage = ({ data }) => {
      const p = waiting.get(data.id)
      if (!p) return
      clearTimeout(p.timer)
      waiting.delete(data.id)
      data.error ? p.reject(new Error(data.error)) : p.resolve(data.result)
    }
    worker.onerror = (e) => {
      for (const p of waiting.values()) {
        clearTimeout(p.timer)
        p.reject(new Error(e.message || '加密进程不可用'))
      }
      waiting.clear()
      worker.terminate()
      worker = null
    }
  }
  return new Promise((resolve, reject) => {
    const id = ++sequence
    const timer = setTimeout(() => {
      waiting.delete(id)
      reject(new Error('加解密超时'))
    }, 120000)
    waiting.set(id, { resolve, reject, timer })
    worker.postMessage({ id, input })
  })
}
export { verifyBundle } from './document-integrity'
export { temperatureRange } from './measurement'
