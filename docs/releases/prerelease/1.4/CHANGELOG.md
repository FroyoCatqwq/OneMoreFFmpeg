# 预览版变更日志（1.4.x）

> 本文件记录 `v1.4.x` 系列的所有预览版（`pre*`）。稳定版见 [`../../stable/1.3/CHANGELOG.md`](../../stable/1.3/CHANGELOG.md)。
>
> **重大变更提醒（`v1.3` 及更早版本用户必读）**：`v1.4` 属于架构与数据契约大版本升级，包含不兼容变更。**从 `v1.3.x` 或更早版本升级/重新安装到 `v1.4` 时，不仅要卸载旧版，还必须彻底清理 OneMoreFFmpeg 数据目录**（Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；Linux/macOS：`~/.local/share/onemoreffmpeg` 或 `$XDG_DATA_HOME/onemoreffmpeg`；或自定义 `ONE_MORE_FFMPEG_HOME`），再重新安装 `v1.4`。`jq` 与 `ripgrep` (`rg`) 保持为可选外部工具，如需使用请由用户自行安装并配置到系统 `PATH`。
>
> **功能冻结声明（Feature Freeze）**：自 **`v1.4.0-pre10`** 起，`v1.4` 系列进入**大功能冻结**阶段；后续 `v1.4.0-pre*` 预览版仅接收安全漏洞修复、Bug 修复、稳定性/回归测试补强与文档勘误，不再引入新的大功能。

## [1.4.0-pre11] - 2026-12-20（安全加固、依赖升级与 openEuler 20.03 实测修复）

> 本版本处于 `v1.4` 大功能冻结期（Feature Freeze），专注安全审计加固、边界 Bug 修复、依赖升级与最低基线实机验证。

### 修复（Fixed）
- **修复 `one-install --system --authorize-system --overwrite-system-ffmpeg --dry-run` 误报 `OMF-E5009`**：
  - 在 `--dry-run` 预览阶段，由于归档尚未实际下载与解压，目标 `apps/.../<hash>/bin` 目录尚不存在；现改为在 dry-run 模式下自动回退返回预期三件套列表（`ffmpeg`/`ffprobe`/`ffplay`）的预览结果，同时保留 `--apply` 阶段的严格源二进制校验。
  - 补充单元测试 `TestOverwriteSystemFFmpegTrioDryRunWithoutExtractedSource`。

### 安全加固与工程质量（Security & Quality）
- **取消 `.golangci.yml` 中的宽泛 `gosec` 全局排除**：
  - 移除 `G103|G104|G115|G204|G301|G302|G304|G306|G702|G703` 统一屏蔽规则，改为全仓三端（Linux / Windows / macOS）逐条审计。
  - **权限收紧（真实安全加固）**：`serve` Unix Domain Socket 权限由 `0o666` 收紧为 **`0o600`**、目录由 `0o755` 收紧为 **`0o700`**（仅限当前用户进程连接）；`<data-root>` 目录统一收紧为 **`0o750`**，状态/配置/下载临时文件统一收紧为 **`0o600`**。
  - **整型溢出防护（`G115`）**：修复 14 处整型转换（权限掩码、PID/FD `math.MaxInt32` 边界校验、`uint32` 缓冲区常量、负值钳位与 darwin `EPIPE` 直接比对）。
  - **细粒度排除与 CI 审计清单**：必要例外全部改为带原因的行内 `// #nosec <规则> -- <原因>`（`G103` 严格限定至 4 个 Win32 FFI 文件），并在 CI 新增 `security exclusion inventory (gosec & #nosec)` 门禁，输出完整排除清单并拦截无原因的 `#nosec`。
- **修复 `.dockerignore` 路径不一致与 CI 卫生检查**：
  - 将误写的 `tests/e2e/results/` 统一为 `test/e2e/results/`，补齐 `site/`、`.cache/`、`**/__pycache__/`、`**/.pytest_cache/`、`*.pyc` 等忽略项，并在 CI 新增 `Docker context & .dockerignore hygiene check` 门禁。

### 依赖与文档（Dependencies & Docs）
- 升级 Go 直接依赖 `github.com/quic-go/quic-go` 至 **`v0.67.0`**，同步刷新主模块与 `test/containers` 间接依赖及 `THIRD_PARTY_NOTICES.md`。
- 同步更新 `SECURITY.md`（受支持版本 `v1.3.5` + `v1.4.0-pre11` 及最新安全边界）与项目主 `README.md`（对齐最新文档结构）。
- 完成最低基线环境 **openEuler 20.03 (LTS-SP4)**（`Linux 4.19`、`glibc 2.28`、`x86-64-v2`、1.4 GiB RAM）实机全链路验证（`one-install --speed-test`、`0750/0600/0700` 权限实测、`preflight`、`serve` UDS、`mcp serve`、`completion`、`one-uninstall`）。

## [1.4.0-pre10] - 2026-12-20（大功能冻结 / Feature Freeze）

> **重要提醒（Feature Freeze）**：自 **`v1.4.0-pre10`** 起至 **`v1.4.0` 正式版**，大特性与大功能正式冻结！
> 接下来的 `v1.4.0-pre*` 预览版将专注于反复实机测试、漏洞修复、Bug 修复与文档打磨，不再引入新的大功能。

### 架构与性能（Architecture & Performance）
- **子包解耦与分层边界守卫加固**：
  - 将大模块进一步拆分为职责单一的子包：`internal/feature/capabilities/checkargs`、`internal/feature/preflight/{input,verify}` 与 `internal/cli/{render,compcatalog}`（全仓 51 个 Go Package）。
  - 同步补强 `architecture_boundary_test.go` 强制单向依赖，并保持代码健康度零棘轮。
