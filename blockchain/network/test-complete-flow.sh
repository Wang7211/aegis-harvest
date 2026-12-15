#!/bin/bash
#
# 测试完整的5组织溯源流程
# 流程: 种植户 -> 质检 -> 入厂物流 -> 工厂 -> 出厂物流 -> 商店

set -e

CHANNEL_NAME="mychannel"
CC_NAME="trace"
ORDERER_CA=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/ordererOrganizations/example.com/orderers/orderer.example.com/msp/tlscacerts/tlsca.example.com-cert.pem

# 颜色输出
GREEN='\033[0;32m'
BLUE='\033[0;34m'
RED='\033[0;31m'
NC='\033[0m' # No Color

function print_step() {
    echo -e "${BLUE}========================================${NC}"
    echo -e "${BLUE}$1${NC}"
    echo -e "${BLUE}========================================${NC}"
}

function print_success() {
    echo -e "${GREEN}✓ $1${NC}"
}

function print_error() {
    echo -e "${RED}✗ $1${NC}"
}

# 设置peer环境变量
setGlobals() {
    local ORG=$1
    
    if [ $ORG -eq 1 ]; then
        export CORE_PEER_LOCALMSPID="Org1MSP"
        export CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt
        export CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp
        export CORE_PEER_ADDRESS=peer0.org1.example.com:7051
    elif [ $ORG -eq 2 ]; then
        export CORE_PEER_LOCALMSPID="Org2MSP"
        export CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/peers/peer0.org2.example.com/tls/ca.crt
        export CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org2.example.com/users/Admin@org2.example.com/msp
        export CORE_PEER_ADDRESS=peer0.org2.example.com:9051
    elif [ $ORG -eq 3 ]; then
        export CORE_PEER_LOCALMSPID="Org3MSP"
        export CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/peers/peer0.org3.example.com/tls/ca.crt
        export CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org3.example.com/users/Admin@org3.example.com/msp
        export CORE_PEER_ADDRESS=peer0.org3.example.com:11051
    elif [ $ORG -eq 4 ]; then
        export CORE_PEER_LOCALMSPID="Org4MSP"
        export CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/peers/peer0.org4.example.com/tls/ca.crt
        export CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org4.example.com/users/Admin@org4.example.com/msp
        export CORE_PEER_ADDRESS=peer0.org4.example.com:13051
    elif [ $ORG -eq 5 ]; then
        export CORE_PEER_LOCALMSPID="Org5MSP"
        export CORE_PEER_TLS_ROOTCERT_FILE=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/peers/peer0.org5.example.com/tls/ca.crt
        export CORE_PEER_MSPCONFIGPATH=/opt/gopath/src/github.com/hyperledger/fabric/peer/organizations/peerOrganizations/org5.example.com/users/Admin@org5.example.com/msp
        export CORE_PEER_ADDRESS=peer0.org5.example.com:15051
    fi
}

# 执行链码调用
chaincodeInvoke() {
    setGlobals $1
    shift
    
    peer chaincode invoke -o orderer.example.com:7050 \
        --ordererTLSHostnameOverride orderer.example.com \
        --tls --cafile $ORDERER_CA \
        -C $CHANNEL_NAME -n $CC_NAME \
        --peerAddresses $CORE_PEER_ADDRESS --tlsRootCertFiles $CORE_PEER_TLS_ROOTCERT_FILE \
        "$@" 2>&1
}

# 查询链码
chaincodeQuery() {
    setGlobals $1
    shift
    
    peer chaincode query -C $CHANNEL_NAME -n $CC_NAME "$@" 2>&1
}

echo ""
print_step "步骤1: 注册各组织用户"
echo ""

# Org1 - 种植户
print_step "1.1 注册种植户（PlantMSP/Org1）"
chaincodeInvoke 1 -c '{"function":"RegisterUser","Args":["farmer001","种植户","hash_farmer001"]}'
print_success "种植户 farmer001 注册成功"

# Org2 - 质检机构
print_step "1.2 注册质检机构（ProcessMSP/Org2）"
chaincodeInvoke 2 -c '{"function":"RegisterUser","Args":["qa001","原材料质检机构","hash_qa001"]}'
print_success "质检机构 qa001 注册成功"

# Org3 - 入厂物流
print_step "1.3 注册入厂物流（RetailMSP/Org3）"
chaincodeInvoke 3 -c '{"function":"RegisterUser","Args":["inbound001","入厂物流","hash_inbound001"]}'
print_success "入厂物流 inbound001 注册成功"

