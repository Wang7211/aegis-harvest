> Historical reference only. Current deployment: ../README.md and IMPLEMENTATION.md.

# 🌾 Fabric-Trace 农产品溯源系统

<p align="center">
  <img src="https://truetechlabs-1259203851.cos.ap-shanghai.myqcloud.com/picgo202404151238196.png" alt="系统截图" width="800"/>
</p>

<p align="center">
  <a href="#快速开始">快速开始</a> •
  <a href="#功能特性">功能特性</a> •
  <a href="#系统架构">系统架构</a> •
  <a href="#项目结构">项目结构</a> •
  <a href="#部署指南">部署指南</a> •
  <a href="#常见问题">常见问题</a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Hyperledger%20Fabric-2.5.6-blue" alt="Fabric Version"/>
  <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go" alt="Go Version"/>
  <img src="https://img.shields.io/badge/Vue.js-3.x-4FC08D?logo=vue.js" alt="Vue Version"/>
  <img src="https://img.shields.io/badge/License-Apache%202.0-green" alt="License"/>
</p>

---

## 📖 项目简介

基于 **Hyperledger Fabric V2.5** 的农产品溯源系统，提供从种植、质检、加工、物流到销售的全链路追溯能力。采用区块链技术确保数据不可篡改，支持多角色协作和移动端扫码溯源。

