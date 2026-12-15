#!/bin/bash
set -eo pipefail
cd "$(dirname "$0")"
export PATH="$PWD/bin:$PATH" FABRIC_CFG_PATH="$PWD/config"
source scripts/envVar.sh
setGlobals 1
peer lifecycle chaincode querycommitted -C mychannel -n trace --output json
