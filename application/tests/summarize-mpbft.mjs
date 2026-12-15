// Credential-free snapshot. Never copy entire fixtures or Docker inspect/env.
import fs from 'node:fs'
import crypto from 'node:crypto'
import {execFileSync} from 'node:child_process'
import {call} from './acceptance-lib.mjs'

const read = path => JSON.parse(fs.readFileSync(path,'utf8').replace(/^\uFEFF/,''))
const directory = 'tmp/implementation/'
const migration = read(directory + 'mpbft-migration.json')
const migratedAt = Date.parse(migration.finished)
if (!migration.passed) throw new Error('Migration has not passed')
const sources = [
  ['enterprise-permissions','stage1-result.json'],
  ['encrypted-ipfs-and-revocation','mpbft-stage2-result.json'],
  ['five-stage-browser-flow','frontend-flow-result.json'],
  ['ledger-explorer','explorer-acceptance.json'],
  ['native-consensus-browser','mpbft-consensus-acceptance.json'],
]
const checks = sources.map(([name,file]) => {
  const path = directory + file, value = read(path)
  if (fs.statSync(path).mtimeMs < migratedAt || value.failure || value.errors?.length || !value.checks?.length) throw new Error('Missing, failed or stale report: ' + file)
  if ('passed' in value && !value.passed) throw new Error('Failed report: ' + file)
  return {name,checks:value.checks.length,report:path}
})
const lab = read(directory + 'mpbft-lab-acceptance.json')
const deployment = read(directory + 'frontend-deployment.json')
const startup = read('application/.runtime/startup-latest.json')
const consensus = (await call('/api/explorer/consensus')).data
const {config,proof,observation} = consensus
if (!lab.passed || !deployment.passed || startup.consensus !== 'mpbft' || !startup.orderingProofVerified || config.type !== 'mpbft' || config.state !== 'STATE_NORMAL' || !proof.verified || observation.agreeing.length < config.quorum) throw new Error('Current runtime is not verified native MP-PBFT')
const docker = args => execFileSync('docker',args,{encoding:'utf8'}).trim()
const orderers = Array.from({length:16},(_,i) => i === 0 ? 'orderer.example.com' : `orderer${i+1}.example.com`)
const expectedImage = docker(['image','inspect','fabric-trace-orderer:mpbft-v1','--format','{{.Id}}'])
const nodes = docker(['inspect','--format','{{.Name}} {{.Image}} {{.State.Running}}',...orderers]).split(/\r?\n/).map(line => {
  const [name,image,running] = line.split(' ')
  return {name:name.slice(1),image,running:running === 'true'}
})
if (nodes.some(node => !node.running || node.image !== expectedImage)) throw new Error('An orderer is stopped or uses a different image')
const hashes = Object.fromEntries([
  'blockchain/build/orderer',
  'blockchain/build/mpbftctl',
  'blockchain/mpbft/go.mod',
  'blockchain/mpbft/node.go',
  'blockchain/mpbft/reputation.go',
  'blockchain/mpbft/election.go',
  'blockchain/fabric-source/orderer/consensus/mpbft/chain.go',
  'application/backend/pkg/consensus.go',
  'application/backend/pkg/consensus_nodes.go',
  'application/web/src/views/blockchain/ConsensusPanel.vue',
  'start.sh',
].map(path => [path,crypto.createHash('sha256').update(fs.readFileSync(path)).digest('hex')]))
const result = {
  checked:new Date().toISOString(),passed:true,
  site:'http://localhost:19090/#/blockchain-explorer/consensus',
  config,proof,online:observation.online,agreeing:observation.agreeing,
  businessChecks:checks.reduce((sum,item) => sum + item.checks,0),checks,
  labChecks:lab.checks.length,labReport:directory+'mpbft-lab-acceptance.json',
  migrationReport:directory+'mpbft-migration.json',
  historicalTipPreserved:deployment.historicalTipPreserved,
  healthyApplicationServices:deployment.services.filter(s => s.health === 'healthy').length,
  fabricNodes:deployment.fabricNodes,pendingJobs:deployment.pendingJobs,
  startupVerified:startup,
  images:{orderer:expectedImage,application:deployment.image},nodes,sha256:hashes,
  limits:['Fixed membership and groups within the current epoch; no online regrouping or rekeying.',
    'Offline trusted BLS dealer; no DKG.',
    'Single-host Docker deployment; no cross-host disaster recovery validation.',
    'Container fault tests cover unavailable nodes; arbitrary Byzantine behavior is not an end-to-end certification.',
    'No controlled consensus performance comparison or independent security audit.'],
}
fs.writeFileSync(directory+'mpbft-final-acceptance.json',JSON.stringify(result,null,2)+'\n')
console.log(JSON.stringify({passed:true,businessChecks:result.businessChecks,labChecks:result.labChecks,consensus:config.type,orderers:nodes.length,online:observation.online,quorum:config.quorum,proofBlock:proof.number,output:directory+'mpbft-final-acceptance.json'}))