- **L2 Zstd 压缩磁盘缓存 + L1 `otter/v2` 长生命周期缓存池（`internal/infra/cache`）**：
  - 磁盘缓存默认升级为原子写入的 `.json.zst`（Zstd 压缩，透明兼容读取旧 `.json` 并按需清理，内置 64 MiB 解压炸弹上限防护）。
  - 新增并发安全 `cache.Pool` 复用 `otter/v2` L1 内存缓存，让 `serve` 与 `mcp serve` 等常驻进程跨请求直接命中热缓存。

### 新增功能（Added — `[EXPERIMENTAL]`）
- **只读 MCP stdio 服务端（`one-more-ffmpeg mcp serve`，`internal/mcp`）**：
  - 基于官方 `github.com/modelcontextprotocol/go-sdk` 提供 7 个只读 MCP 工具：
    `ffmpeg_detect`、`ffmpeg_hardware_profile`、`ffmpeg_doctor`、`ffmpeg_capabilities_list`、`ffmpeg_capabilities_topic`、`ffmpeg_capabilities_check_args`、`ffmpeg_preflight`。
  - 全链路强制只读与安全边界：拦截网络协议、UNC/SMB 路径、控制字符与危险 FFmpeg 写盘参数。
- **Connect-RPC v2 `RawPayload` 原生 CBOR 线编码（`pkg/rpcclient/raw_payload.go`）**：
  - `ExecResult.Payload`、`ExecResult.Frames` 与 `StreamFrameMessage.Frame` 切换为 `RawPayload`。
  - JSON 模式零拷贝透传，CBOR 模式直接编码为原生 CBOR Map/Array/64 位整型而非 `bstr`，消除二次 JSON 解析并内置重复键与 32 层最大嵌套深度防护。
- **全动态镜像站发现（Brotli + Akams Next.js）与下载前实测速（`--speed-test`）**：
  - 引入纯 Go、零 CGO、持续维护的 `github.com/andybalholm/brotli v1.3.0` 解码阿里云 ESA 强制返回的 `Content-Encoding: br` 响应，修复 `git.hiwiki.org` 解析（实测发现 71 个活节点）。
  - 废弃已失效的 `api.akams.cn`，改由 `https://github.akams.cn/` 动态提取 Next.js 静态 Chunk 并解析 `{label:"contribute"|"search", value:"..."}` 镜像节点（零硬编码 Hash/域名，实测发现 86 个节点，合并去重 94 个活节点）。
  - 彻底清空硬编码第三方镜像列表 `DefaultGitHubMirrors`，离线时自动回退直连 GitHub。
  - 在 `download`、`install`、`one-key-install-ffmpeg`、`upgrade` 新增显式 **`--speed-test`** 标志：下载前并发对直连与头部动态镜像执行 128 KiB Range GET 真实吞吐测速（自动过滤 HTML 错误页与超时节点），优先选用最快的有效镜像。
- **允许受控覆盖系统级 FFmpeg 三件套（`--overwrite-system-ffmpeg`）**：
  - 在 `install`、`one-key-install-ffmpeg`、`upgrade` 新增 **`--overwrite-system-ffmpeg`**。
  - 强制四重护栏：必须同时传入 `--system --authorize-system`（否则 `OMF-E7005`）；`--apply` 时强制校验真实 OS Administrator/root 提权（`platform.IsElevated()`，否则 `OMF-E6003`）；受保护的系统/包管理器目录（`/usr/bin`、`/opt/homebrew/bin`、`C:\Windows\System32` 等）额外要求显式 `--force`；替换前自动将既有 `ffmpeg`/`ffprobe`/`ffplay` 备份至 `<DataRoot>/backups/system-overwrite-<journalID>` 并写 Journal，失败自动还原。

### 全仓 `encoding/json` v1 → `encoding/json/v2` 迁移（Migration）
- **生产代码 100% 清零 `encoding/json` v1**：
  - 将全仓剩余全部 **37 个生产 Go 文件**统一迁移至 Go 1.27 原生 **`encoding/json/v2`** 与 **`encoding/json/jsontext`**。
  - 借助 Go 1.27 中 `encoding/json.RawMessage` 与 `jsontext.Value` 的类型别名等价特性，`pkg/rpcclient` 对外 API 保持 **100% 源码兼容**。
  - 逐项加固 v2 语义差异：`warningKey` 显式启用 `json.Deterministic(true)`；macOS `system_profiler` 解析显式启用 `json.MatchCaseInsensitiveNames(true)`；`client_raw.go` 与 `raw_payload.go` 改用 `jsontext.NewDecoder` 原生解析 64 位精确整型并拒绝尾随垃圾数据与重复键。

### 审计修复与安全加固（Fixed & Security）
- **修复 `pkg/rpcclient` 无重试模式下的错误包装不一致**：`MaxRetries == 0` 时与重试路径一致解包内部 `transientTransportError`。
- **修复 `internal/rpc/server_engine.go` NDJSON 帧序列化错误静默丢弃**：`json.Marshal(frame)` 失败时返回结构化错误而非静默跳过。
- **补齐 RPC 端 `Preflight`/`Exec` 的 UNC/SMB/CIFS 路径拦截**：对齐 MCP 安全基线，阻断 `\\server\share`、`//server/share`、`smb://`、`cifs://`。
- **清理仓库根目录残留临时文件** `half-owner-reduce`；`/healthz` 改用 `json.MarshalWrite` 消除 `gosec` G705 告警。

