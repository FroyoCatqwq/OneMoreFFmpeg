# OneMoreFFmpeg 1.4.x 正式版更新日志

> 所属通道：`stable` · 分支系列：`1.4.x` · 返回总索引：[`CHANGELOG.md`](../../CHANGELOG.md) · 1.4.x 预览演进记录（`pre1`–`pre11`）：[`prerelease/1.4/CHANGELOG.md`](../../prerelease/1.4/CHANGELOG.md)

## [1.4.13] — 2027-01-01

`v1.4.13` FFmpeg 7.1+/8.x 数组型 `AVOption` 解析、`check-args` BT.709 色彩合成探针与 Connect-RPC v2 / MCP / `pkg/rpcclient` 对齐增强正式版：彻底修复 FFmpeg 7.1+/8.x 新增 `[<type>]` 数组选项导致 `aformat`/`abuffersink`/`buffersink` 与 `AVCodecContext` 解析漏项、`check-args` 无色彩标签合成帧误报 `zscale`/`colorspace` 失败、Connect-RPC `CapabilitiesCheckArgs` 1024 B 命令行过短截断以及 `pkg/rpcclient` `CallRaw` CBOR 遗漏 `CapabilitiesOptions`/`CapabilitiesProfile` 等真实下游联调问题；同时为 Connect-RPC v2（Unary / Server-Stream / 原始 NDJSON）补齐每请求 `X-OMF-Default-*` 目标头覆写（`rpc-header-target`），全面升级 `pkg/rpcclient` 目标头与自定义 `ConnectTransport` 隔离能力，并对齐内部 `rpc.Client` 与 MCP `omf://server/info` 元数据。

### Added

- **Connect-RPC v2 每请求 `X-OMF-Default-*` 目标头覆写（`rpc-header-target`）**：
  - `one-more-ffmpeg serve` 在 Connect Unary、Connect Server-Streaming（`ExecStream` / `PreflightStream`）与原始 `Accept: application/x-ndjson` 三条路径统一支持互斥请求头 `X-OMF-Default-FFmpeg`、`X-OMF-Default-Dir`、`X-OMF-Default-Installation-Id`（三层优先级：**请求体显式参数 > HTTP 请求头 > 服务端 `--default-*`/`OMF_DEFAULT_*`**），并在 `/healthz`、`Ping` 与 `--ready-file` 的 `features` 数组中广播 **`rpc-header-target`**；
  - 校验严格位于 Bearer `withAuth` 之后（确保未授权请求先返回 `401` 而非 `400`，且不影响 `/healthz` 与 `/mcp`）并早于并发槽位占用与响应头写入；自动拦截重复异值、多头冲突、去空格前控制字符、混合斜杠 UNC（`\\`/`//`/`/\`/`\/`）、远程协议 scheme、`--` 及帮助/补全标志走私，并针对 `Exec` 实现标志感知扫描（不误伤 `--match --` / `--match --dir`）与单 Token `--flag=value` 注入后二次 `validateRPCExecArgs` 纵深校验。
- **公开 Go SDK `pkg/rpcclient` 头管理与隔离升级**：
  - 导出常量 `HeaderDefaultFFmpeg`、`HeaderDefaultDir`、`HeaderDefaultInstallationID`（`X-OMF-Default-Installation-Id`）、`HeaderRequestID`，新增类型安全 **`DefaultTarget`**（`IsZero`/`Validate`/`Headers`）、客户端级 `Config.DefaultTarget` 及单次调用上下文辅助 **`WithDefaultTarget(ctx, target)`** / **`WithRequestID(ctx, id)`**；
  - 无效请求头即时返回 `connect.CodeInvalidArgument`（0 次无效重试）；客户端级默认头自动让位于调用方显式传入的 `WithDefaultTarget` 或 `connect.NewClientContext` `X-OMF-Default-*` 头；自定义 `ConnectTransport`（如 `connectinprocess`）改为克隆至独立子 `CallInfo` 上下文并在完成后回填响应头/Trailer，彻底消除调用方 `ctx` 跨调用状态污染；
  - 内部 `internal/rpc.Client` 完整补齐 `ExpectedTLSFingerprint`、`OnDeprecatedPrefix`、`DefaultTarget`、`MaxRetryDelay`、`Healthz`、`DiscoverCapabilities`、`RefreshCapabilities`、`SupportsMethod`、`SupportsFeature` 并编译期断言 `var _ rpcclient.TypedCaller = (*Client)(nil)`。
- **`capabilities check-args` 专用色彩空间诊断分类（`colorspace_mismatch`）**：
  - 拆出 `internal/feature/capabilities/checkargs/probe_diag.go`，在 `pixel_format_mismatch` 与 `invalid_filter_option` 之前优先识别 `zscale`/`colorspace` 色彩链路错误（`code 3074`、`no path between colorspaces`、`unsupported input primaries/transfer/color`），返回精准诊断分类 `colorspace_mismatch` 与 `setparams` 修正指引。
- **MCP 只读资源 `omf://server/info` 元数据补齐**：
  - `internal/mcp/header_target.go` 复用 `pkg/rpcclient.HeaderDefault*` 常量；`omf://server/info` 新增 **`resource_count`**（`3`）与 **`header_target_headers`**（`["X-OMF-Default-FFmpeg", "X-OMF-Default-Dir", "X-OMF-Default-Installation-Id"]`）字段，方便远程 AI 客户端自省可用资源数量与目标覆写请求头。

### Fixed & Hardened

- **FFmpeg 7.1+/8.x 数组型 `AVOption` 解析与 L2 缓存自动失效（`capability-commands-v10`）**：
  - 修复 `internal/feature/capabilities/parser.go`（`helpAVOptionDashRe` / `helpAVOptionBareRe`）无法识别 FFmpeg 7.1+/8.x 新增 `[<type>]` 数组选项格式（含带尾部空白填充的 `[<int>     ]`，由 `normalizeHelpOptionType` 规范化为 `[<int>]`），恢复 `filter=aformat`（6 选项）、`filter=abuffersink`、`filter=buffersink` 与 `AVCodecContext`（`-view_ids_available` / `-view_pos_available`）全量解析，消除下游 `inspect` 与 `check-args` 对合法音频滤镜链的误报；
  - 能力缓存规格升级至 **`capability-commands-v10`**，旧版 L2 磁盘缓存自动失效刷新。
- **`capabilities check-args` 合成探针 BT.709 色彩元数据标注**：
  - 为 `probe_synth.go` 1:1 多轨合成 `.mkv` 与 `probe.go` 兜底 `lavfi` 输入显式附加 `setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv` 与输出色彩标记（`-color_primaries bt709 -color_trc bt709 -colorspace bt709 -color_range tv`），修复 `zscale` HDR→SDR 色调映射与 `colorspace=all=bt709:trc=bt709` 滤镜链在无真实输入文件时因 `testsrc2` 缺失色彩元数据导致的 `code 3074` 误报失败。
- **Connect-RPC `CapabilitiesCheckArgs` 命令行长度上限提升与 `CallRaw` CBOR 全覆盖**：
  - `CapabilitiesCheckArgs` 单条命令长度上限由 `1024 B`（`maxRPCWhereExprLen`）提升至 **`4096 B`**（`maxRPCParamStrLen`），与 MCP `ffmpeg_capabilities_check_args` 对齐，满足复杂多滤镜转码命令校验需求；
  - 修复 `pkg/rpcclient/client_raw.go` `newRequestTarget` / `newResponseTarget` 遗漏 `CapabilitiesOptions` 与 `CapabilitiesProfile` 导致 CBOR `CallRaw` 编解码失败的缺陷，达成全部 **17/17 Unary Procedure** JSON+CBOR 完整覆盖；
  - `internal/rpc/server_security.go` 将 `--generate-shell-completion` 纳入 `isRPCHelpOrUsageFlag` 阻断清单；`internal/rpc/detect_params_test.go` 补齐 macOS 服务端跳过守卫（`skipServeOnDarwin`）。

### Verification

