# OneMoreFFmpeg

跨平台 FFmpeg 管理工具（纯 Go 零 CGO 单文件静态二进制）。

集 FFmpeg **发现校验、动态镜像测速下载、版本化安装、多 Shell 环境/补全管理、19 项能力探测（L1/L2 Zstd 缓存）、零 CGO 硬件画像、短链实测预检、Connect-RPC v2 远程服务与 MCP AI 代理工具**于一体。

- **当前稳定版**：`v1.4.13`（`stable` / `master` 分支）
- **在线文档站**：<https://froyocatqwq.github.io/OneMoreFFmpeg/>
- **下载与变更**：[GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) · [版本变更总索引](docs/releases/CHANGELOG.md)

> **⚠️ `v1.3` 及更早版本升级/重装到 `v1.4` 必读**：`v1.4` 包含不兼容的契约、配置与缓存变更。从 `v1.3.x` 或更早版本升级或重新安装到 `v1.4` 时，**不仅要卸载旧版，还必须彻底删除 OneMoreFFmpeg 数据目录**（Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；Linux/macOS：`~/.local/share/onemoreffmpeg` 或 `$XDG_DATA_HOME/onemoreffmpeg`；若设置了 `ONE_MORE_FFMPEG_HOME` 则删除对应目录），再重新安装 `v1.4`。详见 [`MIGRATION.md`](docs/guides/MIGRATION.md)。

| 维度 | 说明 |
|---|---|
| **支持平台** | Windows 10 1809+ (`amd64`，强制 `x86-64-v2 + AVX`) · Linux `amd64`（强制 `x86-64-v2 + AVX`） / `arm64` (`glibc >= 2.28`，`ARMv8.0-A + NEON`) · macOS 14+ Apple Silicon (`darwin/arm64`) |
| **下载渠道与加速** | Windows/Linux 默认 `official`（FFmpeg-Builds，`daily` / `--track stable`）；macOS 默认 `martin-riedl`；支持自定义 URL/目录模式、全动态镜像池（Hiwiki Brotli + Akams Next.js + jsDelivr）与 `--speed-test` 实时测速 |
| **CLI 与契约 v2** | 21 个一级命令 / 58 个可见命令；生产代码 100% `encoding/json/v2`；支持 `--output-format text\|json\|ndjson\|cbor\|cbor-seq`、`--where` 动态过滤；退出码 `0` / `1` / `2` / `130` |
| **RPC 与 AI 代理** | `[EXPERIMENTAL]` `serve` / `client` / `pkg/rpcclient` 提供 Connect-RPC v2（19 个 Procedure，含独立 `DetectParams`、17 项 Unary JSON+CBOR `CallRaw` 全覆盖、本地 IPC `h2c` + 统一规范前缀 `https://` / `quic://` / `http://` 与标准 `http_url`、明文默认 `h2c` + RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动转换 + `json`/`cbor`/`ndjson` 三线编码与 `Accept: application/x-ndjson` 直出流 + `--default-*` 默认目标 + 每请求 `X-OMF-Default-*` Header 覆写 `rpc-header-target` + 可选 Bearer 鉴权 + SHA-256 指纹固定与动态能力发现；HTTP/1.1 保留但已弃用 `OMF-W1009`，旧别名 `h3://`/`h2://`/`h2c://` 归一化并提示 `OMF-W1010`；macOS 仅客户端）；`mcp serve` 提供全平台 14 个严格只读 MCP 工具与 3 个只读 MCP 资源（含 `omf://server/info` `resource_count` 与 `header_target_headers`），默认 stdio，支持 `--listen` 纯只读 Streamable HTTP（Stateful/Stateless、SSE/JSON、Bearer Auth、`--default-*` 与每请求 `X-OMF-Default-*` Header 覆写、显式局域网 IP 自动放行与 `--allowed-hosts` 适配 `ngrok`/`frp`，绝不暴露 Connect-RPC） |
| **许可证** | `GPL-3.0-only`（详见 [`LICENSE`](LICENSE)） |

---

## 快速开始

从 [GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) 下载对应平台的裸二进制（以 `v1.4.13` 为例），校验 `SHA256SUMS.txt` 后执行一键安装：

```bash
# Linux (amd64 / arm64) 或 macOS 14+ (darwin-arm64)
chmod +x one-more-ffmpeg-v1.4.13-linux-amd64
./one-more-ffmpeg-v1.4.13-linux-amd64 one-install --speed-test
./one-more-ffmpeg-v1.4.13-linux-amd64 completion install
```

```powershell
# Windows (PowerShell 5.1 / PowerShell 7+)
.\one-more-ffmpeg-v1.4.13-windows-amd64.exe one-install --speed-test
.\one-more-ffmpeg-v1.4.13-windows-amd64.exe completion install
```

**关闭当前终端并打开新终端**后，即可直接使用 `ffmpeg` 与 `one-more-ffmpeg`：

