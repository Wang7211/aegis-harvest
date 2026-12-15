#!/usr/bin/env bash
set -Eeuo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$ROOT"
build=()
check_only=false
for argument in "$@"; do
  case "$argument" in
    --build) build=(--build) ;;
    --check) check_only=true ;;
    -h|--help)
      printf 'Usage: bash start.sh [--build] [--check]\n  --build  Rebuild the application image before starting.\n  --check  Check prerequisites without starting services.\n'
      exit 0 ;;
    *) printf 'Unknown option: %s\n' "$argument" >&2; exit 2 ;;
  esac
done

for command in docker python3 jq flock; do
  command -v "$command" >/dev/null || {
    printf 'Missing command: %s. Use a Linux/WSL terminal with Docker, Python 3, jq and flock installed.\n' "$command" >&2
    exit 1
  }
done
mkdir -p application/.runtime/logs
exec 9>application/.runtime/start.lock
flock -n 9 || { echo 'Startup is already running for this project.' >&2; exit 1; }
log="$ROOT/application/.runtime/logs/start-$(date +%Y%m%d-%H%M%S).log"
exec > >(tee -a "$log") 2>&1
trap 'code=$?; printf "Startup failed (exit %s). Log: %s\n" "$code" "$log" >&2; exit "$code"' ERR

echo '[1/3] Checking Docker and existing project data...'
[[ "$(docker info --format '{{.OSType}}')" == linux ]] || {
  echo 'Docker Linux engine is unavailable. Start Docker Desktop and enable WSL integration.' >&2
  exit 1
}
docker compose version >/dev/null
# Refuse to initialize new keys over existing data or reuse another checkout.
python3 - "$ROOT" <<'PY'
import json
import pathlib
import re
import subprocess
import sys

root = pathlib.Path(sys.argv[1])
def docker(*args):
    return subprocess.check_output(['docker', *args], text=True).strip()
def normalize(value):
    value = re.sub(r'/+', '/', value.replace('\\', '/')).rstrip('/').lower()
    return re.sub(r'^([a-z]):/', lambda m: '/mnt/' + m[1] + '/', value)
for project in ('fabric-trace-app', 'fabric-trace'):
    ids = docker('ps', '-aq', '--filter', 'label=com.docker.compose.project=' + project).split()
    containers = json.loads(docker('inspect', *ids)) if ids else []
    for container in containers:
        directory = container['Config']['Labels'].get('com.docker.compose.project.working_dir', '')
        if not normalize(directory).startswith(normalize(str(root)) + '/'):
            sys.exit('Container belongs to another checkout: ' + container['Name'])
    volumes = docker('volume', 'ls', '-q', '--filter', 'label=com.docker.compose.project=' + project)
    if not (ids or volumes):
        continue
    required = (
        ['application/.env', 'application/.runtime/swarm.key', 'application/.runtime/revocation-signing.key']
        if project == 'fabric-trace-app' else
        ['blockchain/network/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp']
    )
    for name in required:
        if not (root / name).exists():
            sys.exit('Existing data found; restore the original configuration/key before starting: ' + name)
PY
if "$check_only"; then
  echo 'Preflight passed. No project services were started.'
  exit 0
fi

echo '[2/3] Starting Fabric, MySQL, IPFS and application services...'
bash "$ROOT/application/start_docker.sh" "${build[@]}"
echo '[3/3] Verifying administrator login and distributed storage...'
python3 - "$ROOT" <<'PY'
import json
import pathlib
import re
import subprocess
import sys
import time
import urllib.request
from datetime import datetime, timezone

root = pathlib.Path(sys.argv[1])
def docker(*args):
    return subprocess.check_output(['docker', *args], text=True).strip()
binding = docker('compose', '-f', str(root / 'application/compose.yaml'), 'port', 'app', '9090')
match = re.search(r':(\d+)\s*$', binding.splitlines()[0])
if not match:
    sys.exit('Cannot determine the published application port.')
