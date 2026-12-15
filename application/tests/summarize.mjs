import fs from 'node:fs'
const files=['stage1-result','browser-stage1-result','stage2-result','stage2-faults-result','browser-stage2-result','stage3-result','stage3-security-performance-result']
const reports=files.map(name=>({name,...JSON.parse(fs.readFileSync('tmp/implementation/'+name+'.json','utf8'))}))
if(reports.some(r=>!r.passed))throw new Error('An acceptance report is incomplete')
const performance=reports.at(-1)
const summary={generated:new Date().toISOString(),totalChecks:reports.reduce((n,r)=>n+r.passed,0),reports:reports.map(r=>({name:r.name,passed:r.passed})),files:performance.files.map(({bytes,encryptUploadMs})=>({bytes,encryptUploadMs})),anchors:performance.anchors}
fs.writeFileSync('tmp/implementation/acceptance-summary.json',JSON.stringify(summary,null,2))
console.log(JSON.stringify(summary,null,2))
