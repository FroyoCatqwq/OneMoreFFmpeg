# OneMoreFFmpeg 系统架构

- **文档定位**：现行系统架构、分层边界与不变量约束
- **适用版本**：`v1.4.13`
- **架构形态**：纯 Go 零 CGO 模块化单体（CLI + Engine + Connect-RPC v2 + MCP Stdio / Streamable HTTP + 强制 `x86-64-v2 + AVX` SIMD，共 **52 个 Go Package**）

---

## 1. 架构定位与集成边界

OneMoreFFmpeg 以 **CLI 可执行文件**、**`[EXPERIMENTAL]` Connect-RPC v2 服务接口** 与 **MCP Stdio / Streamable HTTP 代理接口** 为对外边界，负责：

- 发现、去重与校验本机 `ffmpeg` / `ffprobe` / `ffplay` 三件套；
- 解析内置官方渠道（`official` / `martin-riedl`）或用户自定义 URL/目录来源，支持动态镜像站发现与实时测速；
- 下载、SHA-256 校验、内核级沙箱解压、版本化安装与受控系统级覆盖；
- 管理 `current` 指针、多 Shell PATH/shim 与事务日志回滚；
- 采集 19 项 FFmpeg 能力（L1/L2 Zstd 缓存）、零 CGO 硬件画像、短链实测预检与健康诊断；
- 检查并原子执行 CLI 自更新；
- 通过 `serve` / `client` / `pkg/rpcclient` 提供跨进程、跨机器的 Connect-RPC v2（19 个 Procedure、17 项 Unary JSON+CBOR `CallRaw` 全覆盖、`json`/`cbor`/`ndjson` 三线编码 + `Accept: application/x-ndjson` 直出流 + 本机 IPC `h2c` + 统一前缀 `https://` / `quic://` / `http://` 与 `http_url` + RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动转换 + `--default-*` 默认目标与每请求 `X-OMF-Default-*` Header 覆写 `rpc-header-target` + 可选 Bearer 鉴权 + `ExpectedTLSFingerprint` 指纹固定与 `DiscoverCapabilities` 动态自适配；HTTP/1.1 保留但已弃用 `OMF-W1009`，旧别名 `h3://`/`h2://`/`h2c://` 自动归一化并提示 `OMF-W1010`；macOS 仅客户端）服务，并通过 `mcp serve` 向 AI 客户端提供 14 个只读诊断工具与 3 个只读 MCP 资源（支持 stdio 与纯只读 Streamable HTTP）。

**`internal/*` 是内部实现，不承诺稳定 Go SDK 或 C ABI**；仅 `pkg/rpcclient` 为零 `internal/` 依赖的实验性公开客户端包。

### 核心设计约束

1. **外部契约优先**：所有 CLI 命令、契约 v2（`omf.*/v2`）、错误码与退出码为稳定外部边界。
2. **默认只读**：常规写操作默认 dry-run，必须显式 `--apply` 生效；一键命令与 `upgrade` 支持 `--dry-run` 预览。
3. **通道分离**：stdout 仅承载机器结构化输出或人类结果；日志、进度与诊断始终写 stderr。
4. **先校验后解压**：归档未通过 SHA-256 校验前绝不解压或执行；归档解压与安装目录写入分离。
5. **跨平台实证**：Windows / Linux / macOS 行为均基于对应平台真实实现与测试验证。

---

## 2. 目录与分层结构（52 个 Go Package）

