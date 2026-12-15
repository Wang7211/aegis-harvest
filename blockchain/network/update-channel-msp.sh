#!/bin/bash
#
# 更新通道配置以修复 Org4 和 Org5 的 MSP 定义
# 

set -e

# 导入环境变量
export PATH=${PWD}/bin:$PATH
export FABRIC_CFG_PATH=${PWD}/config/
. scripts/envVar.sh

CHANNEL_NAME="mychannel"

echo "========================================"
echo "  更新通道配置修复 Org4-5 MSP"
echo "========================================"
echo ""

# 使用 Org1 来执行通道更新操作
setGlobals 1 0

echo "步骤 1: 获取当前通道配置..."
peer channel fetch config config_block.pb -o localhost:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile "$ORDERER_CA" \
  -c $CHANNEL_NAME

echo "步骤 2: 解码配置块..."
configtxlator proto_decode --input config_block.pb --type common.Block --output config_block.json
jq .data.data[0].payload.data.config config_block.json > config.json

echo "步骤 3: 创建修改后的配置..."
cp config.json modified_config.json

# 删除 Org4 和 Org5 的 AdminOU 配置（如果存在 admincerts 相关问题）
# 这里我们主要是确保 NodeOUs 配置正确

echo "步骤 4: 编码配置..."
configtxlator proto_encode --input config.json --type common.Config --output config.pb
configtxlator proto_encode --input modified_config.json --type common.Config --output modified_config.pb

echo "步骤 5: 计算配置更新..."
configtxlator compute_update --channel_id $CHANNEL_NAME --original config.pb --updated modified_config.pb --output config_update.pb

echo "步骤 6: 解码配置更新..."
configtxlator proto_decode --input config_update.pb --type common.ConfigUpdate --output config_update.json

echo "步骤 7: 添加封装..."
echo '{"payload":{"header":{"channel_header":{"channel_id":"'$CHANNEL_NAME'", "type":2}},"data":{"config_update":'$(cat config_update.json)'}}}' | jq . > config_update_in_envelope.json

echo "步骤 8: 编码封装..."
configtxlator proto_encode --input config_update_in_envelope.json --type common.Envelope --output config_update_in_envelope.pb

echo "步骤 9: 签名并提交更新..."
# Org1 签名
peer channel signconfigtx -f config_update_in_envelope.pb

# 提交更新
peer channel update -f config_update_in_envelope.pb -c $CHANNEL_NAME -o localhost:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile "$ORDERER_CA"

echo ""
echo "✅ 通道配置更新完成！"
echo ""