### 测试与文档（Testing & Docs）
- 补齐 `server_security_test.go`、`server_cbor_wire_test.go`、`raw_payload_test.go`、`cache/{zstd,bench}_test.go`、`mirror_speedtest_test.go`、`system_overwrite_test.go`、`internal/mcp/*_test.go` 与 `test/e2e/test_mcp_e2e.py`（36 个 Python E2E 模块，覆盖 57 个可见命令 / 496 个参数槽位）；并补齐 `--usage`（`--speed-test` / `--overwrite-system-ffmpeg`）与 `--request-timeout` 补全候选（`30s`/`60s`/`2m`/`5m`）。
- 全站文档全面重构与审校：拆分 `HOWTO.md`（4 篇专题上手）与 `USAGE.md`（4 篇功能手册），归档 `ADR-0001` / `ADR-0004` 至「历史与归档文档」，删除 `ADR-0002` 并精简依赖原则，统一 `ARCHITECTURE.md` / `V14_TECH_DEEP_DIVE.md` / `E2E_TESTING.md` 至最新 `v1.4.0-pre10` 架构，并在全站醒目提醒 `v1.3` 及更早版本升级必须彻底清理数据目录。
- 完成 Windows 与 WSL2 Arch Linux 双系统全量验证（`golangci-lint` 0 issues、Go `-race` 0 竞态、Python E2E、三平台零 CGO 编译、`zensical build --clean` 全绿）。

## [1.4.0-pre9] - 2026-12-20

### 破坏性变更与体验改进（Breaking / UX）
- **消除参数与自动补全命名冲突**：
  - `client` 传输线编码标志 `--codec` 重命名为 **`--rpc-codec`**（`json` | `cbor`），与 `preflight --codec`（FFmpeg 编码器）彻底隔离，修复 `client --codec <TAB>` 误补全 FFmpeg 编码器列表的问题。
  - 根级原子文件输出标志 `--output` 重命名为 **`--output-file`**，与 `--output-format` 清晰区分。
  - 独立过滤 `serve` / `client` 子树自动补全：隐藏不适用的 `--where` / `--output-file`，补齐 `--rpc-codec`、`--endpoint`、`--listen` 与 `client call <procedure>` 的 9 个 Unary Procedure 补全。
- **改善 `client call` 传参体验（专治 PowerShell 引号剥离）**：
  - 新增 **`--params-file <path>`**（自动剥离 Windows PowerShell 5.1 UTF-8 BOM、限制 32 MiB、拒绝目录）并支持 **`--params -`** 从 stdin 管道读取 JSON；当 `--params` 非法 JSON 时附带 PowerShell 排障提示。
- **`--where` 本机专用边界与 CBOR/CBOR-Seq 实验性支持**：
  - 明确 CLI `--where` 与 `--output-file` 仅限本机命令：在 `serve` / `client` 上误传时显式返回 `OMF-E7001`，远程过滤统一通过 RPC 请求体 `"where"` 字段传递。
  - 实验性放开 `--where` 对 `--output-format cbor` 与 `cbor-seq` 的支持（与 JSON/NDJSON 同构过滤并保留 TTY 防二进制刷屏护栏，新增 1024 字节长度与 NUL 字符校验）。

### 新增与修复（Added / Fixed）
- **类型化 RPC 实验性支持 `ndjson` 与 `installation_id`**：
  - 为 `SimpleQueryParams`、`CapabilitiesListParams`、`PreflightParams` 补齐 `output_format`（支持 `"json"` 或实验性 `"ndjson"` 返回 `frames` 数组）；为 `CapabilitiesListParams` 与 `PreflightParams` 补齐 `installation_id` 字段透传。
- **修复 CBOR 模式下 `CallRaw` 的两处序列化缺陷（`pkg/rpcclient/client_raw.go`）**：
  - 修复 `client --rpc-codec cbor call ...` 将 `ExecResult.Payload` / `Frames`（`json.RawMessage`）编码为 Base64 字符串的问题；
  - 修复 `CallRaw` 发送带整型参数（如 `limit`、`timeout_ms`）的 JSON 到 CBOR 服务端时因 `float64` 被服务端拒收的问题。

### 安全加固（Security）
- **RPC 远端只读白名单与注入防御（`internal/rpc/server_security.go`）**：
  - `Exec` / `ExecStream` 仅允许只读查询命令（`version`、`detect`、`validate`、`capabilities`、`hardware`、`preflight`、`doctor`），拒绝 `install` / `uninstall` / `upgrade` / `update` / `download` / `env` / `journal` / `provider` / `completion`、递归 `serve` / `client` 及前导标志绕过（如 `["--quiet", "serve"]`）。
  - 拦截单/双横杠危险标志（`--output-file`/`-output-file`/`--output`/`--cache-dir`/`--proxy`/`--github-mirror`/`--scan`/`--roots`/`--recursive`/`--help`/`--usage`/`--generate-shell-completion`）、控制字符（NUL/CR/LF）、超大参数列表及 `Preflight`/`Exec` 网络/嵌套协议输入（`http://`/`https://`/`file://`/`pipe:`/`concat:` 等 SSRF 防护）。
- **`capabilities check-args` 实测沙箱加固（`internal/feature/capabilities/check_args_security.go`）**：
  - 实测探针阶段自动拦截 `-report`、`-vstats_file`、`-progress`、`-passlogfile`、`-sdp_file`、`-dump_attachment`、`-segment_list`、`-hls_segment_filename`、`-filter_script`、`-filter_complex_script`、`-protocol_whitelist`、`-f tee`/`-f fifo`、网络 URL 输入及 `movie=`/`amovie=`/`sendcmd`/`zmq`/`drawtext=textfile=`，防止越权写盘或外连。

