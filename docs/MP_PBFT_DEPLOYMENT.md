# MP-PBFT 部署与复验

2026-12-06，现有 `mychannel` 使用原生 MP-PBFT。`orderer/consensus/mpbft` 直接决定并持久化 Fabric 区块。旧共识实现及兼容入口已移除。

## 当前网络

| 项目 | 当前配置 |
| --- | --- |
| Fabric 源码 | 2.5.16，基线提交见 `blockchain/fabric-source/MPBFT_UPSTREAM.json` |
| 活动通道 | `mychannel`，`mpbft`，`STATE_NORMAL` |
| 共识节点 | 16 个 Orderer，4 组，每组 4 个节点 |
| 提交门槛 | 11 个不同节点；故障预算 5；组内证书不替代全局门槛 |
| 角色任期 | 组长 5 个区块，主节点 10 个区块；epoch 内分组固定 |
| 业务节点 | 原有 5 个组织、10 个 Peer |
| 业务链码 | `trace 2.5.0`，sequence 12 |
| 业务服务 | 应用、MySQL、3 Kubo、3 Cluster、2 属性权威、存储代理，共 11 个服务 |

启动固定使用 `compose/compose-mpbft.json`，要求 `.mpbft/native/shares/metadata.json` 与 16 个节点密钥完整存在。旧激活标记仅保留为历史记录，不再切换运行模式。缺失配置时应恢复原始运行材料，不能自动创建另一种网络。

## 入口与启动

- 应用：`http://localhost:19090`
- 公开共识页面：`http://localhost:19090/#/blockchain-explorer/consensus`
- 公开共识接口：`GET /api/explorer/consensus`

在 Linux/WSL 项目根目录运行：

```bash
bash start.sh
```

启动保留原有身份、账本和业务数据。验证管理员登录、11 个健康服务、26 个 Fabric 节点、IPFS 连接，以及活动 MP-PBFT 配置、已核验区块证书和法定节点一致观测。报告为 `application/.runtime/startup-latest.json`。

更新应用源码后可用 `bash start.sh --build`。若 WSL 中 Docker 凭据助手出现 `docker-credential-desktop.exe: exec format error`，可在 PowerShell 根目录先执行 `docker compose -f application/compose.yaml build app`，成功后回 WSL 普通启动。应用构建使用名为 `mpbft` 的附加上下文读取公共协议代码，不包含 `.mpbft` 私钥目录。

更新原生共识源码需要单独构建 Orderer 镜像，再启动网络；应用的 `--build` 不重编译排序节点：

```bash
bash blockchain/mpbft/build-orderer.sh
bash start.sh
```

该构建需要 Go 1.27.4，可使用 WSL Go 或互操作可用时的 `go.exe`；先运行协议和适配器测试，再编译 Linux Orderer、审计工具和原生配置生成工具，并封装 `fabric-trace-orderer:mpbft-v1`。不要在有业务写入时无计划地同时更新所有排序节点；当前同主机研究环境的整体启动可能短暂中断服务。

正常停机保留全部卷和密钥：

```bash
docker compose -f application/compose.yaml stop
bash blockchain/network/stop.sh
```

## 迁移证据与恢复材料

历史切换已完成，既有账本继续使用。用于切换旧网络的一次性执行器及中间部署配置已经删除，不再提供重复迁移入口。

迁移配置区块为 #892，首个原生 MP-PBFT 区块 #893 恢复正常模式。原历史区块 #890 的哈希保持为 `9eb844e877a06436ceb86f87ec05f8a9e6ebaaa46fcac6061712ce76a9c0357d`。原生 #893 哈希为 `335e4776fb9fa07e631128e35940bd53c9fa4e08af7ced32280f3532dd8aaf7d`，独立验签确认 11 个有效身份和 48 字节 BLS 签名。

完整备份路径为 `blockchain/network/.mpbft/backups/20261205T161125Z`，含 38 个经过 SHA-256 与解压校验的卷归档、MySQL 导出、原组织身份、应用运行密钥和配置。`backup-latest.json` 和 `migration-state.json` 记录位置和迁移阶段。