- **Windows 11（x64）**：`gofmt` / `go vet` / `golangci-lint v2.16.0`（0 issues）/ `govulncheck`（0 vulnerabilities）/ `actionlint` / `goreleaser check` / 全仓 52/52 包 `go test -count=1 ./...`（含单文件 `<= 450` 行代码健康红线与 AST 分层边界守卫）/ 无 `GOEXPERIMENT=simd` 的 `pkg/rpcclient` / 真实 FFmpeg 8.1+ 实测（`aformat` 6 选项、`aformat` + `zscale` HDR→SDR `check-args` 通过、1,335 B CBOR + `X-OMF-Default-FFmpeg` RPC）/ 全部 Python 3.15 E2E Pytest（含扩充的 FFmpeg 8 数组选项、`colorspace_mismatch`、3 层 RPC Header 覆写、CBOR `CallRaw` 与安全走私套件 + 6/6 Syrupy 快照）+ Robot Framework + Sybil + `cog --check` + `zensical build --clean` 全部通过；
- **WSL2 Arch Linux（`linux/amd64`）**：全仓 52/52 包 `CGO_ENABLED=1 go test -race -count=1 ./...`（0 竞态）、无 `GOEXPERIMENT=simd` 的 `pkg/rpcclient -race` 与 Python E2E 回归全部通过；
- **openSUSE Leap 16.1 真机虚拟机（`linux/amd64`，全新系统）与 Windows 11 跨机 LAN 联调**：实装 `go1.27.5` / `gcc 15.3` / `uv` 与发行版原生 **FFmpeg 7.1.5**（启用 `libzimg2`/`zscale`），完成真实 FFmpeg 7.1.5 命令行实测（`aformat` 6 选项、`buffersink`、`inspect`、`check-args` 校验 `aformat`/`colorspace`/`zscale` HDR→SDR）、受影响与核心包 `CGO_ENABLED=1 go test -race`（0 竞态）、无 SIMD `pkg/rpcclient -race`、扩充 Python E2E（6/6 Syrupy 快照）以及 Windows 11 → openSUSE Leap 16.1 跨机 TLS 1.3 **HTTP/3 (`h3`)** + Bearer Auth + CBOR `CapabilitiesOptions`/`CapabilitiesProfile`/1,349 B `CapabilitiesCheckArgs` + `X-OMF-Default-FFmpeg` + `401`-before-`400` + Streamable HTTP MCP `omf://server/info`（`resource_count=3`）全链路实测通过。

## [1.4.12] — 2026-12-31

`v1.4.12` 契约精度、合成探针拓扑重构、远程 MCP 头覆写与全栈安全/依赖深度加固正式版：围绕真实联调暴露的分页计数、`check-args` 多轨滤镜拓扑、`detect` 来源解耦与远程 MCP 易用性痛点完成架构级重构与 4 轮对抗安全审查加固——确保分页 `total` / `total_unfiltered` / `next_cursor` 严格守恒，新增 `check-args` 引号感知滤镜链拓扑引擎、批次复用 **1:1 单文件多轨合成探针**（含 5 态 `probe_input_mode` 与 `--probe-subtitle`）、`detect` 受管来源 `managed` 分离与 `--isolated`/`OMF_ISOLATED`、独立强类型 RPC **`DetectParams`**、CLI `--` 参数顺序防呆（`OMF-E7001`）、远程 MCP Streamable HTTP 每请求 **`X-OMF-Default-*` Header 覆写**与显式局域网 IP Host 自动放行，同步加固 FFmpeg 7+ `-/<opt>` / 混合斜杠 UNC / RPC `Exec` 标志走私防护并将全栈 Go/Python/文档依赖升级至最新。

### Breaking Changes（受控契约收敛，详见 [`MIGRATION.md`](../../../guides/MIGRATION.md)）

- **Connect-RPC v2 `Detect` 与 `pkg/rpcclient.Client.Detect` 拆分独立 `DetectParams`**：
  - 将 `Detect` RPC 请求结构从 `SimpleQueryParams` 独立拆分为强类型 **`DetectParams`**（支持 `dir`、`no_path`、`no_env`、`no_common`、`no_managed`、`isolated`、`no_validate`、`no_cache`、`output_format`、`detail`、`where`、`limit`、`cursor`），同步更新 `TypedCaller`、`Client`、`CallRaw` 与 `StreamRawNDJSON`。
- **能力列表分页计数语义严格化（`CapabilityListView.Total` + `total_unfiltered`）**：
  - 移除 `CapabilityListView.Total` 的 `omitzero`（0 命中显式输出 `"total": 0`），`total` 恒等于所有激活筛选（`--match` / `--flags` / `--where`）后的真实命中总数，筛选前原始总数由新增字段 **`total_unfiltered`** 独立给出；旧版 `list-v2` L2 磁盘缓存（`TotalEntries == 0`）读取时自动无损归一化；
  - `CapabilityCheckArgsView` 在分页/筛选时严格保持 `total == valid + invalid` 并双写 `next_cursor`；提取独立 `internal/cli/render/human_capabilities.go` 统一人类视图渲染。

### Added

- **`capabilities check-args` 引号感知滤镜拓扑、1:1 多轨合成探针与 `--probe-subtitle`（`filtergraph_topology.go`、`probe_synth.go`）**：
  - 新增完整引号感知 `-filter_complex` / `-lavfi` 拓扑解析器（支持 `;` 多链、`,` 链内中段节点、`openOutputs`/`pendingInputs` 顺序 pad 遮蔽校验、负向 `-map -0:a` 流排除，精准检测 `invalid_stream_index`、`duplicate_filter_pad` 与 `unbound_filter_pad`）；
  - 缺失输入或部分片段命令不再展开为多路 `lavfi` 输入，改为按批次通过 `singleflight` + 原子临时文件替换复用单文件多轨 `.mkv`（`v:0` + `a:0` + 按 `--probe-subtitle auto|none|text|bitmap` 自动/显式合成 `s:0` SRT 文本或 PGS 位图字幕，保持输入索引 1:1 对齐）；
  - 每条结果（含 `compact` 档位）显式输出 5 态 **`probe_input_mode`**（`real_input` / `synthetic` / `mixed` / `lavfi` / `none`），支持 `--where` 过滤，并同步至 CLI、Connect-RPC v2、MCP（`probe_subtitle`）、5-Shell 补全、JSON Schema 与 `contract_v2.cddl`。
- **`detect` 受管来源 `managed` 分离与跨传输层 `--isolated` / `OMF_ISOLATED`**：
  - OneMoreFFmpeg 受管目录独立标记为 `source: "managed"`（优先级 `explicit_dir < managed < env < PATH < common_dir < scan`），不再与系统 `common_dir` 混淆；
  - 新增 `--no-managed` 与 `--isolated`（环境变量 `OMF_ISOLATED=1|true`，CLI 显式 `--isolated=false` 可覆盖），在 CLI、Connect-RPC 与 MCP 中一致跳过宿主机环境变量与系统常见目录。
- **远程 MCP Streamable HTTP 每请求 `X-OMF-Default-*` Header 覆写、显式局域网 IP 自动放行与服务端可观测性**：
  - 新增 `internal/mcp/header_target.go`，支持通过互斥 HTTP 请求头 `X-OMF-Default-FFmpeg`、`X-OMF-Default-Dir`、`X-OMF-Default-Installation-Id` 为单次工具调用覆写默认目标（优先级：**工具显式参数 > HTTP 请求头 > 服务端 `--default-*`/`OMF_DEFAULT_*`**；特性标签 `mcp-header-target`）；
  - `ResolveEffectiveAllowedHosts` 在绑定具体非回环、非通配 IP（如 `--listen https://192.168.1.115:8443`）时自动放行该 IP（支持 IPv4-mapped `.Unmap()` 与规范 IPv6），同时通配地址 `0.0.0.0`/`::` 继续维持默认回环 DNS Rebinding 防护；
  - `ReadyInfo`、`PingResult`、`rpcclient.ServerCapabilities` 与 `omf://server/info` 统一暴露 `default_target_configured` 与 `default_target_kind`（不泄露宿主机路径），并提取独立 `internal/rpc/server_ready.go`。
- **CLI `--` 参数顺序防呆（`OMF-E7001`）**：
  - `rejectMisplacedOMFFlagsAfterDashDash` 在 `check-args` / `inspect` / `common-args` 等命令检测到将 `--output-format`、`--detail`、`--where` 等 OMF 专属标志误置于 `--` 之后时立即返回 `OMF-E7001` 与正确示例，消除静默吞参。

### Fixed & Hardened