### 测试与文档（Testing & Docs）
- 新增 Go 安全与回归测试（`internal/rpc/server_security_test.go`、`internal/feature/capabilities/check_args_security_test.go`）与 Python E2E 安全/体验套件（`test/e2e/test_rpc_security_and_ux_e2e.py`），并完成 **Windows ↔ WSL2 Arch Linux 双向 4 套实机联调**（明文 HTTP/1.1+h2c 与 TLS 1.3 QUIC HTTP/3 → HTTP/2 → HTTP/1.1 全部通过）。
- 更新 `docs/reference/RPC_AND_NETWORKING.md`（补充 PowerShell 5.1/7 警告、推荐 Postman / resterm 及 `.http` 模板、安全模型与实验性 `ndjson`）、`WHERE_EXPRESSIONS.md`、`CLI_SCHEMA.md`、`ERROR_CODES.md`、各指南、man 手册与 `omf-docgen` 自动生成文档。

## [1.4.0-pre8] - 2026-12-20

### 修复（Fixed）
- **GitHub Actions `quality-e2e`（`macos-15`）修复（`.github/workflows/e2e.yml`）**：
  - 将 `Bats e2e (POSIX)` 步骤的 `bats-core` 拉取由易受 git 凭据提示与瞬时网络中断影响的 `git clone` 改为下载锁定 Tag（`v1.14.0`）的 GitHub Release Tarball（带 `curl --retry 5 --retry-delay 2 --retry-all-errors`），消除 `macos-15` 上 `fatal: could not read Username for 'https://github.com': Device not configured`（exit 128）失败。
- **GitHub Release 预览版文档链接修复（`.github/workflows/release.yml`）**：
  - 修正预览版 Release Notes 底部自动拼接的变更日志与文档链接：预览通道（`prerelease`）指向 `blob/master/...`（解决先前指向 `blob/stable/...` 导致 `1.4` 预览版变更日志 404 的问题），正式通道（`stable`）继续指向 `blob/stable/...`，并附加在线文档站入口链接。

### 文档（Docs）
- **重写并大幅扩充网络通信详尽手册（`docs/reference/RPC_AND_NETWORKING.md`）**：
  - 完整记录实验性 Connect-RPC v2（`omf.rpc/v2`）的总体架构图、平台支持矩阵、5 种典型连接/部署拓扑（本机 Named Pipe/UDS、自签 TLS 1.3、自定义 SAN 证书、macOS 客户端连远端、明文开发模式）、服务端 12 项参数与 `--ready-file` 精确字段（修正 `tls_sha256`）、Connect Unary 与 Server-Streaming 5 字节帧封包规范、11 个 Procedure 完整请求/响应契约、6 种语言/工具调用实战（`one-more-ffmpeg client`、修正可编译的 Go `pkg/rpcclient` 示例、`curl`、Python `httpx` 流式解析、TypeScript `fetch`、PowerShell `Invoke-RestMethod`）、安全边界、环境变量与排错 FAQ。
- **全量同步中文文档站（`https://froyocatqwq.github.io/OneMoreFFmpeg/`，`master` 分支）至 `v1.4.0-pre8`**：
  - 更新 `zensical.toml`（站点描述版本与导航栏“网络通信与 Connect-RPC v2（实验性）”）、`README.md`、`docs/README.md`、`docs/guides/{INSTALL,HOWTO,USAGE,INTEGRATION,MIGRATION}.md`、`docs/reference/{CAPABILITIES,CLI_SCHEMA,CUSTOM_URL_SPEC,DETECTION_AND_VALIDATION,ENVIRONMENT,ERROR_CODES,PLATFORM_ENVIRONMENT,PROVIDERS,SYSTEM_REQUIREMENTS,VERSIONING,WHERE_EXPRESSIONS,schemas/README.md,man/one-more-ffmpeg.1}`、`docs/development/{ARCHITECTURE,TECHNICAL_NOTES,V14_TECH_DEEP_DIVE,DEVLOG_AND_RANTS}.md`，清除所有落后版本号与旧版 JSON-RPC 2.0 过时描述。

## [1.4.0-pre7] - 2026-12-20

### 架构与解耦（Architecture）
- **核心业务引擎与 CLI / RPC 彻底解耦（`internal/engine`、`internal/engine/enginetest`）**：
  - 将 `version`、`hardware`、`detect`、`doctor`、`capabilities`、`preflight` 核心逻辑抽离为独立的 `engine.Service` 接口与默认实现，将契约 v2 渲染器提升至 `internal/core/contractv2`。
  - 拆分测试代码并抽出 `internal/engine/enginetest`，保持 `internal/testutil` 零内部依赖；新增 AST 分层架构守卫测试 `internal/core/contracts/architecture_boundary_test.go`，强制验证 `pkg/rpcclient`、`internal/core/*`、`internal/engine` 与 `internal/cli`/`internal/rpc` 依赖单向性。

### 新增与破坏性变更（Added / Breaking — `[EXPERIMENTAL]`）
- **`[EXPERIMENTAL]` Connect-RPC v2（`omf.rpc/v2`）替换原 JSON-RPC 2.0（`omf.rpc/v1`）**：
  - 引入 `connectrpc.com/connect/v2 v2.2.0`（纯 Go 泛型无 Protobuf 绑定），暴露 11 个 `/omf.v2.Service/*` Procedure（9 个 Unary：`Ping`/`Methods`/`Version`/`Hardware`/`Detect`/`Doctor`/`CapabilitiesList`/`Preflight`/`Exec`；2 个 Server-Streaming：`ExecStream`/`PreflightStream`），只读 Procedure 直接调度 `internal/engine.Service`。
  - 原生支持 `json`（默认）与 `cbor`（`--codec cbor`）双线编码与 `gzip` 压缩；保留 `GET /healthz` 轻量健康检查与 Connect 标准 CORS 头。
  - 新增零 `internal/` 依赖的公开实验性 Go 客户端包 `pkg/rpcclient`（集成 `failsafe-go` 幂等重试与 `iter.Seq2` 流式读取）。