# Org4 - 工厂
print_step "1.4 注册工厂（LogisticsMSP/Org4）"
chaincodeInvoke 4 -c '{"function":"RegisterUser","Args":["factory001","工厂","hash_factory001"]}'
print_success "工厂 factory001 注册成功"

# Org5 - 出厂物流
print_step "1.5 注册出厂物流（InspectMSP/Org5）"
chaincodeInvoke 5 -c '{"function":"RegisterUser","Args":["outbound001","出厂物流","hash_outbound001"]}'
print_success "出厂物流 outbound001 注册成功"

# 商店（可以用任意组织，这里用Org1）
print_step "1.6 注册商店（Org1）"
chaincodeInvoke 1 -c '{"function":"RegisterUser","Args":["shop001","商店","hash_shop001"]}'
print_success "商店 shop001 注册成功"

echo ""
print_step "步骤2: 开始溯源流程 - 溯源码: TRACE20251022001"
echo ""

# 2.1 种植户上传信息
print_step "2.1 种植户上传种植信息（Org1）"
chaincodeInvoke 1 -c '{"function":"Uplink","Args":["farmer001","TRACE20251022001","2025-10-15","2025-10-20","山东烟台","富士苹果","张三果园","","",""]}'
print_success "种植信息上传成功"

# 2.2 质检机构上传检测信息
print_step "2.2 质检机构上传检测信息（Org2）"
chaincodeInvoke 2 -c '{"function":"Uplink","Args":["qa001","TRACE20251022001","2025-10-21","合格","QA-20251021-001","李四","","","",""]}'
print_success "质检信息上传成功"

# 2.3 入厂物流上传信息
print_step "2.3 入厂物流上传物流信息（Org3）"
chaincodeInvoke 3 -c '{"function":"Uplink","Args":["inbound001","TRACE20251022001","2025-10-21 08:00","2025-10-22 10:00","烟台->济南","鲁A12345","王五物流","","",""]}'
print_success "入厂物流信息上传成功"

# 2.4 工厂上传加工信息
print_step "2.4 工厂上传加工信息（Org4）"
chaincodeInvoke 4 -c '{"function":"Uplink","Args":["factory001","TRACE20251022001","2025-10-22","2025-10-23","济南加工厂","苹果汁","BATCH-20251022-001","","",""]}'
print_success "工厂加工信息上传成功"

# 2.5 出厂物流上传信息
print_step "2.5 出厂物流上传物流信息（Org5）"
chaincodeInvoke 5 -c '{"function":"Uplink","Args":["outbound001","TRACE20251022001","2025-10-23 14:00","2025-10-24 09:00","济南->北京","鲁B67890","赵六物流","","",""]}'
print_success "出厂物流信息上传成功"

# 2.6 商店上传销售信息
print_step "2.6 商店上传销售信息（Org1）"
chaincodeInvoke 1 -c '{"function":"Uplink","Args":["shop001","TRACE20251022001","2025-10-24","北京朝阳区超市","89.99","5.0","100","","",""]}'
print_success "商店销售信息上传成功"

echo ""
print_step "步骤3: 查询溯源信息"
echo ""

# 3.1 查询产品完整信息
print_step "3.1 查询产品完整溯源信息"
result=$(chaincodeQuery 1 -c '{"function":"GetFruitInfo","Args":["TRACE20251022001"]}')
echo "$result" | python3 -m json.tool 2>/dev/null || echo "$result"
print_success "产品信息查询成功"

# 3.2 查询用户信息
echo ""
print_step "3.2 查询用户信息示例"
user_info=$(chaincodeQuery 1 -c '{"function":"GetUserInfo","Args":["farmer001"]}')
echo "种植户信息:"
echo "$user_info" | python3 -m json.tool 2>/dev/null || echo "$user_info"

# 3.3 查询历史记录
echo ""
print_step "3.3 查询产品变更历史"
history=$(chaincodeQuery 1 -c '{"function":"GetFruitHistory","Args":["TRACE20251022001"]}')
echo "$history" | python3 -m json.tool 2>/dev/null || echo "$history"
print_success "历史记录查询成功"

echo ""
print_step "测试完成！"
echo ""
echo "=========================================="
echo "总结："
echo "✓ 6个用户注册成功"
echo "✓ 完整的6阶段溯源流程执行成功"
echo "  1. 种植户（Org1-PlantMSP）"
echo "  2. 质检机构（Org2-ProcessMSP）"
echo "  3. 入厂物流（Org3-RetailMSP）"
echo "  4. 工厂（Org4-LogisticsMSP）"
echo "  5. 出厂物流（Org5-InspectMSP）"
echo "  6. 商店（Org1）"
echo "✓ 数据查询功能正常"
echo "=========================================="
echo ""