site = 'http://localhost:' + match[1]
credentials = json.loads((root / 'application/.runtime/bootstrap.json').read_text(encoding='utf-8-sig'))
native = True
def request(path, body=None, token=None):
    headers = {'Content-Type': 'application/json'}
    if token:
        headers['Authorization'] = 'Bearer ' + token
    data = json.dumps(body).encode() if body is not None else None
    with urllib.request.urlopen(urllib.request.Request(site + path, data=data, headers=headers), timeout=25) as response:
        return json.load(response)
deadline = time.monotonic() + 240
while True:
    try:
        if request('/ping').get('message') != 'pong':
            raise RuntimeError('Application health endpoint is not ready.')
        login = request('/login', {k: credentials[k] for k in ('username', 'password')})
        if login.get('code') != 200 or not login.get('jwt'):
            raise RuntimeError('Configured administrator login failed.')
        workspace = request('/api/workspace', token=login['jwt'])
        if workspace.get('code') != 200 or not workspace['data']['me'].get('admin'):
            raise RuntimeError('Administrator workspace is not ready.')
        storage = request('/api/workspace/storage', token=login['jwt'])
        nodes = storage.get('data', {}).get('nodes', [])
        peers = storage.get('data', {}).get('clusterPeers', [])
        if storage.get('code') != 200 or len(nodes) != 3 or len(peers) != 3:
            raise RuntimeError('Waiting for all three IPFS and Cluster nodes.')
        if any(not n.get('online') or n.get('connections', 0) < 2 for n in nodes):
            raise RuntimeError('Waiting for IPFS private swarm connections.')
        if any(p.get('error') or p.get('ipfs', {}).get('error') for p in peers):
            raise RuntimeError('Waiting for IPFS Cluster readiness.')
        consensus = request('/api/explorer/consensus').get('data', {})
        if native:
            config = consensus.get('config', {})
            observation = consensus.get('observation', {})
            if config.get('type') != 'mpbft' or config.get('state') != 'STATE_NORMAL':
                raise RuntimeError('The active channel is not running native MP-PBFT in normal mode.')
            if not consensus.get('proof', {}).get('verified'):
                raise RuntimeError('Waiting for a verified native ordering certificate.')
            if not observation.get('snapshot') or len(observation.get('agreeing', [])) < config.get('quorum', 11):
                raise RuntimeError('Waiting for quorum agreement from authenticated MP-PBFT nodes.')
        break
    except Exception as error:
        if time.monotonic() >= deadline:
            sys.exit('Business readiness check timed out: ' + str(error))
        time.sleep(3)
services = [json.loads(line) for line in docker('compose', '-f', str(root / 'application/compose.yaml'), 'ps', '--format', 'json').splitlines()]
if len(services) != 11 or any(s['State'] != 'running' or s.get('Health') != 'healthy' for s in services):
    sys.exit('Some application/storage services are not healthy.')
fabric = docker('ps', '-q', '--filter', 'label=com.docker.compose.project=fabric-trace').split()
orderers = 16
if len(fabric) != 10 + orderers:
    sys.exit(f'Expected 10 Fabric peers and {orderers} orderers to be running.')
report = dict(checked=datetime.now(timezone.utc).isoformat(), site=site, healthyApplicationServices=len(services), fabricNodes=len(fabric), administratorLoginVerified=True, ipfsNodes=len(nodes), clusterPeers=len(peers), consensus=consensus.get('config', {}).get('type'), orderingProofVerified=consensus.get('proof', {}).get('verified', False))
(root / 'application/.runtime/startup-latest.json').write_text(json.dumps(report, indent=2) + '\n')
print('Ready: ' + site)
print(f'11 application/storage services healthy; 10 peers and {orderers} orderers running.')
print('Committed channel consensus: ' + str(report['consensus']))
print('Administrator credentials: application/.runtime/bootstrap.json')
PY
printf 'Startup log: %s\n' "$log"
