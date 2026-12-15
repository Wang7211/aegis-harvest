#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../network"
export PATH="$PWD/bin:$PATH"
export FABRIC_CFG_PATH="$PWD/config"
export CORE_PEER_LOCALMSPID=OrdererMSP
export OVERRIDE_ORG=""
export VERBOSE=false
export CORE_PEER_MSPCONFIGPATH="$PWD/.mpbft/lab/organizations/ordererOrganizations/example.com/users/Admin@example.com/msp"
ca="$PWD/.mpbft/lab/organizations/ordererOrganizations/example.com/tlsca/tlsca.example.com-cert.pem"
case "${1:-}" in
  fetch) peer channel fetch config "$2" -c mpbft-lab -o localhost:27001 --ordererTLSHostnameOverride orderer.example.com --tls --cafile "$ca" ;;
  update) peer channel update -c mpbft-lab -f "$2" -o localhost:27001 --ordererTLSHostnameOverride orderer.example.com --tls --cafile "$ca" ;;
  info)
    source scripts/envVar.sh
    setGlobals 1 >/dev/null
    export CORE_PEER_ADDRESS=localhost:27051
    peer channel getinfo -c mpbft-lab
    ;;
  *) echo 'Usage: lab-channel.sh fetch|update FILE; lab-channel.sh info' >&2; exit 1 ;;
esac
