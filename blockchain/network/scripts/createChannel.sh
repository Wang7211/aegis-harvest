#!/usr/bin/env bash
set -euo pipefail

CHANNEL_NAME="${1:-mychannel}"
DELAY="${2:-3}"
MAX_RETRY="${3:-5}"
VERBOSE="${4:-false}"
OVERRIDE_ORG="${OVERRIDE_ORG:-}"
source scripts/envVar.sh
source scripts/utils.sh

export PATH="$PWD/../build:$PWD/bin:$PATH"
export FABRIC_CFG_PATH="$PWD/configtx"
BLOCKFILE="$PWD/channel-artifacts/${CHANNEL_NAME}.block"
NATIVE="$PWD/.mpbft/native"
mkdir -p channel-artifacts

if [ ! -f "$BLOCKFILE" ]; then
  [ -x ../build/configtxgen ] || fatalln 'Build the native configuration tools before creating a channel.'
  python3 - "$NATIVE/shares/metadata.json" "$CHANNEL_NAME" <<'PY'
import json
import sys
metadata = json.load(open(sys.argv[1], encoding='utf-8'))
if metadata['protocol']['channel'] != sys.argv[2] or metadata['protocol']['firstSequence'] != 1:
    sys.exit('New channels require matching native metadata with firstSequence=1; existing runtime metadata must not be reused.')
PY
  ../build/configtxgen -profile ChannelUsingMPBFT -outputBlock "$BLOCKFILE" -channelID "$CHANNEL_NAME"
fi

# Every configured member joins the same genesis; existing ledgers are retained.
for id in $(seq 1 16); do
  hostname="orderer${id}.example.com"
  [ "$id" = 1 ] && hostname=orderer.example.com
  case "$id" in
    1) admin=7053 ;;
    2) admin=7055 ;;
    3) admin=7057 ;;
    *) admin=$((18500 + id)) ;;
  esac
  tls="$NATIVE/organizations/ordererOrganizations/example.com/orderers/$hostname/tls"
  connection=(-o "localhost:$admin" --ca-file "$tls/ca.crt" --client-cert "$tls/server.crt" --client-key "$tls/server.key")
  if osnadmin channel list --channelID "$CHANNEL_NAME" "${connection[@]}" >/dev/null 2>&1; then
    continue
  fi
  osnadmin channel join --channelID "$CHANNEL_NAME" --config-block "$BLOCKFILE" "${connection[@]}"
done

export FABRIC_CFG_PATH="$PWD/config"
for org in 1 2 3 4 5; do
  setGlobals "$org"
  if peer channel getinfo -c "$CHANNEL_NAME" >/dev/null 2>&1; then
    continue
  fi
  joined=false
  for attempt in $(seq 1 "$MAX_RETRY"); do
    if peer channel join -b "$BLOCKFILE"; then joined=true; break; fi
    sleep "$DELAY"
  done
  "$joined" || fatalln "Peer of organization $org could not join $CHANNEL_NAME."
  ORDERER_ENDPOINT=localhost:7050 USE_LOCALHOST=true bash scripts/setAnchorPeer.sh "$org" "$CHANNEL_NAME"
done
successln "Native MP-PBFT channel '$CHANNEL_NAME' is ready."