```text
cmd/
├─ one-more-ffmpeg                      # 薄进程入口（signal.NotifyContext + buildinfo）
└─ omf-docgen                           # 自动文档与动态 CLI 命令树生成器
pkg/
└─ rpcclient                            # [EXPERIMENTAL] 零 internal 依赖的 Connect-RPC v2 客户端（JSON/CBOR/NDJSON + 17/17 Unary CallRaw + DefaultTarget/WithDefaultTarget + QUIC H3/H2/h2c + 动态能力发现 + SHA-256 证书指纹固定 + TypedCaller）
internal/
├─ cli                                  # 命令树、FlagGroup 参数解析、契约 v2 输出与管道断管保护
│  ├─ render                            # 表格与人类可读视图渲染
│  └─ compcatalog                       # 动态补全元数据目录
├─ rpc                                  # [EXPERIMENTAL] 本地 IPC（Named Pipe/UDS h2c）+ TLS 1.3 H3/H2 + h2c + RFC 7540 自动升级 + 原始 NDJSON + 每请求 X-OMF-Default-* Header 目标覆写服务端
├─ mcp                                  # MCP stdio / 纯只读 Streamable HTTP 服务端（14 个只读工具 + 3 个只读资源 + X-OMF-Default-* Header 覆写 + 显式局域网 IP 自动放行，复用 engine.Service）
├─ engine                               # 核心业务引擎（Service 接口与实现，隔离 CLI/RPC/MCP 与底层 feature）
│  └─ enginetest                        # 独立测试桩（仅测试用）
├─ app                                  # 跨模块写事务编排、平台/轨道门禁、唯一生产 DataRoot 锁持有者
├─ feature/
│  ├─ detect                            # FFmpeg 三件套发现、去重与校验
│  ├─ capabilities                      # 19 项能力探测、15 类单列表、profile / options / common-args / topic / inspect / batch
│  │  └─ checkargs                      # FFmpeg 命令行参数、引号感知滤镜拓扑、BT.709 1:1 多轨合成探针（--probe-subtitle / colorspace_mismatch）与安全沙箱子包
│  ├─ hardware                          # 零 CGO 硬件画像（WDDM D3DKMT / Linux DRM / VideoToolbox / purego）
│  ├─ preflight                         # 短链实测预检编排、软硬字幕、封面图与 SMB2/3 门禁
│  │  ├─ input                          # 探针输入构造与临时资源管理
│  │  └─ verify                         # 输出真可播回环校验子包
│  ├─ completion                        # 5-Shell 动态补全生成、检测与安装（bash/zsh/fish/pwsh/powershell）
│  ├─ provider                          # 自定义 provider 持久化、resolve 与分发
│  │  ├─ official                       # FFmpeg-Builds daily 与实验性 stable 解析器
│  │  ├─ github                         # GitHub Releases API 客户端
│  │  ├─ martinriedl                    # Martin Riedl 多包解析与合并（macOS 默认 / Linux 可选）
│  │  │  └─ parser                      # goquery / htmlquery / x/net/html 独立 DOM 解析子包
│  │  └─ customurl/{checksum,latest,naming,urlpolicy}
│  ├─ download                          # 断点续传、动态镜像池发现（Hiwiki Brotli / Akams / jsDelivr）、--speed-test 测速与校验
│  ├─ archive                           # ZIP / TAR.XZ / TAR.GZ / TAR.ZST 安全解压（os.OpenRoot）
│  ├─ install                           # 版本化安装、current 指针、受控系统级覆盖备份与卸载清理
│  ├─ env                               # 多 Shell PATH/profile/shims、Windows NTFS 硬链接别名与回滚
│  ├─ journal                           # 事务日志读写与恢复
│  ├─ doctor                            # 安装与运行基线健康检查
│  └─ selfupdate                        # 四平台 CLI 原子自更新与崩溃恢复
├─ infra/
│  ├─ cache                             # L1 otter/v2 内存池 + L2 原子 .json.zst（64 MiB 炸弹防护）
│  ├─ checksum                          # SHA-256 计算与摘要解析
│  ├─ ffexec                            # 参数数组执行 FFmpeg、超时取消与进程树尽力终止
│  ├─ fsatomic                          # Tempfile + Sync + Chmod + Rename 原子写
│  ├─ lock                              # 跨进程文件锁、DataRoot 锁与自更新锁
│  ├─ logging                           # slog / tint 结构化 stderr 日志（token 自动脱敏）
│  ├─ netpolicy                         # Strict/Custom URL 校验、重定向防降级与 retryablehttp 幂等重试
│  ├─ output                            # encoding/json/v2、go-pretty 表格与 mpb/v8 进度条
│  ├─ paths                             # DataRoot、cache、downloads、backups 等统一路径计算
│  ├─ platform                          # Windows/Linux/macOS 权限（IsElevated）、x86-64-v2+AVX 基线、链接与环境变量适配
│  └─ simd                              # 零内部依赖 SIMD 基线门禁（GOAMD64=v2 + AVX + GOEXPERIMENT=simd）与 archsimd/Plan9/sonic 内核
├─ core/
│  ├─ buildinfo                         # 编译注入的版本、commit 与构建时间
│  ├─ contracts                         # 契约注册表与 AST 架构边界门禁
│  ├─ contractv2                        # 契约 v2 信封/流帧（JSON/NDJSON/CBOR）、三档投影与动态 --where 引擎
│  ├─ errors                            # 稳定错误码（OMF-E* / OMF-W*）与退出码映射
│  └─ model                             # 零依赖核心 DTO 模型
└─ testutil                             # 仅测试用辅助工具（fake FFmpeg 等）
```

