#!/bin/bash
#
# 修复所有组织的 MSP 配置，删除 admincerts 文件夹
# cryptogen 生成的证书包含 admincerts，但在 NodeOUs 启用时会导致问题
#

set -e

echo "========================================"
echo "  修复所有组织的 MSP 配置"
echo "========================================"
echo ""

# 定义组织列表
ORGS=("org1" "org2" "org3" "org4" "org5")

# 删除所有组织的 admincerts
for ORG in "${ORGS[@]}"; do
    echo "处理 ${ORG}..."
    
    # 组织级别的 MSP admincerts
    if [ -d "organizations/peerOrganizations/${ORG}.example.com/msp/admincerts" ]; then
        rm -rf "organizations/peerOrganizations/${ORG}.example.com/msp/admincerts"
        echo "  ✓ 已删除 ${ORG} 组织 MSP 的 admincerts"
    fi
    
    # Peer0 的 MSP admincerts
    if [ -d "organizations/peerOrganizations/${ORG}.example.com/peers/peer0.${ORG}.example.com/msp/admincerts" ]; then
        rm -rf "organizations/peerOrganizations/${ORG}.example.com/peers/peer0.${ORG}.example.com/msp/admincerts"
        echo "  ✓ 已删除 peer0.${ORG} 的 admincerts"
    fi
    
    # Peer1 的 MSP admincerts
    if [ -d "organizations/peerOrganizations/${ORG}.example.com/peers/peer1.${ORG}.example.com/msp/admincerts" ]; then
        rm -rf "organizations/peerOrganizations/${ORG}.example.com/peers/peer1.${ORG}.example.com/msp/admincerts"
        echo "  ✓ 已删除 peer1.${ORG} 的 admincerts"
    fi
    
    # Admin 用户的 MSP admincerts
    if [ -d "organizations/peerOrganizations/${ORG}.example.com/users/Admin@${ORG}.example.com/msp/admincerts" ]; then
        rm -rf "organizations/peerOrganizations/${ORG}.example.com/users/Admin@${ORG}.example.com/msp/admincerts"
        echo "  ✓ 已删除 Admin@${ORG} 的 admincerts"
    fi
    
    # User1 用户的 MSP admincerts（如果存在）
    if [ -d "organizations/peerOrganizations/${ORG}.example.com/users/User1@${ORG}.example.com/msp/admincerts" ]; then
        rm -rf "organizations/peerOrganizations/${ORG}.example.com/users/User1@${ORG}.example.com/msp/admincerts"
        echo "  ✓ 已删除 User1@${ORG} 的 admincerts"
    fi
    
    echo ""
done

echo "========================================"
echo "  重启所有 Peer 容器以应用更改"
echo "========================================"
echo ""

# 重启所有 peer 容器
PEER_CONTAINERS=""
for ORG in "${ORGS[@]}"; do
    PEER_CONTAINERS="$PEER_CONTAINERS peer0.${ORG}.example.com peer1.${ORG}.example.com"
done

docker restart $PEER_CONTAINERS

echo ""
echo "等待 Peer 容器完全启动..."
sleep 10

echo ""
echo "========================================"
echo "  验证 Peer 容器状态"
echo "========================================"
echo ""

docker ps --filter "name=peer" --format "table {{.Names}}\t{{.Status}}"

echo ""
echo "✅ MSP 配置修复完成！"
echo ""