**🌐 演示站点:** [http://t.realcool.top/](http://t.realcool.top/)

---

## ✨ 功能特性

### 核心功能

| 功能模块 | 说明 |
|---------|------|
| 🔐 **多角色权限** | 种植户、质检机构、工厂、物流、商店、消费者六种角色 |
| 📝 **溯源信息录入** | 各环节信息上链，支持图片上传 |
| 🔍 **溯源信息查询** | 扫码或输入溯源码查询完整溯源链 |
| 📱 **移动端支持** | 手机扫码直接查看溯源信息 |
| 🔗 **区块链浏览器** | 实时查看区块、交易和链上数据 |
| 📊 **数据可视化** | 区块链统计信息展示 |

### 技术特点

- ✅ **Fabric V2.5** - 最新稳定版本，性能更优
- ✅ **Fabric Gateway** - 推荐的链码调用方式
- ✅ **多组织架构** - 支持5个组织的联盟链网络
- ✅ **内置压测工具** - tape 压测工具
- ✅ **Docker 一键部署** - 简化部署流程

---

## 🏗️ 系统架构

```
┌─────────────────────────────────────────────────────────────────┐
│                        前端 (Vue 3 + Element Plus)                │
│         溯源信息录入 │ 溯源查询 │ 区块链浏览器 │ 移动端页面        │
└─────────────────────────────────────────────────────────────────┘
                                  │
                                  ▼
┌─────────────────────────────────────────────────────────────────┐
│                        后端 (Go + Gin)                           │
│              用户认证 │ 业务逻辑 │ Fabric Gateway                 │
└─────────────────────────────────────────────────────────────────┘
                                  │
                    ┌─────────────┼─────────────┐
                    ▼             ▼             ▼
              ┌──────────┐  ┌──────────┐  ┌──────────┐
              │  MySQL   │  │  Fabric  │  │ Explorer │
              │ 用户数据  │  │ 区块链    │  │ 浏览器   │
              └──────────┘  └──────────┘  └──────────┘
```

### 区块链网络架构

```
                    ┌─────────────────┐
                    │   Orderer 节点   │
                    └─────────────────┘
                            │
     ┌──────────┬───────────┼───────────┬──────────┐
     ▼          ▼           ▼           ▼          ▼
┌─────────┐┌─────────┐┌─────────┐┌─────────┐┌─────────┐
│  Org1   ││  Org2   ││  Org3   ││  Org4   ││  Org5   │
│ 种植户  ││ 质检机构 ││  工厂   ││  物流   ││  商店   │
└─────────┘└─────────┘└─────────┘└─────────┘└─────────┘
```

---

## 📁 项目结构

```
fabric-trace/
├── application/                    # 应用层
│   ├── backend/                    # Go 后端服务
│   │   ├── controller/             # 控制器
│   │   ├── model/                  # 数据模型
│   │   ├── pkg/                    # 公共包
│   │   ├── router/                 # 路由配置
│   │   └── settings/               # 配置文件
│   └── web/                        # Vue 前端
│       ├── src/
│       │   ├── api/                # API 接口
│       │   ├── views/              # 页面组件
│       │   ├── router/             # 路由配置
│       │   └── store/              # 状态管理
│       └── public/
├── blockchain/                     # 区块链层
│   ├── chaincode/                  # 智能合约
│   │   └── chaincode/
│   │       ├── smartcontract.go    # 合约逻辑
│   │       └── model.go            # 数据结构
│   ├── network/                    # Fabric 网络配置
│   │   ├── compose/                # Docker Compose 文件
│   │   ├── organizations/          # 组织证书
│   │   ├── scripts/                # 网络脚本
│   │   ├── start.sh                # 启动脚本
│   │   └── stop.sh                 # 停止脚本
│   └── tape/                       # 压测工具
└── docs/                           # 文档
```

---

## 🚀 快速开始

### 环境要求

| 软件 | 版本 | 说明 |
|-----|------|-----|
| Ubuntu | 20.04 | 推荐使用腾讯云轻量服务器 |
| Docker | 20.10+ | 容器运行环境 |
| Docker Compose | 1.29+ | 容器编排 |
| Go | 1.27.4 | 后端开发语言 |
| Node.js | 24 LTS | 前端运行环境 |

### Docker 启动

在 Linux 或已启用 Docker Desktop 集成的 WSL 中，从项目根目录执行：

```bash
bash application/start_docker.sh
# 修改应用源码后重新构建：
bash application/start_docker.sh --build
```

访问 **http://localhost:19090**。脚本启动 Fabric 网络、部署链码并启动应用和 MySQL；重复执行会保留现有账本、数据库和上传文件。默认使用 Fabric 2.5.16 镜像，首次启动需要拉取镜像并构建应用。网络目录需已有对应的 Fabric 命令行工具；Windows 下请通过 WSL 执行脚本。

停止应用和数据库（保留数据）：

```bash
bash application/stop_docker.sh
```

真实业务回归检查（会注册测试账号并向当前账本写入两个测试产品）：

```bash
python application/tests/core_business.py --url http://localhost:19090
```

检查覆盖六类账号、图片上传、五阶段录入、前置环节限制、不合格质检限制、溯源查询、历史记录和区块交易查询。

### 本地开发启动

```bash
# 1. 克隆项目
git clone https://gitee.com/real__cool/fabric-trace.git
cd fabric-trace

# 2. 启动区块链网络
cd blockchain/network
./install-fabric.sh -f 2.5.6 d  # 首次运行，下载镜像
./start.sh

# 3. 启动后端服务
cd ../../application/backend
go run main.go

# 4. 启动前端服务（新终端）
cd ../web
npm install  # 首次运行
npm run dev

# 5. 访问系统
# 浏览器打开 http://服务器IP:9528
```

### 配置说明

修改前端连接的后端地址：

```bash
# 编辑 application/web/.env.development
VITE_BASE_API = 'http://你的服务器IP:9090/'
VITE_FRONTEND_URL = 'http://你的服务器IP:9528'
```

---

## 📖 部署指南

### 详细部署步骤

<details>
<summary><b>1. 安装 Docker</b></summary>

```bash
# 下载并安装 Docker
curl -fsSL https://gitee.com/real__cool/fabric_install/raw/main/docker_install.sh | bash -s docker --mirror Aliyun

# 添加当前用户到 docker 组
sudo usermod -aG docker $USER
newgrp docker

# 配置镜像加速
sudo mkdir -p /etc/docker
sudo tee /etc/docker/daemon.json <<-'EOF'
{
    "registry-mirrors": [
        "https://docker.m.daocloud.io",
        "https://docker.1panel.live",
        "https://hub.rat.dev"
    ]
}
EOF

# 重启 Docker
sudo systemctl daemon-reload
sudo systemctl restart docker
```

</details>

<details>
<summary><b>2. 安装 Go、Node.js、jq</b></summary>

```bash
# 安装 Go 1.27.4
wget https://golang.google.cn/dl/go1.27.4.linux-amd64.tar.gz
sudo tar -C /usr/local -xzf go1.27.4.linux-amd64.tar.gz
mkdir $HOME/go

# 配置环境变量（添加到 ~/.bashrc）
export GOPATH=$HOME/go
export GOROOT=/usr/local/go
export PATH=$GOROOT/bin:$PATH
export PATH=$GOPATH/bin:$PATH

source ~/.bashrc

# 设置 Go 代理
go env -w GO111MODULE=on
go env -w GOPROXY=https://goproxy.cn,direct

# 安装 nvm 和 Node.js
wget https://gitee.com/real__cool/fabric_install/raw/main/nvminstall.sh
chmod +x nvminstall.sh
./nvminstall.sh
source ~/.bashrc

# 配置 npm 镜像
export NVM_NODEJS_ORG_MIRROR=http://npmmirror.com/mirrors/node/
nvm install 24
npm config set registry https://registry.npmmirror.com

# 安装 jq
sudo apt install jq
```

</details>

<details>
<summary><b>3. 启动区块链网络</b></summary>

```bash
cd fabric-trace/blockchain/network

# 首次运行：下载 Fabric 镜像
./install-fabric.sh -f 2.5.6 d

# 启动网络
./start.sh
```

</details>

<details>
<summary><b>4. 启动应用服务</b></summary>

```bash
# 启动后端
cd fabric-trace/application/backend
go run main.go

# 启动前端（新终端）
cd fabric-trace/application/web
npm install  # 首次运行
npm run dev
```

</details>

<details>
<summary><b>5. 配置防火墙</b></summary>

在云服务器控制台放行以下端口：
- `9528` - 前端服务
- `9090` - 后端服务
- `8080` - 区块链浏览器

</details>

---

## 🔧 运维指南

### 启动与停止

```bash
# 开发模式启动
cd blockchain/network && ./start.sh
cd application/backend && go run main.go
cd application/web && npm run dev

# 生产模式启动
cd application && ./start_prod.sh

# 停止服务
cd blockchain/network && ./stop.sh  # 停止区块链（保留数据库）
cd blockchain/network && ./stop.sh -cleandb  # 停止并清理所有数据
```

### 数据管理

| 命令 | 数据库 | 区块链 | 适用场景 |
|-----|-------|-------|---------|
| `./stop.sh` | ✅ 保留 | ❌ 清理 | 开发调试 |
| `./stop.sh -cleandb` | ❌ 清理 | ❌ 清理 | 完全重置 |

详细说明请参考：[数据管理指南](./blockchain/network/DATA_MANAGEMENT_GUIDE.md)

---

## ❓ 常见问题

<details>
<summary><b>Docker 镜像拉取失败或超时</b></summary>

检查 Docker 镜像加速是否配置正确，并重启 Docker：
```bash
sudo systemctl restart docker
```

</details>

<details>
<summary><b>前端提示 Network Error</b></summary>

1. 检查后端服务是否启动
2. 检查 `.env.development` 中的 IP 是否正确
3. 检查防火墙是否放行端口

</details>

<details>
<summary><b>链码安装失败：go: executable file not found</b></summary>

Go 环境未配置正确，请检查环境变量是否生效：
```bash
source ~/.bashrc
go version
```

</details>

<details>
<summary><b>MySQL 连接失败</b></summary>

MySQL 容器未启动，重启区块链网络即可：
```bash
cd blockchain/network
./start.sh
```

</details>

---

## 📚 相关文档

- [区块链浏览器实现说明](./BLOCKCHAIN_EXPLORER_IMPLEMENTATION.md)
- [数据管理指南](./blockchain/network/DATA_MANAGEMENT_GUIDE.md)
- [数据库同步指南](./blockchain/network/DATABASE_SYNC_GUIDE.md)
- [用户自动同步功能](./blockchain/network/AUTO_USER_SYNC_GUIDE.md)

---
