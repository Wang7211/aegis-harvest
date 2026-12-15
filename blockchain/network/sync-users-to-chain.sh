#!/bin/bash
#
# 自动同步数据库用户到区块链
# 在区块链网络启动后，读取MySQL数据库中的所有用户信息，并注册到链上
#

set -e

# 颜色定义
C_RESET='\033[0m'
C_RED='\033[0;31m'
C_GREEN='\033[0;32m'
C_BLUE='\033[0;34m'
C_YELLOW='\033[1;33m'

# 打印函数
println() {
  echo -e "$1"
}

errorln() {
  println "${C_RED}ERROR: $1${C_RESET}"
}

successln() {
  println "${C_GREEN}$1${C_RESET}"
}

infoln() {
  println "${C_BLUE}$1${C_RESET}"
}

warnln() {
  println "${C_YELLOW}$1${C_RESET}"
}

# 数据库配置（从应用配置文件读取）
DB_HOST="localhost"
DB_PORT="3307"
DB_USER="root"
DB_PASSWORD="123456"
DB_NAME="fabrictrace"

# 区块链配置
CHANNEL_NAME="mychannel"
CHAINCODE_NAME="trace"

# 设置环境变量
export PATH=${PWD}/bin:$PATH
export FABRIC_CFG_PATH=$PWD/config/

# 导入环境变量脚本
. scripts/envVar.sh

# 检查MySQL数据库连接
checkDatabase() {
  infoln "检查MySQL数据库连接..."
  
  if ! command -v mysql &> /dev/null; then
    errorln "MySQL客户端未安装，请先安装MySQL客户端"
    exit 1
  fi
  
  if mysql -h${DB_HOST} -P${DB_PORT} -u${DB_USER} -p${DB_PASSWORD} -e "USE ${DB_NAME};" 2>/dev/null; then
    successln "数据库连接成功"
    return 0
  else
    errorln "无法连接到数据库 ${DB_NAME}"
    return 1
  fi
}

# 检查区块链网络
checkNetwork() {
  infoln "检查区块链网络状态..."
  
  # 检查peer容器是否运行
  if ! docker ps | grep -q "peer0.org1.example.com"; then
    errorln "区块链网络未启动，请先运行: ./network.sh up"
    exit 1
  fi
  
  # 检查chaincode是否已部署
  setGlobals 1 0
  if peer lifecycle chaincode querycommitted --channelID ${CHANNEL_NAME} --name ${CHAINCODE_NAME} &>/dev/null; then
    successln "区块链网络正常运行"
    return 0
  else
    errorln "Chaincode ${CHAINCODE_NAME} 未部署，请先部署chaincode"
    exit 1
  fi
}

# 查询链上是否已存在该用户
queryUserOnChain() {
  local userId=$1
  setGlobals 1 0
  
  # 查询用户
  local result=$(peer chaincode query -C ${CHANNEL_NAME} -n ${CHAINCODE_NAME} \
    -c "{\"function\":\"QueryUser\",\"Args\":[\"${userId}\"]}" 2>/dev/null || echo "")
  
  if [ -n "$result" ] && [ "$result" != "null" ]; then
    return 0  # 用户存在
  else
    return 1  # 用户不存在
  fi
}

# 注册用户到链上
registerUserToChain() {
  local userId=$1
  local userType=$2
  local realInfoHash=$3
  
  infoln "  注册用户到链上: UserID=${userId}, Type=${userType}"
  
  setGlobals 1 0
  
  # 调用RegisterUser
  local txid=$(peer chaincode invoke -o localhost:7050 \
    --ordererTLSHostnameOverride orderer.example.com \
    --tls --cafile "${PWD}/organizations/ordererOrganizations/example.com/orderers/orderer.example.com/msp/tlscacerts/tlsca.example.com-cert.pem" \
    -C ${CHANNEL_NAME} -n ${CHAINCODE_NAME} \
    --peerAddresses localhost:7051 --tlsRootCertFiles "${PWD}/organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com/tls/ca.crt" \
    --peerAddresses localhost:9051 --tlsRootCertFiles "${PWD}/organizations/peerOrganizations/org2.example.com/peers/peer0.org2.example.com/tls/ca.crt" \
    -c "{\"function\":\"RegisterUser\",\"Args\":[\"${userId}\",\"${userType}\",\"${realInfoHash}\"]}" 2>&1 | grep "Chaincode invoke successful" || echo "failed")
  
  if echo "$txid" | grep -q "successful"; then
    successln "  ✓ 用户 ${userId} 注册成功"
    return 0
  else
    errorln "  ✗ 用户 ${userId} 注册失败"
    return 1
  fi
}

# 获取用户类型（根据用户信息推断）
getUserType() {
  local username=$1
  
  # 根据用户名模式推断类型
  # 这里可以根据你的实际业务逻辑调整
  case "$username" in
    *farmer*|*种植*|*农户*)
      echo "种植户"
      ;;
    *quality*|*质检*|*检验*)
      echo "原材料质检机构"
      ;;
    *factory*|*工厂*|*加工*)
      echo "工厂"
      ;;
    *logistics*|*物流*|*运输*)
      echo "物流"
      ;;
    *shop*|*商店*|*零售*)
      echo "商店"
      ;;
    *consumer*|*消费*)
      echo "消费者"
      ;;
    *)
      # 默认为消费者
      echo "消费者"
      ;;
  esac
}

# 同步所有用户
syncUsers() {
  infoln "开始同步数据库用户到区块链..."
  
  # 查询数据库中的所有用户（包括type字段）
  local users=$(mysql -h${DB_HOST} -P${DB_PORT} -u${DB_USER} -p${DB_PASSWORD} -D${DB_NAME} \
    -se "SELECT user_id, username, realInfo, IFNULL(type, '消费者') FROM users;" 2>/dev/null)
  
  if [ -z "$users" ]; then
    warnln "数据库中没有用户数据"
    return 0
  fi
  
  local total=0
  local success=0
  local skipped=0
  local failed=0
  
  # 逐行处理用户（现在包含type字段）
  while IFS=$'\t' read -r userId username realInfoHash userType; do
    total=$((total + 1))
    
    echo ""
    infoln "处理用户 [$total]: $username (ID: $userId)"
    
    # 检查链上是否已存在
    if queryUserOnChain "$userId"; then
      warnln "  用户已存在于链上，跳过"
      skipped=$((skipped + 1))
      continue
    fi
    
    # 使用数据库中的用户类型
    infoln "  用户类型: $userType (来自数据库)"
    
    # 注册到链上
    if registerUserToChain "$userId" "$userType" "$realInfoHash"; then
      success=$((success + 1))
    else
      failed=$((failed + 1))
    fi
    
    # 添加短暂延迟，避免过快提交交易
    sleep 1
  done <<< "$users"
  
  echo ""
  echo "========================================"
  infoln "同步完成！"
  echo "  总用户数: $total"
  echo "  成功注册: $success"
  echo "  已存在(跳过): $skipped"
  echo "  失败: $failed"
  echo "========================================"
}

# 主函数
main() {
  echo ""
  infoln "=========================================="
  infoln "  用户数据同步工具"
  infoln "  从MySQL同步用户到区块链"
  infoln "=========================================="
  echo ""
  
  # 检查数据库
  if ! checkDatabase; then
    exit 1
  fi
  
  # 检查网络
  if ! checkNetwork; then
    exit 1
  fi
  
  # 同步用户
  syncUsers
  
  echo ""
  successln "所有操作完成！"
}

# 执行主函数
main
