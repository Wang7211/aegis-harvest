"""Initialize local deployment secrets once; preserve them on later starts."""
from pathlib import Path
import json
import secrets

root = Path(__file__).resolve().parent
runtime = root / '.runtime'
runtime.mkdir(exist_ok=True)
envfile = root / '.env'
existing = {}
if envfile.exists():
    for line in envfile.read_text(encoding='utf-8').splitlines():
        if '=' in line and not line.startswith('#'):
            key, value = line.split('=', 1)
            existing[key] = value
defaults = {
    'ENTERPRISE_AUTH_TOKEN': secrets.token_hex(32),
    'COLLABORATION_AUTH_TOKEN': secrets.token_hex(32),
    'CLUSTER_SECRET': secrets.token_hex(32),
    'JWT_SECRET': secrets.token_hex(32),
    'MYSQL_PASSWORD': secrets.token_hex(32),
    'EDGE_PROXY_TOKEN': secrets.token_hex(32),
    'BOOTSTRAP_ADMIN': 'platform_admin',
    'BOOTSTRAP_PASSWORD': secrets.token_urlsafe(24),
}
for key, value in defaults.items():
    existing.setdefault(key, value)
envfile.write_bytes(('\n'.join(f'{key}={value}' for key, value in existing.items()) + '\n').encode())
envfile.chmod(0o600)
swarm = runtime / 'swarm.key'
if not swarm.exists():
    swarm.write_bytes(f'/key/swarm/psk/1.0.0/\n/base16/\n{secrets.token_hex(32)}\n'.encode())
    swarm.chmod(0o600)
credentials = runtime / 'bootstrap.json'
credentials.write_text(json.dumps({'username': existing['BOOTSTRAP_ADMIN'], 'password': existing['BOOTSTRAP_PASSWORD']}, indent=2), encoding='utf-8')
credentials.chmod(0o600)
print('Deployment secrets initialized; bootstrap account: application/.runtime/bootstrap.json')
