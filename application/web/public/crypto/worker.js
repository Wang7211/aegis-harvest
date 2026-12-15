/* global Go, fabricCrypto */
importScripts('/crypto/wasm_exec.js')
const go = new Go()
const ready = fetch('/crypto/crypto.wasm')
  .then((r) => {
    if (!r.ok) throw new Error('加密组件加载失败')
    return r.arrayBuffer()
  })
  .then((bytes) => WebAssembly.instantiate(bytes, go.importObject))
  .then(({ instance }) => {
    go.run(instance).catch((e) => console.error(e))
  })
self.onmessage = async ({ data }) => {
  try {
    await ready
    const result = JSON.parse(fabricCrypto(JSON.stringify(data.input)))
    if (result.error) throw new Error(result.error)
    self.postMessage({ id: data.id, result })
  } catch (e) {
    self.postMessage({ id: data.id, error: e.message })
  }
}