- **纵深安全沙箱与 RPC `Exec` 标志走私防护**：
  - `checkargs/security.go` 新增拦截 FFmpeg 7+ `-/<opt>` 读文件标志、`-filter_complex_script` / `-filter_script` 以及混合斜杠 Windows UNC 路径（`\/`、`/\`）；`buildDryRunProbePlan` 在 `os.Stat` 前先识别 `-f lavfi` 虚拟输入并守卫 `ctx` 取消（消除取消态误报 `synthetic_probe_fallback`）；
  - `rpc/server_security.go` 加固 `validateRPCExecArgs`，严格按精确双横线 `exactDoubleDash` 判定值参数与 `--` 位置并拦截单横线（如 `-cmd`/`-dir`）与空白填充变体绕过 `rewriteCapabilitiesCommonArgs` 走私 `--output-file` / `--cache-dir` / `--proxy` / UNC `--dir`，同步阻断值参数后夹带 `--help`/`-h`/`--usage`；全量 RPC/MCP 路径校验与 `X-OMF-Default-*` Header 均在 `TrimSpace` 前执行 `validateControlFree` 并统一阻断 UNC/混合斜杠/远程协议 scheme；
  - `probe_synth.go` 将 `synthPool` 缓存与失败状态读写收敛至 `singleflight.Do` 临界区内并改用临时文件原子 `os.Rename`，彻底消除并发竞态与半写文件风险，且批次取消不再阻塞。
- **POSIX `--system` 目录权限与无特权 dry-run 修复（`internal/feature/env`）**：
  - 修复 Linux `--system` 写入在创建 `/etc/fish/conf.d`、`/etc/profile.d`、`/usr/local/bin` 时误用用户级 `0o750` 导致非 root 用户无法遍历系统目录的缺陷（新增 `ensureManagedDir` 区分系统级 FHS `0o755` 与用户级 `0o750`）；
  - 当既有系统 shell RC 目录权限受限时，非特权用户的 `env set --system --authorize-system` dry-run 预览（`opts.System && !opts.Apply`）自动安全降级而非以 `OMF-E5009` 崩溃，真实 `--apply` 与用户级路径继续严格报错。
- **全栈依赖升级至最新（0 项过期）**：
  - Go 主模块升级 `github.com/urfave/cli/v3 v3.17.1`、`github.com/cloudwego/base64x v0.1.8`、`github.com/tidwall/gjson v1.22.3`、`github.com/tidwall/match v1.2.3`、`github.com/tidwall/sjson v1.2.14`（同步 `THIRD_PARTY_NOTICES.md`）；
  - Python E2E 升级 `anyio>=4.17.0`、`cbor2>=6.4.0`、`numpy>=2.6.0`、`polyfactory>=3.5.1`、`syrupy>=8.0.2`；文档工具链升级 `rumdl>=0.4.5`；全站手册清理全部过时描述并严格对齐 58 可见命令 / 596 参数槽位与最新代码行为。

### Verification

- **Windows 11（x64）**：`gofmt` / `go vet` / `golangci-lint v2.16.0`（0 issues）/ `govulncheck`（0 vulnerabilities）/ `actionlint v1.7.12` / `goreleaser v2.20.7 check` / 63 处 `#nosec` 审计 / `.dockerignore` 卫生校验 / `ruff`（All checks passed）/ 全仓 52/52 包 `go test -count=1 ./...`（含 AST 边界 609 文件 + 代码健康度 373 业务文件 / 2,336 函数 / 236 测试文件 + 52 直接依赖许可一致）/ 无 `GOEXPERIMENT=simd` 的 `pkg/rpcclient` / 3 项 Release CI Fuzz / 四平台零 CGO 交叉编译 / 真实 Windows FFmpeg 16 场景矩阵 / 40 模块 Python 3.15 Pytest（229 passed, 6 snapshots）+ Robot Framework（14/14）+ Sybil（55 篇文档 / 17 实时 CLI 示例 0 失败）+ `cog --check` + `zensical 0.1.8 build --clean`（0 warnings）全部通过；
- **WSL2 Arch Linux（`linux/amd64`）**：全仓 52/52 包 `CGO_ENABLED=1 go test -race -count=1 ./...`（0 竞态，含新增 POSIX `--system` 权限测试）、核心包 `-race -count=3`（`checkargs`、`rpc`、`contracts`、`env`）与真实 Linux FFmpeg `n9.1` 16 场景矩阵全部通过；
- **Debian 12.15 真机（`linux/amd64`）与 Windows 11 跨机 LAN 联调**：Linux 原生 `gofmt` 0 差异、全仓 52/52 包 `CGO_ENABLED=1 go test -race`（低内存分片 0 OOM / 0 竞态）、无 SIMD `pkg/rpcclient -race -count=3`、40 模块 Python 3.15 Pytest（231 passed, 3 skipped, 6 snapshots passed，根目录零残留）+ 14 Robot + 5 Bats、真实 FFmpeg `N-130976` 16 场景全链路（分页守恒 `140/233` 与 0 命中显式 `total=0`、1:1 多轨合成探针、`--probe-subtitle`、FFmpeg 7+ `-/<opt>` 与混合斜杠 UNC 拦截、`--isolated`/`--no-managed`、`--` 防呆 `OMF-E7001`）、`curl 8.24.0` 四协议（HTTP/3 QUIC / HTTP/2 `DetectParams` / CBOR / 原始 `x-ndjson` / `Upgrade: h2c` `101` 与 5 MiB `413`）、`oha 1.17.0` 2,000 请求 32 并发 Ping（6,639 req/s，p99 11.46ms，FD 8→8 零泄漏）与 300 请求 16 并发 `CapabilitiesProfile`（639 req/s），以及 Windows 11 → Debian 12.15 跨机 TLS 1.3 HTTP/3 + `SmartProxyFromEnvironment` 私网直连 + 无 `--allowed-hosts` 显式局域网 IP 自动放行 + 官方 Python `mcp` SDK（14 工具 / 3 资源 / `X-OMF-Default-*` 覆写与冲突·UNC 拒绝 / 401·403·404 隔离）全部通过。

## [1.4.11] — 2026-12-27

`v1.4.11` 能力结构化、RPC/MCP 扩容与全仓 25 项深度审计加固正式版（累积涵盖 `v1.4.6`–`v1.4.11` 全部功能与三阶段安全/并发/契约/依赖加固）：新增单次聚合 **`capabilities profile`**、**`capabilities common-args` 裸名 6 命名空间消歧与双命名空间自动合并**、**`capabilities batch --count-only`**、**服务端默认目标选择器（`--default-*` / `OMF_DEFAULT_*`）**、**`pkg/rpcclient` 智能局域网直连代理与分页元信息解包**、**结构化能力分类与 `usable` 状态**；将 Connect-RPC v2 扩展至 **19 个强类型 Procedure**、只读 MCP 工具扩展至 **14 个**；完成全仓 52/52 包深度代码审计并分三版（`v1.4.9` / `v1.4.10` / `v1.4.11`）彻底修复全部 25 项安全、并发、资源泄漏与契约漂移问题，同步将 Go、Python、Robot Framework 与文档依赖全部升级至最新版本。

### Added（`v1.4.6`–`v1.4.8` 功能总览）

- **结构化能力分类、属性解析与可用性状态（`v1.4.6`）**：
  - `capabilities` 统一硬件分类（`hardware` / `software` / `none`）与三态 `hwaccel`（`true` / `false` / `null`），`--flags` 新增 `Hardware` / `Software`（含 `hw`/`sw`/`cpu`）过滤；
  - `pixel_formats`、`sample_formats`、`channel_layouts` 输出机器可读结构化 `attributes` 与人类可读 `explained` 字段，并同步至 `contract_v2.cddl`；
  - `detect` / `validate` 与 `InstallationView` 统一新增 `usable` 布尔字段（`healthy`/`degraded` 为 `true`，`unusable`/`unknown` 为 `false`）。
- **服务端默认目标、智能局域网代理与 SDK 增强（`v1.4.7`）**：
  - `serve` 与 `mcp serve`（stdio + Streamable HTTP）新增服务端默认 FFmpeg 目标标志 `--default-ffmpeg` / `--default-dir` / `--default-installation-id` / `--default-from-env`（对应环境变量 `OMF_DEFAULT_*`），单请求显式参数始终优先于服务端默认目标，消除多 FFmpeg 主机上省略目标参数时的 `OMF-E7001`；
  - `pkg/rpcclient` 新增默认 **`SmartProxyFromEnvironment`**（环回、RFC 1918 私网、IPv6 ULA、Link-Local、Tailscale CGNAT `100.64.0.0/10` 及 `.local`/`.ts.net` 自动直连，公网域名实时读取环境变量代理；代理生效时自动绕开 UDP HTTP/3 与明文 `h2c`）；新增 **`DecodeDataWithMeta[T]`** 同时解包载荷与顶层 `Cursor`/`Detail`/`Warnings`，`CapabilityListView` 双写 `next_cursor`；`PreflightParams.Codecs` 升级为 `StringList`（规范序列化为字符串数组，反序列化兼容旧逗号字符串）。
- **Scoped `common-args` 消歧、`CapabilitiesProfile`/`CapabilitiesOptions`（19 RPC / 14 MCP）与 `batch --count-only`（`v1.4.8`）**：
  - 新增 **`capabilities profile`**（19 项 RPC 新增 `CapabilitiesProfile` + `CapabilitiesOptions`；14 项 MCP 新增 `ffmpeg_capabilities_profile` + `ffmpeg_capabilities_options`），单次调用返回 FFmpeg 版本、`installation_id`、`fingerprint`、15 类能力计数、`hwaccels` 及硬件编码器/解码器/滤镜可用标记与样例；`compact` 档位亦保留 `installation_id` 与 `fingerprint`；
  - **`capabilities common-args` 作用域增强**：`--help-topic` / `scope_topic` 支持裸组件名 6 命名空间并发消歧（`encoder` / `decoder` / `filter` / `format` / `protocol` / `bsf`）、多命名空间自动合并（如 `flv`/`mp4`）与扩展名别名回退，传 `scope_topic` 时可留空 `arg` 列出该作用域全部参数，严格隔离全局 `-h full` 噪声；
  - **`capabilities batch` 新增 `--count-only` / `count_only`**，列表项仅返回 `count` 与 `hardware_count` 而不展开明细行。

