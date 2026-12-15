import fs from 'node:fs'
import crypto from 'node:crypto'
import {execFileSync} from 'node:child_process'
import {base,checks,check,fixture,administrator,call,view,manage,command,cryptoBrowser,upload} from './acceptance-lib.mjs'
const f=await fixture(),u=f.users,admin=await administrator(),{browser,crypt}=await cryptoBrowser(),result={checks},output='tmp/implementation/hardening-5-result.json'
const env=Object.fromEntries(fs.readFileSync('application/.env','utf8').split(/\r?\n/).filter(s=>s&&!s.startsWith('#')).map(s=>[s.slice(0,s.indexOf('=')),s.slice(s.indexOf('=')+1)]))
const sql=input=>execFileSync('docker',['exec','-i','-e','MYSQL_PWD','fabrictrace-mysql','mysql','-uroot','fabrictrace','-N'],{input,encoding:'utf8',env:{...process.env,MYSQL_PWD:env.MYSQL_PASSWORD},stdio:['pipe','pipe','pipe']})
const poll=async fn=>{for(let i=0;i<200;i++){try{if(await fn())return true}catch{}await new Promise(r=>setTimeout(r,750))}return false}
async function keyed(user,action,input,key){return (await fetch(base+'/api/workspace/manage/'+action,{method:'POST',headers:{Authorization:'Bearer '+user.token,'Content-Type':'application/json','Idempotency-Key':key},body:JSON.stringify(input)})).json()}
let trigger=false,paused=false
try{
 const state=await view(u.farmer),batch=state.batches.find(b=>b.status!=='recalled');result.batchId=batch.id
 const key=crypto.randomUUID(),input={id:batch.id,reason:'Idempotent complaint '+Date.now()},a=await keyed(u.shop,'case.create',input,key),b=await keyed(u.shop,'case.create',input,key)
 check('management idempotency returns same result without duplicate record',a.code===200&&b.code===200&&a.data.id===b.data.id&&(await view(u.shop)).cases.filter(c=>c.reason===input.reason).length===1)
 check('idempotency key cannot be reused for different request',(await keyed(u.shop,'case.create',{...input,reason:'Different input'},key)).code!==200)
 const p1=(await call('/api/workspace/records/document?page=1&size=2',undefined,admin)).data,p2=(await call('/api/workspace/records/document?page=2&size=2',undefined,admin)).data
 check('indexed paginated query returns bounded disjoint pages',p1.items.length===2&&p2.items.length===2&&p1.total>=4&&!p1.items.some(a=>p2.items.some(b=>a.id===b.id)))
 check('page size is capped and invalid kinds rejected',(await call('/api/workspace/records/document?size=10000',undefined,admin)).data.size===100&&(await call('/api/workspace/records/unknown',undefined,admin,false)).code!==200)
 const outsider=(await call('/api/workspace/records/batch?size=100',undefined,f.outsider)).data;check('pagination preserves batch relationship authorization',!outsider.items.some(b=>b.id===batch.id))
 const members=(await call('/api/workspace/records/member?size=100',undefined,admin)).data;check('paged member records never expose encrypted identity backups',members.items.every(m=>!m.wallet))
 const username='hard5_'+Date.now(),password=crypto.randomBytes(18).toString('base64url');await call('/register',{username,password,userType:'消费者'});const target={username,password,token:(await call('/login',{username,password})).jwt};target.id=(await view(target)).me.id;const pair=crypto.generateKeyPairSync('ed25519');await call('/api/workspace/identity',{publicKey:Buffer.from(pair.publicKey.export({format:'jwk'}).x,'base64url').toString('base64')},target);await manage(target,'member.join',{org:f.organizations.farmer})
 sql("DELIMITER $$\nCREATE TRIGGER hardening_management_fault BEFORE UPDATE ON workspace_records FOR EACH ROW BEGIN IF NEW.kind='member' AND NEW.id='"+target.id+"' AND JSON_UNQUOTE(JSON_EXTRACT(NEW.payload,'$.status'))='active' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='acceptance management projection outage'; END IF; END$$\nDELIMITER ;\n");trigger=true
 const failed=await call('/api/workspace/manage/member.approve',{user:target.id},u.farmer,false);check('SQL projection failure does not report false success',failed.code!==200&&(await view(target)).me.status==='pending')
 const jid=sql("SELECT id FROM workspace_jobs WHERE actor='"+u.farmer.id+"' AND action='manage:member.approve' AND JSON_UNQUOTE(JSON_EXTRACT(input,'$.user'))='"+target.id+"' ORDER BY created_at DESC LIMIT 1;").trim();result.jobId=jid
 const job=(await call('/api/workspace/jobs?size=100',undefined,u.farmer)).data.items.find(j=>j.id===jid)
 check('failed external operation preserves attempts error and retry schedule',job?.state==='pending'&&job.attempts>=1&&job.error.includes('projection outage')&&!!job.nextRetry)
 check('unrelated user cannot manually retry another task',(await call('/api/workspace/jobs/'+jid+'/retry',{},u.shop,false)).code!==200)
 sql('DROP TRIGGER hardening_management_fault;');trigger=false;await call('/api/workspace/jobs/'+jid+'/retry',{},admin);execFileSync('docker',['restart','fabric-trace-app'],{stdio:'pipe'})
 check('restart replays durable member approval after chain already accepted',await poll(async()=>(await view(target)).me.status==='active'))
 const recovered=(await call('/api/workspace/jobs?size=100',undefined,u.farmer)).data.items.find(j=>j.id===jid);check('recovered task is completed and cannot be replayed manually',recovered.state==='done'&&recovered.attempts>=2&&(await call('/api/workspace/jobs/'+jid+'/retry',{},admin,false)).code!==200)
 const disableKey=crypto.randomUUID(),disableInput={user:target.id},disabled=await keyed(u.farmer,'member.disable',disableInput,disableKey),disabledAgain=await keyed(u.farmer,'member.disable',disableInput,disableKey);check('member disable honors idempotency after target status changes',disabled.code===200&&disabledAgain.code===200&&(await view(target)).me.revision===1)
 const restoreKey=crypto.randomUUID(),restored=await keyed(u.farmer,'member.restore',disableInput,restoreKey),restoredAgain=await keyed(u.farmer,'member.restore',disableInput,restoreKey);check('governance idempotency replays completed result before revalidation',restored.code===200&&restoredAgain.code===200&&(await view(target)).eligible)
 const d=await upload(crypt,u.quality,batch.id,Buffer.from('Concurrency evidence'),{name:'concurrency-'+Date.now()+'.txt',type:'inspection_report'});await command(u.quality,'anchor.publish',{documents:[d.d.id]});const share=await manage(u.factory,'share.request',{documentId:d.d.id,reason:'Concurrent revocation test'});await manage(u.quality,'share.approve',{id:share.id})
 execFileSync('docker',['pause','fabric-trace-edgeproxy'],{stdio:'pipe'});paused=true
 let finished=false;const pending=call('/api/workspace/manage/share.revoke',{id:share.id},u.quality,false).finally(()=>{finished=true})
 check('slow external update acquires a durable worker lease',await poll(async()=>Number(sql("SELECT COUNT(*) FROM workspace_jobs WHERE action='share.revoke' AND document_id='"+d.d.id+"' AND lease_owner<>'' AND state='pending';").trim())===1))
 const started=performance.now();await manage(u.shop,'case.create',{id:batch.id,reason:'Independent complaint during slow storage'});const elapsed=performance.now()-started
 check('unrelated organization writes while storage update is blocked',!finished&&elapsed<2000);result.unrelatedWriteMs=Math.round(elapsed)
 check('pending revocation blocks affected document immediately',(await call('/api/workspace/documents/'+d.d.id+'/tickets',undefined,u.factory,false)).code!==200)
 execFileSync('docker',['unpause','fabric-trace-edgeproxy'],{stdio:'pipe'});paused=false;const completed=await pending;check('slow task completes once dependency returns',completed.code===200&&(await view(u.quality)).shares.find(r=>r.id===share.id).status==='revoked')
 result.passed=checks.length;result.finished=new Date().toISOString();console.log(JSON.stringify({passed:checks.length,output}))
}finally{if(trigger)sql('DROP TRIGGER IF EXISTS hardening_management_fault;');if(paused)execFileSync('docker',['unpause','fabric-trace-edgeproxy'],{stdio:'pipe'});fs.writeFileSync(output,JSON.stringify(result,null,2));await browser.close()}