- **`[EXPERIMENTAL]` TLS 1.3 加密传输与 HTTP/3 → HTTP/2 → HTTP/1.1 自动回退**：
  - `serve --listen https://host:port` 支持 `--tls-cert/--tls-key` 与开发自签 `--tls-self-signed --tls-ca-out`，同时监听 UDP/QUIC（HTTP/3）与 TCP（HTTP/2 + HTTP/1.1）并下发 `Alt-Svc`；支持 `--disable-http3` / `--disable-http2` 协议降级开关；Windows `:0` 端口绑定采用 UDP-first 双栈策略自动避开 Hyper-V/WSL2 保留 UDP 端口段。
  - `client`（与 `pkg/rpcclient`）支持 `--tls-ca`、`--tls-insecure-skip-verify`、`--disable-http3`、`--disable-http2`，首次连接通过 `1.5s` 只读 `GET /healthz` 幂等探测 QUIC，遇 UDP 黑洞自动回退 TCP HTTP/2 → HTTP/1.1（绝不重放非幂等 POST）。
- **恶劣网络故障注入测试（`internal/rpc/server_faults_test.go`、`test/e2e/test_rpc_fault_injection_e2e.py`）**：
  - Go 与 Python 真实二进制双端覆盖 **100% UDP 黑洞强制 H3→H2 回退（含 CBOR）、20% UDP 丢包+抖动、400ms–500ms 高延迟（紧超时速败与宽超时成功）、TCP RST 瞬断重试恢复、流式半截断断连与服务端并发槽位回收**。

### 文档（Docs）
- 全面更新内置 `--usage`、`docs/reference/RPC_AND_NETWORKING.md`、`README.md`、`docs/README.md`、`docs/guides/{USAGE,INTEGRATION,MIGRATION}.md`、`docs/reference/{CLI_SCHEMA,ENVIRONMENT,CLI_REFERENCE,AUTOGEN_SUMMARY}.md`、`docs/development/{ARCHITECTURE,E2E_TESTING}.md`、`test/README.md` 与 `ADR-0002`，明确标注 Connect-RPC v2、TLS 1.3 HTTP/3 回退、CBOR 与 `pkg/rpcclient` 为 `[EXPERIMENTAL]`。

## [1.4.0-pre6] - 2026-12-19

### 新增（Added）
- **RPC 与网络通信专项强化测试（`internal/rpc/server_protocol_edge_test.go`、`test/e2e/test_rpc_network_and_probing_e2e.py`）**：
  - 补齐 HTTP 方法与 CORS 防护（`GET /rpc` 返回 `405` + `Allow: POST`、`POST /healthz` 返回 `405`、`OPTIONS` 返回 `204`）、JSON-RPC 2.0 Notification（单条与纯通知 Batch 返回 `204`，混合 Batch 静默跳过通知）、Batch 边界（空数组 `[]` 返回 `400`、`64` 条通过、`65` 条超限拦截）、单次请求 `timeout_ms` 超时取消与并发槽位回收、`/stream` 畸形 JSON（`400`）与超大请求体（`413`）拒绝、以及 `ParseEndpoint` 非法地址校验。
  - 新增真实二进制 E2E：验证 `serve` + `client exec --stream` 端到端链路、`omf.exec` / `/stream` 远程执行 `capabilities common-args` 与 `preflight`，以及 `--github-mirror` 明文协议与 `--proxy` 非法地址拦截。
- **`capabilities common-args` / `check-args` / `preflight` 专项深化测试**：
  - 覆盖 `capabilities common-args` 参数交集矩阵（单参数 `-crf`、OR 组 `[-bufsize|-crf]`、AND 组 `[-bufsize,-crf]`、NDJSON + `--limit`、空段拒收）、`capabilities check-args` 并发 `--static-only`（含 Unicode/空格路径与 NDJSON），以及 `preflight` 定向编解码/滤镜/封装格式（`--format mp4`）/字幕模式（`--subtitle-mode`）/`--where` 过滤与负例边界。
- **代码健康度、许可证一致性与文档生成测试门禁**：
  - 新增 Go AST 代码可维护性棘轮门禁（`internal/core/contracts/code_health_test.go`，审计 276 个非测试 Go 文件 / 1,639 个函数）与自动化许可证一致性门禁（`internal/core/contracts/license_sync_test.go`，校验 47 个 `go.mod` 直接依赖与 `THIRD_PARTY_NOTICES.md` / `third_party/licenses/` 同步，并补齐 5 份缺失许可证）。
  - 新增 `cmd/omf-docgen/main_test.go` 与 2 个 Go Fuzzer（`FuzzDynamicWhereExpression`、`FuzzRPCRequestDecodeAndDispatch`，全仓达 11 个 fuzz 目标），均已接入 `.github/workflows/e2e.yml`。
- **CLI 参数分组面向对象重构与零硬编码动态 PBT 全量覆盖**：
  - 基于 Go 1.27 `iter.Seq` + `FlagGroup`/`FlagSet` 移除 25 处子命令对全局 `--no-cache` 的重复声明，将 `--scan`/`--recursive`/`--max-depth` 收口为 `detect` 专属，重写 `omf-docgen` 自动折叠父子继承参数。
  - 在 Go `rapid` 与 Python `Hypothesis` + `Faker` 中落地零硬编码递归 `--where` AST 生成器，覆盖全部 55 个可见命令与 476 个参数槽位。

### 修复与清理（Fixed & Cleaned Up）
- 清理两处遗留的 v1.3 NDJSON 占位测试（`audit_contract_test.go`、`test_audit_matrix_e2e.py`），全面对齐 v2 契约。

### 文档（Docs）
- 更新 `docs/development/E2E_TESTING.md`、`test/README.md`（共 29 个 pytest 模块）与 `docs/development/DEVLOG_AND_RANTS.md`，补充动态属性测试实测输入/输出、专项 RPC/探测测试与工程门禁说明。

## [1.4.0-pre5] - 2026-12-19

