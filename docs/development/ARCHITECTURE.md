# OneMoreFFmpeg 架构设计

- **文档定位**：当前架构说明与分层边界约束
- **适用版本**：`v1.4.0-pre10`
- **架构形态**：Go CLI + Engine + Connect-RPC v2 Server/Client / Modular Monolith（`pkg/rpcclient` + `internal/{core,infra,engine,rpc,app,feature,cli,testutil}`，45 个包）
- **重构决策**：[`ADR-0004`](adr/0004-modular-architecture.md)

分层概览：

- `cmd/one-more-ffmpeg`：薄进程入口。
- `pkg/rpcclient`：`[EXPERIMENTAL]` 零 `internal/` 依赖的公开 Connect-RPC v2 客户端与 TLS 1.3（HTTP/3 → HTTP/2 → HTTP/1.1）传输回退包。
- `internal/cli`：命令解析、参数校验、契约 v2 输出与按需 FFmpeg 命令日志，通过 `internal/engine.Service` 调用核心能力。
- `internal/rpc`：`[EXPERIMENTAL]` 本地 IPC（Windows Named Pipe / Linux UDS）、TLS 1.3（HTTP/3 + HTTP/2 + HTTP/1.1）与明文 HTTP/1.1+h2c Connect-RPC v2 服务端与适配层（macOS 客户端专用）。
- `internal/engine`：独立核心业务引擎（`Service` 接口 + 默认实现 + `enginetest` 测试桩），将 FFmpeg 核心探测/预检/诊断逻辑与 CLI/RPC 传输层彻底解耦。
- `internal/app`：跨模块写事务编排、宿主机平台与轨道门禁，唯一生产 `lock.DataRoot` 持有者。
- `internal/feature/*`：业务领域（`archive` / `capabilities` / `completion` / `detect` / `doctor` / `download` / `env` / `hardware` / `install` / `journal` / `preflight` / `provider` / `selfupdate`）。
- `internal/infra/*`：跨平台基础设施（`cache` / `checksum` / `ffexec` / `fsatomic` / `lock` / `logging` / `netpolicy` / `output` / `paths` / `platform`）。
- `internal/core/*`：契约、模型、错误码与构建信息（`buildinfo` / `contracts` / `contractv2` / `errors` / `model`）。

## 1. 架构定位与边界

OneMoreFFmpeg 是一个以 **CLI 可执行文件** 和 **`[EXPERIMENTAL]` Connect-RPC v2 服务接口** 为稳定集成边界的 FFmpeg 管理工具，负责：

- 发现、识别和验证本机 FFmpeg / ffprobe / ffplay；
- 查询官方 FFmpeg-Builds 发布信息，或解析用户注册的自定义来源；
- 下载、校验、解压和版本化安装；
- 管理 `current` 指针、环境变量和 PATH；
- 读取安装状态、运行健康检查、查询 FFmpeg 能力、硬件画像与短链预检；
- 通过 journal 支持写操作回滚；
- 检查并应用 CLI 自更新；
- 通过 `serve` / `client` 与公开包 `pkg/rpcclient` 提供跨用户、跨机器的 `[EXPERIMENTAL]` Connect-RPC v2（JSON/CBOR + TLS 1.3 HTTP/3→H2→H1.1）服务调用（macOS 仅作为客户端）。

**`internal/*` 是内部实现，不是公共 Go API。**

`pkg/rpcclient` 为实验性远程调用客户端包（零 `internal/` 依赖），不承诺稳定的本地业务 Go SDK、插件协议或 C ABI。

核心约束：

1. CLI 与 RPC 外部契约优先于内部包结构；重构不得无意改变命令、契约 v2 schema、错误码、退出码和文件布局。
2. 默认只读；会修改安装或环境状态的命令使用 dry-run / `--apply` 明确区分。
3. stdout 是机器接口；日志、进度和诊断信息写 stderr。
4. 下载内容在校验前不执行、不解压；归档处理与安装目录写入分离。
5. 跨平台行为必须基于 Windows / Linux / macOS 实际实现与测试，不以单个平台行为推定另一个平台。
6. 先保留已正确的实现，再收敛重复与依赖方向；不为“分层”或“接口化”而改造。