```bash
ffmpeg -version                                          # 验证 FFmpeg 已就绪
one-more-ffmpeg doctor                                   # 环境与三件套健康检查
one-more-ffmpeg capabilities                             # 19 项 FFmpeg 能力摘要（L1/L2 Zstd 缓存）
one-more-ffmpeg capabilities formats --match mkv         # 格式别名与编码器提示
one-more-ffmpeg hardware                                 # 零 CGO 本机 CPU / GPU 硬件画像
one-more-ffmpeg preflight                                # 零参数自动预检（硬件 + 常用软编基线）
one-more-ffmpeg preflight --codecs libx264+aac --format mp4
one-more-ffmpeg upgrade --speed-test                     # 测速升级受管 FFmpeg
one-more-ffmpeg update --apply                           # 自更新 CLI 并自动刷新补全
```

---

## 核心功能

- **发现与校验（`detect` / `validate`）**
  自动识别受管目录（`managed`，支持 `--no-managed`）、`PATH` 与常见路径，支持 `--isolated` / `OMF_ISOLATED` 便携隔离模式，校验 `ffmpeg` / `ffprobe` / `ffplay` 三件套指纹；深度扫描参数严格收口至 `detect`。
- **动态镜像测速、安装与受控系统覆盖（`one-install` / `install` / `upgrade` / `uninstall` / `journal`）**
  零硬编码镜像表，运行时动态解析 Hiwiki（Brotli 解压）与 Akams（Next.js chunk）90+ 活节点并支持 jsDelivr；支持 `--speed-test` 128 KiB Range GET 实时吞吐优选、断点续传、SHA-256 校验、内核级 `os.OpenRoot` 安全解压与事务回滚。
  支持 `--overwrite-system-ffmpeg` 受控替换系统级三件套（强制 `--system --authorize-system` + 真实 Administrator/root 提权 + 受保护目录 `--force` + 自动备份回滚）。
- **多 Shell 环境与动态补全（`env` / `completion` / `doctor` / `update`）**
  Windows 自动配置 NTFS 硬链接别名与用户/系统 `PATH`；Linux/macOS 配置 `~/.local/bin` shim（`--system` 默认落盘 `/usr/local/share/onemoreffmpeg` 以支持跨用户访问）与多 Shell 配置；内置 `bash` / `zsh` / `fish` / `pwsh` / `powershell` 五种 Shell 实时动态补全（严格拒绝 `cmd` 与 `/bin/sh`）。
- **能力探测、硬件画像与短链预检（`capabilities` / `hardware` / `preflight`）**
  支持 19 项能力探测、15 类单列表（分页精确返回 `total` 与 `total_unfiltered`）、FFmpeg 7.1+/8.x 数组型 `AVOption`（`[<type>]`）解析、`profile` / `options` / `common-args` / `topic` / `inspect` / `batch`（含 `--count-only`） / `check-args` 静态与 BT.709 色彩标注 1:1 多轨合成命令诊断（含 `probe_input_mode`、`--probe-subtitle`、`colorspace_mismatch` 与 `--verify-decode`）；L2 原子 `.json.zst`（约 30× 压缩、64 MiB 炸弹防护、`capability-commands-v10`）+ L1 `otter/v2` 内存池；零 CGO 硬件探测与真可播回环预检。
- **Connect-RPC v2 与 AI 代理 MCP Stdio / Streamable HTTP（`serve` / `client` / `mcp` / `pkg/rpcclient`，`[EXPERIMENTAL]`）**
  Windows / Linux 支持本机 IPC（`h2c` over Named Pipe / UDS）、统一规范前缀 `https://`（TLS 1.3 QUIC HTTP/3 → HTTP/2，遇 UDP 黑洞 1.5s 无感回退）、`quic://`（严格 QUIC HTTP/3）与明文 `http://`（默认 `h2c` + 自动 RFC 7540 HTTP/1.1 `Upgrade: h2c` 升级，保留 HTTP/1.1 兼容并提示 `OMF-W1009`；对外 `ReadyInfo`/`PingResult` 附带标准 `http_url` 便于 Postman/浏览器直连），支持 `json` / 原生 CBOR `RawPayload` / `ndjson` 三线编码、`Accept: application/x-ndjson` 原始流与每请求 `X-OMF-Default-*` Header 目标覆写（`rpc-header-target`，旧别名 `h3://`/`h2://`/`h2c://` 归一化并提示 `OMF-W1010`；macOS 仅作为客户端）。
  `one-more-ffmpeg mcp serve` 为 Claude Desktop / Cursor / Gemini CLI 等 AI 客户端暴露 14 个严格只读 FFmpeg 诊断工具与 3 个只读 MCP 资源（`omf://server/info`、`omf://hardware/profile`、`omf://doctor/status`），默认 stdio 模式，传入 `--listen` 可启用纯只读 **MCP Streamable HTTP**（不暴露 Connect-RPC，默认 Stateful + SSE 保活 + `http.CrossOriginProtection`，支持显式局域网 IP 自动放行、`--allowed-hosts`、`--default-*`、单请求 `X-OMF-Default-*` Header 覆写与 Bearer Token 配合 `ngrok`/`frp` 等隧道工具使用）。
