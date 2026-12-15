# 🔗 区块链浏览器功能实现说明

## 📋 概述

本系统内置了区块链浏览器功能，可以实时查看区块链网络状态、区块信息和交易详情。

---

## ✨ 功能特性

| 功能 | 说明 |
|-----|------|
| 📊 **统计信息** | 实时显示区块高度、交易数、组织数等关键指标 |
| 🔍 **搜索功能** | 支持按区块号、交易ID、溯源码搜索 |
| 📦 **区块列表** | 展示最近区块的详细信息 |
| 📄 **区块详情** | 查看区块内的完整交易信息 |
| 🔄 **自动刷新** | 每30秒自动更新数据 |

---

## 🏗️ 技术实现

### 后端 API

| 接口 | 方法 | 说明 |
|-----|------|-----|
| `/blockchain/info` | GET | 获取区块链基本信息 |
| `/blockchain/block` | GET | 获取指定区块详情 |
| `/blockchain/blocks/recent` | GET | 获取最近N个区块 |
| `/blockchain/transaction` | GET | 获取交易详情 |
| `/blockchain/stats` | GET | 获取统计信息 |

### 相关文件

```
application/
├── backend/
│   ├── controller/
│   │   └── blockchain.go      # 区块链浏览器控制器
│   └── router/
│       └── router.go          # 路由配置
└── web/
    ├── src/
    │   ├── api/
    │   │   └── blockchain.js  # API 封装
    │   └── views/
    │       └── blockchain/
    │           ├── index.vue      # 主页面
    │           ├── explorer.vue   # 独立浏览器页面
    │           └── redirect.vue   # 跳转组件
    └── router/
        └── index.js           # 路由配置
```

### 链码函数

智能合约中新增的查询函数：

```go
GetBlockchainInfo()        // 获取区块链基本信息
GetBlockByNumber(blockNum) // 根据区块号获取区块
GetRecentBlocks(limit)     // 获取最近N个区块
GetTransactionByID(txId)   // 根据交易ID获取交易
GetBlockchainStats()       // 获取统计信息
```

> 💡 这些函数使用 Fabric 的 QSCC（查询系统链码）来获取区块链数据。

---

## 🚀 使用方式

### 访问方式

1. **侧边栏入口**：点击"区块链浏览器"菜单项
2. **独立页面**：访问 `http://服务器IP:9528/#/blockchain-explorer`

### 搜索功能

- **区块号搜索**：输入数字，如 `10`
- **交易ID搜索**：输入完整的交易哈希值
- **溯源码搜索**：输入产品溯源码

---

## 📝 数据流程

```
用户操作 → 前端页面 → API调用 → 后端Controller → 链码查询 → QSCC → Fabric账本 → 返回数据
```

---

## ⚠️ 注意事项

1. **QSCC 权限**：确保链码有权限调用 QSCC 系统链码
2. **性能考虑**：大量区块数据查询可能影响性能，建议实现分页
3. **虚拟机问题**：虚拟机环境下浏览器可能无法访问，可尝试重启容器

---

## 🔧 故障排除

### 浏览器无法访问

```bash
# 重启区块链浏览器容器
docker restart explorer.mynetwork.com
```

### 数据不更新

1. 检查后端服务是否正常运行
2. 检查区块链网络状态
3. 查看浏览器控制台错误信息