---

## 3. 依赖方向不变量

以下边界由 AST 门禁测试（`internal/core/contracts/architecture_boundary_test.go`）与 `go list` 持续校验：

1. `core/{errors,model,buildinfo}`、`infra/output`、`testutil` 保持**零内部依赖**。
2. `pkg/rpcclient` 保持**零 `internal/` 依赖**；`internal/engine` 与 `internal/core/*` 不反向依赖 `internal/cli`、`internal/rpc` 或 `internal/mcp`。
3. `core/contracts` 仅依赖 `core/errors` 与 `core/model`。
4. `infra/platform` 仅依赖 `core/errors`，不依赖 `feature/*` 或 `core/model`。
5. `feature/{download,selfupdate}` 通过局部进度接口解耦 `infra/output`，由 `cli` 注入实现。
6. `internal/app` 是生产路径中**唯一**持有 `lock.DataRoot` 的包；`cli`、`feature/{install,env,journal}` 均不自行获取 DataRoot 锁。

---

## 4. 核心分层职责一览

| 层 / 包 | 核心职责 | 边界约束 |
|---|---|---|
| `cli` / `cli/render` / `cli/compcatalog` | 命令树（`FlagGroup`）、参数校验、契约 v2 输出与人类可读视图 | 只读探测调用 `engine.Service`；跨模块写事务调用 `internal/app` |
| `engine` / `engine/enginetest` | 统一只读核心引擎（`version` / `hardware` / `detect` / `doctor` / `capabilities` / `preflight`） | 隔离入口层与底层 feature，零传输层依赖 |
| `rpc` / `pkg/rpcclient` | `[EXPERIMENTAL]` Connect-RPC v2 服务端与公开客户端（JSON/CBOR/NDJSON 三线编码 + 原始 NDJSON 直出流 + QUIC H3/H2/`h2c` + HTTP/1.1 弃用 `OMF-W1009`） | macOS 仅客户端；只读 Procedure 直调 `engine.Service` |
| `mcp` | MCP stdio / 纯只读 Streamable HTTP 服务端（14 个只读工具 + 3 个只读资源） | 仅暴露只读诊断能力，复用 `engine.Service` |
| `app` | `install` / `uninstall` / `upgrade` / `onekey` / `env` / `journal` 跨模块写事务 | 唯一持有 `lock.DataRoot`；负责轨道互斥与系统覆盖权限门禁 |
| `feature/*` | 各独立业务领域（发现、能力、硬件、预检、渠道、下载、解压、安装、环境、日志、体检、自更新） | 保持单一领域职责；子包按语义独立拆分 |
| `infra/*` | 跨平台基础设施（L1/L2 Zstd 缓存、进程执行、原子写、文件锁、网络策略、平台权限与路径） | 不反向依赖 `feature/*` 或入口层 |
| `core/*` | 契约 v2、动态 `--where`、错误码、模型与构建元数据 | 全仓最低层共享契约，零业务副作用 |

---

## 5. 外部契约与持久化