### Fixed & Hardened（`v1.4.9`–`v1.4.11` 全仓审计 25 项加固）

- **安全沙箱、ZIP 并发解压、系统覆盖与原生句柄加固（`v1.4.9`）**：
  - `checkargs` 实测沙箱新增拦截 UNC 路径（`\\`/`//`）、`smb://`、`cifs://`、`pipe:`、DASH 写文件参数（`-init_seg_name` / `-media_seg_name`）及滤镜读本地文件操作符（`subtitles=` / `ass=` / `lut3d=`），`probe.go` 在 `os.Stat` 前二次守卫防 Windows NTLM 泄漏；
  - 修复 `install/system_overwrite.go` 将事务日志误写入复数目录 `"journals"`（应为单数 `"journal"`）、上下文取消误报 `OMF-E7006`（应为 `OMF-E9004`）、回滚未清理本次新写入二进制以及未拒绝同名目录覆盖的缺陷；
  - 加固 `archive/zip.go`：Phase 1 拒绝重复与大小写碰撞条目并延后目录创建确保被拒归档零残留；引入 `atomicBudgetReader` 在解压途中实时强制全局字节预算与取消（消除 4× Zip-Bomb 放大），并为并发进度回调加锁与 256 KiB 节流；
  - 修复 Windows `preflight/input/smb_windows.go` `NetUseEnum` 0 条目/错误分支泄漏 `NetApiBuffer`、`hardware/probe_windows.go` `D3DKMTQueryAdapterInfo` 补齐 `runtime.KeepAlive`、`infra/lock/lock.go` `TryLock` 失败分支补 `fl.Close()`。
- **RPC / MCP / SDK / HTTP/3 与 Transport 生命周期加固（`v1.4.10`）**：
  - 修复 `rpc/server_h2c_upgrade.go` 在 HTTP/1.1 `Upgrade: h2c` 大包超限时耗尽 `r.Body` 回退导致下游损坏（现直接返回 `413`）、`Hijack()` 失败时完整还原 `r.Body`，以及停机时排空并关闭 `chanListener` 队列残留连接；
  - `rpc/server.go` 将 `startIdleWatcher` 纳入 `serveWG` 消除停机竞态；`server_connect.go` `hasFlag` 遇 `--` 停止扫描；
  - `pkg/rpcclient/ndjson_stream.go` 引入 `readBoundedNDJSONLine`（硬上限 `32 MiB`）防御无换行超大帧 OOM；修复 `buildServerCapabilities` 在 `ping == nil` 时提前解引用 panic；
  - 修复 `cli/client.go` 显式 `--output-format text client ping`/`methods` 误输出 JSON 与 `client methods` 漏报 `OMF-W1009`，并将 `client_io.go` CBOR 编解码错误由 `OMF-E9002` 更正为 `OMF-E7006`；
  - 修复默认 HTTP/3 下配置自定义 CA 时 `customurl/urlpolicy` 对 `directory` Provider 必报 `OMF-E7007`（新增 `http3FallbackTransport.BaseTransport()` 供解包克隆，同时补充 `Close()` 与 `failedHosts` 1024 上限）；`provider/github.Client`、`selfupdate/apply.go` 与 `netpolicy/mirror_*` 复用并正确释放 HTTP Transport。
- **Capabilities 并发缓存、契约 v2 元数据、测试卫生与依赖全量升级（`v1.4.11`）**：
  - `capabilities/common_args_scope.go`：`ResolveScopeTopics` 在 `group.Wait()` 后正确传播 `ctx` 取消/超时（`OMF-E9004` / `OMF-E1006`，不再误报 `OMF-E2005`）；
  - `capabilities/help.go`：L1 缓存读取改为 `cloneHelpData` 完整防御克隆切片消除并发别名写竞争，`Found=false` 不再落盘写 L2 缓存；
  - `capabilities/profile.go`：全部 15 类均失败时返回真实错误而非 `ok: true` 全 0 计数；`capabilities/batch.go` 指纹纳入 `CountOnly`；
  - `contractv2/codec.go` `DecodeStream(FormatNDJSON)` 新增 `MaxNDJSONLineBytes = 32 MiB` 单帧上限；`render_meta.go` / `filter_meta.go` / `projection.go` 补齐 `capabilities profile`、`decode_status`/`decode_duration_ms` 与 `attributes` 元数据；
  - 修复 `test/e2e/pbt_strategies.py` 键名 `"output"` → `"output-file"` 彻底根除测试在根目录遗留 `half-owner-reduce` 文件；修正 `RPC_AND_NETWORKING.md` 与 `RPC_CLIENT_TOOLS.md` 中 `CapabilitiesOptions` 参数名（`level` → `scope`）；同步更新并接入 `docs/reference/man/one-more-ffmpeg.1` 发布打包 Man 手册；
  - **全栈依赖升级至最新**：Go 主模块 `urfave/cli/v3 v3.17.0`、`bitset v1.30.3`、`bytedance/gopkg v0.2.0`、`cloudwego/base64x v0.1.7`、`golang.org/x/arch v0.34.0`（同步 `THIRD_PARTY_NOTICES.md`）；`test/containers/go.mod` `dario.cat/mergo v1.1.0`；Python E2E `hypothesis>=6.179.0`、`nox>=2026.12.24`（`robotframework>=7.5.1` 已最新）；文档 `zensical>=0.1.8`；`scripts/check_deps_updates.py` 核验 0 项过期。

### Verification

- **Windows 11（x64）**：`gofmt` / `go vet` / `golangci-lint v2.16.0`（0 issues）/ `govulncheck v1.11.0`（0 vulnerabilities）/ `ruff`（0 issues）/ 全仓 52/52 包 `go test -count=1 ./...`（含 AST 边界 593 文件 + 代码健康度 367 文件 / 2,297 函数 + 229 测试文件红线 + 第三方许可一致校验）/ 无 `GOEXPERIMENT=simd` 的 `pkg/rpcclient` / 5 项核心 Fuzz / 四平台零 CGO 交叉编译（`windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`）/ 40 模块 Python Pytest（229 passed, 5 skipped, 0 failed，根目录零残留）/ Robot Framework（14/14 passed）/ `omf-docgen` + `cog --check` + `zensical 0.1.8 build --clean` 全部通过；
- **WSL2 Arch Linux（`linux/amd64`）**：全仓 52/52 包 `CGO_ENABLED=1 go test -race -count=1 ./...`（0 竞态）、高并发加固包 `-race -count=3` 压测（`archive`、`contractv2`、`mcp`、`capabilities`、`rpc`、`pkg/rpcclient` 无 SIMD 均 0 竞态）、原生 Linux 二进制对接真实 FFmpeg `n9.1` 实测全部通过；
- **Debian 12.15 真机（`linux/amd64`）与 Windows 11 跨机 LAN 联调**：52/52 包 `-race`（低内存分片 0 OOM / 0 竞态）、40 模块 Pytest + 14 Robot + Bats、真实 FFmpeg `N-130772` 全链路、`curl 8.24.0` 四协议（H3/H2/CBOR/NDJSON/`Upgrade: h2c` 413）、`oha` 7,689 req/s 零 FD 泄漏压测，以及 Windows 11 ↔ Debian 12.15 跨机 TLS 1.3 HTTP/3、`SmartProxyFromEnvironment` 私网直连与官方 Python `mcp` SDK（14 工具 / 3 资源 / 401·404 隔离）全部通过。

## [1.4.5] — 2026-12-26

`v1.4.5` 纯只读 **MCP Streamable HTTP** 正式版：为 `one-more-ffmpeg mcp serve` 新增标准 **MCP Streamable HTTP** 网络传输（传入 `--listen` 时开启，不传时保持 100% 兼容的 stdio 模式），严格隔离、**绝不暴露 Connect-RPC 端点**（`serve` 命令亦默认关闭 `/mcp`），原生适配用户自建 `ngrok` / `frp` / Cloudflare Tunnel / Nginx 反向代理与局域网 TLS 1.3；同步将零内部依赖公开 Go 客户端包 `pkg/rpcclient` 对齐至 `v1.4.5`，并新增零基础 MCP Streamable HTTP 实战指南。

### Added

