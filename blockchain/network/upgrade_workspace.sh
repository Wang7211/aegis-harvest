#!/bin/bash
set -eo pipefail
cd "$(dirname "$0")"
export COMPOSE_PROJECT_NAME=fabric-trace
export PATH="$PWD/bin:$PATH" FABRIC_CFG_PATH="$PWD/config"
source scripts/envVar.sh
setGlobals 1
version=$(peer lifecycle chaincode querycommitted -C mychannel -n trace --output json)
if [ "$(printf '%s' "$version" | jq -r .version)" = "2.5.0" ]; then
  echo "Workspace chaincode 2.5.0 is already committed."
  exit 0
fi
sequence=$(printf '%s' "$version" | jq -r '.sequence + 1')
builder="${FABRIC_CCENV_IMAGE:-}"
if [ -z "$builder" ]; then
  if docker image inspect fabric-trace-ccenv:local >/dev/null 2>&1; then
    builder=fabric-trace-ccenv:local
  else
    builder=hyperledger/fabric-ccenv:2.5.16
  fi
fi
blockchain_dir="$(cd .. && pwd)"
docker run --rm -v "$blockchain_dir:/workspace" -w /workspace/network \
  -e FABRIC_CFG_PATH=/workspace/network/config -e GOFLAGS=-mod=vendor "$builder" \
  /workspace/network/bin/peer lifecycle chaincode package trace.tar.gz --path ../chaincode --lang golang --label trace_2.5.0
SKIP_CC_PACKAGE=true ./network.sh deployCC -ccn trace -ccp ../chaincode -ccl go -ccv 2.5.0 -ccs "$sequence" \
  -ccep "OR('Org1MSP.peer','Org2MSP.peer','Org3MSP.peer','Org4MSP.peer','Org5MSP.peer')"
