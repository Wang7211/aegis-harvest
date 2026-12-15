#!/bin/bash
#
# 修复 Org4 和 Org5 的通道配置
# 问题：fabric_node_ous.enable 为 null，导致身份验证失败
#

set -e

# 导入环境变量
source scripts/envVar.sh

echo "=========================================="
echo "  修复 Org4 和 Org5 的 MSP 通道配置"
echo "=========================================="
echo ""

# 设置环境为 Org1
setGlobals 1

# 1. 获取当前通道配置
echo "步骤 1: 获取当前通道配置..."
peer channel fetch config config_block.pb -o localhost:7050 --ordererTLSHostnameOverride orderer.example.com -c mychannel --tls --cafile $ORDERER_CA

# 2. 解码配置块
echo "步骤 2: 解码配置块..."
configtxlator proto_decode --input config_block.pb --type common.Block | jq .data.data[0].payload.data.config > config.json

# 3. 修改 Org4MSP 配置
echo "步骤 3: 修复 Org4MSP 的 fabric_node_ous..."
jq '.channel_group.groups.Application.groups.Org4MSP.values.MSP.value.config.fabric_node_ous.enable = true' config.json > modified_config.json

# 4. 修改 Org5MSP 配置  
echo "步骤 4: 修复 Org5MSP 的 fabric_node_ous..."
jq '.channel_group.groups.Application.groups.Org5MSP.values.MSP.value.config.fabric_node_ous.enable = true' modified_config.json > modified_config2.json
mv modified_config2.json modified_config.json

# 5. 转换为 protobuf
echo "步骤 5: 转换配置为 protobuf..."
configtxlator proto_encode --input config.json --type common.Config --output config.pb
configtxlator proto_encode --input modified_config.json --type common.Config --output modified_config.pb

# 6. 计算配置更新
echo "步骤 6: 计算配置差异..."
configtxlator compute_update --channel_id mychannel --original config.pb --updated modified_config.pb --output config_update.pb

# 7. 解码更新
echo "步骤 7: 解码配置更新..."
configtxlator proto_decode --input config_update.pb --type common.ConfigUpdate --output config_update.json

# 8. 包装更新
echo "步骤 8: 包装配置更新..."
echo '{"payload":{"header":{"channel_header":{"channel_id":"mychannel", "type":2}},"data":{"config_update":'$(cat config_update.json)'}}}' | jq . > config_update_in_envelope.json

# 9. 转换为 protobuf
echo "步骤 9: 转换为最终 protobuf..."
configtxlator proto_encode --input config_update_in_envelope.json --type common.Envelope --output config_update_in_envelope.pb

# 10. 签名和提交配置更新
echo "步骤 10: 签名配置更新 (Org1)..."
peer channel signconfigtx -f config_update_in_envelope.pb

echo "步骤 11: 提交配置更新..."
peer channel update -f config_update_in_envelope.pb -c mychannel -o localhost:7050 --ordererTLSHostnameOverride orderer.example.com --tls --cafile $ORDERER_CA

echo ""
echo "✅ 通道配置已更新！"
echo ""

# 清理临时文件
rm -f config_block.pb config.json modified_config.json config.pb modified_config.pb config_update.pb config_update.json config_update_in_envelope.json config_update_in_envelope.pb

echo "=========================================="
echo "  等待配置生效（5秒）..."
echo "=========================================="
sleep 5

# 验证修复
echo ""
echo "=========================================="
echo "  验证修复结果"
echo "=========================================="
echo ""

# 测试 Org4
echo "测试 Org4 链码调用..."
setGlobals 4
peer chaincode query -C mychannel -n trace -c '{"Args":["GetUserType","test"]}' 2>&1 | head -5

echo ""
echo "测试 Org5 链码调用..."
setGlobals 5
peer chaincode query -C mychannel -n trace -c '{"Args":["GetUserType","test"]}' 2>&1 | head -5

echo ""
echo "✅ 修复完成！"
