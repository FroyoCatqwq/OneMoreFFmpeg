# OneMoreFFmpeg

跨平台 FFmpeg 管理工具（Go 单文件静态二进制）。

负责 FFmpeg 的发现、校验、下载、安装、环境配置、能力探测、硬件画像、预检与实验性 Connect-RPC v2 服务调用。

- **当前稳定版**：`v1.3.5`（`stable` 分支）
- **最新预览版**：`v1.4.0-pre10`（`master` 分支）
- **变更与下载**：[`更新日志`](docs/releases/CHANGELOG.md) · [在线文档站](https://froyocatqwq.github.io/OneMoreFFmpeg/) · [GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases)

> **重要公告（Feature Freeze）**：自 **`v1.4.0-pre10`** 起至 **`v1.4.0` 正式版**，`v1.4` 系列的**大特性与大功能正式冻结**。后续所有 `v1.4.0-pre*` 预览版将专注于反复实机测试、漏洞修复、Bug 修复与文档打磨，不再引入新的大功能。
>
> **`v1.3` 及更早版本升级必读**：`v1.4` 包含不兼容的契约、配置与缓存变更。从 `v1.3.x` 或更早版本升级/重新安装到 `v1.4` 时，**不仅要卸载旧版，还必须彻底删除 OneMoreFFmpeg 数据目录**（Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；Linux/macOS：`~/.local/share/onemoreffmpeg` 或 `$XDG_DATA_HOME/onemoreffmpeg`；如设置了 `ONE_MORE_FFMPEG_HOME` 则清理对应目录），再重新安装 `v1.4`。详见 [`MIGRATION.md`](docs/guides/MIGRATION.md)。

| 项目 | 说明 |
|---|---|
| **支持平台** | Windows 10 1809+ (`amd64`) · Linux `amd64` / `arm64` (`glibc >= 2.28`) · macOS 14+ Apple Silicon (`darwin/arm64`) |
| **默认来源** | Windows / Linux：`official`（FFmpeg-Builds）；macOS：`martin-riedl`（GPLv3）；均支持自定义 URL |
| **外部契约** | 26 个一级命令（含 `serve` / `client` / `mcp`）；契约 v2（`--output-format json\|ndjson\|cbor\|cbor-seq`）；退出码 `0` / `1` / `2` / `130` |
| **服务边界** | `[EXPERIMENTAL]` `serve` 支持 Windows / Linux（本地 IPC + TLS 1.3 HTTP/3→H2→H1.1 + 明文 HTTP/h2c，Connect-RPC v2）；`mcp serve` 提供全平台只读 stdio MCP 服务；macOS 仅作为 `client` 使用 RPC |
| **许可证** | `GPL-3.0-only`（详见 [`LICENSE`](LICENSE)） |

## 快速开始

从 [GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) 下载对应平台的裸二进制，校验 `SHA256SUMS.txt` 后执行一键安装。

```bash
# Linux (amd64 / arm64) 或 macOS 14+ (darwin-arm64)
chmod +x one-more-ffmpeg-v1.3.5-linux-amd64
./one-more-ffmpeg-v1.3.5-linux-amd64 one-install
./one-more-ffmpeg-v1.3.5-linux-amd64 completion install
```

```powershell
# Windows (PowerShell 5.1 / 7)
.\one-more-ffmpeg-v1.3.5-windows-amd64.exe one-install
.\one-more-ffmpeg-v1.3.5-windows-amd64.exe completion install
```

重开终端后即可直接使用 `ffmpeg` 和 `one-more-ffmpeg`：

```bash
one-more-ffmpeg doctor                                   # 环境与三件套健康检查
one-more-ffmpeg capabilities                             # 19 项 FFmpeg 能力摘要
one-more-ffmpeg capabilities formats --match mkv         # 格式别名与编码器提示
one-more-ffmpeg hardware                                 # 本机 CPU / GPU / 运行时画像
one-more-ffmpeg preflight --format mp4 --codec libx264   # 端到端短链实测预检
one-more-ffmpeg upgrade                                  # 升级受管 FFmpeg
one-more-ffmpeg update --apply                           # 自更新 CLI
```

完整用法见 [`HOWTO.md`](docs/guides/HOWTO.md)（新手入门）与 [`USAGE.md`](docs/guides/USAGE.md)（完整手册）。

## 核心功能

- **发现与校验（`detect` / `validate`）**
  自动扫描 `PATH`、环境变量与受管目录，校验 `ffmpeg` / `ffprobe` / `ffplay` 三件套指纹。
- **下载、安装与回滚（`one-install` / `install` / `upgrade` / `uninstall` / `journal`）**
  全程强制 SHA-256 校验，支持系统代理、无硬编码全动态镜像发现（Hiwiki Brotli + Akams Next.js）、下载前 128 KiB 真实吞吐测速选优（`--speed-test`）、HTTP/3、断点续传与事务回滚。
  支持在管理员/root 提权与显式参数授权下受控覆盖系统级 FFmpeg 三件套（`--overwrite-system-ffmpeg`，自动备份并支持失败回滚）。
- **环境与补全（`env` / `completion` / `doctor` / `update`）**
  Windows 使用 NTFS 硬链接别名与注册表 `PATH`；Linux / macOS 使用 `~/.local/bin` shim 与多 Shell 配置；支持 5 种 Shell 动态补全。
- **能力探测与预检（`capabilities` / `hardware` / `preflight`）**
  提供 19 项能力查询、`inspect` / `batch` / `check-args`、零 CGO 硬件画像，以及编码器/容器/字幕/SMB2-3 短链实测。
- **Connect-RPC v2 与 MCP stdio 服务（`serve` / `client` / `mcp` / `pkg/rpcclient`，`[EXPERIMENTAL]`）**
  Windows / Linux 支持本地 IPC（Named Pipe / UDS，跨用户可连）、TLS 1.3（HTTP/3 → HTTP/2 → HTTP/1.1 自动回退）与明文 HTTP/1.1+h2c，支持 JSON（`encoding/json/v2`）/ 原生 CBOR 双线编码与服务端流式推送（默认无鉴权，禁止直接暴露公网）；macOS 仅作为 `client` 连接远端服务。
  `one-more-ffmpeg mcp serve` 为 AI 代理提供 7 个只读 stdio MCP 工具（复用 L1 `otter` + L2 Zstd 缓存，严格拦截写盘与网络/UNC 输入）。详见 [`docs/reference/RPC_AND_NETWORKING.md`](docs/reference/RPC_AND_NETWORKING.md)。
- **安全边界**
  常规写入命令默认 dry-run，需显式 `--apply`；全局事务锁串行化写入。
  不接管第三方包管理器（Scoop / winget / apt），不提供 GUI（实验性客户端库 `pkg/rpcclient` 仅封装远程 RPC 协议）。

## 文档导航

文档总目录见 [`docs/README.md`](docs/README.md)，按详略分层维护：

| 分类 | 入口 | 说明 |
|---|---|---|
| **简明入门** | [`INSTALL.md`](docs/guides/INSTALL.md) · [`INTEGRATION.md`](docs/guides/INTEGRATION.md) · [`MIGRATION.md`](docs/guides/MIGRATION.md) | 下载校验、外部调用与版本迁移速查 |
| **详细手册** | [`HOWTO.md`](docs/guides/HOWTO.md) · [`USAGE.md`](docs/guides/USAGE.md) | 零基础分步教程与全命令用法 |
| **权威参考** | [`CLI_SCHEMA.md`](docs/reference/CLI_SCHEMA.md) · [`RPC_AND_NETWORKING.md`](docs/reference/RPC_AND_NETWORKING.md) · [`WHERE_EXPRESSIONS.md`](docs/reference/WHERE_EXPRESSIONS.md) · [`ERROR_CODES.md`](docs/reference/ERROR_CODES.md) | 契约 v2、Connect-RPC v2 网络通信、`--where` 与错误码 |
| **开发与测试** | [`ARCHITECTURE.md`](docs/development/ARCHITECTURE.md) · [`E2E_TESTING.md`](docs/development/E2E_TESTING.md) | 分层架构、依赖边界与多平台测试 |
| **版本日志** | [`docs/releases/`](docs/releases/) · [`CHANGELOG.md`](docs/releases/CHANGELOG.md) | 按版本系列查阅正式版与预览版变更 |
| **历史归档** | [`docs/archive/README.md`](docs/archive/README.md) | 统一存放已退役 v1 契约与早期版本日志 |

## 开发与验证

需要 Go 1.27（推荐使用 `mise` 管理工具链）：

```bash
mise exec -- go test -count=1 ./...
mise run quality
mise run e2e-all
```

四平台静态编译（`CGO_ENABLED=0`）：`amd64` 使用 `GOAMD64=v2`，`arm64` 使用 `GOARM64=v8.0`。

## 许可证与安全

- 源码与文档遵循 `GPL-3.0-only`（[`LICENSE`](LICENSE)），不覆盖第三方 FFmpeg 二进制；第三方依赖见 [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)。
- 安全漏洞报告流程见 [`SECURITY.md`](SECURITY.md)。