- **纯只读 MCP Streamable HTTP 服务端（`internal/mcp/streamable_http.go`、`internal/rpc/server_mcp.go`、`internal/cli/mcp.go`）**：
  - 基于官方 `github.com/modelcontextprotocol/go-sdk v1.9.1`（`mcp.NewStreamableHTTPHandler` 与 `auth.RequireBearerToken`）与 Go 1.27 标准库 `http.NewCrossOriginProtection()`，复用 `internal/rpc.Server` 统一传输底座（支持 `https://` TLS 1.3 HTTP/3 + HTTP/2、`quic://`、`http://` `h2c` + RFC 7540 `Upgrade: h2c` 及本机 IPC），且以 `DisableRPC: true` 严格关闭 `/omf.v2.Service/*`（固定返回 `404`）；
  - **默认 Stateful + 完整模式开关**：默认启用标准 `Mcp-Session-Id` 有状态会话（`--session-timeout 30m` 空闲自动回收）与 SSE 响应（`--stream-keepalive 15s` 防隧道空闲断连、`X-Accel-Buffering: no` 防反代缓冲、`PropagateRequestCancellation: true` 断连立即终止 FFmpeg 探测），同时提供 `--stateless`（SEP-2567）、`--response-format sse|json` 与 `--mcp-path`（默认 `/mcp`）；
  - **开箱适配 `ngrok` / `frp` 与安全防护**：提供 `--allowed-hosts`（支持精确域名、通配符子域 `*.ngrok-free.app` 与 `*`，回环地址恒放行）解决默认 DNS Rebinding 保护拦截隧道 `Host` 头的问题；提供 `--trusted-origins` 按需放行 MCP Inspector 等浏览器工具；鉴权依次读取 `--auth-token` → `OMF_MCP_TOKEN` → `OMF_RPC_TOKEN` 并输出 RFC 6750 `WWW-Authenticate: Bearer realm="omf.mcp"`；对 `POST` 工具执行单独并发限流（`--max-concurrent`）而不阻塞长连接 `GET` SSE 与 `DELETE` 会话释放；
  - 新增警告码 **`OMF-W1011`**（`UNAUTHENTICATED_MCP_HTTP`）：在非回环地址监听或配置了 `--allowed-hosts` 且未启用 Bearer Token 时输出安全告警并允许启动；在 stdio 模式下误传 HTTP 专属参数立即以 `OMF-E7001` 快速失败。
- **公开 Go SDK `pkg/rpcclient` 对齐 `v1.4.5`**：
  - 导出常量 `MCPProtocolVersion`（`"omf.mcp/streamable-http"`）与哨兵错误 `ErrMCPOnlyEndpoint`；
  - `ReadyInfo`、`PingResult` 与 `ServerCapabilities` 新增 `MCPURL` / `MCPMode` 字段及 `IsMCPOnly()` / `SupportsMCP()` 辅助方法；`NewFromReadyFile` 检测到纯 MCP ready-file 时返回 `ErrMCPOnlyEndpoint` 及完整 `ReadyInfo` 避免误调 Connect-RPC；
  - 新增 `Client.Healthz(ctx)` 与 `ProbeHealthz(ctx, cfg)`，支持跨 IPC / `http://` / `https://` / `quic://`（含 CA 与 `ExpectedTLSFingerprint`）一键探测服务端协议与 MCP 发现元数据。
- **零基础中文指南与文档全量同步**：
  - 新增 [`docs/guides/howto/MCP_STREAMABLE_HTTP_GUIDE.md`](../../../guides/howto/MCP_STREAMABLE_HTTP_GUIDE.md)（带拓扑图、Windows PowerShell & Linux bash 命令、`ngrok` 双解法、`frpc.toml` + Nginx 反代配置、MCP Inspector 调试、局域网 TLS 1.3 及 401/403/404/405 报错速查表）；
  - 同步更新 `README.md`、`docs/README.md`、`zensical.toml`、`HOWTO.md`、`SERVE_AND_MCP.md`、`CONTRACT_WHERE_RPC_MCP.md`、`INTEGRATION.md`、`CLI_SCHEMA.md`、`ERROR_CODES.md`、`TESTED_ENVIRONMENTS.md`（新增 Debian 12.15 实测记录）及 `omf-docgen`/`cog` 自动生成参考文档。

### Changed & Fixed

- **长连接 SSE 优雅关停加速（`internal/rpc/server.go`、`server_h2c_upgrade.go`）**：将 `http.Server.BaseContext` 与 `h2cUpgradeBridge` 绑定至 `serveCtx`，收到 `SIGINT`/`SIGTERM` 时所有活跃 SSE 连接立即收到上下文取消并毫秒级退出，消除原先 5 秒 `Shutdown` 等待；
- **CORS 响应头扩展与告警隔离**：CORS 放行方法新增 `DELETE`，允许/暴露头新增 `Mcp-Session-Id`、`MCP-Protocol-Version` 与 `Last-Event-ID`；纯 MCP HTTP 模式下不再发射针对 RPC 的 `OMF-W1009` HTTP/1.1 弃用头；
- **三平台与跨机全量实测**：在 **Windows 11**、**WSL2 Arch Linux** 与 **Debian 12.15 虚拟机**（52/52 包 `go test -race` 0 竞态、官方 Python `mcp` SDK 6 组套件、真实 FFmpeg 全套只读工具、Homebrew `curl 8.24.0` HTTPS HTTP/3 + HTTP/2 + `h2c` + RFC 7540 `Upgrade: h2c`、`oha` 2,000 请求 32 并发 100% 200 OK @ 9,180 req/s / RSS 46 MB / 7 FD、以及 Windows 11 → Debian 12.15 跨机 TLS 1.3 + `ngrok` Host 实测）全部通过。

## [1.4.4] — 2026-12-25

`v1.4.4` 统一 RPC 协议前缀、HTTP/1.1 → `h2c` 自动升级与全栈 `x86-64-v2 + AVX` 强制 SIMD 正式版：将对外 Connect-RPC v2 网络前缀统一收敛为 Postman/浏览器友好的标准 **`https://`**、严格 QUIC **`quic://`** 与明文 **`http://`**（旧 `h3://`/`h2://`/`h2c://` 保留为自动归一化并输出 `OMF-W1010` 的弃用别名），新增基于 Go 1.27 原生 `net/http`（零弃用依赖）的 **RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动转换**（同时保留纯 HTTP/1.1 兼容与 `OMF-W1009` 告警）；全面强制 **`x86-64-v2 + AVX`** 编译与启动硬门禁（ARM64 保持 `GOARM64=v8.0` + NEON），并开启 Go `1.27.5` 原生 **`GOEXPERIMENT=simd`（`simd/archsimd`）**、精简 Plan 9 SSE4.2/AVX 汇编内核与持续维护的 **`bytedance/sonic v1.16.0`** SIMD JSON 引擎加速热路径。

### Added

- **全栈强制 `x86-64-v2 + AVX` + Go 1.27 `GOEXPERIMENT=simd` + 活跃 SIMD 库与汇编内核（`internal/infra/simd`）**：
  - **双重硬门禁（编译期 + 启动期）**：`internal/infra/simd` 与 `pkg/rpcclient` 均在 `amd64` 上通过 `//go:build amd64 && !amd64.v2` 编译期硬拒绝 `GOAMD64=v1`，在内部构建中通过 `//go:build !goexperiment.simd` 强制开启 Go 1.27 `GOEXPERIMENT=simd`；进程 `init()` 启动期与 `platform.CheckRuntimeBaseline()` 强制校验 `x86-64-v2`（SSE3/SSSE3/SSE4.1/SSE4.2/POPCNT/CMPXCHG16B）+ **`AVX`（含 OSXSAVE）**，不满足的 CPU 无法编译且无法启动（ARM64 维持 `GOARM64=v8.0` + NEON）；
  - **三层 SIMD 向量加速内核**：
    - Go 1.27 原生 `simd/archsimd`（AMD64 128-bit AVX / 256-bit AVX2 与 ARM64 NEON 向量内建：`CountByte`、`ToLowerASCII`、`IndexByte`、`HasControlOrNewline`）；
    - 精简 Plan 9 SSE4.2 + AVX（纯 VEX-128）汇编内核（`internal/infra/simd/kernels_amd64.s`：`crc32cSSE42`、`popcountWordsSSE42`、`hasControlBytesAVX`、`indexByteAVX`）；
    - 引入活跃维护的 **`github.com/bytedance/sonic v1.16.0`** 加速 L2 `.json.zst` 能力/探针缓存编解码与 NDJSON 流帧结构预校验（保持对外契约 100% 遵循 Go 1.27 `encoding/json/v2`），与 `klauspost/cpuid/v2`、`klauspost/compress` 及标准库硬件 SHA-256 协同；
  - 真实接入热路径：`internal/infra/cache`、`internal/feature/capabilities`、`internal/core/contractv2`、`internal/mcp` 与 `internal/feature/doctor`（新增 `simd_acceleration` 检查项并增强 `platform_baseline` 输出 `x86-64-v2+avx`）。