## 2. 当前总体结构（v1.4.0-pre10 现行，45 个 Go Package）

> 重构前（`v1.1.2`）扁平布局历史快照已归档至 [`ADR-0004`](adr/0004-modular-architecture.md) §1，本文直接描述现行分层布局：

```text
cmd/
├─ one-more-ffmpeg                      # 薄进程入口（signal.NotifyContext + buildinfo）
└─ omf-docgen                           # 文档与动态 CLI 命令树生成器
pkg/
└─ rpcclient                            # [EXPERIMENTAL] Connect-RPC v2 客户端（JSON/CBOR）与 TLS 1.3 H3->H2->H1.1 回退
internal/
├─ cli                                  # 命令树、参数解析、契约 v2 输出、管道断管保护（依赖 engine.Service）
├─ rpc                                  # [EXPERIMENTAL] 本地 IPC + TLS 1.3 H3/H2/H1.1 + HTTP/h2c Connect-RPC v2 服务端
├─ engine                               # 核心业务引擎（Service 接口与实现，隔离 CLI/RPC 与底层 feature）
│  └─ enginetest                        # 独立测试桩（仅测试用，保持 internal/testutil 零依赖）
├─ app                                  # 跨模块写事务编排、宿主机平台/轨道门禁、唯一 DataRoot 锁持有者
├─ feature/
│  ├─ detect                            # FFmpeg 三件套发现、去重与校验
│  ├─ capabilities                      # 19 项能力探测、common-args、inspect、batch、check-args
│  ├─ hardware                          # 零 CGO 硬件画像（WDDM D3DKMT / sysfs / VideoToolbox / purego）
│  ├─ preflight                         # 短链实测、格式兼容性、软硬字幕、封面图与 SMB2/3 门禁
│  ├─ completion                        # 5-Shell 动态补全脚本生成、检测与安装/刷新
│  ├─ provider                          # 自定义 provider 持久化、resolve 与分发
│  │  ├─ official                       # FFmpeg-Builds daily & 实验性 stable 解析器
│  │  ├─ github                         # GitHub Releases API 客户端
│  │  ├─ martinriedl                    # Martin Riedl 多包解析与合并（macOS 默认 / Linux 可选）
│  │  │  └─ parser                      # goquery / htmlquery / x/net/html 独立 DOM 解析子包
│  │  └─ customurl/{checksum,latest,naming,urlpolicy}
│  ├─ download                          # 断点续传、低速自动切源、SHA-256 校验与原子提交
│  ├─ archive                           # ZIP / TAR.XZ / TAR.GZ / TAR.ZST 安全解压（os.Root）
│  ├─ install                           # 版本化安装、current 指针、卸载隔离与清理
│  ├─ env                               # 多 Shell PATH/profile/shims、Windows NTFS 硬链接别名与回滚
│  ├─ journal                           # 事务日志读写与恢复
│  ├─ doctor                            # 安装与运行基线健康检查
│  └─ selfupdate                        # 4 平台 CLI 原子自更新与崩溃恢复
├─ infra/
│  ├─ cache / checksum / ffexec / fsatomic
│  └─ lock / logging / netpolicy / output / paths / platform
├─ core/
│  └─ buildinfo / contracts / contractv2 / errors / model
└─ testutil                             # 仅测试使用（fake FFmpeg 等）
```

## 3. 依赖方向不变量

- `core/{errors,model,buildinfo}`、`infra/output`、`testutil` 保持**零内部依赖**；
- `pkg/rpcclient` 保持**零 `internal/` 依赖**；`internal/engine` 与 `internal/core/*` 不反向依赖 `internal/cli` 或 `internal/rpc`（由 AST 门禁 `internal/core/contracts/architecture_boundary_test.go` 强制守卫）；
- `core/contracts` 仅依赖 `core/errors` 与 `core/model`（不反向依赖 `feature/capabilities` 或 `cli`）；
- `infra/platform` 仅依赖 `core/errors`（不反向依赖 `feature/*` 或 `core/model`）；
- `feature/{download,selfupdate}` 通过局部进度接口解耦 `infra/output`，由 `cli` 注入实现；
- `internal/app` 是生产路径中**唯一**持有 `lock.DataRoot` 的包；`cli` 不直接 import `infra/lock`。

