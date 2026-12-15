#!/bin/bash
set -e
cd "$(dirname "$0")"
export COMPOSE_PROJECT_NAME=fabric-trace
export DOCKER_SOCK=/var/run/docker.sock
export PATH="$PWD/../build:$PWD/bin:$PATH"
export FABRIC_CFG_PATH="$PWD/config"
export FABRIC_VERSION=2.5.16

if docker image inspect fabric-trace-ccenv:local >/dev/null 2>&1; then
  export FABRIC_CCENV_IMAGE=fabric-trace-ccenv:local
  export FABRIC_RUNTIME_IMAGE=fabric-trace-chaincode-runtime:local
  export FABRIC_GOLANG_DYNAMIC_LINK=true
fi
export FABRIC_CCENV_IMAGE="${FABRIC_CCENV_IMAGE:-hyperledger/fabric-ccenv:2.5.16}"
export FABRIC_RUNTIME_IMAGE="${FABRIC_RUNTIME_IMAGE:-hyperledger/fabric-baseos:2.5.16}"

for image in peer; do
  docker image inspect "hyperledger/fabric-$image:2.5.16" >/dev/null 2>&1 ||
    docker pull "hyperledger/fabric-$image:2.5.16"
done
for image in "$FABRIC_CCENV_IMAGE" "$FABRIC_RUNTIME_IMAGE"; do
  docker image inspect "$image" >/dev/null 2>&1 || docker pull "$image"
done

if [ ! -f .mpbft/native/shares/metadata.json ] || [ ! -f .mpbft/native/shares/node16.json ]; then
  echo 'Native MP-PBFT configuration and node keys are missing; restore the original runtime materials before starting.' >&2
  exit 1
fi
docker image inspect fabric-trace-orderer:mpbft-v1 >/dev/null 2>&1 || bash ../mpbft/build-orderer.sh
python3 ../mpbft/render-compose.py
docker compose -f compose/compose-mpbft.json up -d
source scripts/envVar.sh
wait_for_peer() {
  echo "Waiting for Fabric peer at $CORE_PEER_ADDRESS..."
  for attempt in $(seq 1 60); do
    if CORE_PEER_CLIENT_CONNTIMEOUT=3s peer channel list >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  echo "Fabric peer did not become ready: $CORE_PEER_ADDRESS" >&2
  return 1
}
setGlobals 1
wait_for_peer
if ! peer channel getinfo -c mychannel >/dev/null 2>&1; then
  ./network.sh createChannel
fi

# Keep both peers of every organization on the same channel.
for org in 1 2 3 4 5; do
  setGlobals "$org"
  case "$org" in
    1) port=8051 ;;
    2) port=10051 ;;
    3) port=12051 ;;
    4) port=14051 ;;
    5) port=16051 ;;
  esac
  export CORE_PEER_ADDRESS="localhost:$port"
  wait_for_peer
  if ! peer channel getinfo -c mychannel >/dev/null 2>&1; then
    peer channel join -b channel-artifacts/mychannel.block
  fi
done

setGlobals 1
if ! peer lifecycle chaincode querycommitted -C mychannel -n trace >/dev/null 2>&1; then
  # Package with the container's Go toolchain and the vendored dependencies.
  blockchain_dir="$(cd .. && pwd)"
  docker run --rm -v "$blockchain_dir:/workspace" -w /workspace/network \
    -e FABRIC_CFG_PATH=/workspace/network/config -e GOFLAGS=-mod=vendor "$FABRIC_CCENV_IMAGE" \
    /workspace/network/bin/peer lifecycle chaincode package trace.tar.gz --path ../chaincode --lang golang --label trace_1.0.3
  SKIP_CC_PACKAGE=true ./network.sh deployCC -ccn trace -ccp ../chaincode -ccl go
fi
printf '%s\n' "Fabric network and trace chaincode are ready."
