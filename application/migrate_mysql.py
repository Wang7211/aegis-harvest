"""Back up and rotate only this project's existing MySQL credential.

No password appears in subprocess arguments or output. Data volumes are retained.
"""
from pathlib import Path
import datetime
import json
import os
import re
import subprocess
import time

root = Path(__file__).resolve().parent
env = dict(line.split('=', 1) for line in (root / '.env').read_text().splitlines() if '=' in line and not line.startswith('#'))
target = env['MYSQL_PASSWORD']
if not re.fullmatch(r'[a-f0-9]{64}', target):
    raise SystemExit('MYSQL_PASSWORD must be the generated 32-byte hexadecimal credential.')
container = 'fabrictrace-mysql'
record = root / '.runtime/mysql-auth.json'
candidates = [target, os.environ.get('MYSQL_CURRENT_PASSWORD', '')]
if record.exists():
    candidates.append(json.loads(record.read_text())['password'])
candidates.append('fabrictrace')
candidates = list(dict.fromkeys(p for p in candidates if p))

def mysql(password, sql):
    return subprocess.run(['docker', 'exec', '-i', '-e', 'MYSQL_PWD', container, 'mysql', '-uroot', '-N'], input=sql.encode(), env={**os.environ, 'MYSQL_PWD': password}, stdout=subprocess.PIPE, stderr=subprocess.PIPE)

current = None
for _ in range(90):
    for password in candidates:
        if mysql(password, 'SELECT 1;').returncode == 0:
            current = password
            break
    if current is not None:
        break
    time.sleep(1)
if current is None:
    raise SystemExit('Cannot authenticate project MySQL; provide its existing password through MYSQL_CURRENT_PASSWORD.')
if current != target:
    stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%d-%H%M%S')
    backup = root / f'.runtime/mysql-before-credential-{stamp}.sql'
    with backup.open('wb') as output:
        result = subprocess.run(['docker', 'exec', '-e', 'MYSQL_PWD', container, 'mysqldump', '-uroot', '--single-transaction', '--no-tablespaces', '--set-gtid-purged=OFF', 'fabrictrace'], env={**os.environ, 'MYSQL_PWD': current}, stdout=output, stderr=subprocess.PIPE)
    if result.returncode:
        raise SystemExit('Project database backup failed; credential was not changed.')
    backup.chmod(0o600)
    hosts = mysql(current, "SELECT Host FROM mysql.user WHERE User='root';")
    if hosts.returncode:
        raise SystemExit('Cannot inspect project database administrator accounts.')
    hostnames = hosts.stdout.decode().splitlines()
    if not hostnames or any(not re.fullmatch(r'[A-Za-z0-9_.%:-]+', host) for host in hostnames):
        raise SystemExit('Unexpected administrator account host; credential was not changed.')
    statements = '\n'.join(f"ALTER USER 'root'@'{host}' IDENTIFIED BY '{target}';" for host in hostnames)
    if mysql(current, statements).returncode:
        raise SystemExit('Credential migration failed; backup retained and migration may be retried.')
    if mysql(target, 'SELECT 1;').returncode:
        raise SystemExit('New project credential could not be verified.')
    print('Project database backed up and credential rotated; data retained.')
record.write_text(json.dumps({'password': target}), encoding='utf-8')
record.chmod(0o600)
print('Project database authentication verified.')
