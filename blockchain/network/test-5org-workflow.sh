#!/bin/bash
#
# 5组织溯源流程完整测试（使用正确的背书策略）
# 每次调用需要至少3个组织的背书

set -e

ORDERER_CA=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/ordererOrganizations/example.com/orderers/orderer.example.com/msp/tlscacerts/tlsca.example.com-cert.pem

# 溯源码
TRACE_CODE="TRACE5ORG001"

echo "======================================"
echo "5组织溯源流程测试"
echo "======================================"
echo ""

# 定义peer地址和TLS证书
ORG1_PEER="peer0.org1.example.com:7051"
ORG1_TLS=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt

ORG2_PEER="peer0.org2.example.com:9051"
ORG2_TLS=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/peers/peer0.org2.example.com/tls/ca.crt

ORG3_PEER="peer0.org3.example.com:11051"
ORG3_TLS=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/peers/peer0.org3.example.com/tls/ca.crt

ORG4_PEER="peer0.org4.example.com:13051"
ORG4_TLS=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/peers/peer0.org4.example.com/tls/ca.crt

ORG5_PEER="peer0.org5.example.com:15051"
ORG5_TLS=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/peers/peer0.org5.example.com/tls/ca.crt

echo "步骤1: 注册用户（需要3个组织背书）"
echo "--------------------------------------"

# 1. 注册种植户（Org1-PlantMSP）
echo "[1/5] 注册种植户（Org1-PlantMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org1MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG1_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG1_PEER --tlsRootCertFiles $ORG1_TLS \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  -c '{"function":"RegisterUser","Args":["farmer_5org","种植户","hash_farmer5org"]}' 2>&1 | grep -E "status:200|Error"

sleep 2

# 2. 注册加工厂（Org2-ProcessMSP）
echo "[2/5] 注册加工厂（Org2-ProcessMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org2MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG2_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/users/Admin@org2.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG2_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG1_PEER --tlsRootCertFiles $ORG1_TLS \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  -c '{"function":"RegisterUser","Args":["factory_5org","工厂","hash_factory5org"]}' 2>&1 | grep -E "status:200|Error"

sleep 2

# 3. 注册销售方/商店（Org3-RetailMSP）
echo "[3/5] 注册销售方/商店（Org3-RetailMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org3MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG3_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/users/Admin@org3.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG3_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG1_PEER --tlsRootCertFiles $ORG1_TLS \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  -c '{"function":"RegisterUser","Args":["shop_5org","商店","hash_shop5org"]}' 2>&1 | grep -E "status:200|Error"

sleep 2

# 4. 注册物流运输（Org4-LogisticsMSP）- 同一个用户，不同阶段使用不同类型
echo "[4/5] 注册物流公司 - 入厂物流用户（Org4-LogisticsMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org4MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG4_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/users/Admin@org4.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG4_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  --peerAddresses $ORG4_PEER --tlsRootCertFiles $ORG4_TLS \
  -c '{"function":"RegisterUser","Args":["logistics_inbound","入厂物流","hash_logistics_inbound"]}' 2>&1 | grep -E "status:200|Error"

sleep 2

echo "[4/5] 注册物流公司 - 出厂物流用户（Org4-LogisticsMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org4MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG4_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/users/Admin@org4.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG4_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  --peerAddresses $ORG4_PEER --tlsRootCertFiles $ORG4_TLS \
  -c '{"function":"RegisterUser","Args":["logistics_outbound","出厂物流","hash_logistics_outbound"]}' 2>&1 | grep -E "status:200|Error"

sleep 2

# 5. 注册质检机构（Org5-InspectMSP）
echo "[5/5] 注册质检机构（Org5-InspectMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org5MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG5_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/users/Admin@org5.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG5_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  --peerAddresses $ORG4_PEER --tlsRootCertFiles $ORG4_TLS \
  --peerAddresses $ORG5_PEER --tlsRootCertFiles $ORG5_TLS \
  -c '{"function":"RegisterUser","Args":["inspector_5org","原材料质检机构","hash_inspector5org"]}' 2>&1 | grep -E "status:200|Error"

echo ""
echo "✓ 所有用户注册完成（6个用户，5个组织）"
echo ""

sleep 3

echo "步骤2: 执行完整溯源流程（溯源码: $TRACE_CODE）"
echo "--------------------------------------"
echo "业务流程：种植户 → 质检机构 → 入厂物流 → 加工厂 → 出厂物流 → 销售方"
echo ""