- **RFC 7540 HTTP/1.1 → `h2c` 自动协议升级（`internal/rpc/server_h2c_upgrade.go`）**：
  - 零弃用包实现（不使用已弃用的 `golang.org/x/net/http2/h2c` 或 `x/net/http2.Server`），基于 Go 1.27 `net/http` 原生 `SetUnencryptedHTTP2(true)` 与 `golang.org/x/net/http2/hpack`，自动将带 `Connection: Upgrade, HTTP2-Settings` + `Upgrade: h2c` 的 HTTP/1.1 请求（如 `curl --http2 http://...`）原地回 `101 Switching Protocols` 并无缝转交 `h2c` 处理；
  - 纯 HTTP/1.1 请求（无 Upgrade 头，如 Postman / `curl --http1.1`）继续保留支持，返回 `OMF-W1009` 弃用告警与 `Upgrade: h2c` / `X-OMF-H2C-Upgrade: supported` 升级提示头；`ReadyInfo` 与 `PingResult` 新增 `h2c_upgrade` 标识。
- **统一 RPC 端点前缀、解耦客户端能力发现、TLS 指纹固定与 MCP 只读资源**：
  - 规范网络前缀统一为 **`https://`**（TLS 1.3 H3+H2）、**`quic://`**（严格 QUIC/HTTP/3）与 **`http://`**（明文默认 `h2c` + HTTP/1.1 自动升级）；`ReadyInfo`、`PingResult` 与启动日志统一输出规范化 `endpoint`、标准 **`http_url`**（加密端点恒为 `https://host:port`，明文端点恒为 `http://host:port`）、**`features`** 能力标签清单与 **`simd_baseline`**，HTTP 响应与 CORS 透出 `X-OMF-Protocol-Version` 与 `X-OMF-Server-Version`；
  - 新增警告码 **`OMF-W1010`**（`DEPRECATED_RPC_PREFIX`），旧前缀 `h3://`（→ `quic://`）、`h2://`（→ `https://`）、`h2c://`（→ `http://`，保留严格 `h2c` 语义）自动归一化并向 `stderr`（及 `Config.OnDeprecatedPrefix` 回调）输出迁移提示；
  - 零内部依赖 SDK **`pkg/rpcclient`** 升级解耦能力：新增 `TypedCaller` 接口、`DiscoverCapabilities` / `RefreshCapabilities` / `SupportsMethod` / `SupportsFeature` 动态版本自适配、`NewFromReadyFile` 一键拉起并自动固定证书指纹，以及基于 `tls.Config.VerifyConnection`（覆盖 TLS 1.3 会话复用）的 **`ExpectedTLSFingerprint`** 常量时间 SHA-256 证书指纹固定；
  - MCP stdio 只读服务端在 12 个只读工具基础上新增 **3 个只读 MCP Resources**（`omf://server/info`、`omf://hardware/profile`、`omf://doctor/status`）。

### Changed & Fixed

- **跨机局域网自签 TLS 修复（`internal/rpc/server_tls.go`）**：将 `--tls-self-signed` 证书 `NotBefore` 宽容窗口由 `-5m` 扩展至 `-24h`（解决 Windows/Linux 虚拟机 RTC 时钟偏差导致的 X.509 时间校验失败），并在通配符绑定（`0.0.0.0` / `::`）时自动将宿主机局域网网卡 IP 与 `os.Hostname()` 写入证书 SAN。
- **E2E 独立环境与 CI/构建全量同步**：修复 `test/e2e/test_dynamic_pbt_faker_e2e.py` 在未激活 `mise` 环境直接跑 `pytest` 时自动注入 `GOAMD64=v2` + `GOEXPERIMENT=simd`；`.goreleaser.yaml`、`Dockerfile` 与 `.github/workflows/{e2e,release,docs-pages}.yml` 统一启用 `GOAMD64=v2` + `GOEXPERIMENT=simd`，全量同步第三方许可清单（`THIRD_PARTY_NOTICES.md`、`third_party/licenses/github.com_bytedance_sonic.txt`）及所有中文手册、CLI 参考与 man 手册页。

## [1.4.3] — 2026-12-24

`v1.4.3` Connect-RPC v2 框架扩容与 MCP 全能力对齐正式版：将 Connect-RPC v2 服务端与零内部依赖公开 SDK `pkg/rpcclient` 从 11 个扩展至 **17 个强类型接口**（补齐全部能力查询/检查/实时校验接口与完整参数透传），新增常量时间 **Bearer Token 鉴权（`--auth-token` / `OMF_RPC_TOKEN`）**、**`X-Request-Id`** 链路追踪与 `PingResult.HTTPProtocol` 协议回传，同时将 **MCP stdio 只读服务端从 7 个对齐扩展至 12 个严格只读工具**并加固输入校验与模糊测试。

### Added

- **Connect-RPC v2 框架扩展至 17 个强类型 Procedure（`d9df21c`）**：
  - `/omf.v2.Service/*` 新增 6 个由 `internal/engine.Service` 直驱的一元强类型接口（均同步支持原始 `Accept: application/x-ndjson` 直出流）：`Validate`、`CapabilitiesTopic`、`CapabilitiesCommonArgs`、`CapabilitiesInspect`、`CapabilitiesBatch`、`CapabilitiesCheckArgs`（连同原有 11 个接口共 15 一元 + 2 服务端流 `ExecStream` / `PreflightStream`）；
  - 补全 `SimpleQueryParams`（`limit` / `cursor` / `include_virtual` / `skip_runtime_probe` / `no_validate` / `strict`）、`CapabilitiesListParams`（`match` / `flags` / `refresh`）与 `PreflightParams`（`codec` / `media_types` / `decoders` / `hwaccels` / `filters` / `subtitle_*` / `status_filters` / `tag_filters` / `verify_play` / `skip_hardware` / `refresh` / `limit` / `cursor`）全量参数透传与安全校验。
- **可选常量时间 Bearer Token 鉴权与 `X-Request-Id` 追踪**：
  - `serve` 与 `client` 新增 `--auth-token`（推荐通过环境变量 `OMF_RPC_TOKEN` 传入，避免 Shell 历史泄露），对全部 `/omf.v2.Service/*`（含原始 NDJSON 直出流）强制执行常量时间校验（未授权返回 HTTP `401 unauthenticated`），同时保持 `GET/HEAD /healthz` 免鉴权并暴露 `auth_required` 字段以便负载均衡与 QUIC/h2c 探活；
  - 新增 `X-Request-Id` 请求追踪头透传与自动生成（`omf-<hex>-<seq>`），并同步更新 CORS 允许/暴露头清单。
- **零内部依赖公开 Go SDK `pkg/rpcclient` 能力增强**：
  - 新增 6 个对应强类型客户端方法（`Validate` / `CapabilitiesTopic` / `CapabilitiesCommonArgs` / `CapabilitiesInspect` / `CapabilitiesBatch` / `CapabilitiesCheckArgs`）；
  - 新增 `WaitReadyFile`（原子轮询 `--ready-file`）、泛型解码器 `Envelope[T]` / `DecodeEnvelope[T]` / `DecodeData[T]` / `DecodeStreamFrame` / `ErrorPayload`、`StreamRawNDJSON`（`iter.Seq2` 原生流式消费）、`AuthToken` / 自定义 `Headers` / `OnDeprecation` 回调与 `LastDeprecationWarning()`。
- **只读 MCP stdio 服务端扩展至 12 个工具并实现全能力对齐（`1542953`）**：
  - 在原有 7 个工具基础上新增 5 个严格只读工具（全部声明 `ReadOnlyHint=true`、`DestructiveHint=false`、`IdempotentHint=true`、`OpenWorldHint=false`）：`ffmpeg_version`、`ffmpeg_validate`、`ffmpeg_capabilities_common_args`、`ffmpeg_capabilities_inspect`、`ffmpeg_capabilities_batch`；
  - 补齐现有工具参数：`ffmpeg_detect` 新增 `no_cache`；`ffmpeg_capabilities_check_args` 新增 `refresh` / `limit` / `cursor` 与 `static_only` 下自动关闭 `verify_decode` 护栏；
  - 强化全工具输入边界校验（拒绝控制字符、参数长度上限 `4096`、`where` 上限 `1024`、批量 `<=32`、inspect `<=64`、`check-args` `<=16`）并新增 `FuzzMCPToolInputValidation`。

### Changed & Fixed