私有运行目录包括原 `organizations`、应用 `.env` / `.runtime` 和 `.mpbft/native`。节点的 Ed25519/BLS 私钥份额各自挂载；观察接口使用现有管理员 TLS 身份，只读且不能作为协议节点投票。应备份这些目录并保持私钥权限，不将其提交仓库。

恢复需要在停写情况下成套恢复匹配的账本、数据库、身份与密钥；不能混用不同时点的数据。已归档的解码配置快照位于 `.mpbft/history/config-snapshots`，不参与编译和启动。

## 已执行与可复验的检查

PowerShell 项目根目录：

```powershell
$env:GOTOOLCHAIN='go1.27.4'
go -C blockchain/mpbft test -count=1 ./...
go -C blockchain/mpbft vet ./...
go -C blockchain/fabric-source test -mod=mod -count=1 ./orderer/consensus/mpbft
go -C blockchain/fabric-source vet -mod=mod ./orderer/consensus/mpbft
go -C application/backend test -mod=mod ./...
go -C application/backend vet -mod=mod ./...
./application/.runtime/tools/node/node.exe application/tests/consensus.mjs
./application/.runtime/tools/node/node.exe application/tests/frontend-flow.mjs
./application/.runtime/tools/node/node.exe application/tests/explorer.mjs
./application/.runtime/tools/node/node.exe application/tests/verify-current.mjs
```

`consensus.mjs` 只读检查真实接口及桌面/手机页面；`frontend-flow.mjs` 创建独立测试批次并通过五个实际业务环节；`explorer.mjs` 包含一次应用重启。上述检查不清空原数据。

独立实验网络使用 `.mpbft/lab/compose.json`，项目名 `fabric-trace-mpbft-lab`；不与现网共享账本。已运行的真实 16 节点/1 Peer 验收为 `blockchain/mpbft/accept-lab.py`，当前实验服务已停止且保留卷。重做故障实验时须先确认项目与通道是 `mpbft-lab`，不能把现网当故障测试对象。

最终汇总为 `tmp/implementation/mpbft-final-acceptance.json`：迁移后 241 项实际业务/界面检查、9 项独立容器网络验收；另外前端 73 项单元测试及 Go 协议、适配器、后端测试与 vet 通过。汇总包含当前链上配置、证书核验结果、16 个排序节点镜像一致性及关键源码/二进制 SHA-256，不复制测试账号、钱包或 Docker 环境变量。

在部署核查与上述专项通过后，可运行 `node application/tests/summarize-mpbft.mjs` 更新汇总；过期或失败的报告会被拒绝。当前 `.runtime/startup-latest.json` 也验证启动后实际共识仍为 `mpbft`，历史区块 #890 的哈希经真实浏览器接口重新核对保持一致。完整协议、安全假设及尚未实现的跨 epoch 变更、DKG、跨主机部署和性能对照见 [协议记录](MP_PBFT_PROTOCOL.md)。

## 原生源码清理

已移除旧引擎源码、专属测试、过时上游部署文档、Go 模块依赖、迁移命令和前后端兼容识别分支。通道创建脚本使用 `ChannelUsingMPBFT` 和公共元数据文件，为全部 16 个排序节点加入通道；配置生成器写入与协议一致的精确身份门槛。历史账本、完整备份与受保护运行材料保留，不改写已提交区块。

原生镜像版本为 `2.5.16-mpbft.2`，同时覆盖基础镜像中的默认排序配置。公共元数据与签名策略提取到 `common/mpbftconfig`，排序服务与配置生成器共同使用；初始化、成员检查和镜像构建无需旧引擎。

清理专项证据为 `tmp/implementation/native-source-cleanup.json` 与 `native-cleanup-acceptance.json`。扫描覆盖项目源码、隐藏 CI 配置、当前模板和文档，排除运行密钥、历史账本/备份、构建产物与已安装的第三方依赖。单独在 Linux 容器中通过排序服务和节点引导测试；协议、适配器、配置生成、通道管理、区块拉取、后端以及前端检查分别执行。完整五环节和公开共识页面在新镜像上重新验收。