### 新增（Added）
- **`[EXPERIMENTAL]` 合并本地 IPC 与明文 HTTP/1.1+h2c JSON-RPC 2.0 服务及客户端（`internal/rpc/`、`one-more-ffmpeg serve`、`one-more-ffmpeg client`）**：
  - 本地 IPC：Windows Named Pipe（Authenticated Users 可读写）与 Linux Unix Domain Socket（`0o666`），支持本机跨用户连接。
  - 明文 HTTP/1.1+h2c：需显式传 `--insecure-http` 启用，自动输出 `OMF-W1008` 安全告警（无 TLS、无鉴权，禁止直接暴露公网）。
  - 开放跨机与跨客户端访问：开启 CORS（`Access-Control-Allow-Origin: *`），提供 `/healthz`、`/rpc`（JSON-RPC 2.0 单次与 Batch：`omf.ping` / `omf.methods` / `omf.exec` 及 6 个便捷查询方法）与 `/stream`（NDJSON 流式执行）。
  - 平台边界：macOS 仅作为客户端使用，运行 `serve` 返回 `OMF-E1001`。
  - 补全高并发背压限流、客户端中途断连取消、半关闭/畸形大包防御与优雅退出测试（Go + Python `httpx` + `hypothesis` + `Faker`）。
- **动态 CLI 命令树自省与 `--where` AST 属性测试底座**：
  - 新增 `omf-docgen -mode cli-tree` 导出全量命令树元数据。
  - 新增 Go `rapid` 与 Python `hypothesis` + `Faker` 动态属性测试（`dynamic_cli_pbt_test.go`、`filter_dynamic_pbt_test.go`、`test_dynamic_pbt_faker_e2e.py`），自动生成合法/非法参数组合与 `--where` 表达式并校验不变量。

### 移除与清理（Removed & Cleaned Up）
- **暂时移除旧版 TOML 配置文件支持**：移除 `--config` / `-c`、`config.toml`、`internal/infra/config/` 及关联配置逻辑（计划在未来版本重新设计引入）。
- **全量代码死代码清理**：清理 `paths.ConfigFile`、`preflight.Options.SMBHealthDefaults` 等残留无用代码，全仓通过 `golangci-lint` 零告警检查。

### 文档（Docs）
- 梳理全仓文档详略分工（简明入口 vs 详细参考），精简冗余长句与过度逐文件链接（变更日志与历史示例改为目录/索引访问），并更新全部文档与 Zensical 文档站配置（默认 `master` 分支）至 `v1.4.0-pre5`。

## [1.4.0-pre4] - 2026-12-19

### 新增（Added）
- **动态 GitHub 镜像测速池（`internal/infra/netpolicy/github_mirror.go`、`mirror_pool.go`、`scripts/probe_github_mirrors.py`）**：
  - 彻底移除硬编码镜像列表，改为运行时从上游公开节点源动态发现并并发实测延迟，按当前网络最优节点自动排序回退。
  - `--github-mirror` 支持 `auto`（默认，直连失败后自动回退动态测速最快节点）、`fast`（优先从测速最快镜像下载）、`off`（仅直连）或逗号分隔自定义 `https://` 前缀；新增 `mise run mirror-probe` 实时测速命令。
- **跨平台系统代理自动识别（`internal/infra/netpolicy/sysproxy*.go`）**：
  - Windows 自动读取 `Internet Settings` / WinHTTP 系统代理与例外列表，macOS 自动读取 `scutil --proxy`，Linux 严格遵循标准代理环境变量（`HTTP_PROXY` / `HTTPS_PROXY` / `ALL_PROXY` / `NO_PROXY`），优先级遵循 `--proxy` > `ONE_MORE_FFMPEG_PROXY` > `config.toml` > 标准环境变量 > OS 系统代理。
- **在线中文文档站（GitHub Pages + Zensical）与全栈依赖更新监测**：
  - 启用 Zensical 静态中文文档站（`https://froyocatqwq.github.io/OneMoreFFmpeg/`）与 `.github/workflows/docs-pages.yml` 自动发布流水线，修复全部 24 处文档链接与锚点告警实现零告警构建。
  - 新增 `scripts/check_deps_updates.py`（`mise run deps-check`），自动检测 Go / PyPI / mise / GitHub Actions 依赖更新；全栈升级至 Go 1.27.5、Python 3.15.3 及各 Go/Python/GitHub Actions 最新版本。
- **全面重构 `--help`、`--usage` / `--in-detail-usage` 与 Shell 自动补全（`internal/cli/completion*.go`、`usage.go`、`root_args.go`）**：
  - 修复带值参数（如 `--dir <TAB>`、`--path <TAB>`）缺失处理导致的补全错误穿透问题；修复 `completion` 命令树不再暴露禁用全局参数（`--output-format`/`--where`/`--proxy`/`--github-mirror`）；修复单位置参数子命令重复提示位置参数；修复 `capabilities common-args -bufsize --help|--usage` 被误重写的问题。
  - 重写 `--usage` / `--in-detail-usage` 为纯 v2 契约且支持按子命令路径精准展示；新增 `internal/cli/help_usage_completion_audit_test.go` 自动化审计全部 30+ 命令/子命令的帮助、用法与补全契约。

### 移除（Removed）
- **正式移除历史 v1 `--json` 契约与 `--lae-compat` / `LAE_FFMPEG_DIR`**：
  - 全面清除已弃用的 `--json`（`onemoreffmpeg.result/v1` / `onemoreffmpeg.error/v1`）与 `--lae-compat`（及 `LAE_FFMPEG_DIR` 环境变量写入与扫描），显著精简代码量；误传旧参数将直接返回退出码 `2`（`OMF-E7001`）。
  - 全量 Go 单测、testscript、Python 3.15 E2E、Robot Framework、BATS、Syrupy 快照、外部调用示例（`examples/external-caller/`）与全部文档均已迁移至契约 v2（`--output-format json|ndjson|cbor|cbor-seq`，`omf.*/v2`）。

