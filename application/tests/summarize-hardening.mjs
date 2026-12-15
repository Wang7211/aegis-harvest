import fs from 'node:fs'
const names=['hardening-1','hardening-2','browser-hardening-2','hardening-3','browser-hardening-3','hardening-4','browser-hardening-4','hardening-5','browser-hardening-5','mysql-hardening']
const reports=names.map(name=>{const r=JSON.parse(fs.readFileSync('tmp/implementation/'+name+'-result.json','utf8').replace(/^\uFEFF/,''));if(!r.passed)throw new Error('Incomplete report: '+name);return {name,passed:r.passed,checks:r.checks,skipped:r.skipped||[]}})
const baseline=JSON.parse(fs.readFileSync('tmp/implementation/acceptance-summary.json','utf8'))
const summary={generated:new Date().toISOString(),baseline:baseline.totalChecks,hardening:reports.reduce((n,r)=>n+r.passed,0),total:baseline.totalChecks+reports.reduce((n,r)=>n+r.passed,0),reports}
fs.writeFileSync('tmp/implementation/hardening-summary.json',JSON.stringify(summary,null,2));console.log(JSON.stringify({baseline:summary.baseline,hardening:summary.hardening,total:summary.total}))
