import fs from 'node:fs'
import {base,checks,check,metrics,fixture,call,view,manage,prepared,commit,command,bundle,keys,chromium,login as apiLogin,cryptoBrowser,stageEvidence,upload} from './acceptance-lib.mjs'
const f=await fixture(),u=f.users,s=JSON.parse(fs.readFileSync('tmp/implementation/stage2-result.json','utf8'))
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROME_PATH||(process.platform==='win32'?'C:/Program Files/Google/Chrome/Application/chrome.exe':undefined)})
const contexts=[],errors=[]
const cryptoClient=await cryptoBrowser()
const output='tmp/implementation/stage3-result.json',result={baseUrl:base,batchId:s.batchId,checks,metrics}
const ready=async page=>page.locator('.workspace > .el-loading-mask').waitFor({state:'hidden',timeout:90000})
async function login(user){const ctx=await browser.newContext({viewport:{width:1440,height:1050}});contexts.push(ctx);const page=await ctx.newPage();page.on('pageerror',e=>errors.push(e.message));await page.goto(base+'/#/login');await page.getByPlaceholder('请输入用户名',{exact:true}).fill(user.username);await page.getByPlaceholder('请输入密码',{exact:true}).fill(user.password);await page.getByRole('button',{name:'登录',exact:true}).click();await page.getByRole('heading',{name:'供应链协作工作台'}).waitFor();await ready(page);return page}
async function refresh(page){await page.getByRole('button',{name:'刷新工作台'}).click();await ready(page)}
async function prompt(page,text){const box=page.locator('.el-message-box');await box.locator('.el-message-box__input input').fill(text);await box.getByRole('button',{name:/^(OK|确定|确认)$/}).click();await box.waitFor({state:'hidden'})}
const caseRow=(page,text)=>page.locator('#pane-cases .el-table').first().locator('tr').filter({hasText:text})
async function poll(checkFn){for(let i=0;i<60;i++){if(await checkFn())return true;await new Promise(r=>setTimeout(r,500))}return false}
try{
 const carrier=await login(u.logistics);await carrier.getByRole('tab',{name:'资料与共享'}).click();await carrier.getByRole('button',{name:'上传业务资料',exact:true}).click()
 const dialog=carrier.getByRole('dialog',{name:'上传业务资料'})
 await dialog.locator('.el-form-item').filter({hasText:'关联批次'}).locator('.el-select').click();await carrier.getByRole('option').filter({hasText:s.batchId}).click()
 await dialog.locator('input[type=file]').setInputFiles({name:'invalid-temperature.csv',mimeType:'text/csv',buffer:Buffer.from('timestamp,temperature\n2026-12-01,bad\n')})
 await dialog.getByRole('button',{name:'加密上传并存证',exact:true}).click();await carrier.getByText('温度 CSV 包含空值或非法数字',{exact:true}).waitFor()
 check('temperature UI rejects malformed measurements before upload',await dialog.isVisible())
 const filename='cold-chain-'+Date.now()+'.csv'
 await dialog.locator('input[type=file]').setInputFiles({name:filename,mimeType:'text/csv',buffer:Buffer.from('timestamp,temperature\n2026-12-01T10:00,3.2\n\n2026-12-01T10:10,12.5\n2026-12-01T10:20,4.1\n')})
 await dialog.getByRole('button',{name:'加密上传并存证',exact:true}).click();await dialog.waitFor({state:'hidden',timeout:180000})
 let state=await view(u.logistics),batch=state.batches.find(b=>b.id===s.batchId),exception=state.cases.find(c=>c.batchId===s.batchId&&c.type==='temperature')
 check('out-of-range CSV is encrypted, anchored and linked to a case',state.documents.some(d=>d.name===filename&&d.state==='anchored')&&exception?.min===3.2&&exception?.max===12.5&&!!exception.documentId)
check('backend freezes from anchored signed measurement',batch.status==='frozen'&&batch.beforeFreeze==='in_transit'&&batch.events.at(-1).action==='temperature.alert')
 check('frozen batch cannot be received',(await call('/api/workspace/prepare/receive',{batchId:s.batchId},u.shop,false)).code!==200)
 check('carrier cannot review its own exception',(await call('/api/workspace/manage/case.resolve',{id:exception.id,resolution:'Self-approved release'},u.logistics,false)).code!==200)
 check('quality cannot release before recording an exception review',(await call('/api/workspace/prepare/release',{batchId:s.batchId,reason:'Premature release'},u.quality,false)).code!==200)
 const quality=await login(u.quality);await quality.getByRole('tab',{name:'异常与审计'}).click();const coldRow=caseRow(quality,exception.documentId)
 const coldReport=await upload(cryptoClient.crypt,u.quality,s.batchId,Buffer.from('Synthetic cold-chain review report'),{name:'cold-review.txt',type:'review_report',caseId:exception.id});await command(u.quality,'anchor.publish',{documents:[coldReport.d.id]});await refresh(quality)
 await coldRow.getByRole('button',{name:'登记复核结论'}).click();let reviewDialog=quality.getByRole('dialog',{name:'登记复核结论'});await reviewDialog.locator('.el-select').click();await quality.getByRole('option',{name:coldReport.d.name,exact:true}).click();await reviewDialog.locator('textarea').fill('复测合格，短时温度波动未影响质量，可以继续运输');await reviewDialog.getByRole('button',{name:'签名并提交复核'}).click();await reviewDialog.waitFor({state:'hidden'});await coldRow.getByText('已复核',{exact:true}).waitFor()
 await coldRow.getByRole('button',{name:'复核解冻'}).click();await prompt(quality,'复核报告确认本批次合格，批准恢复运输')
 check('assigned inspector reviews and restores the original stage through UI',await poll(async()=>(await view(u.shop)).batches.find(b=>b.id===s.batchId)?.status==='in_transit'))
 const shop=await login(u.shop);await shop.getByRole('tab',{name:'批次与任务'}).click()
 await stageEvidence(cryptoClient.crypt,u.shop,s.batchId,'receive');await stageEvidence(cryptoClient.crypt,u.shop,s.batchId,'sell');await refresh(shop)
 const batchRow=shop.locator('#pane-batches .el-table').first().locator('tr').filter({hasText:s.batchId})
 for(const action of ['确认交接','确认上架']){await batchRow.getByRole('button',{name:action,exact:true}).click();const evidenceDialog=shop.getByRole('dialog',{name:'确认环节凭证'});await evidenceDialog.locator('.el-select').click();await shop.getByRole('option').filter({hasText:action==='确认交接'?'receive-evidence.txt':'sell-evidence.txt'}).click();await evidenceDialog.getByRole('button',{name:'签名并提交结论'}).click();await evidenceDialog.waitFor({state:'hidden'})}
 check('receiver completes handover and sale after release',await poll(async()=>(await view(u.shop)).batches.find(b=>b.id===s.batchId)?.status==='on_sale'))
 const descendants=[]
 for(let i=0;i<2;i++){const title='Derived acceptance '+Date.now()+' '+i,parent=i?descendants[0]:s.batchId;await command(u.factory,'batch.create',{title,origin:'Processing center',quantity:20,unit:'kg',minTemp:0,maxTemp:8,participants:f.organizations,parents:[parent],inputs:[{batchId:parent,quantity:20}],lossQuantity:0});descendants.push((await view(u.factory)).batches.find(b=>b.title===title).id)}
 result.descendants=descendants
 const preRecall=await prepared(u.factory,'freeze',{batchId:descendants[1],reason:'Prepared before upstream recall'})
 const outsider=await login(f.outsider);await outsider.getByRole('tab',{name:'异常与审计'}).click();await outsider.getByRole('button',{name:'反馈质量问题',exact:true}).click()
 const complaint=outsider.getByRole('dialog',{name:'反馈质量问题'}),reason='包装质量隐患，需要调查召回 '+Date.now()
 await complaint.locator('.el-form-item').filter({hasText:'批次溯源码'}).locator('input').fill(s.batchId);await complaint.locator('textarea').fill(reason);await complaint.getByRole('button',{name:'提交反馈',exact:true}).click();await complaint.waitFor({state:'hidden'})
 check('nonparticipant may file a quality complaint without gaining batch access',(await view(f.outsider)).cases.some(c=>c.reason===reason)&&!(await view(f.outsider)).batches.some(b=>b.id===s.batchId))
 await refresh(quality);const reported=caseRow(quality,reason)
 const complaintCase=(await view(u.quality)).cases.find(c=>c.reason===reason),complaintReport=await upload(cryptoClient.crypt,u.quality,s.batchId,Buffer.from('Synthetic complaint review report'),{name:'complaint-review.txt',type:'review_report',caseId:complaintCase.id});await command(u.quality,'anchor.publish',{documents:[complaintReport.d.id]});await refresh(quality)
 await reported.getByRole('button',{name:'登记复核结论'}).click();reviewDialog=quality.getByRole('dialog',{name:'登记复核结论'});await reviewDialog.locator('.el-select').click();await quality.getByRole('option',{name:complaintReport.d.name,exact:true}).click();await reviewDialog.locator('textarea').fill('核查确认存在包装质量隐患，决定召回关联产品');await reviewDialog.getByRole('button',{name:'签名并提交复核'}).click();await reviewDialog.waitFor({state:'hidden'});await reported.getByText('已复核',{exact:true}).waitFor()
 await reported.getByRole('button',{name:'确认召回'}).click();await prompt(quality,'质量复核确认召回本批次及关联下游产品')
 check('quality investigator can recall through the case UI',await poll(async()=>(await call('/api/public/batches/'+s.batchId)).data.status==='recalled'))
 for(const id of descendants){const b=(await call('/api/public/batches/'+id)).data;check('ancestor recall affects descendant '+id,b.status==='recalled'&&b.recallSource===s.batchId&&b.events.length===1&&b.revision===1)}
 let blocked=false;try{await commit(u.factory,preRecall)}catch(e){blocked=/upstream recall/.test(e.message)}
 check('chaincode rejects a command signed before the ancestor recall',blocked)
 check('recalled ancestry cannot be reused for a new processing batch',(await call('/api/workspace/prepare/batch.create',{title:'Should not exist',origin:'Test',quantity:1,unit:'kg',minTemp:0,maxTemp:8,participants:f.organizations,parents:[descendants[1]]},u.factory,false)).code!==200)
 await bundle(u.quality,s.documents[0]);await keys(u.quality,s.documents[0])
 const ownAudit=(await call('/api/workspace/audit',undefined,u.quality)).data
 check('ciphertext release and attribute tickets are separately audited',ownAudit.some(a=>a.action==='access.bundle'&&a.objectId===s.documents[0])&&ownAudit.some(a=>a.action==='access.ticket'&&a.objectId===s.documents[0]))
 const currentBundle=await bundle(u.quality,s.documents[0])
 const anchor=(await view(u.quality)).anchors.find(a=>a.id===currentBundle.document.anchorId)
 const first=(await call('/api/workspace/anchors/'+anchor.id+'/versions/1',undefined,u.quality)).data
 const latest=(await call('/api/workspace/anchors/'+anchor.id+'/versions/'+anchor.epoch,undefined,u.quality)).data
 check('historical and current anchor roots can be independently retrieved',first.epoch===1&&latest.epoch===anchor.epoch&&first.root!==latest.root&&latest.root===anchor.root)
 check('operational metrics restricted to platform administrator',(await call('/api/workspace/metrics',undefined,u.shop,false)).code!==200)
 const credentials=JSON.parse(fs.readFileSync('application/.runtime/bootstrap.json','utf8'));const admin=await apiLogin(credentials)
 const runtime=(await call('/api/workspace/storage',undefined,admin)).data
 check('runtime status probes three actual connected Kubo nodes',runtime.nodes.length===3&&runtime.nodes.every(n=>n.online&&n.connections>=2)&&runtime.requiredReplicas===2)
 const observed=(await call('/api/workspace/metrics',undefined,admin)).data
 check('dashboard reports measured request latency and durable job counts',observed.window>0&&observed.window<=200&&observed.routes.some(r=>r.count>0&&r.p95Ms>=0)&&observed.pendingRevocations===0)
 const adminPage=await login(credentials);await adminPage.getByRole('tab',{name:'运行状态'}).click();await adminPage.getByRole('heading',{name:'实际运行统计'}).waitFor()
 check('administrator sees live storage and latency panels',await adminPage.locator('.nodes .el-tag').filter({hasText:'在线'}).count()===3)
 const anchorRow=adminPage.locator('#pane-operations .anchors-table').locator('tr').filter({hasText:anchor.id})
 await anchorRow.getByRole('button',{name:'查看版本'}).click();const history=adminPage.getByRole('dialog',{name:'核对存证版本'});await history.locator('input').fill('1');await history.getByRole('button',{name:'从链上查询'}).click();await history.getByText(first.root,{exact:true}).waitFor()
 check('administrator can inspect historical commitment through UI',await history.isVisible());await history.locator('.el-dialog__headerbtn').click();await history.waitFor({state:'hidden'})
 await adminPage.screenshot({path:'tmp/implementation/stage3-operations.png',fullPage:true})
 await refresh(quality);await quality.screenshot({path:'tmp/implementation/stage3-cases.png',fullPage:true})
 const mobileContext=await browser.newContext({viewport:{width:390,height:844},isMobile:true});contexts.push(mobileContext);const mobile=await mobileContext.newPage();await mobile.goto(base+'/#/batch/'+descendants[1]);await mobile.getByText('此批次涉及召回，请联系销售方处理。',{exact:true}).waitFor()
 check('anonymous mobile trace displays inherited recall and source link',await mobile.getByRole('link',{name:s.batchId,exact:true}).count()>=1&&(await mobile.locator('body').evaluate(el=>el.scrollWidth))<=390)
 await mobile.screenshot({path:'tmp/implementation/stage3-mobile-recall.png',fullPage:true})
 check('third-stage pages have no browser runtime exceptions',errors.length===0)
 result.passed=checks.length;result.finished=new Date().toISOString();console.log(JSON.stringify({passed:checks.length,output,descendants}))
}finally{fs.writeFileSync(output,JSON.stringify(result,null,2));for(const c of contexts)await c.close();await browser.close();await cryptoClient.browser.close()}
