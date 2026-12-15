import fs from 'node:fs'
import {base,checks,metrics,check,hash,call,view,manage,fixture,cryptoBrowser,upload,bundle,keys,verify,prepared,commit,command} from './acceptance-lib.mjs'
const f=await fixture(),u=f.users,s=JSON.parse(fs.readFileSync('tmp/implementation/stage2-result.json','utf8'))
const {browser,crypt}=await cryptoBrowser(),result={baseUrl:base,checks,metrics,files:[],anchors:[]}
const output='tmp/implementation/stage3-security-performance-result.json'
try{
 const grant=await manage(f.employee,'share.request',{documentId:s.documents[0],reason:'Member disable acceptance'})
 await manage(u.quality,'share.approve',{id:grant.id})
 const old=await bundle(f.employee,s.documents[0]),oldKeys=await keys(f.employee,s.documents[0])
 await manage(u.farmer,'member.disable',{user:f.employee.id})
 check('enterprise manager disables a member and revokes its document grants',(await view(f.employee)).me.status==='disabled'&&(await call('/api/workspace/documents/'+s.documents[0]+'/tickets',undefined,f.employee,false)).code!==200)
 check('disabled member cannot perform business commands',(await call('/api/workspace/prepare/freeze',{batchId:s.batchId,reason:'Unauthorized freeze'},f.employee,false)).code!==200)
 const current=await bundle(u.quality,s.documents[0]);let blocked=false
 try{await crypt({op:'decrypt',encrypted:verify(current),aad:current.document.aad,keys:oldKeys.keys})}catch{blocked=true}
 check('member disable rotates scope cryptographically without rewriting file data',blocked&&current.document.dataCID===old.document.dataCID&&current.document.keyCID!==old.document.keyCID&&current.anchor.epoch===old.anchor.epoch+1)
 const refreshed=await keys(u.quality,s.documents[0])
 check('remaining user still decrypts after member disable',hash(Buffer.from((await crypt({op:'decrypt',encrypted:verify(current),aad:current.document.aad,keys:refreshed.keys})).plain,'base64'))===hash(fs.readFileSync('tmp/implementation/inspection-fixture.pdf')))
 const title='Measured storage '+Date.now()
 await command(u.farmer,'batch.create',{title,origin:'Acceptance field',quantity:100,unit:'kg',minTemp:0,maxTemp:8,participants:f.organizations,parents:[]})
 const batch=(await view(u.farmer)).batches.find(b=>b.title===title);result.batchId=batch.id
 let group='',ids=[]
 for(const size of [16*1024,256*1024,1024*1024]){
  const plain=Buffer.alloc(size,65);Buffer.from('Synthetic agricultural record '+size).copy(plain)
  const start=performance.now(),v=await upload(crypt,u.farmer,batch.id,plain,{name:'agricultural-record-'+size+'.bin',type:'planting_record',storageBatch:group})
  group=v.d.anchorId;ids.push(v.d.id);result.files.push({bytes:size,encryptUploadMs:Math.round(performance.now()-start),documentId:v.d.id})
 }
 const p=await prepared(u.farmer,'anchor.publish',{documents:ids}),start=performance.now();await commit(u.farmer,p)
 result.anchors.push({count:3,payloadBytes:Buffer.byteLength(p.payload),commitMs:Math.round(performance.now()-start)})
 const last=await bundle(u.farmer,ids[2]),fragments=await keys(u.farmer,ids[2]),decoded=await crypt({op:'decrypt',encrypted:verify(last),aad:last.document.aad,keys:fragments.keys})
 const expected=Buffer.alloc(1024*1024,65);Buffer.from('Synthetic agricultural record '+expected.length).copy(expected)
 check('one MiB encrypted file round-trips through IPFS and browser WASM',hash(Buffer.from(decoded.plain,'base64'))===hash(expected))
 const single=await upload(crypt,u.farmer,batch.id,Buffer.from('Independent agricultural record'),{name:'single-record.txt',type:'planting_record'})
 const p1=await prepared(u.farmer,'anchor.publish',{documents:[single.d.id]}),start1=performance.now();await commit(u.farmer,p1)
 result.anchors.push({count:1,payloadBytes:Buffer.byteLength(p1.payload),commitMs:Math.round(performance.now()-start1)})
 check('actual one-object and three-object anchor payloads have equal byte length',Buffer.byteLength(p.payload)===Buffer.byteLength(p1.payload))
 check('actual browser encryption timings recorded for all three file sizes',metrics.filter(m=>m.operation==='browser.encrypt').length===4&&result.files.length===3&&metrics.filter(m=>m.operation==='browser.encrypt').every(m=>m.ms>0))
 result.passed=checks.length;result.finished=new Date().toISOString();console.log(JSON.stringify({passed:checks.length,files:result.files.map(({bytes,encryptUploadMs})=>({bytes,encryptUploadMs})),anchors:result.anchors,output}))
}finally{fs.writeFileSync(output,JSON.stringify(result,null,2));await browser.close()}
