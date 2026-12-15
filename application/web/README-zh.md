# 🌐 Fabric-Trace 前端（中文说明）

农产品溯源系统前端项目，基于 Vue 3 + Element Plus 构建。

---

## 📋 技术栈

| 技术 | 版本 | 说明 |
|-----|------|-----|
| Vue.js | 3.5.x | 渐进式 JavaScript 框架 |
| Element Plus | 2.14.x | Vue 组件库 |
| Vue Router | 4.6.x | 路由管理 |
| Pinia | 4.x | 状态管理 |
| Axios | 1.x | HTTP 请求库 |
| SCSS | - | CSS 预处理器 |

---

## 🚀 快速开始

### 安装依赖

```bash
npm ci
```

> 💡 建议使用淘宝镜像加速：`npm config set registry https://registry.npmmirror.com`

### 开发模式

```bash
npm run dev
```

浏览器访问 http://localhost:9528

### 生产构建

```bash
# 测试环境构建
npm run build:stage

# 生产环境构建
npm run build:prod
```

---

## ⚙️ 配置说明

### 环境变量配置

开发环境配置文件：`.env.development`

```bash
# 后端 API 地址（替换为你的服务器IP）
VITE_BASE_API = 'http://192.168.228.128:9090/'

# 前端访问地址（用于生成二维码）
VITE_FRONTEND_URL = 'http://192.168.228.128:9528'
```

生产环境配置文件：`.env.production`

---

## 📁 项目结构

```
src/
├── api/              # API 接口定义
│   ├── user.js       # 用户相关接口
│   ├── trace.js      # 溯源相关接口
│   └── blockchain.js # 区块链浏览器接口
├── assets/           # 静态资源
│   └── logo/         # Logo 图片
├── components/       # 公共组件
├── icons/            # SVG 图标
├── layout/           # 页面布局组件
│   ├── components/   # 布局子组件
│   └── index.vue     # 主布局
├── router/           # 路由配置
│   └── index.js      # 路由定义
├── store/            # Vuex 状态管理
│   └── modules/      # 状态模块
├── styles/           # 全局样式
├── utils/            # 工具函数
│   ├── request.js    # Axios 封装
│   └── auth.js       # 认证相关
└── views/            # 页面组件
    ├── login/        # 登录页面
    ├── register/     # 注册页面
    ├── uplink/       # 溯源信息录入
    ├── trace/        # 溯源查询
    │   ├── index.vue # PC端页面
    │   └── mobile.vue# 移动端页面
    └── blockchain/   # 区块链浏览器
```

---

## 📱 功能页面

### 用户管理
- **登录页** `/login` - 用户登录
- **注册页** `/register` - 新用户注册（支持多角色）

### 溯源功能
- **溯源录入** `/uplink` - 各角色录入溯源信息
- **溯源查询** `/trace` - 输入溯源码查询产品信息
- **移动端溯源** `/m/trace/:code` - 手机扫码直接查看

### 区块链浏览器
- **浏览器入口** `/blockchain` - 区块链数据概览
- **独立页面** `/blockchain-explorer` - 全屏浏览器页面

---

## 🔧 常用命令

```bash
# 安装项目依赖
npm ci

# 启动开发服务器
npm run dev

# 构建生产版本
npm run build:prod

# 代码格式检查
npm run lint

# 代码格式检查并自动修复
npm run lint -- --fix

# 预览构建结果
npm run preview

# 预览并生成报告
npm run preview -- --report
```

---

## 🌍 浏览器支持

| IE / Edge | Firefox | Chrome | Safari |
|-----------|---------|--------|--------|
| IE10, IE11, Edge | 最新2个版本 | 最新2个版本 | 最新2个版本 |

---

## ❓ 常见问题

### npm ci 失败

```bash
# 清除缓存后重试
npm cache clean --force
npm ci
```

### 启动后页面空白

检查 `.env.development` 中的 API 地址是否正确配置。

### 移动端扫码无法访问

1. 确保服务器 IP 正确
2. 确保防火墙放行 9528 端口
3. 确保手机与服务器在同一网络

## ????????

?? npm run test:ci????? ESLint????????????????? dist/??????? dist/static/?? Gin ???????????

???????? http://localhost:9528????????? VITE_FRONTEND_URL ????? API ???????????? .env.production ?? VITE_BASE_API ???
