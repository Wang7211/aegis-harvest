#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
go_command=go
if command -v go.exe >/dev/null 2>&1; then go_command=go.exe; fi
command -v "$go_command" >/dev/null 2>&1 || { echo 'Go 1.27.4 is required.' >&2; exit 1; }
command -v docker >/dev/null 2>&1 || { echo 'Docker is required.' >&2; exit 1; }
mkdir -p build
export GOTOOLCHAIN=go1.27.4
cd mpbft
"$go_command" test -count=1 ./...
cd ../fabric-source
"$go_command" test -mod=mod -count=1 ./orderer/consensus/mpbft
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 "$go_command" build -mod=mod -trimpath \
  -ldflags '-X github.com/hyperledger/fabric/common/metadata.Version=2.5.16-mpbft.2' \
  -o ../build/orderer ./cmd/orderer
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 "$go_command" build -mod=mod -trimpath -o ../build/mpbftctl ./cmd/mpbftctl
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 "$go_command" build -mod=mod -trimpath -o ../build/configtxgen ./cmd/configtxgen
cd ..
docker build -f mpbft/Dockerfile.orderer -t fabric-trace-orderer:mpbft-v1 .
printf '%s\n' 'Built native MP-PBFT orderer. No channel or running service was changed.'