```text
调用方（CLI / Connect-RPC v2 / MCP Stdio & Streamable HTTP）
  └─ one-more-ffmpeg
       ├─ stdout：契约 v2（json / ndjson / cbor / cbor-seq）或人类文本
       ├─ stderr：结构化日志（slog/tint）、进度条（mpb/v8）与诊断告警
       ├─ exit code：成功 / 运行失败 / 参数或配置错误 / 中断
       └─ 持久化：apps / current / downloads / cache / backups / journal / providers.toml
```

- **契约与编码**：生产代码 100% 使用 Go 1.27 `encoding/json/v2` 与 `fxamacker/cbor/v2`；结构化契约以 [`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md)、[`schemas/`](../reference/schemas/) 与 [`ERROR_CODES.md`](../reference/ERROR_CODES.md) 为准。
- **零配置文件设计**：运行参数全部由 CLI 标志与环境变量控制；仅自定义渠道清单持久化为 `<data-root>/providers.toml`。

---

## 6. 进程执行、安装事务与锁语义

### 6.1 外部进程执行（`internal/infra/ffexec`）

- 仅使用 `exec.CommandContext` 与参数数组，严禁拼装 shell 字符串；
- stdout / stderr 分离捕获并设输出上限，超时或取消时按平台尽力终止进程树；
- 除 `-buildconf` 外统一附加 `-hide_banner`，不把敏感路径无差别写入日志。

### 6.2 数据目录与安装事务

```text
<data-root>/
├─ apps/<provider>/<release-tag>/<sha256-prefix>/
├─ current                     # symlink / junction / fallback pointer
├─ backups/                    # 系统级覆盖前的事务备份（system-overwrite-<journalID>）
├─ downloads/
├─ cache/capabilities/         # L2 原子 .json.zst 能力与预检缓存
├─ journal/
├─ tmp/
└─ providers.toml
```

- **DataRoot 锁**：仅由 `internal/app` 在最外层事务（安装、升级、卸载、系统覆盖、环境变更、回滚）持有。
- **独立文件写语义**：不同文件操作严格区分语义，不强行合并为单一函数：
  - 普通元数据与配置文件：`fsatomic.WriteFile`（Tempfile + Sync + Chmod + Rename）；
  - 事务日志与 `providers.toml`：跨进程文件锁串行写入；
  - 下载归档提交：独占 `.bak` 并发提交与失败恢复；
  - CLI 自更新：`selfupdate.FileOps` 可注入阶段替换与 Windows `.old` 延迟清理；
  - 指针切换：平台区分 symlink / NTFS junction / fallback 替换。

---

## 7. 网络、动态镜像与 URL 安全边界

网络请求按风险域分离处理：

1. **官方控制平面 API**（GitHub Releases 等）：受限 HTTPS 策略（允许 loopback 测试例外），强制校验 host/userinfo、拦截重定向降级并脱敏 token。
2. **动态镜像站发现与测速**：零硬编码静态镜像表；运行时从 Hiwiki（Brotli 解压）与 Akams（Next.js chunk 解析）动态获取在线节点，并支持 jsDelivr 与 `--speed-test` 128 KiB Range GET 实时吞吐排序。
3. **用户自定义来源**（direct / directory）：允许用户显式配置的 HTTP/HTTPS 地址，校验规则由 `customurl/urlpolicy` 独立治理。
4. **归档下载与小文本抓取**：归档使用流式写盘 + 体积上限 + SHA-256 校验；元数据抓取使用有界读取与 `hashicorp/go-retryablehttp` 幂等重试。

---

## 8. 依赖选型策略

依赖准入遵循简洁明确的标准：**经常维护、持续更新、具备 4–6 个月以上稳定 Release 历史、纯 Go 零 CGO 优先、适合本项目**。

当前 `go.mod` 基于 `go 1.27.5`，包含 **52 个直接依赖**（完整模块与许可证清单见 `go.mod` 与 `THIRD_PARTY_NOTICES.md`，由 `TestThirdPartyNoticesMatchesGoMod` 自动核验）。

主要领域落点：

| 领域 | 核心依赖 |
|---|---|
| CLI / Shell / TOML | `urfave/cli/v3`、`mattn/go-shellwords`、`mvdan.cc/sh/v3`、`pelletier/go-toml/v2` |
| 契约 / 过滤 / 校验 | Go `encoding/json/v2`、`bytedance/sonic`（热路径 SIMD JSON）、`fxamacker/cbor/v2`、`expr-lang/expr`、`santhosh-tekuri/jsonschema/v6` |
| RPC / MCP / 网络 | `connectrpc.com/connect/v2`、`quic-go/quic-go`、`failsafe-go`、`modelcontextprotocol/go-sdk`、`go-retryablehttp`、`go-github/v93`、`andybalholm/brotli`、`goquery`、`htmlquery` |
| 并发 / 缓存 / 文件锁 | `alitto/pond/v2`、`maypok86/otter/v2`、`klauspost/compress`、`ulikunitz/xz`、`gofrs/flock` |
| 硬件与系统基线 | `ghw`、`gopsutil/v4`、`cpuid/v2`、`purego`、`go-winio`、`moby/sys/*` |
| 终端 / 媒体 / 测试 | `slog` + `tint`、`go-pretty/v6`、`mpb/v8`、`go-astisub`、`mimetype`、`rapid`、`testify`、`go-internal`、`go-snaps` |

---

## 9. 质量门禁与跨平台验证

每次代码或文档变更需通过以下基线门禁：

```bash
gofmt -w <changed-go-files>
GOAMD64=v2 GOEXPERIMENT=simd go test -race ./...
GOAMD64=v2 GOEXPERIMENT=simd go vet ./...
CGO_ENABLED=0 GOAMD64=v2 GOEXPERIMENT=simd GOOS=windows GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOAMD64=v2 GOEXPERIMENT=simd GOOS=linux GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOARM64=v8.0 GOEXPERIMENT=simd GOOS=linux GOARCH=arm64 go build ./...
CGO_ENABLED=0 GOARM64=v8.0 GOEXPERIMENT=simd GOOS=darwin GOARCH=arm64 go build ./...
```

自动化验证体系包括：

- **Go 侧**：全仓单元测试、`-race` 竞态检查、AST 架构边界守卫、58 个可见命令 / 596 个参数槽位 100% 动态 PBT、12 个 Fuzz 目标及恶劣网络故障注入；
- **Python E2E 侧**：40 个黑盒测试模块（含动态 `--where` AST PBT、RPC 故障注入、Sybil 文档命令实跑与四平台 CI 矩阵），详见 [`E2E_TESTING.md`](E2E_TESTING.md)。

---

## 10. 权威参考映射

| 主题 | 权威来源 |
|---|---|
| 命令与参数 | `internal/cli` + [`CLI_REFERENCE.md`](../reference/CLI_REFERENCE.md) |
| 契约 v2 Schema 与字段 | `internal/core/{model,contractv2}` + [`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md) |
| 错误码与退出码 | `internal/core/errors` + [`ERROR_CODES.md`](../reference/ERROR_CODES.md) |
| RPC 与网络传输 | `internal/rpc`、`pkg/rpcclient` + [`RPC_AND_NETWORKING.md`](../reference/RPC_AND_NETWORKING.md) |
| 渠道与自定义 URL | `internal/feature/provider/*` + [`PROVIDERS.md`](../reference/PROVIDERS.md) / [`CUSTOM_URL_SPEC.md`](../reference/CUSTOM_URL_SPEC.md) |
| 环境布局与平台细则 | `internal/infra/{paths,platform}` + [`ENVIRONMENT.md`](../reference/ENVIRONMENT.md) / [`PLATFORM_ENVIRONMENT.md`](../reference/PLATFORM_ENVIRONMENT.md) |
| 依赖与许可证清单 | `go.mod` / `THIRD_PARTY_NOTICES.md` + [`ADR-0003`](adr/0003-license.md) |
| 历史架构演进归档 | [`docs/archive/README.md`](../archive/README.md) |

