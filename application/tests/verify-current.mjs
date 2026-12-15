import fs from "node:fs";
import { execFileSync } from "node:child_process";
import { administrator, call, base } from "./acceptance-lib.mjs";
const admin = await administrator(),
  storage = (await call("/api/workspace/storage", undefined, admin)).data;
const native = true;
const consensus = (await call('/api/explorer/consensus')).data;
const history = native ? (await call('/api/explorer/blocks/890')).data : null;
const names = [
  "fabric-trace-app",
  "fabrictrace-mysql",
  "fabric-trace-edgeproxy",
  "fabric-trace-aa-enterprise",
  "fabric-trace-aa-collaboration",
  ...Array.from({ length: 3 }, (_, i) => "fabric-trace-ipfs" + i),
  ...Array.from({ length: 3 }, (_, i) => "fabric-trace-cluster" + i),
];
const inspect = JSON.parse(
  execFileSync("docker", ["inspect", ...names], {
    encoding: "utf8",
    stdio: ["pipe", "pipe", "pipe"],
  }),
);
const services = inspect.map((v) => ({
  name: v.Name.slice(1),
  running: v.State.Running,
  health: v.State.Health?.Status || "not-configured",
}));
const running = execFileSync("docker", ["ps", "--format", "json"], {
  encoding: "utf8",
}).trim();
const fabric = running
  .split(/\r?\n/)
  .filter(Boolean)
  .map((s) => JSON.parse(s))
  .filter((v) =>
    /^(peer[01]\.org[1-5]\.example\.com|orderer(?:[2-9]|1[0-6])?\.example\.com)$/.test(
      v.Names,
    ),
  )
  .map((v) => v.Names);
const env = Object.fromEntries(
  fs
    .readFileSync("application/.env", "utf8")
    .split(/\r?\n/)
    .filter((s) => s && !s.startsWith("#"))
    .map((s) => [s.slice(0, s.indexOf("=")), s.slice(s.indexOf("=") + 1)]),
);
const sql = (input) =>
  execFileSync(
    "docker",
    [
      "exec",
      "-i",
      "-e",
      "MYSQL_PWD",
      "fabrictrace-mysql",
      "mysql",
      "-uroot",
      "fabrictrace",
      "-N",
    ],
    {
      input,
      encoding: "utf8",
      env: { ...process.env, MYSQL_PWD: env.MYSQL_PASSWORD },
      stdio: ["pipe", "pipe", "pipe"],
    },
  ).trim();
const pendingJobs = Number(
    sql("SELECT COUNT(*) FROM workspace_jobs WHERE state='pending';"),
  ),
  faultTriggers = Number(
    sql(
      "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='fabrictrace' AND (TRIGGER_NAME LIKE 'acceptance%' OR TRIGGER_NAME LIKE 'hardening%');",
    ),
  );
const script =
  process
    .cwd()
    .replaceAll("\\", "/")
    .replace(/^([A-Za-z]):/, (_, drive) => "/mnt/" + drive.toLowerCase()) +
  "/blockchain/network/query_workspace.sh";
const raw = execFileSync("wsl", ["-d", "Ubuntu-22.04", "--", "bash", script], {
    encoding: "utf8",
    stdio: ["pipe", "pipe", "pipe"],
  }),
  chain = JSON.parse(raw.slice(raw.indexOf("{")));
const index = await (await fetch(base)).text(),
  image = inspect.find(v => v.Name === '/fabric-trace-app').Image,
  expectedImage = execFileSync('docker', ['image', 'inspect', 'fabric-trace-app:local', '--format', '{{.Id}}'], {encoding:'utf8'}).trim(),
  imageIndex = execFileSync('docker', ['run', '--rm', '--network', 'none', '--entrypoint', 'cat', image, '/app/dist/index.html'], {encoding:'utf8'}),
  asset = (html) => html.match(/src="(\/static\/[^\"]+\.js)"/)?.[1],
  sameBuild = image === expectedImage && asset(index) === asset(imageIndex) && !!asset(index);
const favicon = await fetch(base + "/static/favicon.svg");
const result = {
  checked: new Date().toISOString(),
  base,
  services,
  fabricNodes: fabric.length,
  chain: {
    version: chain.version,
    sequence: chain.sequence,
    approvals: chain.approvals,
  },
  pendingJobs,
  faultTriggers,
  storageNodes: storage.nodes.map((n) => ({
    name: n.name,
    online: n.online,
    connections: n.connections,
  })),
  clusterPeers: storage.clusterPeers.length,
  consensus: {
    type: consensus.config.type,
    state: consensus.config.state,
    groups: consensus.config.groups?.length,
    quorum: consensus.config.quorum,
    online: consensus.observation.online,
    agreeing: consensus.observation.agreeing?.length || 0,
    proofVerified: consensus.proof?.verified || false,
  },
  historicalTipPreserved: !native || history.blockHash === '9eb844e877a06436ceb86f87ec05f8a9e6ebaaa46fcac6061712ce76a9c0357d',
  image,
  sameBuild,
  faviconServed: favicon.ok,
};
const valid =
  services.every((s) => s.running && s.health === "healthy") &&
  fabric.length === (native ? 26 : 13) &&
  (!native || (consensus.config.type === 'mpbft' && consensus.config.state === 'STATE_NORMAL' && consensus.config.quorum === 11 && consensus.proof?.verified && consensus.observation.agreeing?.length >= 11)) &&
  result.historicalTipPreserved &&
  chain.version === "2.5.0" &&
  Number(chain.sequence) >= 1 &&
  Object.values(chain.approvals).length === 5 &&
  Object.values(chain.approvals).every(Boolean) &&
  pendingJobs === 0 &&
  faultTriggers === 0 &&
  storage.nodes.length === 3 &&
  storage.nodes.every((n) => n.online && n.connections >= 2) &&
  storage.clusterPeers.length === 3 &&
  sameBuild &&
  favicon.ok;
result.passed = valid;
fs.writeFileSync(
  "tmp/implementation/frontend-deployment.json",
  JSON.stringify(result, null, 2),
);
console.log(
  JSON.stringify({
    passed: valid,
    healthyServices: services.filter((s) => s.health === "healthy").length,
    fabricNodes: fabric.length,
    version: chain.version,
    sequence: chain.sequence,
    pendingJobs,
    faultTriggers,
    sameBuild,
    consensus: result.consensus,
    historicalTipPreserved: result.historicalTipPreserved,
    faviconServed: favicon.ok,
  }),
);
if (!valid)
  throw new Error(
    "Deployment verification failed; see the credential-free deployment report",
  );