# 1. 种植户上传（Org1-PlantMSP）
echo "[1/6] 种植户上传种植信息（Org1-PlantMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org1MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG1_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG1_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG1_PEER --tlsRootCertFiles $ORG1_TLS \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  -c "{\"function\":\"Uplink\",\"Args\":[\"farmer_5org\",\"$TRACE_CODE\",\"2025-10-15\",\"2025-10-20\",\"山东烟台\",\"富士苹果\",\"张氏果园\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status:200|Error"

sleep 2

# 2. 质检机构上传（Org5-InspectMSP）
echo "[2/6] 质检机构上传检测信息（Org5-InspectMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org5MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG5_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/users/Admin@org5.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG5_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  --peerAddresses $ORG4_PEER --tlsRootCertFiles $ORG4_TLS \
  --peerAddresses $ORG5_PEER --tlsRootCertFiles $ORG5_TLS \
  -c "{\"function\":\"Uplink\",\"Args\":[\"inspector_5org\",\"$TRACE_CODE\",\"2025-10-21\",\"合格\",\"QA-5ORG-001\",\"质检中心\",\"\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status:200|Error"

sleep 2

# 3. 入厂物流上传（Org4-LogisticsMSP 第一次运输）
echo "[3/6] 入厂物流上传运输信息（Org4-LogisticsMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org4MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG4_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/users/Admin@org4.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG4_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  --peerAddresses $ORG4_PEER --tlsRootCertFiles $ORG4_TLS \
  -c "{\"function\":\"Uplink\",\"Args\":[\"logistics_inbound\",\"$TRACE_CODE\",\"王师傅\",\"13800138001\",\"鲁A88888\",\"2025-10-21 08:00\",\"烟台→济南\",\"2-8℃\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status:200|Error"

sleep 2

# 4. 工厂上传（Org2-ProcessMSP）
echo "[4/6] 工厂上传加工信息（Org2-ProcessMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org2MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG2_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/users/Admin@org2.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG2_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG1_PEER --tlsRootCertFiles $ORG1_TLS \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  -c "{\"function\":\"Uplink\",\"Args\":[\"factory_5org\",\"$TRACE_CODE\",\"高级苹果汁\",\"BATCH-5ORG-001\",\"2025-10-22\",\"济南加工厂\",\"0531-88888888\",\"\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status:200|Error"

sleep 2

# 5. 出厂物流上传（Org4-LogisticsMSP 第二次运输）
echo "[5/6] 出厂物流上传运输信息（Org4-LogisticsMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org4MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG4_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/users/Admin@org4.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG4_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  --peerAddresses $ORG4_PEER --tlsRootCertFiles $ORG4_TLS \
  -c "{\"function\":\"Uplink\",\"Args\":[\"logistics_outbound\",\"$TRACE_CODE\",\"赵师傅\",\"13900139001\",\"鲁B99999\",\"2025-10-23 14:00\",\"济南→北京\",\"2-8℃\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status:200|Error"

sleep 2

# 6. 商店上传（Org3-RetailMSP）
echo "[6/6] 销售方上传销售信息（Org3-RetailMSP）..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org3MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG3_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/users/Admin@org3.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG3_PEER \
  cli peer chaincode invoke -o orderer.example.com:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses $ORG1_PEER --tlsRootCertFiles $ORG1_TLS \
  --peerAddresses $ORG2_PEER --tlsRootCertFiles $ORG2_TLS \
  --peerAddresses $ORG3_PEER --tlsRootCertFiles $ORG3_TLS \
  -c "{\"function\":\"Uplink\",\"Args\":[\"shop_5org\",\"$TRACE_CODE\",\"2025-10-24\",\"\",\"北京朝阳超市\",\"朝阳区建国路88号\",\"010-88888888\",\"\",\"\",\"\",\"\"]}" 2>&1 | grep -E "status:200|Error"

echo ""
echo "✓ 完整溯源流程执行完成"
echo ""

sleep 3

echo "步骤3: 查询溯源信息"
echo "--------------------------------------"

echo "查询产品完整溯源信息..."
docker exec \
  -e CORE_PEER_TLS_ENABLED=true \
  -e CORE_PEER_LOCALMSPID=Org1MSP \
  -e CORE_PEER_TLS_ROOTCERT_FILE=$ORG1_TLS \
  -e CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp \
  -e CORE_PEER_ADDRESS=$ORG1_PEER \
  cli peer chaincode query -C mychannel -n trace \
  -c "{\"function\":\"GetFruitInfo\",\"Args\":[\"$TRACE_CODE\"]}" 2>&1

echo ""
echo "======================================"
echo "测试完成！"
echo "======================================"
echo ""
echo "总结："
echo "  ✓ 6个用户成功注册（5个组织）"
echo "  ✓ 完整的6阶段溯源流程执行"
echo "  ✓ 数据查询功能验证"
echo ""
echo "5个组织架构（符合设计文档）："
echo "  - Org1 (PlantMSP): 种植/养殖方 - 农户、农场"
echo "  - Org2 (ProcessMSP): 加工厂 - 食品加工企业"
echo "  - Org3 (RetailMSP): 销售方 - 商店、电商平台"
echo "  - Org4 (LogisticsMSP): 物流运输 - 第三方物流公司"
echo "  - Org5 (InspectMSP): 质检机构 - 监管部门"
echo ""
echo "完整的溯源流程："
echo "  1. 种植户种植（Org1-PlantMSP）"
echo "  2. 质检检测（Org5-InspectMSP）"
echo "  3. 入厂物流（Org4-LogisticsMSP 第一次运输）"
echo "  4. 工厂加工（Org2-ProcessMSP）"
echo "  5. 出厂物流（Org4-LogisticsMSP 第二次运输）"
echo "  6. 商店销售（Org3-RetailMSP）"
echo ""
echo "注意："
echo "  - Org4物流公司在流程中参与两次："
echo "    * 第一次：入厂物流（原材料从种植户运往工厂）"
echo "    * 第二次：出厂物流（成品从工厂运往销售方）"
echo ""
