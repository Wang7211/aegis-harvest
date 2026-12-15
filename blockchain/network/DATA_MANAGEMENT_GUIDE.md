# 📊 数据管理指南

## 📋 概述

本系统包含三类数据，可以灵活控制清理策略：

| 数据类型 | 存储位置 | 控制参数 |
|---------|---------|---------|
| **MySQL 数据库** | fabrictrace-mysql 容器 | `-cleandb` |
| **区块链 Ledger** | peer/orderer volumes | `-keepledger` |
| **证书配置** | organizations 目录 | 总是清理 |

---

## 🎯 常用场景

### 场景1：完全重置（推荐 ⭐）

```bash
./network.sh down -cleandb
./network.sh upWithCC
```

**效果**：
- ✅ 清理区块链 Ledger
- ✅ 清理 MySQL 数据库  
- ✅ 清理所有证书

**适用**：开发测试、完全重置、保证数据一致性

---

### 场景2：保留数据库，重置区块链（默认）

```bash
./network.sh down
./network.sh upWithCC
```

**效果**：
- ✅ 清理区块链 Ledger
- ❌ **保留** MySQL 数据库
- ✅ 清理所有证书

**适用**：
- 保留用户注册信息
- 重置区块链数据
- ⚠️ 用户需要重新在链上注册

---

### 场景3：只重启网络（保留所有数据）

```bash
./network.sh down -keepledger
./network.sh upWithCC
```

**效果**：
- ❌ **保留** 区块链 Ledger
- ❌ **保留** MySQL 数据库
- ✅ 清理证书（会重新生成）

> ⚠️ **警告**：新证书与旧 Ledger 不匹配，可能导致无法访问区块链

---

## 📊 参数速查表

| 命令 | 数据库 | Ledger | 证书 | 推荐度 |
|-----|-------|--------|------|-------|
| `down` | ✅ 保留 | ❌ 清理 | ❌ 清理 | ⚠️ |
| `down -cleandb` | ❌ 清理 | ❌ 清理 | ❌ 清理 | ⭐⭐⭐ |
| `down -keepledger` | ✅ 保留 | ✅ 保留 | ❌ 清理 | ❌ |
| `down -cleandb -keepledger` | ❌ 清理 | ✅ 保留 | ❌ 清理 | ❌ |

---

## 💡 最佳实践

### 开发环境

```bash
# 每次开发前完全重置
./network.sh down -cleandb
./network.sh upWithCC
```

### 生产环境

```bash
# 不要使用 down 命令
# 使用 docker restart 重启容器
docker restart $(docker ps -q --filter "label=service=hyperledger-fabric")
```

### 数据备份

```bash
# 备份数据库
docker exec fabrictrace-mysql mysqldump -uroot -p123456 fabrictrace > backup.sql

# 恢复数据库
docker exec -i fabrictrace-mysql mysql -uroot -p123456 fabrictrace < backup.sql
```

---

## ⚠️ 注意事项

### 关于 `-keepledger` 的限制

当前系统使用 **cryptogen** 生成证书：
- ✅ 优点：简单快速
- ❌ 缺点：每次生成的证书都不同

**问题**：保留 Ledger 但重新生成证书，新证书无法访问旧 Ledger

**建议**：开发阶段使用 `down -cleandb` 完全重置

### 数据一致性原则

- ✅ **推荐**：都清理 (`down -cleandb`)
- ⚠️ **谨慎**：只保留数据库 (`down`) - 需要重新注册链上身份
- ❌ **避免**：只保留 Ledger (`down -keepledger`) - 证书不匹配