- **明确的安全边界**
  常规写命令默认 dry-run（需显式 `--apply`），全局写事务由 `internal/app` 单点锁串行化；不接管第三方包管理器（Scoop / winget / apt），无 GUI。

---

## 文档导航

文档中心总目录见 [`docs/README.md`](docs/README.md)（或直接访问 [在线文档站](https://froyocatqwq.github.io/OneMoreFFmpeg/)）：

| 分类 | 入口 | 说明 |
|---|---|---|
| **快速安装与迁移** | [`INSTALL.md`](docs/guides/INSTALL.md) · [`MIGRATION.md`](docs/guides/MIGRATION.md) · [`INTEGRATION.md`](docs/guides/INTEGRATION.md) | 四平台下载校验、v1.3→v1.4 清理迁移与外部集成规范 |
| **零基础教程（分主题）** | [`HOWTO.md`](docs/guides/HOWTO.md)：[安装与环境](docs/guides/howto/INSTALL_AND_ENV.md) · [渠道 Provider](docs/guides/howto/PROVIDERS.md) · [能力与预检](docs/guides/howto/CAPABILITIES_AND_PREFLIGHT.md) · [Serve 与 MCP](docs/guides/howto/SERVE_AND_MCP.md) · [MCP Streamable HTTP（ngrok/frp）](docs/guides/howto/MCP_STREAMABLE_HTTP_GUIDE.md) | 拆分为 6 篇短小聚焦的场景上手教程 |
| **完整手册（分功能）** | [`USAGE.md`](docs/guides/USAGE.md)：[安装升级环境](docs/guides/usage/INSTALL_UPGRADE_ENV.md) · [发现与渠道](docs/guides/usage/DETECT_AND_PROVIDERS.md) · [能力硬件预检](docs/guides/usage/CAPABILITIES_HARDWARE_PREFLIGHT.md) · [契约/where/RPC/MCP](docs/guides/usage/CONTRACT_WHERE_RPC_MCP.md) | 按 4 大功能域拆分的详细参数与操作手册 |
| **权威契约与参考** | [`CLI_REFERENCE.md`](docs/reference/CLI_REFERENCE.md) · [`CLI_SCHEMA.md`](docs/reference/CLI_SCHEMA.md) · [`RPC_AND_NETWORKING.md`](docs/reference/RPC_AND_NETWORKING.md) · [`WHERE_EXPRESSIONS.md`](docs/reference/WHERE_EXPRESSIONS.md) · [`ERROR_CODES.md`](docs/reference/ERROR_CODES.md) · [`TESTED_ENVIRONMENTS.md`](docs/reference/TESTED_ENVIRONMENTS.md) | 自动生成全量参数、契约 v2、Connect-RPC v2、`--where`、错误码与已测试系统环境 |
| **开发与架构** | [`ARCHITECTURE.md`](docs/development/ARCHITECTURE.md) · [`V14_TECH_DEEP_DIVE.md`](docs/development/V14_TECH_DEEP_DIVE.md) · [`E2E_TESTING.md`](docs/development/E2E_TESTING.md) · [`TECHNICAL_NOTES.md`](docs/development/TECHNICAL_NOTES.md) | 52 包分层架构、v1.4 技术栈与工程决策、多平台测试指南 |
| **版本日志** | [`docs/releases/CHANGELOG.md`](docs/releases/CHANGELOG.md) · [`v1.4.x 稳定版`](docs/releases/stable/1.4/CHANGELOG.md) · [`v1.4.x 预览演进`](docs/releases/prerelease/1.4/CHANGELOG.md) | 按版本系列查阅正式版与预览版变更 |
| **历史与归档** | [`docs/archive/README.md`](docs/archive/README.md) | 统一归档已退役 v1 Schema、`ADR-0001` / `ADR-0004` 与早期变更日志 |

---

## 开发与验证

需要 Go `1.27.5`（推荐使用 `mise` 管理工具链）：

```bash
mise exec -- go test -race -count=1 ./...
mise run quality
mise run e2e-all
```

四平台零 CGO 静态编译（`CGO_ENABLED=0`、`GOEXPERIMENT=simd`）：`amd64` 强制 `GOAMD64=v2`（启动期硬校验 **`x86-64-v2 + AVX`**，无此指令集的 CPU 无法编译与启动），`arm64` 使用 `GOARM64=v8.0`（NEON）。外部 Go 项目仅导入公开客户端包 `github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient` 时，在 `amd64` 平台同样须设置 **`GOAMD64=v2`**（但**不要求**开启 `GOEXPERIMENT=simd`）。依赖选型遵循“经常维护、持续更新、4–6 个月以上稳定 Release 历史、纯 Go 零 CGO 优先、适合本项目”。

---

## 许可证与安全

- 源码与文档遵循 `GPL-3.0-only`（[`LICENSE`](LICENSE)），不覆盖第三方 FFmpeg 二进制；第三方依赖与许可证清单见 [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)。
- 安全漏洞报告流程见 [`SECURITY.md`](SECURITY.md)。

