import fs from 'node:fs'
import {execFileSync} from 'node:child_process'
import {checks,check,metrics,hash,call,view,fixture,manage,prepared,commit,command,cryptoBrowser,upload,bundle,keys,verify} from './acceptance-lib.mjs'
const f=await fixture(),u=f.users
const previous=JSON.parse(fs.readFileSync('tmp/implementation/stage2-result.json','utf8'))
const documentId=previous.documents[0]
const env=Object.fromEntries(fs.readFileSync('application/.env','utf8').split(/\r?\n/).filter(s=>s&&!s.startsWith('#')).map(s=>[s.slice(0,s.indexOf('=')),s.slice(s.indexOf('=')+1)]))
const sql=input=>execFileSync('docker',['exec','-i','-e','MYSQL_PWD','fabrictrace-mysql','mysql','-uroot','fabrictrace','-N'],{input,encoding:'utf8',env:{...process.env,MYSQL_PWD:env.MYSQL_PASSWORD},stdio:['pipe','pipe','pipe']})
const stopped=new Set(),result={checks,metrics}
const {browser,crypt}=await cryptoBrowser()
let trigger=false
const output='tmp/implementation/stage2-faults-result.json'
try{
 const grant=await manage(u.farmer,'share.request',{documentId,reason:'Revocation recovery acceptance'})
 await manage(u.quality,'share.approve',{id:grant.id})
 const oldKeys=await keys(u.farmer,documentId),before=await bundle(u.quality,documentId)
 execFileSync('docker',['stop','fabric-trace-aa-collaboration'],{stdio:'pipe'});stopped.add('fabric-trace-aa-collaboration')
 check('AA outage prevents pretending revocation completed',(await call('/api/workspace/manage/share.revoke',{id:grant.id},u.quality,false)).code!==200)
 check('durable revocation intent blocks target access during outage',(await call('/api/workspace/documents/'+documentId+'/tickets',undefined,u.farmer,false)).code!==200&&(await call('/api/workspace/documents/'+documentId+'/bundle',undefined,u.farmer,false)).code!==200)
 check('revocation recovery job persisted before external update',Number(sql("SELECT COUNT(*) FROM workspace_jobs WHERE state='pending' AND document_id='"+documentId+"';").trim())>=1)
 execFileSync('docker',['start','fabric-trace-aa-collaboration'],{stdio:'pipe'});stopped.delete('fabric-trace-aa-collaboration')
 let recovered=false
 for(let i=0;i<60;i++) {if((await view(u.quality)).shares.find(s=>s.id===grant.id)?.status==='revoked'){recovered=true;break}await new Promise(r=>setTimeout(r,1000))}
 check('background recovery completes accepted revocation after AA restarts',recovered)
 const after=await bundle(u.quality,documentId)
 check('recovered revocation publishes exactly one next epoch',after.anchor.epoch===before.anchor.epoch+1&&after.document.dataCID===before.document.dataCID)
 let rejected=false;try{await crypt({op:'decrypt',encrypted:verify(after),aad:after.document.aad,keys:oldKeys.keys})}catch{rejected=true}
 check('recovered update cryptographically rejects old fragments',rejected)
 // Fail only the SQL projection of this prepared command, after Fabric commit.
 const p=await prepared(u.farmer,'batch.create',{title:'Projection recovery '+Date.now(),origin:'Acceptance',quantity:10,unit:'kg',minTemp:0,maxTemp:8,participants:f.organizations,parents:[]})
 const batchId=JSON.parse(p.payload).batchId;result.batchId=batchId
 sql("DELIMITER $$\nCREATE TRIGGER acceptance_projection_fault BEFORE UPDATE ON workspace_records FOR EACH ROW BEGIN IF NEW.kind='command' AND NEW.id='"+p.commandId+"' AND JSON_UNQUOTE(JSON_EXTRACT(NEW.payload,'$.state'))='committed' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='acceptance projection outage'; END IF; END$$\nDELIMITER ;\n");trigger=true
 let failed=false;try{await commit(u.farmer,p)}catch(e){failed=e.message.includes('acceptance projection outage')}
 check('injected projection failure reaches the real commit path',failed)
 check('Fabric committed while SQL command remains recoverable',(await call('/api/public/batches/'+batchId)).data.events.length===1&&(await view(u.farmer)).commands.find(c=>c.id===p.commandId)?.state==='executing')
 sql('DROP TRIGGER acceptance_projection_fault;');trigger=false
 let projected=false
 for(let i=0;i<60;i++){if((await view(u.farmer)).commands.find(c=>c.id===p.commandId)?.state==='committed'){projected=true;break}await new Promise(r=>setTimeout(r,1000))}
 check('background recovery projects committed ledger receipt into MySQL',projected)
 const retry=await commit(u.farmer,p)
 check('recovered command retry is idempotent',(await call('/api/public/batches/'+batchId)).data.events.length===1&&retry.state==='committed'&&retry.txId.length===64)
 // Two nodes unavailable: ciphertext may be added locally but is never marked
 // stored or published before the minimum number of pins is confirmed.
 for(const name of ['fabric-trace-ipfs1','fabric-trace-ipfs2']){execFileSync('docker',['stop',name],{stdio:'pipe'});stopped.add(name)}
 await new Promise(r=>setTimeout(r,12000))
 const countBefore=(await view(u.quality)).documents.filter(d=>d.batchId===batchId).length
 let insufficient=false;try{await upload(crypt,u.quality,batchId,fs.readFileSync('tmp/implementation/inspection-fixture.pdf'),{name:'insufficient-replicas.pdf'})}catch(e){insufficient=/replica|context deadline|timed out|timeout|storage HTTP/i.test(e.message)}
 check('insufficient IPFS replicas reject document publication',insufficient)
 const incomplete=(await view(u.quality)).documents.filter(d=>d.batchId===batchId)
 check('failed replica confirmation leaves a reserved, unpublished record',incomplete.length===countBefore+1&&incomplete.every(d=>d.state==='reserved'))
 result.passed=checks.length;result.finished=new Date().toISOString()
 console.log(JSON.stringify({passed:checks.length,output}))
}finally{
 if(trigger)sql('DROP TRIGGER IF EXISTS acceptance_projection_fault;')
 for(const name of stopped)execFileSync('docker',['start',name],{stdio:'pipe'})
 let ready=false;for(let i=0;i<80;i++){try{const status=(await call('/api/workspace/storage',undefined,u.quality)).data;if(status.nodes.every(n=>n.online&&n.connections>=2)&&status.clusterPeers.length===3&&status.clusterPeers.every(p=>!p.error&&!p.ipfs?.error)){ready=true;break}}catch{}await new Promise(r=>setTimeout(r,750))}
 if(!ready)throw new Error('Restored IPFS topology did not become ready')
 fs.writeFileSync(output,JSON.stringify(result,null,2))
 await browser.close()
}
