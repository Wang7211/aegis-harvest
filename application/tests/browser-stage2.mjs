import fs from 'node:fs'
import {base,checks,check,hash,fixture,view,call,chromium,manage} from './acceptance-lib.mjs'
const f=await fixture(),u=f.users,s=JSON.parse(fs.readFileSync('tmp/implementation/stage2-result.json','utf8'))
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROME_PATH||(process.platform==='win32'?'C:/Program Files/Google/Chrome/Application/chrome.exe':undefined)})
const errors=[],uploads=[],contexts=[]
const pdf=fs.readFileSync('tmp/implementation/inspection-fixture.pdf')
async function login(user){
 const context=await browser.newContext({viewport:{width:1440,height:1050},acceptDownloads:true});contexts.push(context)
 const page=await context.newPage();page.on('pageerror',e=>errors.push(e.message));page.on('response',async r=>{if(r.status()>=400&&r.url().includes('/api/workspace/')){try{console.log('API_FAILURE',r.url().split('/api/workspace/')[1],(await r.json()).message)}catch{}}})
 page.on('request',r=>{if(r.url().endsWith('/api/workspace/documents/upload'))uploads.push(JSON.parse(r.postData()))})
 await page.goto(base+'/#/login');await page.getByPlaceholder('请输入用户名',{exact:true}).fill(user.username);await page.getByPlaceholder('请输入密码',{exact:true}).fill(user.password);await page.getByRole('button',{name:'登录',exact:true}).click()
 await page.getByRole('heading',{name:'供应链协作工作台'}).waitFor();await page.locator('.workspace > .el-loading-mask').waitFor({state:'hidden',timeout:90000})
 check('browser business identity unlocked',await page.locator('.workspace .el-alert--error').count()===0)
 await page.getByRole('tab',{name:'资料与共享'}).click();return page
}
const rowFor=(page,name)=>page.locator('#pane-documents .el-table').first().locator('tr').filter({hasText:name}).filter({hasText:s.batchId})
async function download(page,row){const [d]=await Promise.all([page.waitForEvent('download',{timeout:120000}),row.getByRole('button',{name:'\u6838\u9a8c\u5e76\u89e3\u5bc6'}).click()]);return fs.readFileSync(await d.path())}
try{
 for(const r of (await view(u.quality)).shares){if(r.documentId===s.documents[0]&&r.user===u.factory.id&&r.status==='approved'&&r.reason.startsWith('Browser approval '))await manage(u.quality,'share.revoke',{id:r.id})}
 const owner=await login(u.quality)
 check('owner uses page verification and local WASM to download PDF',hash(await download(owner,rowFor(owner,'inspection-v1.pdf')))===hash(pdf))
 await owner.getByRole('button',{name:'上传业务资料',exact:true}).click()
 const dialog=owner.getByRole('dialog',{name:'上传业务资料'})
 await dialog.locator('.el-form-item').filter({hasText:'关联批次'}).locator('.el-select').click()
 await owner.getByRole('option').filter({hasText:s.batchId}).click()
 const prefix='browser-'+Date.now()
 await dialog.locator('input[type=file]').setInputFiles([{name:prefix+'-1.pdf',mimeType:'application/pdf',buffer:pdf},{name:prefix+'-2.pdf',mimeType:'application/pdf',buffer:pdf}])
 await dialog.getByRole('button',{name:'加密上传并存证',exact:true}).click()
 await dialog.waitFor({state:'hidden',timeout:180000})
 const docs=(await view(u.quality)).documents.filter(d=>d.name.startsWith(prefix))
 check('actual upload form anchors two files in one storage batch',docs.length===2&&docs.every(d=>d.state==='anchored')&&docs[0].anchorId===docs[1].anchorId)
 check('browser submits ciphertext without file plaintext or session keys',uploads.length===2&&uploads.every(v=>v.encrypted.cipher&&!JSON.stringify(v).includes(pdf.toString('base64'))&&!/sessionKey|"plain"/.test(JSON.stringify(v))))
 await owner.screenshot({path:'tmp/implementation/stage2-documents.png',fullPage:true})
 const partner=await login(u.factory)
 await rowFor(partner,'inspection-v1.pdf').getByRole('button',{name:'申请访问',exact:true}).click()
 const prompt=partner.locator('.el-message-box');const reason='Browser approval '+Date.now()
 await prompt.locator('.el-message-box__input input').fill(reason);await prompt.getByRole('button',{name:/^(OK|确认|确定)$/}).click()
 for(const title of [/^(Access scope|\u8bbf\u95ee\u6743\u9650)$/,/^(Grant expiry|\u6388\u6743\u671f\u9650)$/]){const extra=partner.getByRole('dialog',{name:title});await extra.waitFor();await extra.getByRole('button',{name:/^(OK|\u786e\u8ba4|\u786e\u5b9a)$/}).click();await extra.waitFor({state:'hidden'})}
 for(let i=0;i<80;i++){if((await view(u.factory)).shares.some(r=>r.reason===reason))break;await new Promise(r=>setTimeout(r,250))}
 await owner.getByRole('button',{name:'刷新工作台'}).click();await owner.locator('.workspace > .el-loading-mask').waitFor({state:'hidden'})
 const shareRow=owner.locator('#pane-documents .el-table').nth(1).locator('tr').filter({hasText:reason})
 await shareRow.getByRole('button',{name:'批准访问'}).click()
 for(let i=0;i<80;i++){if((await view(u.factory)).shares.some(r=>r.reason===reason&&r.status==='approved'))break;await new Promise(r=>setTimeout(r,250))}
 await partner.getByRole('button',{name:'刷新工作台'}).click();await partner.locator('.workspace > .el-loading-mask').waitFor({state:'hidden'})
 check('partner can request, receive approval and decrypt through UI',hash(await download(partner,rowFor(partner,'inspection-v1.pdf')))===hash(pdf))
 await owner.getByRole('button',{name:'刷新工作台'}).click();await owner.locator('.workspace > .el-loading-mask').waitFor({state:'hidden'})
 await shareRow.getByRole('button',{name:'撤销访问'}).click();await owner.locator('.el-message-box').getByRole('button',{name:/^(OK|确认|确定)$/}).click()
 await shareRow.getByText('已撤销',{exact:true}).waitFor({timeout:150000})
 check('owner can revoke approved access through UI',(await call('/api/workspace/documents/'+s.documents[0]+'/tickets',undefined,u.factory,false)).code!==200)
 check('document pages have no browser runtime exceptions',errors.length===0)
 fs.writeFileSync('tmp/implementation/browser-stage2-result.json',JSON.stringify({passed:checks.length,checks,errors},null,2))
 console.log(JSON.stringify({passed:checks.length}))
}finally{for(const c of contexts)await c.close();await browser.close()}
