// Read-only acceptance against the deployed channel, real TLS observations and UI.
import fs from 'node:fs'
import { base, checks, check, call } from './acceptance-lib.mjs'
import { launch } from './frontend-lib.mjs'

const data = (await call('/api/explorer/consensus')).data
const { config, proof, observation, scoring } = data
check('committed channel uses native MP-PBFT in normal mode', config.type === 'mpbft' && config.state === 'STATE_NORMAL')
check('sixteen unique orderers and four balanced groups', config.members.length === 16 && new Set(config.members.map(n => n.id)).size === 16 && config.groups.length === 4 && config.groups.every(g => g.length === 4))
check('global safety threshold is eleven with fault budget five', config.quorum === 11 && config.faults === 5)
check('group and primary terms use five and ten blocks', config.groupInterval === 5 && config.primaryInterval === 10)
check('all sixteen TLS-pinned nodes are observable', observation.online === 16 && observation.nodes.every(n => n.online))
check('at least quorum nodes agree on certified state', observation.agreeing.length >= 11 && new Set(observation.agreeing).size === observation.agreeing.length && !!observation.snapshot)
const snapshot = observation.snapshot
check('observation is bound to committed channel configuration', snapshot.configHash === config.configHash && snapshot.channel === config.channel && snapshot.quorum === config.quorum)
check('real reputation dimensions and frozen election weights are available', snapshot.scores.length === 16 && snapshot.scores.every(s => snapshot.dimensions[s.id] && snapshot.electionWeights[s.id] > 0))
check('engineering weights match the protocol profile', JSON.stringify(scoring.weights) === JSON.stringify({history:35,participation:25,honesty:30,transactions:10}))
check('latest committed native block has independently verified quorum proof', proof.verified && proof.quorum === config.quorum && proof.number >= config.firstBlock && proof.voters.length >= 11 && new Set(proof.voters).size === proof.voters.length && proof.blsBytes === 48)
check('public response excludes certificates and key material', !/BEGIN CERTIFICATE|BEGIN .*PRIVATE KEY|"(?:privateKey|globalSecret|groupSecret|certificate|tlsCertificate|publicKey)"/.test(JSON.stringify(data)))
const expired = await fetch(base + '/api/explorer/consensus', {headers:{Authorization:'Bearer expired.invalid.token'}})
check('consensus endpoint remains public with expired credentials', expired.ok && (await expired.json()).code === 200)

const browser = await launch(), errors = [], screenshots = []
try {
  for (const [name, width, height] of [['desktop',1500,1000],['mobile',390,844]]) {
    const page = await browser.newPage({viewport:{width,height}})
    page.on('pageerror', e => errors.push(e.message))
    await page.goto(base + '/#/blockchain-explorer/consensus')
    await page.getByRole('heading',{name:'MP-PBFT',exact:true}).waitFor()
    await page.getByRole('heading',{name:'最新已提交区块证书已核验',exact:true}).waitFor()
    check(name + ' renders four groups and sixteen node rows', await page.locator('.consensus-group').count() === 4 && await page.locator('.consensus-node').count() === 16)
    check(name + ' renders all certified reputation rows', await page.locator('.consensus-score-table tbody tr').count() === 16)
    check(name + ' has no document-level horizontal overflow', await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1))
    check(name + ' remains public without login redirect', !page.url().includes('/login'))
    const path = 'tmp/implementation/mpbft-consensus-' + name + '.png'
    await page.screenshot({path,fullPage:true,animations:'disabled'})
    screenshots.push(path)
    await page.close()
  }
  check('consensus browser has no runtime errors', errors.length === 0)
  fs.writeFileSync('tmp/implementation/mpbft-consensus-acceptance.json', JSON.stringify({checked:new Date().toISOString(),checks,errors,screenshots,config,proof,online:observation.online,agreeing:observation.agreeing},null,2)+'\n')
  console.log('Consensus acceptance passed: ' + checks.length + ' checks.')
} finally {
  await browser.close()
}