### 验证（Verification）
- 在 Windows（Go 1.27.5 + Python 3.15.3）与 Arch Linux WSL2 双环境完成全量 `go test`、Python E2E、Robot Framework、Sybil 文档可执行示例校验、Cog 漂移检查与 Zensical 零告警构建验证。

## [1.4.0-pre3] - 2026-12-19

### 新增（Added）
- **实验性 `--where`（`expr-lang`）全面升级（`internal/core/contractv2/filter_dynamic.go`、`filter_meta.go`）**：
  - **正式标记为 `[EXPERIMENTAL]`**：在 `--help`、`--usage` / `--in-detail-usage`、Shell 动态补全、man 手册与文档中统一标注为实验性功能，经过充分测试后再转正。
  - **全面支持 `compact` / `standard` / `full` 三档 `--detail`**：`--where` 现可在 `--output-format json` 与 `--output-format ndjson` 下搭配全部三档 `--detail`（省略 `--detail` 时默认为 `compact`），并严格依据当前 `--detail` 实际投影出的 JSON 字段树动态匹配；在 `text` / `cbor` / `cbor-seq` / 已弃用 `--json` 下仍显式拒绝并返回 `OMF-E1001`。
  - **彻底移除命令白名单（全命令动态过滤）**：所有支持 v2 `json`/`ndjson` 的命令（含 `version`、`detect`、`validate`、`hardware`、`preflight`、`doctor`、`capabilities` 及全部子命令、`provider list/add`、`env status/set/unset/rollback`、`journal list`、`update` 等）均可直接对输出 JSON/NDJSON 执行 `--where` 过滤，且报错提示由 `BuildDynamicWhereHint` 动态生成并做长度封顶（`<= 420` 字节）避免触发错误对象校验异常。
  - **支持子字段与非布尔 Truthy 表达式**：移除强制 `expr.AsBool()` 限制，支持任意标量/数组/对象真值判断（如 `--where "verify_commands"`、`--where "verify_commands[0].tool == 'ffmpeg'"`、`--where "any(verify_commands, .phase == 'decode')"`、`--where "any(checks, .status == 'supported')"`）。
  - **全面开放 `expr-lang` 扩展语法**：支持管道 `|`、可选链 `?.`、空值合并 `??`、`let` 局部绑定、三元 `?:`、负索引/切片（`[-1]`、`[0:2]`）、集合函数（`all`/`any`/`one`/`none`/`filter`/`map`/`find`/`count`/`first`/`last`/`uniq`/`sort`/`keys`/`values`/`len`/`sum`/`min`/`max`）及字符串内置函数（`lower`/`upper`/`trim`/`split`/`join`/`replace`/`contains`/`startsWith`/`endsWith`/`matches`）。
- **专用 `--where` 测试套件与权威测试依赖**：
  - Go 侧引入 `pgregory.net/rapid`（属性测试）与 `github.com/google/go-cmp/cmp`（结构化差异断言），新增 `internal/core/contractv2/filter_where_comprehensive_test.go`。
  - Python 3.15 E2E 侧引入 `deepdiff` 与 `jsonschema`（配合既有 `hypothesis` / `orjson`），新增 `test/e2e/test_where_experimental_e2e.py`，端到端覆盖 `compact|standard|full`、`json|ndjson`、truthy 子字段、扩展 `expr-lang` 语法、动态报错提示与真实 FFmpeg `preflight --where "verify_commands"`。

### 弃用（Deprecated）
- **历史 v1 契约与遗留参数标记为 `[DEPRECATED]`**：
  - `--json`（`onemoreffmpeg.result/v1` 单一信封）标记为 `[DEPRECATED]`，计划在 `v1.4.x` 演进周期中逐步移除；请迁移至 `--output-format json|ndjson|cbor|cbor-seq`（`omf.*/v2`）。
  - `--lae-compat`（在 `install` / `one-install` / `upgrade` / `env set` 中）标记为 `[DEPRECATED]`，当前继续保留向后兼容，后续版本将逐步退场。

### 文档（Docs）
- 全面更新 [`docs/reference/WHERE_EXPRESSIONS.md`](../../../reference/WHERE_EXPRESSIONS.md) 及 `README.md`、`docs/README.md`、`USAGE.md`、`HOWTO.md`、`INSTALL.md`、`MIGRATION.md`、`INTEGRATION.md`、`CLI_SCHEMA.md`、`DEVLOG_AND_RANTS.md`、`one-more-ffmpeg.1`、`test/README.md`、`docs/development/adr/0002-dependencies.md`，对齐 `v1.4.0-pre3` 实验性 `--where` 能力、弃用清单与新增测试依赖。

## [1.4.0-pre2] - 2026-12-19

### 新增（Added）
- **动态全量 JSON `--where` 过滤引擎（`internal/core/contractv2/filter_dynamic.go`、`filter_meta.go`）**：
  - `--where` 现直接绑定到命令实际序列化的完整 JSON（`--detail full`）字段树，并对数字做统一 `int64` 归一化。
  - **严格格式与详细度边界**：`--where` 仅支持 `--output-format json` 与 `--output-format ndjson`；未指定 `--detail` 时自动默认提升为 `--detail full`，显式传入 `--detail compact|standard` 或在 `text`/`cbor`/`cbor-seq`/传统 `--json` 下使用 `--where` 均明确返回 `OMF-E1001` 并给出引导（人类 `text` 模式请改用 `--match`/`--flags`/`--status`）。
  - **复合文档 + 列表简写双模匹配**：`hardware` 等复合命令同时支持完整 JSON 文档路径表达式（如 `any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends`、`cpu.physical_cores >= 8 && 'AVX2' in cpu.simd`、`any(runtimes, .name == 'cuda' && .state == 'supported')`；不匹配时 JSON 返回显式 `"data": null`、NDJSON 返回 0 条 `item`）与 GPU 单条简写（如 `dedicated_vram_mib == 485`）。
  - **数组与字段强提示**：`FormatWhereHint` 自动提取字符串数组字段并提示 `list fields (<fields>) use 'val' in field`，精准覆盖 9 个支持 `--where` 的列表/复合命令，拒绝非过滤命令。