- **修复 `/omf.v2.Service/Ping` 返回的 `http_protocol` 字段恒为空的问题**：在 HTTP 中间件将服务端实际观测到的协议规范化为标准短标识（`h3` / `h2` / `h2c` / `http/1.1`）并写入请求上下文透传至 `PingResult.HTTPProtocol`，外部 `pkg/rpcclient` 与 Connect-ES 调用方无需客户端侧回填即可直接读取实际协商协议。
- **模块化拆分与下游全链路验证**：
  - 拆分 `internal/cli/client_io.go`、`internal/rpc/server_typed_handlers.go`、`internal/rpc/server_typed_helpers.go`、`internal/mcp/tools_capabilities_ext.go`，全仓严格守住单文件 `<= 450` 行门禁；
  - 新增 `TestRPCFrameworkDownstreamSimulation`（32 并发压力回归 + 401 槽位防泄漏验证）、扩展 `FuzzRPCRequestDecodeAndDispatch` 与 Python MCP/RPC E2E；完成 Windows 11 ↔ WSL2 Arch Linux（含 `-race` 服务端 0 竞态）8 组双向跨 OS 全协议（`https://` CA 信任 / 严格 `h3://`·`quic://` / 严格 `h2c://` / HTTP/1.1 `OMF-W1009` / Bearer 401 / 三线编码 `json`·`cbor`·`ndjson` / 原始 NDJSON 流）、本地 Named Pipe & Linux UDS `0600`、真实 Python & Go MCP SDK 12 工具接入、221 项 pytest E2E、14 项 Robot、5 项 Bats、Sybil 文档示例与 Zensical 构建全量验证。

## [1.4.2] — 2026-12-24

`v1.4.2` 网络协议与 NDJSON 增强正式版：完善 Connect-RPC v2 对 **NDJSON 线编码与原生 `Accept: application/x-ndjson` 直出流**的端到端支持，强化 **QUIC / HTTP/3 与 `h2c`**（新增 `h3://`/`quic://`/`h2c://` 严格端点、本机 IPC 与明文默认优先 `h2c`），正式将 **HTTP/1.1 RPC 传输标记为弃用（`OMF-W1009`，将在未来版本移除）**，同步全量升级 Go/Python 依赖并完成 Windows 11 ↔ WSL2 Arch Linux（含 `-race` 竞态检测）双向高并发实机压测与文档勘误。

### Added

- **完整 NDJSON 编解码与 RPC 传输/直出流支持**：
  - Connect-RPC v2 新增 **`ndjson` 线编码**（`rpcclient.CodecNDJSON`，支持 `application/ndjson` 与 `application/connect+ndjson`），注册至 `ConnectCodecs()`、`/healthz`、`Ping`、`ReadyInfo` 及 CLI `--rpc-codec json|cbor|ndjson` 与动态补全；
  - 新增原始 NDJSON 流式直出层（`internal/rpc/server_ndjson.go`）：对 `/omf.v2.Service/*` 发送 `Accept: application/x-ndjson` 可直接接收每帧 `http.Flusher` 即时刷盘的 `omf.stream/v2` 换行 JSON 流（无需 5 字节 Connect 二进制包头），内置 `Content-Encoding: gzip` 受限解压、超限 `413 resource_exhausted` 防护与 `Connect-Timeout-Ms` 超时夹紧；
  - `contractv2.DecodeStream(FormatNDJSON)` 从整包 `io.ReadAll` 重写为 `bufio.Reader` 真正逐行增量流式解码。
- **强化 QUIC / HTTP/3 与 `h2c` 协议支持**：
  - 新增显式严格协议端点前缀 **`h3://host:port`**、**`quic://host:port`**（严格 TLS 1.3 QUIC/HTTP/3，服务端纯 UDP 监听不占 TCP 端口、客户端不回退 TCP）与 **`h2c://host:port`**（严格明文 HTTP/2，拒绝 HTTP/1.1），`--ready-file` 与启动日志完整保留原始协议前缀；
  - 修复明文 `http://` 与本机 IPC（Windows Named Pipe / Linux UDS）客户端原先默认落回 HTTP/1.1 的问题，改为优先探测并协商 **`h2c`**（兼容旧版或 `--disable-http2` 守护进程时自动平滑回退）；
  - 统一优化服务端、RPC 客户端与下载层的 QUIC 参数（`KeepAlivePeriod: 15s`、`MaxIdleTimeout: 45s`、`MaxIncomingStreams: 256`、`MaxIncomingUniStreams: 128`、`Allow0RTT: false`）。
- **新增 `--disable-http1` 开关（`serve` 与 `client`）**：支持立即禁用已弃用的 HTTP/1.1 协议，强制只允许 HTTP/3、HTTP/2 或 `h2c`。

### Deprecated

- **HTTP/1.1 RPC 传输正式标记为弃用（`OMF-W1009`，将在未来版本中移除）**：
  - 注册新警告码 **`OMF-W1009`**（`DEPRECATED_HTTP11`），并在 `ReadyInfo` 与 `PingResult` 中输出 `deprecated_protocols: ["http/1.1"]`；
  - 服务端对 HTTP/1.1 请求自动附带标准弃用头 `Deprecation: true`、`Warning: 299 - "OMF-W1009: ..."` 与 `X-OMF-Deprecated-Protocol: http/1.1`（同步加入 CORS `Access-Control-Expose-Headers`），服务端启动与 CLI `client` 协商到 `http/1.1` 时向 `stderr` 打印 `OMF-W1009` 告警；
  - `--disable-http2` 标记为 `[DEPRECATED]`。

### Changed & Fixed

- **架构模块化重构与边界修复**：
  - 将 `internal/rpc/server.go` 拆出 `internal/rpc/server_listen.go`（`server.go` 精简至 350 行），将 `pkg/rpcclient/transport_http3.go` 拆出 `transport_h2c.go` 与 `transport_tls.go`，严格遵守单文件 `<= 450` 行可维护性门禁；
  - 修复 `ExecStream` 命中 CLI 执行器非零退出且零帧输出时静默断流的问题，现自动补发结构化 `OMF-E1007` 错误帧；
  - 统一 `internal/cli/client.go` 的 `writeClientCBORItem` 为 `cbor.CoreDetEncOptions()`（与 `contractv2`/`pkg/rpcclient` 对齐）并补齐 `res.Frames` 的 `cbor-seq` 编码分支；
  - 修复 `internal/infra/netpolicy/proxy.go` 中 `http.ProxyFromEnvironment` 全局 `sync.Once` 缓存导致动态环境变量与测试隔离失效的问题（切换为 `httpproxy.FromEnvironment()`）；
  - 修复 `internal/cli/render/human.go` 滞后的 `--where` 格式报错提示（补全 `cbor` / `cbor-seq`）。
- **依赖升级与合规同步**：
  - 升级 Go 依赖：`github.com/jedib0t/go-pretty/v6` (`v6.9.6 -> v6.10.0`)、`github.com/tidwall/pretty` (`v1.3.2 -> v1.4.0`) 及间接依赖（`bitset`、`ciinfo`、`natural`、`go-diff`、`gjson`/`match`/`sjson`），同步更新 `THIRD_PARTY_NOTICES.md`；
  - 升级 Python 工具链下限：`rumdl>=0.4.4`、`hypothesis>=6.177.4`。
- **文档全面审校与多平台验证**：
  - 修正 `SERVE_AND_MCP.md`、`CONTRACT_WHERE_RPC_MCP.md`、`INTEGRATION.md`、`RPC_AND_NETWORKING.md`、`CLI_SCHEMA.md`、`ERROR_CODES.md` 中的历史示例与 Linux UDS 权限（`0o600`）偏差，同步刷新 `omf-docgen`（`CLI_REFERENCE.md`、`man/one-more-ffmpeg.1`）与 `AUTOGEN_SUMMARY.md`；
  - 完成 Windows 11 ↔ WSL2 Arch Linux（`-race` 竞态检测 0 数据竞态）双向 32 并发全协议风暴压测、全量 Go 单测/Fuzz/四平台交叉编译与 Python E2E 回归验证。

## [1.4.1] — 2026-12-22

`v1.4.1` 维护与行为改进版：修复 `capabilities check-args` 在 Matroska 封装不兼容时自相矛盾地推荐 `.mkv / -f matroska` 的缺陷，新增可选解码回环验证 `--verify-decode`（覆盖 CLI / 契约 v2 / `--where` / MCP），并按方案 B 恢复 `preflight` 零参数默认 `--scope auto`（含 Connect-RPC `PreflightParams` 补齐 `scope` 与 `all` 字段）。

### Breaking Changes

- **恢复 `preflight` 零参数默认 `--scope auto`**：直接执行 `one-more-ffmpeg preflight`、Connect-RPC 空参数 `Preflight{}` 或 MCP `ffmpeg_preflight` `{}` 不再返回 `OMF-E7001`，而是默认按 `scope=auto` 探测全部 FFmpeg 声明的硬件加速/硬件编码器及常用软件编码基线（`libx264`、`libx265`、`libvpx-vp9`、`libsvtav1`、`mjpeg`、`aac`、`libmp3lame`、`libopus`、`flac`、`png`；极简构建自动回退为最多 4 个非实验编码器）。`preflight` 缓存版本同步升至 `preflight-v10`。单独传入 `--format <fmt>` 而不提供 `--codec`/`--codecs`/`--all` 仍返回 `OMF-E7001`。