## 4. Package 职责与边界

| Package | 当前职责 | 边界要求 |
|---|---|---|
| `cli` | 命令树、参数/配置、日志和输出接线、调用 feature、单模块命令展示 | 不把业务规则散落进 flag callback；不把单模块调用包成 App 转发层 |
| `feature/detect` | 查找、去重、校验 FFmpeg 三件套、生成 fingerprint / installation id | 只发现与验证，不写安装布局或环境变量 |
| `feature/capabilities` | 运行 FFmpeg 能力命令（19 项探测 / 15 类单列表 / `options` / `common-args` / `topic` / `inspect` / `batch` / `check-args`）、解析结果、协调缓存 | 进程调用统一走 `ffexec`；除 `-buildconf` 外统一 `-hide_banner`；缓存路径走 `paths` / `cache` |
| `feature/hardware` | 零 CGO 主机硬件画像（CPU/SIMD、平台基线、Windows WDDM `D3DKMT` 与物理 PCI/LUID 去重、Linux DRM/ghw、macOS VideoToolbox、`purego` 运行库） | 严格只读、零 CGO；不依赖外部 GPU CLI |
| `feature/preflight` | 短链实测预检、输出格式真可播回环校验、多格式软硬字幕与封面图验证、SMB2/3 健康门禁与分级内容指纹缓存 | 单探针临时文件即时清理；严禁 SMB1 与未认证访问 |
| `feature/completion` | 动态 Shell 自动补全脚本生成、当前 Shell 检测与 rc 托管块安装/刷新/卸载 | 仅支持 `bash`/`zsh`/`fish`/`pwsh`/`powershell`，拒绝 `cmd`；纯文本输出，不接入 JSON 契约 |
| `feature/provider` | 自定义 provider 数据、解析和 URL 命名协调 | 不直接写 PATH / install current；内置 provider 保持独立子包 |
| `feature/provider/official` | 官方 FFmpeg-Builds `daily` 与实验性 `stable` release / asset 选择规则 | 上游命名规则集中在 `Rules`；API/网络失败映射稳定错误 |
| `feature/provider/martinriedl` & `parser` | `ffmpeg.martin-riedl.de` HTML DOM 解析、多包 SHA-256 固定与历史页回退 | 独立 `parser` 子包封装 `goquery`/`htmlquery`/`x/net/html`；Linux 构建强制 `--allow-nonfree` |
| `feature/provider/github` | GitHub Releases API 客户端 | 不依赖 CLI；token 不写日志；网络策略语义需与其他客户端明确对齐 |
| `feature/provider/customurl/*` | URL 命名、checksums、latest 元数据和 TLS/URL policy | 子包独立治理；不要只因目录相邻就把不同语义合并 |
| `feature/download` | 归档下载、大小限制、校验、进度和目标提交 | 只处理下载，不承担解压与安装事务；`.bak` 提交并发语义不能被普通原子写替代 |
| `feature/archive` | ZIP / TAR 安全解压 | 不依赖 install；路径逃逸、链接和权限边界必须由测试覆盖 |
| `feature/install` | 版本化目录、install metadata、current 指针、卸载/恢复基础动作 | 不自己取得 DataRoot 事务锁；由最外层协调者持锁 |
| `feature/env` | 环境变量、PATH、shell rc / shim 写入与回滚计划 | 不自行取得 DataRoot 事务锁；平台 IO 走 `platform` |
| `feature/journal` | 写操作状态记录与恢复数据 | `fsatomic.WriteFile` 原子写与 journal 目录边界不可破坏 |
| `feature/selfupdate` | 当前 CLI 检查、下载、暂存、替换、恢复（Windows 延迟清理 `.old` 备份并先完成进度刷新） | 与安装 data-root 事务分开；保留 `FileOps` 测试注入 |
| `feature/doctor` | 安装健康状态检查 | 尽量只读；汇总 feature 状态而不是实施修复 |
| `infra/ffexec` | 执行 FFmpeg 进程、超时/取消、输出限制、平台进程树终止 | 不拼 shell 命令；参数数组；统一进程终止行为 |
| `infra/platform` | Windows/Linux 文件系统、链接、环境和权限差异适配 | 不依赖 feature；不依赖 `core/model` |
| `infra/paths` | data-root、cache、downloads、配置等路径计算 | 所有命令使用统一入口，不自行拼系统路径 |
| `infra/lock` | 文件级锁、executable 更新锁与 DataRoot 事务锁原语 | 由 `internal/app` 或各持久化模块按语义持有，不在子事务内重复加 DataRoot 锁 |
| `infra/cache` | JSON cache 读取/写入及通用 `Store[K, V]` 容器 | 已通过 `otter/v2` 接入 `feature/capabilities` 缓存 |
| `infra/checksum` | SHA-256、摘要计算与 checksum 行解析 | 纯校验能力，不依赖网络或下载流程 |
| `core/model` | CLI JSON DTO、结果载荷、schema 名称 | 零内部依赖；通过拷贝函数提供能力元数据而不依赖 `capabilities` |
| `core/contracts` | 命令和数据 schema、错误码及样例校验 | 不依赖 CLI，不反向依赖 `feature/capabilities` |
| `core/errors` | 稳定错误码、错误构造和错误映射 | 零内部依赖；已有错误码视为兼容数据，不随意删除 |
| `core/contractv2` | 契约 v2 信封/流式帧（JSON/NDJSON/CBOR）、三档投影器、渲染器、动态 `--where` 引擎与 Schema/CDDL 校验 | 不依赖 CLI 或网络层 |
| `engine` & `engine/enginetest` | 统一核心业务服务接口（`version` / `hardware` / `detect` / `doctor` / `capabilities` / `preflight`）与测试桩 | 隔离 CLI/RPC 入口与底层 feature；不反向依赖 `cli` 或 `rpc` |
| `pkg/rpcclient` | `[EXPERIMENTAL]` 公开 Connect-RPC v2 客户端（JSON/CBOR、`failsafe-go` 重试、TLS 1.3 H3→H2→H1.1 自动回退） | 零 `internal/` 依赖，可供外部 Go 程序直接调用 |
| `rpc` | `[EXPERIMENTAL]` 本地 IPC（Named Pipe / UDS）、TLS 1.3（HTTP/3 + HTTP/2 + HTTP/1.1）与明文 HTTP/h2c Connect-RPC v2 服务端、CORS、并发限流与优雅退出 | macOS 仅支持客户端；只读 Procedure 直调 `engine.Service`，不绕过安全门禁 |
| `infra/logging` | slog / tint 设置、context logger | 日志写 stderr；禁止敏感 token / header 泄露 |
| `infra/output` | JSON（`encoding/json/v2`）、`go-pretty` 表格、`mpb/v8` TTY 进度输出实现 | 零内部依赖；进度接口由 `download` / `selfupdate` 各自定义 |
| `core/buildinfo` | 编译注入的版本、commit、构建时间 | 零内部依赖 |
| `infra/netpolicy` | Strict/Custom HTTP URL 校验、redirect-chain 策略与有界文本抓取 | 保持控制平面 HTTPS 与自定义来源 HTTP/HTTPS 风险域分离 |
| `infra/fsatomic` | Tempfile + Sync + Chmod + Rename 原子写与路径预留 | 仅承载普通原子写，不合并 `lockedfile` 或下载 `.bak` 提交 |
| `app` | `install`、`uninstall`、`upgrade`、`onekey`、`env`、`journal` 跨模块写事务编排 | 唯一在生产路径获取 `lock.DataRoot` 的包 |
| `testutil` | fake FFmpeg 等测试辅助 | 不被生产路径引用；零内部依赖 |

