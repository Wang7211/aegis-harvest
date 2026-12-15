# AegisHarvest

**Verifiable agricultural supply chains, protected by native consensus and encrypted data sharing.**

系统按 **原料供应 → 质量检验 → 生产加工 → 物流运输 → 销售接收** 组织前端与业务办理，同时覆盖企业入驻、加密资料共享、冷链异常复核及上下游召回。原有溯源数据保留查询，新业务统一进入协作工作台。

入口：**http://localhost:19090**。平台初始账号保存在 `application/.runtime/bootstrap.json`，密码不写入源码或说明文档。

## 源码与运行资料

仓库保存业务代码、前端、链码、自定义共识源码、测试和公共配置。部署私钥、身份、账号配置、账本、数据库、IPFS 内容、备份及下载的二进制工具保留在本地，不随源码上传。

首次在新机器使用时，需要另行准备 Fabric 工具，以及原生网络的身份与门限密钥。`start.sh` 用于启动已配置的部署；已有环境应恢复匹配的运行资料，详见 [MP-PBFT 部署记录](docs/MP_PBFT_DEPLOYMENT.md)。本地 Docker 资源标识沿用已有配置，以便继续使用现有数据卷。

## 当前技术栈

| 层次 | 本次部署版本 |
| --- | --- |
| 浏览器 | Vue 3.5.46、Element Plus 2.14.9、Pinia 4.1.0、Vite 8.4.0 |
| 构建环境 | Node 24.22.3、Go 1.27.4 |
| 业务后端 | Go、Gin、Fabric Gateway |
| 联盟链 | Fabric 2.5.16 原生 MP-PBFT；5 个组织、10 个 Peer、16 个 Orderer / 4 组；trace 2.5.0（sequence 12） |
| 业务数据库 | MySQL 8.4.11 |
| 加密对象存储 | Kubo 0.43.1 × 3、IPFS Cluster 1.1.6 × 3 |
| 客户端密码模块 | Go WASM Worker、AES-256-GCM、LW11 多权威 CP-ABE 研究实现 |

## 三个阶段

1. **企业与流程**：企业资质审核和续期、成员审批与停用、指定五方参与企业、个人签名、批次版本校验、质检不合格与复检、流转任务和公开二维码。
2. **论文机制落地**：浏览器加密、三节点私有 IPFS、独立代理、两个属性权威、批量 Merkle 锚定、共享申请与批准、密钥封装版本更新和撤销恢复。
3. **业务闭环**：温度 CSV 校验、越界冻结、质检复核和解冻、投诉调查、上下游关联召回、访问审计、历史锚定查询和实际运行指标。

具体数据模型与协议见 [实施说明](docs/IMPLEMENTATION.md)，测试结果见 [验收记录](docs/ACCEPTANCE.md)。