### Added

- **`capabilities check-args --verify-decode` 解码回环验证**：
  - 在编码探针退出码为 0 后，自动对临时输出文件执行第二段严格解码回环探针（`ffmpeg -hide_banner -loglevel error -xerror -i <outFile> -f null -`），精准捕获「封装写盘成功但缺失 FourCC/extradata 导致无法回读解码」的伪成功组合（例如 `-c:v rv20 -f avi`）及空输出文件，输出诊断码 `decode_roundtrip_failed`、原生容器修正建议与 `suggested_command`；
  - 对 `null`、`md5`、`framemd5`、`crc`、`hash`、`tee`、`pcm_*` 等不可解码 sink 封装器自动标记 `decode_status=skipped`；
  - 完整贯穿 `model.CapabilityCheckArgsData`、`contractv2` 投影视图、`--where` 过滤环境（`decode_status` / `decode_duration_ms`）、人类视图及 MCP `ffmpeg_capabilities_check_args`（`verify_decode` 参数）。
- **Connect-RPC `PreflightParams` 新增 `scope` 与 `all` 字段**：`pkg/rpcclient.PreflightParams`、服务端 `server_connect.go` 与安全校验 `server_security.go` 全面支持 `scope: "auto"|"hardware"|"all"` 及 `all: true`。

### Fixed

- **修复 `capabilities check-args` 容器/编码不兼容建议自相矛盾（`format_codec_mismatch`）**：
  - 提取命令中显式 `-f <muxer>` 与输出扩展名，当失败命令本身已使用 Matroska（`-f matroska` / `.mkv`）时不再反向推荐 `.mkv / -f matroska`；
  - 内置常见编码器原生容器映射（如 `rv10`/`rv20` → `-f rm`/`.rm`、`wmv1`/`wmv2` → `-f asf`/`.asf`、`flv` → `-f flv`/`.flv` 等），同时填充 `diagnostic.token` 并生成可直接替换 `-f` 与输出扩展名的 `suggested_command`；
  - 扩展匹配 FFmpeg `does not yet support muxing` 类封装报错信息。

## [1.4.0] — 2026-12-21

`v1.4.0` 正式版：全面切换至 **Data Contract v2（`omf.*/v2`）** 与 **Go 1.27 `encoding/json/v2`**，引入多格式输出（JSON / NDJSON / CBOR / CBOR-Seq）、`--where` 动态表达式过滤、Connect-RPC v2 本地/HTTPS（TLS 1.3 HTTP/3→H2→H1.1）远程服务与 `pkg/rpcclient`、全平台 MCP stdio AI 工具、L1/L2 Zstd 能力缓存、实时探针缓存失效、全动态镜像池测速下载、受控系统三件套覆盖以及多用户 Linux FHS `--system` 权限隔离。

> **⚠️ 从 `v1.3.x` 及更早版本升级必读**：`v1.4.0` 包含不兼容的契约、配置与缓存变更。升级前请先用旧版执行 `one-uninstall` 与 `completion uninstall`，并**彻底删除旧数据目录**（Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；Linux/macOS：`~/.local/share/onemoreffmpeg` 或 `$XDG_DATA_HOME/onemoreffmpeg`；若设置了 `ONE_MORE_FFMPEG_HOME` 则删除对应目录），再使用 `v1.4.0` 重新安装。详见 [`MIGRATION.md`](../../../guides/MIGRATION.md)。

### Breaking Changes

- **全面切换 Data Contract v2（`omf.*/v2`）**：移除历史 `--json`（`onemoreffmpeg.result/v1`）与 `--lae-compat` / `LAE_FFMPEG_DIR`，统一采用 `--output-format text|json|ndjson|cbor|cbor-seq`，配套 `--detail compact|standard|full`、`--limit`、`--cursor`、`--output-file`、`--no-cache`；向交互式 TTY 直接输出二进制 `cbor`/`cbor-seq` 返回 `OMF-E1001`。
- **移除旧版 `config.toml`（`--config` / `-c`）**：配置统一收口至 CLI 标志与环境变量（`providers.toml` 保持保留）。
- **明确区分 `--output-format` 与 `--compact`**：`--output-format` 控制输出编码协议，`--detail` 控制语义字段档位，`--compact` 仅用于将 JSON 输出压缩为单行紧凑格式以便管道交接给 `jq` / `jid` 等外部工具。
- **严格 Shell 探测**：补全探测与安装仅支持 `bash` / `zsh` / `fish` / `pwsh` / `powershell`，明确拒绝 `cmd` 与 POSIX `/bin/sh`（返回 `OMF-E7005`）。
- **零 GitHub Token 透传**：移除全部 `GITHUB_TOKEN` / `GH_TOKEN` 读取与透传逻辑，GitHub API 始终保持匿名请求，触发速率限制时返回 `OMF-E3006` 提示稍后重试。
- **Linux/POSIX `--system` 默认数据根目录调整**：未设置 `ONE_MORE_FFMPEG_HOME` 时，POSIX `--system` 默认使用 `/usr/local/share/onemoreffmpeg`（发布路径链 `0755`，私有元数据目录 `0750`，不修改 `/root` 权限），解决多用户 Linux 下 `root` 系统级安装后普通用户无权访问的问题。

### Added

- **多格式输出与 `--where` 动态表达式过滤（`[EXPERIMENTAL]`）**：支持全部 v2 命令的 `json` / `ndjson` / `cbor` / `cbor-seq` 输出与三档 `--detail` 过滤；CLI `--where` 锁定为本机专用，RPC/MCP 侧通过请求载荷中的 `where` 字段过滤。
- **Connect-RPC v2 服务与 Go 客户端包（`serve` / `client` / `pkg/rpcclient`，`[EXPERIMENTAL]`）**：提供 11 个 `/omf.v2.Service/*` Procedure，支持本地 IPC（Windows Named Pipe / Linux UDS `0700`/`0600`）、TLS 1.3（HTTP/3 → HTTP/2 → HTTP/1.1 遇 UDP 黑洞 1.5s 自动回退）、JSON / 原生 CBOR `RawPayload` 双线编码以及流式 `ExecStream`。
- **MCP Stdio AI 代理服务端（`mcp serve`）**：基于官方 `modelcontextprotocol/go-sdk` 面向全平台暴露 7 个严格只读工具（`ffmpeg_detect`、`ffmpeg_doctor`、`ffmpeg_hardware_profile`、`ffmpeg_capabilities_list`、`ffmpeg_capabilities_topic`、`ffmpeg_capabilities_check_args`、`ffmpeg_preflight`）。
- **核心引擎解耦（`internal/engine`）**：统一 CLI、Connect-RPC v2 与 MCP 的只读/执行业务边界，并通过 AST 门禁强制单向依赖。
- **L1/L2 缓存体系与实时探针防击穿**：`capabilities` 接入 L2 原子 `.json.zst`（约 30× 压缩、64 MiB 解压炸弹防护）+ L1 `otter/v2` 内存池；`detect` 接入按二进制指纹与 `mtime` 校验的探针缓存，明确划分实时命令（`validate`/`preflight`/`doctor`）不缓存边界并支持 `--no-cache` 强制绕过。
- **全动态镜像发现与 `--speed-test` 测速**：移除硬编码镜像表，运行时动态解析 Hiwiki（纯 Go Brotli）与 Akams（Next.js chunk）90+ 活节点并支持 jsDelivr；新增 `--speed-test` 128 KiB Range GET 实时吞吐优选。
- **受控系统三件套覆盖（`--overwrite-system-ffmpeg`）**：强制同时传 `--system --authorize-system` 并校验真实 Administrator/root 提权，覆盖受保护系统目录需显式 `--force`，写入前强制备份并记录 journal 支持回滚。

### Changed & Fixed

- **全仓生产代码 100% 迁移至 Go 1.27 `encoding/json/v2`**：移除所有生产代码 `encoding/json` v1 导入，保证确定性序列化与 64 位精确整数解析。
- **客户端 CBOR / CBOR-Seq 输出修复**：修复 `client call` / `client ping` / `client methods` / `client exec` 在 `--output-format cbor` 与 `--output-format cbor-seq` 下回退为 JSON 的问题，统一输出规范 RFC 8949 / RFC 8742 二进制。
- **安全加固与多环境实机验证**：收紧 `gosec` 行内 `#nosec` 审计与 RPC/MCP 输入路径及 `check-args` 沙箱拦截；完成 Windows 11、WSL2 Arch Linux、openEuler 20.03（最低基线 `glibc 2.28` / `x86-64-v2`）、openEuler 22.03（PVE VM 三类账号跨用户 + UDS RPC + MCP 复测）与 GitHub Actions 四平台 CI 全量回归。