- **扩展 v2 投影器与正式契约规范**：
  - 补齐 `validate`、`provider list/add`、`env status/set/unset/rollback`、`journal list`、`capabilities check-args`、`update` 的 `compact|standard|full` 三档投影，彻底移除内层冗余 `data.schema`；`preflight` 新增 `PreflightFormatProbeView` 完整投影与过滤 `format_probes`。
  - 新增 Draft 2020-12 JSON Schema（`internal/core/contractv2/schema/{envelope_v2,stream_frame_v2}.schema.json`）、RFC 8610 CDDL（`internal/core/contractv2/cddl/contract_v2.cddl`）、Go `go:embed` 运行时校验器及跨语言黄金测试向量（`testdata/vectors_v2.json`）。
- **全命令 v2 动态 Shell 补全（`internal/cli/completion_values.go`）**：为 `--output-format`、`--detail`、`--limit` 以及按子命令自适应的 `--where` 字段与动态示例注册全套动态补全（支持 `bash`/`zsh`/`fish`/`pwsh`/`powershell`）。

### 修复与重构（Fixed & Refactored）
- **修复交互式终端（TTY）直接输出 CBOR 乱码 Bug（`internal/infra/output/pipe.go`、`internal/cli/v2_output.go`）**：新增 `output.IsTerminalOutput` 穿透 `PipeSafeWriter` 并结合 `go-isatty` 在成功与失败双路径拦截 TTY 二进制 CBOR 输出，安全改写人类可读 `OMF-E1001` 到 stderr。
- **人类可读 `text` 视图接入分页与投影（`internal/cli/v2_human.go`）**：`--output-format text` 支持 `--detail`、`--limit`、`--cursor`、`--output` 并与 `--match`、`--flags`、`--compact` 无缝叠加。
- **修复 `capabilities` 媒体类型推断（`internal/core/contractv2/projectors_capabilities.go`）**：修复 `demuxers` 被首字母 `'D'` 误判为 `data` 以及 `codecs` 媒体类型识别缺失。
- **模块化代码拆分**：将 `contractv2/projectors.go` 拆分为 `projectors_core.go`、`projectors_capabilities.go`、`projectors_preflight.go`；将 `cli/v2_output.go` 拆分为 `v2_output.go`、`v2_project_single.go`、`v2_project_stream.go`。

### 文档（Docs）
- 新增简体中文 [`docs/reference/WHERE_EXPRESSIONS.md`](../../../reference/WHERE_EXPRESSIONS.md)，完整覆盖动态全量 JSON `--where` 规则、`expr` 语法（数组 `'val' in field`、`any`/`all`/`len`、字符串、空值与 Shell 引号）、9 命令字段表与常见报错排查。
- 全面更新内置 `--usage` / `--in-detail-usage`、`--help`、Linux man 页（`docs/reference/man/one-more-ffmpeg.1`）、`README.md`、`docs/README.md`、`USAGE.md`、`HOWTO.md`、`INSTALL.md`、`MIGRATION.md`、`INTEGRATION.md`、`DEVLOG_AND_RANTS.md`、`test/README.md` 与 `examples/external-caller/README.md`。

### 测试（Tests）
- 拆分单体 E2E 测试为 6 个聚焦 Python 3.15 模块（`v2_helpers.py` + `test_contract_v2_{unit,vectors,core,capabilities,lifecycle,human_and_completion}_e2e.py`，65/65 全部通过），新增 Go 单元测试 `filter_dynamic_test.go`、`v2_where_dynamic_test.go`、`v2_human_and_completion_test.go`；并在 Windows 与 WSL2 Arch Linux（`bash` + `fish`）双环境完成实机验证。

### 升级说明（Upgrade Notes）
- 本版本为 `v1.4.0` 第二个预览版（仅发布在 `master` 分支与 GitHub Pre-Release，`stable` 分支仍保持在 `v1.3.5`）。
- 已有 `v1.3.x` 或 `v1.4.0-pre1` 用户请重新下载对应平台产物或执行 `one-more-ffmpeg update --prerelease --apply` 更新，并建议运行 `one-more-ffmpeg doctor` 与 `one-more-ffmpeg capabilities --refresh`。

## [1.4.0-pre1] - 2026-12-18

### 新增（Added）
- **数据契约 v2 基础层（`internal/core/contractv2`）**：引入 `omf.*/v2` 统一信封、CBOR 解码加固（`DupMapKeyEnforcedAPF` + `16 MiB` 输入上限）、核心只读投影器（`version` / `detect` / `hardware` / `capabilities` / `preflight` / `doctor`）以及 `FilterAndPaginate` 过滤分页器。
- **CLI v2 输出管线**：新增 `--output-format json|ndjson|cbor|cbor-seq`、`--detail compact|standard|full`、`--where`、`--limit`、`--cursor`、`--output`、`--no-cache`，支持 TTY 二进制 CBOR 保护、原子文件写入与结构化错误信封/流错误帧。
- **全命令随机化测试基线**：新增 Go 1.27 模糊测试与随机投影矩阵测试，以及覆盖全部 19 个顶层命令与 38 个子命令的 Python 3.15 动态随机 E2E 测试套件。