现有 `mychannel` 使用原生 MP-PBFT，保留历史账本。多维信誉、信誉加权概率选举及分组共识直接参与实际排序，提交需 11 个不同节点。公开 [共识网络页面](http://localhost:19090/#/blockchain-explorer/consensus) 展示真实配置、节点角色与信誉及已核验区块证书。部署、备份和复验见 [MP-PBFT 部署记录](docs/MP_PBFT_DEPLOYMENT.md)，算法约束见 [协议记录](docs/MP_PBFT_PROTOCOL.md)。

## 五项业务完善

在三阶段基础上，补齐加工、发运、销售接收的强制凭证及检验报告、投入产出和损耗核算、后端冷链异常任务与签名复核、企业与成员生命周期、换钥及双人恢复、限时共享，以及统一任务恢复和权限分页。前端已按五个环节重做导航、总览、业务列表、资料共享、异常复核、企业成员、身份恢复、运行审计和手机溯源。销售端一次确认完成接收，不再分别交接与上架。实现与联调说明见 [前端重构记录](docs/FRONTEND_REDESIGN.md)，历史后端完善过程见 [业务完善记录](docs/BUSINESS_HARDENING.md)。

## 数据分别放在哪里

| 位置 | 保存内容 |
| --- | --- |
| MySQL | 企业、成员、业务关联、资料名称、授权、异常、审计、可恢复命令和任务 |
| IPFS | 带 nonce/AAD/发布者签名的加密数据对象、CP-ABE 密钥封装、批次清单与 Merkle 证明 |
| Fabric | 企业和业务身份、签名业务事件、根承诺、清单 CID、版本摘要和锚定版本 |
| 用户浏览器 | 本机加解密、不可导出的业务签名私钥；服务器仅保存其密码加密备份 |
| 两个属性权威 | 各自持久化的主密钥与属性版本；浏览器直接领取与 GID 绑定的属性片段 |

代理容器只有存储和更新职责，无数据库、Fabric 身份或属性主密钥挂载。业务后端承担受信任的身份审批和票据签发职责。

## 一键启动

在 Linux 或 WSL 项目终端中执行：

```bash
bash start.sh
```

如果项目终端使用 Windows PowerShell，可直接执行 `wsl bash ./start.sh`。

脚本自动检查环境、启动 Fabric、MySQL、IPFS、属性权威及应用服务，验证管理员登录和三个 IPFS 节点的连接。成功后访问 **http://localhost:19090**（修改端口配置时，以终端输出为准）。默认复用已有镜像、账号、数据库、账本和密钥，不自动打开浏览器。

```bash
# 只检查环境，不启动服务
bash start.sh --check

# 修改源码后，通过 Docker 重新构建应用镜像并启动
bash start.sh --build

# 查看参数
bash start.sh --help
```

需要 Docker Linux 引擎、Docker Compose、Python 3、jq 和 flock。Windows 请使用 WSL 终端，并启动 Docker Desktop、启用对应发行版的 WSL 集成。首次构建和拉取镜像需要网络；普通启动已有镜像时不要求本机安装 Go/Node。

脚本支持从其他工作目录通过完整路径执行，阻止并发启动，并在已有数据缺失原配置、密钥或证书时退出。同名 Docker 项目属于其他工作目录时也会报错。启动日志位于 `application/.runtime/logs/start-*.log`，成功验证结果位于 `application/.runtime/startup-latest.json`。管理员凭据位于 `application/.runtime/bootstrap.json`，不会在启动日志中输出密码。

## Docker 手动启动

Windows 使用 Docker Desktop 的 Linux 容器和 WSL Ubuntu。首次需要拉取 Fabric、MySQL、IPFS 镜像，端口 19090 供应用使用。

```powershell
# 在项目根目录运行；初始化一次，后续保留已有密钥和密码
python application/init_runtime.py

# 本机 Go/Node 构建，再封装 Docker 镜像；包含 Go 检查和前端检查
./application/build_local.ps1

# 启动并复用现有 Fabric 网络，升级链码，迁移数据库认证，再启动应用
wsl -d Ubuntu-22.04 -- bash /mnt/d/Code/Go/fabric-trace-main/application/start_docker.sh
```

`build_local.ps1` 优先使用 `application/.runtime/tools/node`，也可通过 `-NodeDirectory` 指定 Node 24.15+。新机器需提供 Go 1.27.4、Node、Python 3、Docker 和 WSL；本仓库已有的 Fabric Linux 工具位于 `blockchain/network/bin`。

网络可用时也可运行 `docker compose -f application/compose.yaml build app`，走完整多阶段 Docker 构建；本次已成功构建并部署。WSL 凭据助手异常时可在 PowerShell 构建，然后从 WSL 普通启动。更新原生排序镜像的命令见 MP-PBFT 部署记录。

`application/.env` 包含随机生成的 JWT、MySQL、代理及属性权威凭据。已有系统需保留这些文件。已有 MySQL 密码的迁移会先备份项目数据库，再修改认证，不会删除数据卷。

## 区块链浏览器

新版入口为 **http://localhost:19090/#/blockchain-explorer**，无需登录。支持五个业务环节的交易查询、区块与交易详情、聚合锚定及版本历史、Merkle 包含性核验。资料页的“导出核验证明”供已获授权的用户准备核验文件。旧页面和旧查询接口已删除，交易详情使用独立页面。

新增 `/consensus` 共识网络页读取真实账本与认证节点，包含三个核心机制、分组角色、信誉维度及最新区块证书。共识页面通过 21 项真实接口/浏览器检查，原浏览器在迁移后重跑通过 91 项检查；前端现有 73 项单元测试、构建及 Go 检查通过。功能、访问边界与运行方式见 [区块链浏览器说明](docs/BLOCKCHAIN_EXPLORER.md)。

## 验收

12 月 1 日五环节重构基线通过 323 项真实服务、浏览器和 MySQL 检查（其中前端场景 100 项），以及当时的 71 项前端单元测试。12 月 6 日 MP-PBFT 迁移后通过 241 项实际业务/界面专项复验、9 项独立容器网络验收，当前前端单元测试为 73 项。两轮结果分别记录，不合并为一次完整回归。详见 [验收记录](docs/ACCEPTANCE.md) 和 [MP-PBFT 部署记录](docs/MP_PBFT_DEPLOYMENT.md)。

启动系统并安装项目前端依赖后，在根目录运行：

```powershell
./application/tests/run_all.ps1
```

需要本机 Chrome，也可设置 `CHROME_PATH`。脚本使用实际 MySQL、Fabric、IPFS、属性权威和浏览器 WASM，不拦截或模拟接口。每次创建独立测试企业与批次，不清空原有账本。故障测试会暂时停止本项目的存储节点或属性权威，并在结束时恢复。

报告和截图位于 `tmp/implementation/`；`current-acceptance-summary.json` 为当前五环节验收汇总，`frontend-deployment.json` 为部署核查；旧 `acceptance-summary.json` 与 `hardening-summary.json` 保留历史结果，均不含登录凭据。部分逐阶段测试数据含测试账号及签名私钥，已由 `.gitignore` 排除。历史期初台账迁移只执行一次，复测保留原核定结果与历史验收证据。

## 运行与停机

```powershell
# 查看应用、存储、权威服务健康状态
docker compose -f application/compose.yaml ps

# 只停止应用及存储服务，保留卷和密钥；Fabric 继续运行
docker compose -f application/compose.yaml stop

# 原数据启动；修改源码后需先重新构建镜像
docker compose -f application/compose.yaml up -d --no-build --wait --wait-timeout 180
```

在 WSL 执行 `bash blockchain/network/stop.sh` 可停止当前 Fabric 网络；该脚本已改为保留账本、身份和数据卷。历史说明另存于 [README-legacy.md](docs/README-legacy.md)。

## 当前边界

这是可运行、可验收的研究原型。密码库和自定义版本更新尚未独立审计，不能据此声称完整复现论文安全证明。主业务服务仍受信任，两个权威容器尚不代表由两个独立机构治理。

撤销阻止旧属性片段解密当前更新后的封装；已缓存的历史封装、旧密钥或明文无法收回。新内容版本重新生成随机文件密钥。现有三个 IPFS 节点位于同一台主机，用于验证复制与节点故障恢复，跨主机容灾需要分别部署并备份密钥、数据库及存储卷。温度数据通过 CSV 导入并在浏览器校验，尚未接入可信传感器。
