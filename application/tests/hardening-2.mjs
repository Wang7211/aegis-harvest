import fs from 'node:fs'
import {base,checks,check,fixture,call,view,command,prepared,commit,cryptoBrowser,upload,administrator,legacyOpening} from './acceptance-lib.mjs'
const f=await fixture(),u=f.users,admin=await administrator(),{browser,crypt}=await cryptoBrowser()
const result={baseUrl:base,checks},output='tmp/implementation/hardening-2-result.json'
const source=async(quantity,unit='kg')=>{const title='Quantity source '+Date.now()+' '+Math.random();await command(u.farmer,'batch.create',{title,origin:'Acceptance',quantity,unit,minTemp:0,maxTemp:8,participants:f.organizations,parents:[]});return (await view(u.farmer)).batches.find(b=>b.title===title)}
const input=(parents,inputs,quantity,lossQuantity=0,unit='kg')=>({title:'Derived '+Date.now()+' '+Math.random(),origin:'Processing',quantity,unit,minTemp:0,maxTemp:8,participants:f.organizations,parents,inputs,lossQuantity})
try{
 const a=await source(100),b=await source(50)
 check('derived batch requires explicit per-parent inputs',(await call('/api/workspace/prepare/batch.create',input([a.id],[],10),u.factory,false)).code!==200)
 check('input must balance output and loss',(await call('/api/workspace/prepare/batch.create',input([a.id],[{batchId:a.id,quantity:60}],55,6),u.factory,false)).code!==200)
 check('input and output units cannot be mixed',(await call('/api/workspace/prepare/batch.create',input([a.id],[{batchId:a.id,quantity:60}],60,0,'g'),u.factory,false)).code!==200)
 await command(u.factory,'batch.create',input([a.id],[{batchId:a.id,quantity:60}],55,5))
 let p=(await call('/api/public/batches/'+a.id)).data
 check('creating output reserves input and records exact remaining balance',p.allocatedQuantity===60&&p.availableQuantity===40)
 check('allocated quantity cannot be spent again',(await call('/api/workspace/prepare/batch.create',input([a.id],[{batchId:a.id,quantity:60}],60),u.factory,false)).code!==200)
 await command(u.factory,'batch.create',input([a.id,b.id],[{batchId:a.id,quantity:40},{batchId:b.id,quantity:10}],48,2))
 check('merge consumes independently checked parent quantities',(await call('/api/public/batches/'+a.id)).data.availableQuantity===0&&(await call('/api/public/batches/'+b.id)).data.availableQuantity===40)
 const one=await prepared(u.factory,'batch.create',input([b.id],[{batchId:b.id,quantity:30}],30)),two=await prepared(u.factory,'batch.create',input([b.id],[{batchId:b.id,quantity:30}],30))
 const settled=await Promise.allSettled([commit(u.factory,one),commit(u.factory,two)])
 check('concurrent commands cannot overspend one parent',settled.filter(v=>v.status==='fulfilled').length===1&&(await call('/api/public/batches/'+b.id)).data.availableQuantity===10)
 const success=settled[0].status==='fulfilled'?one:two,first=settled.find(v=>v.status==='fulfilled').value
 check('retry preserves original transaction and allocation',(await commit(u.factory,success)).txId===first.txId&&(await call('/api/public/batches/'+b.id)).data.allocatedQuantity===40)
 const decimal=await source(0.3);await command(u.factory,'batch.create',input([decimal.id],[{batchId:decimal.id,quantity:0.3}],0.2,0.1))
 check('decimal allocation uses exact integer arithmetic',(await call('/api/public/batches/'+decimal.id)).data.availableQuantity===0)
 check('more than six decimal places rejected',(await call('/api/workspace/prepare/batch.create',input([],[],0.0000001),u.farmer,false)).code!==200)
 // Existing pre-upgrade descendants remain present; their missing input detail
 // must be reviewed explicitly and never silently treated as unused quantity.
 const old=JSON.parse(fs.readFileSync('tmp/implementation/stage3-result.json','utf8')),legacy=(await view(u.factory)).batches.find(v=>v.id===old.descendants[0])
 if(legacy?.accountingStatus==='review_required'){
 check('legacy parent with unknown inputs is marked for review',legacy.accountingStatus==='review_required'&&legacy.availableQuantity===0)
 const statement=await upload(crypt,u.factory,legacy.id,Buffer.from('Synthetic opening allocation statement: legacy child consumed 20 kg'),{name:'opening-allocation.txt',type:'allocation_statement'})
 await command(u.factory,'anchor.publish',{documents:[statement.d.id]})
 const review={batchId:legacy.id,usedQuantity:legacy.quantity,documentId:statement.d.id,reason:'Reviewed source enterprise statement and legacy descendants'}
 check('enterprise cannot approve its own opening statement',(await call('/api/workspace/prepare/batch.balance.open',review,u.factory,false)).code!==200)
 await command(admin,'batch.balance.open',review)
 p=(await call('/api/public/batches/'+legacy.id)).data
 check('platform review records opening balance without clearing recall',p.accountingStatus==='ready'&&p.allocatedQuantity===legacy.quantity&&p.availableQuantity===0&&p.status==='recalled')
  }else{
 const opening=legacyOpening();if(opening){const batch=(await call('/api/public/batches/'+opening.event.batchId)).data;check('previously reviewed legacy opening remains effective',batch.accountingStatus==='ready'&&batch.allocatedQuantity>=opening.input.usedQuantity&&batch.availableQuantity+batch.allocatedQuantity===batch.quantity)
 let rejected=false;try{await command(admin,'batch.balance.open',opening.input)}catch(e){rejected=/opening allocation already/.test(e.message)}
 check('completed legacy opening cannot be applied a second time',rejected)
 check('duplicate opening preserves recall and allocated balance',(await call('/api/public/batches/'+batch.id)).data.allocatedQuantity===batch.allocatedQuantity&&batch.status==='recalled')
 }else{result.notApplicable=['No pre-upgrade opening exists; chaincode legacy migration tests apply']}
 }
 result.sources=[a.id,b.id,decimal.id];result.passed=checks.length;result.finished=new Date().toISOString();console.log(JSON.stringify({passed:checks.length,output}))
}finally{fs.writeFileSync(output,JSON.stringify(result,null,2));await browser.close()}
