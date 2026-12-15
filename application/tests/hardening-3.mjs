import fs from 'node:fs'
import {execFileSync} from 'node:child_process'
import {base,checks,check,fixture,call,view,manage,command,cryptoBrowser,upload,stageEvidence} from './acceptance-lib.mjs'
const f=await fixture(),u=f.users,{browser,crypt}=await cryptoBrowser(),result={baseUrl:base,checks},output='tmp/implementation/hardening-3-result.json'
const env=Object.fromEntries(fs.readFileSync('application/.env','utf8').split(/\r?\n/).filter(s=>s&&!s.startsWith('#')).map(s=>[s.slice(0,s.indexOf('=')),s.slice(s.indexOf('=')+1)]))
const sql=input=>execFileSync('docker',['exec','-i','-e','MYSQL_PWD','fabrictrace-mysql','mysql','-uroot','fabrictrace','-N'],{input,encoding:'utf8',env:{...process.env,MYSQL_PWD:env.MYSQL_PASSWORD},stdio:['pipe','pipe','pipe']})
const poll=async fn=>{for(let i=0;i<100;i++){try{if(await fn())return true}catch{}await new Promise(r=>setTimeout(r,750))}return false}
let trigger=false
async function review(c,resolution){const d=await upload(crypt,u.quality,c.batchId,Buffer.from('Synthetic review report for '+c.id),{name:'review-'+c.id+'.txt',type:'review_report',caseId:c.id});await command(u.quality,'anchor.publish',{documents:[d.d.id]});await command(u.quality,'case.review',{caseId:c.id,documentId:d.d.id,resolution});return d.d.id}
try{
 const title='Durable cold-chain '+Date.now();await command(u.farmer,'batch.create',{title,origin:'Acceptance',quantity:100,unit:'kg',minTemp:0,maxTemp:8,participants:f.organizations,parents:[]})
 const b=(await view(u.quality)).batches.find(b=>b.title===title);result.batchId=b.id
 const report=await upload(crypt,u.quality,b.id,fs.readFileSync('application/tests/fixtures/inspection.pdf'));await command(u.quality,'anchor.publish',{documents:[report.d.id]});await command(u.quality,'inspect.pass',{batchId:b.id,reportId:report.d.id})
 await command(u.factory,'process',{batchId:b.id,documentId:await stageEvidence(crypt,u.factory,b.id,'process')});await command(u.logistics,'dispatch',{batchId:b.id,documentId:await stageEvidence(crypt,u.logistics,b.id,'dispatch')})
 check('temperature reservation requires signed source summary',(await call('/api/workspace/documents/reserve',{batchId:b.id,name:'unbound.csv',type:'temperature_csv',size:30},u.logistics,false)).code!==200)
 const csv=Buffer.from('time,temperature\na,3.2\nb,12.5\nc,4.1\n'),temperature=await upload(crypt,u.logistics,b.id,csv,{name:'signed-temperature.csv',type:'temperature_csv'});result.documentId=temperature.d.id
 check('measurement commitment included in encrypted-object AAD',JSON.parse(Buffer.from(temperature.d.aad,'base64')).length===10&&temperature.d.contextDigest.length===64&&temperature.d.measurement.actor===u.logistics.id)
 sql("DELIMITER $$\nCREATE TRIGGER hardening_temperature_fault BEFORE UPDATE ON workspace_records FOR EACH ROW BEGIN IF NEW.kind='batch' AND NEW.id='"+b.id+"' AND JSON_UNQUOTE(JSON_EXTRACT(NEW.payload,'$.status'))='frozen' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='acceptance temperature projection outage'; END IF; END$$\nDELIMITER ;\n");trigger=true
 await command(u.logistics,'anchor.publish',{documents:[temperature.d.id]})
 check('backend freezes from anchored signed measurement without browser orchestration',await poll(async()=>(await call('/api/public/batches/'+b.id)).data.status==='frozen'))
 const c=(await view(u.quality)).cases.find(c=>c.documentId===temperature.d.id)
 check('exception and pending task persist across projection failure',!!c&&Number(sql("SELECT COUNT(*) FROM workspace_jobs WHERE action='temperature.alert' AND document_id='"+temperature.d.id+"' AND state='pending';").trim())===1)
 check('pending cold-chain review blocks receiver',(await call('/api/workspace/prepare/receive',{batchId:b.id},u.shop,false)).code!==200)
 sql('DROP TRIGGER hardening_temperature_fault;');trigger=false
 execFileSync('docker',['restart','fabric-trace-app'],{stdio:'pipe'})
 check('application restart recovers durable freeze projection',await poll(async()=>{const state=await view(u.quality);return state.batches.find(x=>x.id===b.id)?.status==='frozen'&&Number(sql("SELECT COUNT(*) FROM workspace_jobs WHERE action='temperature.alert' AND document_id='"+temperature.d.id+"' AND state='pending';").trim())===0}))
 check('recovery does not duplicate alert on the ledger',(await call('/api/public/batches/'+b.id)).data.events.filter(e=>e.action==='temperature.alert').length===1)
 check('old text-only case-resolution route cannot bypass review',(await call('/api/workspace/manage/case.resolve',{id:c.id,resolution:'No report'},u.quality,false)).code!==200)
 check('signed review requires anchored report',(await call('/api/workspace/prepare/case.review',{caseId:c.id,resolution:'No evidence'},u.quality,false)).code!==200)
 check('carrier cannot sign its own quality review',(await call('/api/workspace/prepare/case.review',{caseId:c.id,resolution:'Self review'},u.logistics,false)).code!==200)
 const other=await manage(u.farmer,'case.create',{id:b.id,reason:'Separate quality question'}),wrong=await upload(crypt,u.quality,b.id,Buffer.from('Another case report'),{name:'other-review.txt',type:'review_report',caseId:other.id})
 await command(u.quality,'anchor.publish',{documents:[wrong.d.id]})
 check('review report cannot be reused across cases',(await call('/api/workspace/prepare/case.review',{caseId:c.id,resolution:'Wrong case',documentId:wrong.d.id},u.quality,false)).code!==200)
 const reviewDoc=await review(c,'Signed report confirms safe continuation');const resolved=(await view(u.quality)).cases.find(x=>x.id===c.id)
 check('case resolution retains signed review document and transaction',resolved.status==='resolved'&&resolved.reviewDocumentId===reviewDoc&&resolved.reviewTxId.length===64)
 await command(u.quality,'release',{batchId:b.id,reason:'Reviewed report permits resumption'})
 check('reviewed exception restores original transport stage',(await call('/api/public/batches/'+b.id)).data.status==='in_transit')
 await command(u.logistics,'freeze',{batchId:b.id,reason:'A new issue requires another review'})
 check('old review cannot release a new freeze',(await call('/api/workspace/prepare/release',{batchId:b.id,reason:'Reuse previous conclusion'},u.quality,false)).code!==200)
 const manual=(await view(u.quality)).cases.find(x=>x.batchId===b.id&&x.type==='freeze'&&x.status==='open');await review(manual,'Fresh manual-freeze review passed');await command(u.quality,'release',{batchId:b.id,reason:'New review completed'})
 await command(u.quality,'case.review',{caseId:other.id,documentId:wrong.d.id,resolution:'Separate question checked and closed'})
 check('manual freezes create reviewable cases with new anchored evidence',(await call('/api/public/batches/'+b.id)).data.status==='in_transit')
 result.passed=checks.length;result.finished=new Date().toISOString();console.log(JSON.stringify({passed:checks.length,output}))
}finally{if(trigger)sql('DROP TRIGGER IF EXISTS hardening_temperature_fault;');fs.writeFileSync(output,JSON.stringify(result,null,2));await browser.close()}
