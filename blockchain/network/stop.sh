#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
export COMPOSE_PROJECT_NAME=fabric-trace
docker compose -f compose/compose-mpbft.json stop
printf '%s\n' 'Fabric network stopped. Ledger volumes, identities and application data are preserved.'
