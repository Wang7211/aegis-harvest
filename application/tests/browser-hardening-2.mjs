import fs from 'node:fs'
import {base,checks,check,fixture,view,call,command,cryptoBrowser,upload,administrator,legacyOpening} from './acceptance-lib.mjs'
const f=await fixture(),u=f.users,h=JSON.parse(fs.readFileSync('tmp/implementation/hardening-2-result.json','utf8'))
const {browser,crypt}=await cryptoBrowser(),result={checks},output='tmp/implementation/browser-hardening-2-result.json'
async function login(user){const page=await browser.newPage();await page.goto(base+'/#/login');await page.getByPlaceholder('请输入用户名',{exact:true}).fill(user.username);await page.getByPlaceholder('请输入密码',{exact:true}).fill(user.password);await page.getByRole('button',{name:'登录',exact:true}).click();await page.getByRole('heading',{name:'供应链协作工作台'}).waitFor();await page.locator('.workspace > .el-loading-mask').waitFor({state:'hidden',timeout:90000});await page.getByRole('tab',{name:'批次与任务'}).click();return page}
try{
 const page=await login(u.factory);await page.getByRole('button',{name:'创建协作批次',exact:true}).click();const dialog=page.getByRole('dialog',{name:'创建协作批次'}),title='Browser quantity allocation '+Date.now()
 await dialog.locator('.el-form-item').filter({hasText:'批次名称'}).locator('input').fill(title)
 await dialog.locator('.el-form-item').filter({hasText:'数量'}).locator('input').fill('9')
 const state=await view(u.factory)
 for(const [role,label] of [['farmer','种植企业'],['quality','质检机构'],['logistics','物流企业'],['shop','销售企业']]){await dialog.locator('.el-form-item').filter({hasText:label}).locator('.el-select').click();await page.getByRole('option',{name:state.organizations.find(o=>o.id===f.organizations[role]).name,exact:true}).click()}
 await dialog.locator('.el-form-item').filter({hasText:'关联上游批次'}).locator('.el-select').click();await page.getByRole('option').filter({hasText:h.sources[1]}).click();await dialog.getByText('创建协作批次',{exact:true}).click()
 await dialog.locator('.el-form-item').filter({hasText:'上游投入：'}).locator('input').fill('10');await dialog.locator('.el-form-item').filter({hasText:'加工损耗'}).locator('input').fill('1')
 await dialog.getByRole('button',{name:'签名并创建',exact:true}).click();await dialog.waitFor({state:'hidden',timeout:90000})
 const created=(await view(u.factory)).batches.find(b=>b.title===title)
 check('browser creates a split with explicit input, output and loss',created.quantity===9&&created.lossQuantity===1&&created.inputQuantity===10&&created.inputs[0].batchId===h.sources[1])
 check('browser allocation consumes remaining parent balance',(await call('/api/public/batches/'+h.sources[1])).data.availableQuantity===0)
 const legacyInfo=JSON.parse(fs.readFileSync('tmp/implementation/stage3-result.json','utf8'));if((await call('/api/public/batches/'+legacyInfo.batchId)).data.accountingStatus==='review_required'){
 const old=JSON.parse(fs.readFileSync('tmp/implementation/stage3-result.json','utf8')),statement=await upload(crypt,u.farmer,old.batchId,Buffer.from('Reviewed legacy source consumed 20 kg'),{name:'browser-opening-source.txt',type:'allocation_statement'})
 await command(u.farmer,'anchor.publish',{documents:[statement.d.id]})
 const admin=await administrator(),adminPage=await login(admin),row=adminPage.locator('#pane-batches .el-table__row').filter({hasText:old.batchId})
 await row.locator('.el-table__expand-icon').click();await adminPage.locator('.batch-detail').filter({hasText:old.batchId}).getByRole('button',{name:'复核期初台账'}).click()
 const opening=adminPage.getByRole('dialog',{name:'复核期初台账'});await opening.locator('.el-select').click();await adminPage.getByRole('option',{name:statement.d.name,exact:true}).click();await opening.locator('textarea').fill('核对来源企业台账与历史派生批次用量');await opening.getByRole('button',{name:'签名并确认期初用量'}).click();await opening.waitFor({state:'hidden',timeout:90000})
 const reviewed=(await call('/api/public/batches/'+old.batchId)).data
 check('platform can sign opening-balance review through UI',reviewed.accountingStatus==='ready'&&reviewed.allocatedQuantity===20&&reviewed.availableQuantity===80&&reviewed.status==='recalled')
  }else{
 const opening=legacyOpening();if(opening){const adminPage=await login(await administrator()),row=adminPage.locator('#pane-batches .el-table__row').filter({hasText:opening.event.batchId});await row.locator('.el-table__expand-icon').click();check('reviewed legacy opening is visible without a second approval action',await adminPage.locator('.batch-detail').filter({hasText:opening.event.batchId}).getByRole('button',{name:'\u590d\u6838\u671f\u521d\u53f0\u8d26'}).count()===0)}else{result.notApplicable=['No pre-upgrade opening exists in this deployment']}
 }
 result.passed=checks.length;console.log(JSON.stringify({passed:checks.length,output}))
}finally{fs.writeFileSync(output,JSON.stringify(result,null,2));await browser.close()}
