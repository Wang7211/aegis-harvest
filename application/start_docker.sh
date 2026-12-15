#!/bin/bash
set -e
APP_DIRECTORY="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$APP_DIRECTORY"
python3 init_runtime.py
bash ../blockchain/network/start.sh
# Refresh the working-directory handle after Docker/WSL bind mounts change.
cd "$APP_DIRECTORY"
bash ../blockchain/network/upgrade_workspace.sh
mkdir -p backend/files/images backend/files/uploadfiles backend/files/downloadfiles
if [ "${1:-}" = "--build" ] || [ "$(docker image inspect fabric-trace-app:local --format '{{index .Config.Labels "org.fabrictrace.version"}}' 2>/dev/null || true)" != "2.0" ]; then
  docker compose build app
fi
# Existing MySQL volumes keep their original password. Back up and migrate it
# before starting the application with its newly generated credential.
docker compose stop app
docker compose up -d --no-build mysql
python3 migrate_mysql.py
docker compose up -d --no-build --wait --wait-timeout 240
printf '%s\n' "Fabric-Trace is available at http://localhost:${APP_PORT:-19090}"
