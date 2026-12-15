// Real application/Fabric/IPFS helpers. No request interception or mocked data.
import fs from 'node:fs'
import crypto from 'node:crypto'
import {execFileSync} from 'node:child_process'
import { createRequire } from 'node:module'
const require = createRequire(new URL('../web/package.json', import.meta.url))
export const { chromium } = require('playwright')
export const base = process.env.TEST_URL || 'http://localhost:19090'
export const checks = [], metrics = []
export function check(name, condition) {
  if (!condition) throw new Error('FAIL '+name)
  checks.push(name); console.log('PASS '+name)
}
export const hash = bytes => crypto.createHash('sha256').update(bytes).digest('hex')
export function legacyOpening(){
 const env=Object.fromEntries(fs.readFileSync('application/.env','utf8').split(/\r?\n/).filter(s=>s&&!s.startsWith('#')).map(s=>[s.slice(0,s.indexOf('=')),s.slice(s.indexOf('=')+1)]))
 const raw=execFileSync('docker',['exec','-i','-e','MYSQL_PWD','fabrictrace-mysql','mysql','-uroot','fabrictrace','-N','--raw'],{input:"SELECT payload FROM workspace_records WHERE kind='command' AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.state'))='committed' AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.payload')) LIKE '%batch.balance.open%' ORDER BY id LIMIT 1;",encoding:'utf8',env:{...process.env,MYSQL_PWD:env.MYSQL_PASSWORD},stdio:['pipe','pipe','pipe']}).trim()
 if(!raw)return null;const command=JSON.parse(raw),event=JSON.parse(command.payload);return {command,event,input:command.input}
}
export const b64 = bytes => Buffer.from(bytes).toString('base64')
export async function call(path, input, user, expected=true) {
  const start = performance.now()
  const response = await fetch(base+path, {method:input===undefined?'GET':'POST',headers:{'Content-Type':'application/json',...(user?{Authorization:'Bearer '+user.token}:{})},body:input===undefined?undefined:JSON.stringify(input),signal:AbortSignal.timeout(190000)})
  const value = await response.json()
  metrics.push({path:path.replace(/doc_[a-f0-9]+/g,':doc'),ms:Math.round(performance.now()-start),success:value.code===200})
  if(expected && value.code!==200)throw new Error(path+': '+JSON.stringify(value))
  return value
}
export const view = async user => (await call('/api/workspace',undefined,user)).data
export const manage = async (user,action,input) => (await call('/api/workspace/manage/'+action,input,user)).data
export async function login(user) {
  const r=await call('/login',{username:user.username,password:user.password});user.token=r.jwt;return user
}
export async function administrator(){
 const user=await login(JSON.parse(fs.readFileSync('application/.runtime/bootstrap.json','utf8'))),profile=await view(user)
 user.id=profile.me.id;const wallet=profile.me.wallet
 if(!wallet)throw new Error('Administrator signing identity has not been initialized')
 const key=crypto.pbkdf2Sync(user.password,Buffer.from(wallet.salt,'base64'),600000,32,'sha256'),encrypted=Buffer.from(wallet.cipher,'base64')
 const decipher=crypto.createDecipheriv('aes-256-gcm',key,Buffer.from(wallet.nonce,'base64'));decipher.setAAD(Buffer.from(user.id));decipher.setAuthTag(encrypted.subarray(-16));user.privateKey=Buffer.concat([decipher.update(encrypted.subarray(0,-16)),decipher.final()]).toString('base64');return user
}
export function sign(user,payload) {
  return crypto.sign(null,Buffer.from(payload),crypto.createPrivateKey({key:Buffer.from(user.privateKey,'base64'),type:'pkcs8',format:'der'})).toString('base64')
}
export async function prepared(user,action,input) {return (await call('/api/workspace/prepare/'+action,input,user)).data}
export async function commit(user,p) {return (await call('/api/workspace/commit',{commandId:p.commandId,signature:sign(user,p.payload)},user)).data}
export async function command(user,action,input) {return commit(user,await prepared(user,action,input))}
export async function fixture() {
  const f=JSON.parse(fs.readFileSync(process.env.STAGE1_RESULT||'tmp/implementation/stage1-result.json','utf8'))
  for(const user of [...Object.values(f.users),f.employee,f.outsider])await login(user)
  return f
}
export async function cryptoBrowser() {
  const browser=await chromium.launch({headless:true,executablePath:process.env.CHROME_PATH||(process.platform==='win32'?'C:/Program Files/Google/Chrome/Application/chrome.exe':undefined)})
  const page=await browser.newPage()
  await page.goto(base+'/ping')
  await page.evaluate(()=>{
    const worker=new Worker('/crypto/worker.js');let seq=0;const pending=new Map()
    worker.onmessage=({data})=>{const p=pending.get(data.id);pending.delete(data.id);if(data.error)p.reject(new Error(data.error));else p.resolve(data.result)}
    window.cryptoCall=input=>new Promise((resolve,reject)=>{const id=++seq;pending.set(id,{resolve,reject});worker.postMessage({id,input})})
  })
  return {browser,page,crypt:async input=>{
    const start=performance.now();const out=await page.evaluate(input=>window.cryptoCall(input),input)
    metrics.push({operation:'browser.'+input.op,ms:Math.round(performance.now()-start),bytes:input.plain?Buffer.from(input.plain,'base64').length:undefined})
    return out
  }}
}
export async function upload(crypt,user,batchId,bytes,{name='inspection.pdf',type='inspection_report',previous='',storageBatch='',caseId=''}={}) {
  let measurement
  if(type==='temperature_csv'){const rows=bytes.toString().trim().split(/\r?\n/).map(r=>r.split(',')),column=rows[0].findIndex(v=>/^(temperature|温度)$/i.test(v.trim())),values=rows.slice(1).filter(r=>r.some(v=>v.trim())).map(r=>Number(r[column]));measurement={source:'manual-csv',actor:user.id,count:values.length,min:Math.min(...values),max:Math.max(...values),plainHash:hash(bytes)}}
  const r=(await call('/api/workspace/documents/reserve',{batchId,name,type,previous,size:bytes.length,storageBatch,measurement,caseId},user)).data
  const d=r.document
  const encrypted=await crypt({op:'encrypt',plain:b64(bytes),aad:d.aad,policy:d.policy,public:r.public})
  const ownerSignature=sign(user,'DOC|'+d.id+'|'+hash(Buffer.from(encrypted.cipher,'base64'))+'|'+hash(Buffer.from(d.aad,'base64'))+'|'+d.policyDigest+'|'+encrypted.nonce)
  const stored=(await call('/api/workspace/documents/upload',{id:d.id,encrypted,ownerSignature},user)).data
  return {d:stored,encrypted,ownerSignature,bytes:b64(bytes)}
}
export const bundle=async (user,id)=>(await call('/api/workspace/documents/'+id+'/bundle',undefined,user)).data
export async function stageEvidence(crypt,user,batchId,action){
 const type=({process:'processing_record',dispatch:'shipping_record',receive:'handover_record',sell:'sales_record'})[action]
 const v=await upload(crypt,user,batchId,Buffer.from('Synthetic '+action+' evidence for '+batchId),{name:action+'-evidence.txt',type})
 await command(user,'anchor.publish',{documents:[v.d.id]})
 return v.d.id
}
export async function keys(user,id) {
  const tickets=(await call('/api/workspace/documents/'+id+'/tickets',undefined,user)).data
  const result=[]
  for(const t of tickets){const r=await fetch(t.url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(t)});if(!r.ok)throw new Error('Authority issuance HTTP '+r.status);result.push(...(await r.json()).keys)}
  return {keys:result,tickets}
}
export function verify(v) {
  const d=v.document,f=d.fields,dec=s=>Buffer.from(s,'base64')
  check('data and capsule digests verified',hash(dec(v.encrypted.cipher))===d.dataHash&&hash(dec(v.keyBytes))===d.keyHash)
  const aad=JSON.parse(dec(d.aad).toString())
  const expected=[d.id,v.anchor.id,d.batchId,d.type,d.policyDigest,String(d.size),String(d.version),d.previous,d.owner];if(d.contextDigest)expected.push(d.contextDigest)
  check('object, storage batch, owner and content version bound',f.length===16&&f[0]===d.id&&f[12]===v.anchor.id&&f[13]===d.owner&&f[14]===hash(dec(d.ownerSignature))&&f[15]===d.nonce&&JSON.stringify(aad)===JSON.stringify(expected))
  let root=hash(Buffer.from('leaf:'+JSON.stringify(f)))
  for(const p of d.proof||[])root=hash(Buffer.from('node:'+(p.left?p.hash+root:root+p.hash)))
  check('membership proof matches current Fabric root',root===v.anchor.root)
  const pub=crypto.createPublicKey({key:{kty:'OKP',crv:'Ed25519',x:dec(v.ownerPublicKey).toString('base64url')},format:'jwk'})
  check('publisher content signature verified',crypto.verify(null,Buffer.from('DOC|'+d.id+'|'+d.dataHash+'|'+hash(dec(d.aad))+'|'+d.policyDigest+'|'+d.nonce),pub,dec(d.ownerSignature)))
  return {...v.encrypted,header:JSON.parse(dec(v.keyBytes).toString())}
}
