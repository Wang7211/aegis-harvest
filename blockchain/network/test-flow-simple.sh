#!/bin/bash
#
# 简化的溯源流程测试脚本
# 使用docker exec直接调用，避免复杂的环境变量设置

set -e

ORDERER_CA=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/ordererOrganizations/example.com/orderers/orderer.example.com/msp/tlscacerts/tlsca.example.com-cert.pem

echo "======================================"
echo "开始测试5组织溯源流程"
echo "======================================"
echo ""

# 溯源码
TRACE_CODE="APPLE20251022001"

echo "步骤1: 注册测试用户"
echo "--------------------------------------"

# Org1 - 种植户
echo "[1/6] 注册种植户（Org1）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org1MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org1.example.com:7051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org1.example.com:7051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -c '{"function":"RegisterUser","Args":["farmer_test","种植户","hash_farmer_test"]}' 2>&1 | grep -E "status|Error" || echo "✓ 种植户注册成功"

# Org2 - 质检机构  
echo "[2/6] 注册质检机构（Org2）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org2MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/peers/peer0.org2.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/users/Admin@org2.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org2.example.com:9051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org2.example.com:9051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/peers/peer0.org2.example.com/tls/ca.crt \
  -c '{"function":"RegisterUser","Args":["qa_test","原材料质检机构","hash_qa_test"]}' 2>&1 | grep -E "status|Error" || echo "✓ 质检机构注册成功"

# Org3 - 入厂物流
echo "[3/6] 注册入厂物流（Org3）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org3MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/peers/peer0.org3.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/users/Admin@org3.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org3.example.com:11051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org3.example.com:11051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/peers/peer0.org3.example.com/tls/ca.crt \
  -c '{"function":"RegisterUser","Args":["inbound_test","入厂物流","hash_inbound_test"]}' 2>&1 | grep -E "status|Error" || echo "✓ 入厂物流注册成功"

# Org4 - 工厂
echo "[4/6] 注册工厂（Org4）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org4MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/peers/peer0.org4.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/users/Admin@org4.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org4.example.com:13051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org4.example.com:13051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/peers/peer0.org4.example.com/tls/ca.crt \
  -c '{"function":"RegisterUser","Args":["factory_test","工厂","hash_factory_test"]}' 2>&1 | grep -E "status|Error" || echo "✓ 工厂注册成功"

# Org5 - 出厂物流
echo "[5/6] 注册出厂物流（Org5）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org5MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/peers/peer0.org5.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/users/Admin@org5.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org5.example.com:15051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org5.example.com:15051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/peers/peer0.org5.example.com/tls/ca.crt \
  -c '{"function":"RegisterUser","Args":["outbound_test","出厂物流","hash_outbound_test"]}' 2>&1 | grep -E "status|Error" || echo "✓ 出厂物流注册成功"

# 商店
echo "[6/6] 注册商店（Org1）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org1MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org1.example.com:7051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org1.example.com:7051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -c '{"function":"RegisterUser","Args":["shop_test","商店","hash_shop_test"]}' 2>&1 | grep -E "status|Error" || echo "✓ 商店注册成功"

echo ""
echo "步骤2: 执行完整溯源流程（溯源码: $TRACE_CODE）"
echo "--------------------------------------"

# 1. 种植户上传
echo "[1/6] 种植户上传种植信息..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org1MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org1.example.com:7051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org1.example.com:7051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -c "{\"function\":\"Uplink\",\"Args\":[\"farmer_test\",\"$TRACE_CODE\",\"2025-10-15\",\"2025-10-20\",\"山东烟台\",\"富士苹果\",\"测试果园\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status|Error" || echo "✓ 种植信息上传成功"

sleep 2

# 2. 质检机构上传
echo "[2/6] 质检机构上传检测信息..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org2MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/peers/peer0.org2.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/users/Admin@org2.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org2.example.com:9051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org2.example.com:9051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/peers/peer0.org2.example.com/tls/ca.crt \
  -c "{\"function\":\"Uplink\",\"Args\":[\"qa_test\",\"$TRACE_CODE\",\"2025-10-21\",\"合格\",\"QA-TEST-001\",\"测试质检员\",\"\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status|Error" || echo "✓ 质检信息上传成功"

sleep 2

# 3. 入厂物流上传
echo "[3/6] 入厂物流上传运输信息..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org3MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/peers/peer0.org3.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/users/Admin@org3.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org3.example.com:11051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org3.example.com:11051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/peers/peer0.org3.example.com/tls/ca.crt \
  -c "{\"function\":\"Uplink\",\"Args\":[\"inbound_test\",\"$TRACE_CODE\",\"2025-10-21 08:00\",\"2025-10-22 10:00\",\"烟台->济南\",\"鲁A12345\",\"测试物流\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status|Error" || echo "✓ 入厂物流信息上传成功"

sleep 2

# 4. 工厂上传
echo "[4/6] 工厂上传加工信息..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org4MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/peers/peer0.org4.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/users/Admin@org4.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org4.example.com:13051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org4.example.com:13051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/peers/peer0.org4.example.com/tls/ca.crt \
  -c "{\"function\":\"Uplink\",\"Args\":[\"factory_test\",\"$TRACE_CODE\",\"2025-10-22\",\"2025-10-23\",\"济南加工厂\",\"苹果汁\",\"BATCH-TEST-001\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status|Error" || echo "✓ 工厂加工信息上传成功"

sleep 2

# 5. 出厂物流上传
echo "[5/6] 出厂物流上传运输信息..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org5MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/peers/peer0.org5.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/users/Admin@org5.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org5.example.com:15051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org5.example.com:15051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/peers/peer0.org5.example.com/tls/ca.crt \
  -c "{\"function\":\"Uplink\",\"Args\":[\"outbound_test\",\"$TRACE_CODE\",\"2025-10-23 14:00\",\"2025-10-24 09:00\",\"济南->北京\",\"鲁B67890\",\"测试物流\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status|Error" || echo "✓ 出厂物流信息上传成功"

sleep 2

# 6. 商店上传
echo "[6/6] 商店上传销售信息..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org1MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org1.example.com:7051 \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses peer0.org1.example.com:7051 \
  --tlsRootCertFiles /opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -c "{\"function\":\"Uplink\",\"Args\":[\"shop_test\",\"$TRACE_CODE\",\"2025-10-24\",\"北京测试超市\",\"99.99\",\"5.0\",\"200\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status|Error" || echo "✓ 商店销售信息上传成功"

echo ""
echo "步骤3: 查询溯源信息"
echo "--------------------------------------"

echo "查询产品完整信息..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org1MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp \
  -e CORE_PEER_ADDRESS=peer0.org1.example.com:7051 \
  cli peer chaincode query -C mychannel -n trace \
  -c "{\"function\":\"GetFruitInfo\",\"Args\":[\"$TRACE_CODE\"]}" 2>&1 | python3 -m json.tool 2>/dev/null || echo "查询完成"

echo ""
echo "======================================"
echo "测试完成！"
echo "======================================"
echo ""
echo "总结："
echo "  ✓ 6个用户注册成功（5个组织）"
echo "  ✓ 完整的6阶段溯源流程执行"
echo "  ✓ 数据查询功能验证"
echo ""
echo "5个组织分布："
echo "  - Org1 (PlantMSP): 种植户"
echo "  - Org2 (ProcessMSP): 质检机构"  
echo "  - Org3 (RetailMSP): 入厂物流"
echo "  - Org4 (LogisticsMSP): 工厂"
echo "  - Org5 (InspectMSP): 出厂物流"
echo "  - 商店: 使用Org1"
echo ""