## 5. 外部契约

对外兼容边界是 CLI 行为，不是 Go struct 的字段或 package API。

```text
调用方
  └─ one-more-ffmpeg <command> [flags]
       ├─ stdout：结构化输出（`--output-format json|ndjson|cbor|cbor-seq`）或命令约定的人类输出 / 文件路径
       ├─ stderr：日志、进度、警告和错误诊断
       ├─ exit code：成功 / 运行失败 / 用法或配置失败 / 中断
       └─ 文件产物：release / artifact / install / journal / 可选 ffmpeg-trio.lock
```

- JSON 字段、schema 和命令映射以 [`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md)、[`schemas/`](../reference/schemas/) 为准。
- 错误码以 [`ERROR_CODES.md`](../reference/ERROR_CODES.md) 为准。
- 参数、默认值和命令行为以 CLI 实现与对应 reference 为准；若文档冲突，以源码和冻结测试复核后修正文档，不能靠口头描述确定契约。
- 结构化输出模式下 stdout 只能输出契约 v2 信封或流帧；日志和进度仍走 stderr。
- 内部 `model` struct 不是 SDK；修改 JSON tag 或 `omitempty` 必须经过 schema、golden 和契约测试。

### 5.1 Provider 与 URL 模式

当前支持的来源不是“仅自定义 URL”或“只有官方 provider”二选一：

- 默认来源是 `official`，由 `internal/feature/provider/official` 解析 FFmpeg-Builds release；
- 用户还可以注册自定义 provider；自定义来源支持 direct 与 directory 等模式；
- `internal/feature/provider/provider.go` 注释已与 CLI 默认 `official` 路径对齐；
- 用户自定义来源与官方 GitHub API 的 URL 风险模型不同，不能强制套用同一个 URL 校验策略；
- 自定义源的 HTTP/HTTPS 支持、checksums 获取失败行为和 redirect 规则，必须以 resolver 与调用点实际逻辑为准。

### 5.2 配置与持久化

- 旧版 `config.toml` 已在 `v1.4.0-pre5` 移除，运行参数统一由 CLI 标志与环境变量控制；`providers.toml` 继续采用 TOML 严格解析。
- data-root 由 `paths` 统一解析；下载、cache、安装、journal 和 provider 配置均位于确定的数据根目录。
- 文件写入有不同语义，详见第 8 节；provider 存储和 journal 的文件级锁不粗略合并为一个“原子写”函数。

## 6. 进程执行模型

所有 FFmpeg/ffprobe 等外部工具进程通过 `internal/infra/ffexec`：

- 使用 `exec.CommandContext` 和参数数组，不使用 shell 字符串拼接；
- stdout / stderr 分开捕获并设置输出上限；
- 每个操作有独立 timeout / context；
- 超时或取消时按平台策略尽力终止进程树；
- 记录必要的退出码、耗时和输出摘要/hash；
- 不把完整、可能含敏感路径或异常内容的 stderr 无差别写入日志。

Windows 与 Linux 的进程树终止实现不同。当前文档描述的是“尽力终止”，不得承诺操作系统在所有环境下都能强制清理全部子进程。新增进程抽象必须有测试注入的实际需求，不能仅为了接口数量增加 `Runner` 接口。

## 7. 安装与事务边界

当前安装布局的主要元素：

```text
<data-root>/
├─ apps/<provider>/<release-tag>/<sha256-prefix>/
├─ current                     # symlink / junction / fallback pointer
├─ downloads/
├─ cache/capabilities/
├─ journal/
├─ tmp/
└─ providers.toml
```

典型业务路径由命令组合多个 feature：

```text
resolve release
    ↓
fetch archive (when needed) → verify SHA-256
    ↓
extract into temporary directory → validate FFmpeg trio
    ↓
write installation metadata → switch current pointer
    ↓
write/update journal → optional env update
```

具体命令参数可能让用户提供已经存在的 release JSON 或 artifact 路径，因此上图表达能力流程，不代表所有命令调用都必须执行全部步骤。

`download` 与 `install` 是独立命令，也存在 install 路径中按参数获取归档的组合行为；实现和 HOWTO 必须统一说明，不能在文档中绝对声称 install 永远不触发下载。

### 7.1 DataRoot 事务锁

- 当前 DataRoot 事务锁的唯一生产者所有者已收拢至 `internal/app`（涵盖 `Install`、`Uninstall`、`Upgrade`、`OneKeyInstall`、`OneKeyUninstall`、`EnvApply`、`EnvRollback`、`JournalRollback` 事务）。
- `internal/feature/{install,env,journal}` 不自行获取 DataRoot 事务锁。
- `internal/cli` 不直接 import `internal/infra/lock`。
- `download` 的下载文件提交、`journal` 文件级锁和 `selfupdate` 的 executable 更新互斥锁（`.update.lock`）按各自锁语义独立，不与 DataRoot 锁混用。

## 8. 文件写入与锁语义

文件操作不能因为函数名相似都收敛为一个 `AtomicWrite`。至少需要保留以下不同语义：

| 语义 | 当前典型用途 | 必须保留的属性 |
|---|---|---|
| 临时文件 + rename 替换 | install metadata、shell 等普通文件写入 | 临时文件与目标位置关系、mode、rename 行为和失败清理 |
| 带文件锁写入 | journal、部分 cache / provider 配置 | 跨进程串行化；不等于 temp+rename 原子替换 |
| 下载目标提交 | download 的目标文件与 `.bak` 恢复 | 并发提交检查、唯一备份、失败恢复 |
| Self-update FileOps | CLI 可执行文件替换与恢复 | 注入能力、阶段状态与 rollback 语义 |
| 链接替换 / 预留 | current symlink / junction | 链接类型、目标解析、Windows junction 与 symlink 差异 |

任何共享文件系统抽象必须先写明支持的语义、平台保证、失败行为和调用方，再迁移真实调用点。尤其不能：

- 用 `lockedfile.Write` 替换下载提交逻辑；
- 用简单 rename 替换 journal 的跨进程互斥；
- 把普通文件 rename 和 symlink / junction replace 合为同一函数；
- 删除 `selfupdate.FileOps` 测试注入；
- 声称所有 Windows 文件系统都具有已验证的原子替换或掉电持久性。

## 9. 网络与 URL 安全边界

网络调用至少分成不同风险域：

1. **官方控制平面 API**（例如 GitHub Releases）：按受限 HTTPS 策略处理，谨慎保留 loopback 测试例外、host/userinfo 检查、redirect 约束和 token 脱敏。
2. **用户自定义资源来源**（direct / directory）：当前支持用户显式提供的 HTTP/HTTPS 地址；对这类来源强行套用“仅 HTTPS 或 loopback HTTP”的严格策略会改变现有契约。
3. **归档下载**：流式写文件、校验摘要、控制体积；不能用小文本抓取 helper 替代。
4. **小型文本 / 元数据抓取**：checksums、latest 元数据等可以考虑统一有界读取，但必须保留调用方 HTTP client、TLS、代理、超时、认证、重试和错误码语义。

重构网络策略时，至少区分：

- URL 单点校验（scheme / host / userinfo）；
- redirect 目标校验；
- 整条 redirect chain 的 downgrade 约束；
- 调用方自定义 `CheckRedirect` 回调；
- `http.ErrUseLastResponse` 的标准库语义。

不得把“所有重定向使用同一套规则”作为未经验证的默认。尤其要测试回调改写 `req.URL` 的情况，避免项目校验被调用方回调绕过。

**完整 SSRF 防护目前不属于本架构文档的既有保证**。DNS 解析后的私网 / metadata IP 约束、DNS rebinding、代理环境变量和自托管服务放行策略，需要单独安全设计。

## 10. 依赖策略与当前 go.mod

当前仓库 `go.mod` 声明 `go 1.27.5`；截至 `v1.3.4` 实测记录 **38 个直接依赖、28 个间接依赖（共 66 个非主模块）**；

完整版本与许可证清单以 `go.mod` / `go.sum` / `THIRD_PARTY_NOTICES.md` 与 [`ADR-0002`](adr/0002-dependencies.md) §8 为准。

主要落点：

| 用途 | 当前采用 |
|---|---|
| CLI / Shell 分词 | `github.com/urfave/cli/v3`、`github.com/mattn/go-shellwords`、`mvdan.cc/sh/v3` |
| TOML 1.1 | `github.com/pelletier/go-toml/v2` |
| HTTP 重试 / HTTP/3 / GitHub API / DOM 解析 | `github.com/hashicorp/go-retryablehttp`、`github.com/quic-go/quic-go`、`github.com/google/go-github/v93`、`github.com/PuerkitoBio/goquery`、`github.com/antchfx/htmlquery`、`golang.org/x/net` |
| 日志 / TTY / 表格 / 进度条 / 美化 | `log/slog` + `github.com/lmittmann/tint`、`github.com/mattn/go-isatty`、`github.com/jedib0t/go-pretty/v6`、`github.com/vbauerster/mpb/v8`、`github.com/tidwall/pretty`、`github.com/dustin/go-humanize` |
| 并发 / 文件锁 / 缓存 | `golang.org/x/sync`、`github.com/alitto/pond/v2`、`github.com/gofrs/flock`、`github.com/maypok86/otter/v2` |
| 硬件 / 系统 API / 平台基线 | `golang.org/x/sys`、`golang.org/x/mod`、`github.com/ebitengine/purego`、`github.com/klauspost/cpuid/v2`、`github.com/shirou/gopsutil/v4`、`github.com/jaypipes/ghw`、`github.com/Microsoft/go-winio`、`github.com/moby/sys/{mountinfo,sequential,symlink,user}` |
| Archive / 媒体与字幕 | `github.com/klauspost/compress`、`github.com/ulikunitz/xz`、`github.com/asticode/go-astisub`、`github.com/gabriel-vasile/mimetype` |
| JSON schema / 测试 | `github.com/santhosh-tekuri/jsonschema/v6`、`github.com/stretchr/testify`、`github.com/rogpeppe/go-internal` |

> 说明：`sethvargo/go-retry`、`golang.org/x/term`、`golang.org/x/time/rate` 已不在 `go.mod` 中；
>
> HTTP 幂等重试由 `hashicorp/go-retryablehttp` 统一封装在 `internal/infra/netpolicy/retry.go`。

依赖治理原则：

- 不为了抽象引入新第三方依赖；
- 新 package 至少要有清晰职责和两个以上真实使用点，或有明确边界收益；
- 避免一函数一 package；
- 禁止超级 `common` / `util` / `utils`；
- 依赖方向必须可通过 `go list` 自动核验；
- license 清单与实际模块清单保持一致。

## 11. 测试与质量门禁

现有测试体系由 Go package tests、命令行为测试以及独立 E2E 组成。

截至 `v1.3.4` 包含 **147 个 `*_test.go`**，并配套 `testscript`、`testcontainers-go`（独立子模块 `test/containers`）、`pytest`（16 个 E2E/回归/快照/基准文件）、Robot Framework、Bats 和 4 平台真实环境 CI 测试。

既有测试能力：

| 测试边界 | 当前注入能力 | 观察 / 约束 |
|---|---|---|
| HTTP | 多个 package 支持注入 `*http.Client` 或 fetch 函数 | 较好，但策略与客户端构造重复；不应丢失 Transport/TLS/Proxy 配置 |
| Clock | 个别 options / resolver 可注入 Now 或 Sleep | 不完整；不要为格式化时间建立全局时钟框架 |
| Filesystem | `selfupdate.FileOps` 可注入；其他包多直接使用 `os.*` | 迁移文件 API 前先补行为测试 |
| Environment | `platform.EnvStore` 与 rollback 测试路径 | 保留平台差异和回滚语义 |
| Progress | 输出侧有 progress 实现 | 将接口移至使用方，不让 feature 依赖 output |
| Process runner | `ffexec.Runner` 是配置 struct | 只有出现具体测试缺口时才考虑窄接口 |

**覆盖率基线不能使用失败命令生成的部分数字。** 既有 ADR 记载：`go test -coverprofile=... ./...` 曾因 CLI testscript 的 stderr 断言失败，部分 `67.3%` 并非完整、可信基线。

该问题应先在固定 commit 上复现并修复，再采集完整覆盖率。

### 11.1 每次重构至少执行

```bash
gofmt -w <changed-go-files>
go test ./...
go vet ./...
go build ./...
CGO_ENABLED=0 GOAMD64=v2 GOOS=windows GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOAMD64=v2 GOOS=linux GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOARM64=v8.0 GOOS=linux GOARCH=arm64 go build ./...
CGO_ENABLED=0 GOARM64=v8.0 GOOS=darwin GOARCH=arm64 go build ./...
```

涉及并发、重定向、归档和事务状态时还必须执行相应 race / fuzz / 故障注入 / 跨平台 E2E。不能把“之前某 commit 测试通过”当作本 PR 的测试结果。

## 12. 文档的权威来源

| 内容 | 权威来源 |
|---|---|
| 命令、参数、全局 flags | `internal/cli` 实现 + `docs/reference/CLI_SCHEMA.md` |
| JSON 结构和示例 | `internal/core/model`、`internal/core/contracts`、`docs/reference/schemas/` |
| 错误码 | `internal/core/errors` + `docs/reference/ERROR_CODES.md` |
| Provider / release 行为 | `internal/feature/provider/*`、`internal/cli/resolve.go` + `PROVIDERS.md` |
| data-root / 文件布局 | `internal/infra/paths`、`internal/infra/config` + `ENVIRONMENT.md` |
| 环境变量 / 平台行为 | `internal/feature/env`、`internal/infra/platform` + `PLATFORM_ENVIRONMENT.md` |
| 架构及依赖关系 | 本文件 + ADR-0004 |
| 构建依赖 | `go.mod` / `go.sum` + ADR-0002 |

文档、注释、CLI help 和源码发生冲突时，先确认代码与冻结测试的实际行为，再在同一改动内修正文档；不要在架构文档中复制未经验证的命令默认值。

## 13. 重构架构不变量（Stage 1–4 已落地）

以下架构约束已在 `refactor/modular-cleanup` 分支落地并由 `go list` 与测试持续验证：

1. `cmd/one-more-ffmpeg` 保持薄入口（`run()`）；

   `internal/cli` 负责 CLI 展示与组合，直接依赖内部包数由 22 降至 19（不再直接 import `lock`、`checksum`、`install`、`platform`）。
2. `internal/app` 承担 `install` / `uninstall` / `upgrade` / `onekey` / `env` / `journal` 跨模块写事务，并作为生产代码中唯一持有 `lock.DataRoot` 的包；

   单模块命令仍由 CLI 直接调用 `feature`。
3. `internal/core/{errors,model,buildinfo}`、`internal/infra/output` 与 `internal/testutil` 均保持零内部依赖。
4. `internal/infra/platform` 不依赖任何 feature 或 `core/model`（仅依赖 `core/errors`）。
5. `internal/core/contracts` 不依赖 `cli` 或 `feature/capabilities`（仅依赖 `core/errors` 与 `core/model`）。
6. `internal/feature/download` 与 `internal/feature/selfupdate` 通过局部进度接口解耦 `infra/output`，由 `cli` 注入 `output.NewProgress`。
7. `internal/feature/{install,env,journal}` 不自行获取 DataRoot 事务锁；由 `internal/app` 在最外层统一加锁。
8. `selfupdate` 通过 `lock.FilePathWithTimeout` 对目标可执行路径持有独立更新互斥锁，不与 DataRoot 锁混用。
9. `internal/infra/netpolicy` 显式区分 Strict（控制平面 HTTPS）与 Custom（允许自定义 HTTP/HTTPS）策略，并先校验 redirect 目标合法性再判定最大跳数、阻止跨链降级并验证自定义回调后的 `req.URL`。
10. `internal/infra/fsatomic` 封装 temp + Sync + Chmod + Rename 语义，不篡改 `lockedfile`、下载 `.bak` 提交、`selfupdate.FileOps` 与 `platform` 链接替换语义。
11. `internal/deps` 等 dead code 及冗余 `cache/fileio.go`、`github.LatestRelease`/`ReleaseByTag`、`selfupdate.Options.Now`、`platform.LinkKind` 已移除；

    `cache.Store` 已实际接入 `feature/capabilities`。
12. 对外 CLI JSON v1（23 个冻结命令 / 24 个 `/v1` schema）、错误码与安装目录布局保持完全兼容。
13. `infra/output` 使用 `vbauerster/mpb/v8` 渲染 TTY 进度条（`Wait()` 通过 `sync.Once` 串行刷新）；

    `selfupdate` 在替换可执行文件后先 flush 进度输出再删除旧备份，并在 Windows 下把被占用的 `.old` 备份留待下次 `update` 自动清理。

## 14. 目录重组与实测规模（v1.3.4 基线）

源码采用 `internal/{core,infra,app,feature,cli,testutil}` 分层结构（**40** 个 Go package，新增 `feature/hardware`、`feature/preflight`、`feature/provider/martinriedl` 与 `feature/provider/martinriedl/parser`；
非测试 Go 文件按职责模块化拆分，个别解析/安装核心文件约 450–600 行），
另设独立按需容器测试子模块 `test/containers/`（`testcontainers-go`）。
