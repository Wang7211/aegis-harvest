#!/bin/bash

# 测试5组织区块链溯源业务流程
# 业务流程: 种植户 → 质检机构 → 入厂物流 → 工厂 → 出厂物流 → 商店

echo "=========================================="
echo "开始测试5组织区块链溯源业务流程"
echo "=========================================="

# 设置环境变量
export PATH=${PWD}/../bin:$PATH
export FABRIC_CFG_PATH=$PWD/../config/
export CORE_PEER_TLS_ENABLED=true
export ORDERER_CA=${PWD}/organizations/ordererOrganizations/example.com/tlsca/tlsca.example.com-cert.pem

# 函数: 设置组织环境变量
setGlobals() {
  local ORG=$1
  if [ $ORG -eq 1 ]; then
    export CORE_PEER_LOCALMSPID="Org1MSP"
    export CORE_PEER_TLS_ROOTCERT_FILE=${PWD}/organizations/peerOrganizations/org1.example.com/tlsca/tlsca.org1.example.com-cert.pem
    export CORE_PEER_MSPCONFIGPATH=${PWD}/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp
    export CORE_PEER_ADDRESS=localhost:7051
  elif [ $ORG -eq 2 ]; then
    export CORE_PEER_LOCALMSPID="Org2MSP"
    export CORE_PEER_TLS_ROOTCERT_FILE=${PWD}/organizations/peerOrganizations/org2.example.com/tlsca/tlsca.org2.example.com-cert.pem
    export CORE_PEER_MSPCONFIGPATH=${PWD}/organizations/peerOrganizations/org2.example.com/users/Admin@org2.example.com/msp
    export CORE_PEER_ADDRESS=localhost:9051
  elif [ $ORG -eq 3 ]; then
    export CORE_PEER_LOCALMSPID="Org3MSP"
    export CORE_PEER_TLS_ROOTCERT_FILE=${PWD}/organizations/peerOrganizations/org3.example.com/tlsca/tlsca.org3.example.com-cert.pem
    export CORE_PEER_MSPCONFIGPATH=${PWD}/organizations/peerOrganizations/org3.example.com/users/Admin@org3.example.com/msp
    export CORE_PEER_ADDRESS=localhost:11051
  elif [ $ORG -eq 4 ]; then
    export CORE_PEER_LOCALMSPID="Org4MSP"
    export CORE_PEER_TLS_ROOTCERT_FILE=${PWD}/organizations/peerOrganizations/org4.example.com/tlsca/tlsca.org4.example.com-cert.pem
    export CORE_PEER_MSPCONFIGPATH=${PWD}/organizations/peerOrganizations/org4.example.com/users/Admin@org4.example.com/msp
    export CORE_PEER_ADDRESS=localhost:13051
  elif [ $ORG -eq 5 ]; then
    export CORE_PEER_LOCALMSPID="Org5MSP"
    export CORE_PEER_TLS_ROOTCERT_FILE=${PWD}/organizations/peerOrganizations/org5.example.com/tlsca/tlsca.org5.example.com-cert.pem
    export CORE_PEER_MSPCONFIGPATH=${PWD}/organizations/peerOrganizations/org5.example.com/users/Admin@org5.example.com/msp
    export CORE_PEER_ADDRESS=localhost:15051
  fi
}

# 步骤1: 种植户(Org1)上链
echo ""
echo "步骤1: 种植户(PlantMSP/Org1)上传种植信息"
echo "------------------------------------------"
setGlobals 1
peer chaincode invoke -o localhost:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses localhost:7051 --tlsRootCertFiles ${PWD}/organizations/peerOrganizations/org1.example.com/tlsca/tlsca.org1.example.com-cert.pem \
  -c '{"function":"Uplink","Args":["APPLE001","种植户","张三农场","2024-01-15","富士苹果","陕西洛川","有机种植","批次20240115001",""]}'

sleep 3

# 步骤2: 质检机构(Org5)质检
echo ""
echo "步骤2: 质检机构(InspectMSP/Org5)上传原材料质检信息"
echo "------------------------------------------"
setGlobals 5
peer chaincode invoke -o localhost:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses localhost:15051 --tlsRootCertFiles ${PWD}/organizations/peerOrganizations/org5.example.com/tlsca/tlsca.org5.example.com-cert.pem \
  -c '{"function":"Uplink","Args":["APPLE001","原材料质检机构","国家质检中心","2024-01-16","合格","农药残留检测合格","糖度18%","无重金属","质检报告QC20240116001"]}'

sleep 3

# 步骤3: 入厂物流(Org4)运输到工厂
echo ""
echo "步骤3: 入厂物流(LogisticsMSP/Org4)上传入厂物流信息"
echo "------------------------------------------"
setGlobals 4
peer chaincode invoke -o localhost:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses localhost:13051 --tlsRootCertFiles ${PWD}/organizations/peerOrganizations/org4.example.com/tlsca/tlsca.org4.example.com-cert.pem \
  -c '{"function":"Uplink","Args":["APPLE001","入厂物流","顺丰冷链","2024-01-17","张三农场","果汁加工厂","冷链运输","陕AE1234","李四"]}'

sleep 3

# 步骤4: 工厂(Org2)加工
echo ""
echo "步骤4: 工厂(ProcessMSP/Org2)上传加工信息"
echo "------------------------------------------"
setGlobals 2
peer chaincode invoke -o localhost:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses localhost:9051 --tlsRootCertFiles ${PWD}/organizations/peerOrganizations/org2.example.com/tlsca/tlsca.org2.example.com-cert.pem \
  -c '{"function":"Uplink","Args":["APPLE001","工厂","果汁加工厂","2024-01-18","苹果浓缩汁","低温榨汁","巴氏杀菌","生产批号PRO20240118001",""]}'

sleep 3

# 步骤5: 出厂物流(Org4)运输到商店
echo ""
echo "步骤5: 出厂物流(LogisticsMSP/Org4)上传出厂物流信息"
echo "------------------------------------------"
setGlobals 4
peer chaincode invoke -o localhost:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses localhost:13051 --tlsRootCertFiles ${PWD}/organizations/peerOrganizations/org4.example.com/tlsca/tlsca.org4.example.com-cert.pem \
  -c '{"function":"Uplink","Args":["APPLE001","出厂物流","京东物流","2024-01-19","果汁加工厂","沃尔玛超市","常温运输","京B56789","王五"]}'

sleep 3

# 步骤6: 商店(Org3)上架销售
echo ""
echo "步骤6: 商店(RetailMSP/Org3)上传销售信息"
echo "------------------------------------------"
setGlobals 3
peer chaincode invoke -o localhost:7050 \
  --ordererTLSHostnameOverride orderer.example.com \
  --tls --cafile $ORDERER_CA \
  -C mychannel -n trace \
  --peerAddresses localhost:11051 --tlsRootCertFiles ${PWD}/organizations/peerOrganizations/org3.example.com/tlsca/tlsca.org3.example.com-cert.pem \
  -c '{"function":"Uplink","Args":["APPLE001","商店","沃尔玛超市","2024-01-20","进口水果区","冷藏陈列","保质期12个月","销售价格29.9元/瓶",""]}'

sleep 3

# 查询完整溯源信息
echo ""
echo "=========================================="
echo "查询完整溯源信息"
echo "=========================================="
setGlobals 1
peer chaincode query -C mychannel -n trace -c '{"function":"Query","Args":["APPLE001"]}' | jq '.'

echo ""
echo "=========================================="
echo "测试完成!"
echo "=========================================="
