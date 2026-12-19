# OneMoreFFmpeg

> 统一管理 FFmpeg 发现、校验、下载、安装、环境变量、硬件画像与能力预检的跨平台 Go CLI。
>
> **当前稳定版**：`v1.3.5`（[`1.3.x CHANGELOG`](docs/releases/stable/1.3/CHANGELOG.md)） · **最新预览版（`master`）**：`v1.4.0-pre4`（[`1.4.x CHANGELOG`](docs/releases/prerelease/1.4/CHANGELOG.md)） · **全系列索引**：[`docs/releases/CHANGELOG.md`](docs/releases/CHANGELOG.md)

| 项目 | 说明 |
|---|---|
| **仓库与文档站** | <https://github.com/FroyoCatqwq/OneMoreFFmpeg> · [在线文档站](https://froyocatqwq.github.io/OneMoreFFmpeg/) · [GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) |
| **支持平台** | Windows 10 1809 / Server 2019+ (`amd64`, `x86-64-v2`) · Linux `amd64` / `arm64` (`glibc >= 2.28`) · macOS 14 Sonoma+ Apple Silicon (`darwin/arm64`) |
| **默认来源** | Windows / Linux：`official`（FFmpeg-Builds `daily` 与实验性 `stable`）；macOS：`martin-riedl`（GPLv3 静态包）；均支持自定义 URL |
| **外部契约** | 23 个一级命令 / `v1.4` `/v2`（`--output-format json\|ndjson\|cbor\|cbor-seq`，`[EXPERIMENTAL]` `--where` 动态过滤覆盖全命令与 `compact\|standard\|full`）（已正式移除历史 `--json` v1 与 `--lae-compat`） / 退出码 `0`·`1`·`2`·`130` |
| **许可证** | `GPL-3.0-only`（详见 [`LICENSE`](LICENSE) 与 [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)） |

## 快速开始

从 [GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) 下载对应平台的裸二进制并校验 `SHA256SUMS.txt`（详见 [`安装指南`](docs/guides/INSTALL.md) 与 [`新手上手`](docs/guides/HOWTO.md)）：

```bash
# Linux（amd64 / arm64）或 macOS 14+ Apple Silicon（darwin-arm64）
chmod +x one-more-ffmpeg-v1.3.5-linux-amd64
./one-more-ffmpeg-v1.3.5-linux-amd64 one-install
./one-more-ffmpeg-v1.3.5-linux-amd64 completion install
```

```powershell
# Windows (PowerShell 5.1 / 7)
.\one-more-ffmpeg-v1.3.5-windows-amd64.exe one-install
.\one-more-ffmpeg-v1.3.5-windows-amd64.exe completion install
```

安装完成后重开终端，即可直接使用 `ffmpeg` 与 `one-more-ffmpeg`：

```bash
one-more-ffmpeg doctor                                   # 环境与三件套健康检查
one-more-ffmpeg capabilities                             # 19 项 FFmpeg 能力摘要
one-more-ffmpeg capabilities formats --match mkv         # 格式/扩展名别名与编码器提示
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480 -c:v libx264
one-more-ffmpeg hardware                                 # 本机 CPU / GPU / 运行时画像
one-more-ffmpeg preflight --format mp4 --codec libx264   # 端到端短链实测预检
one-more-ffmpeg upgrade                                  # 升级受管 FFmpeg（--save-old 保留旧版）
one-more-ffmpeg update --apply                           # 自更新 OneMoreFFmpeg CLI
```

更多完整示例（代理/镜像加速、`--track stable`、`capabilities batch` / `check-args`、SMB2/3 预检、TOML 配置等）见 [`USAGE.md`](docs/guides/USAGE.md)。

## 核心能力概览

- **发现与校验（`detect` / `validate`）**：自动扫描 `PATH`、环境变量、受管目录与常见路径，校验 `ffmpeg` / `ffprobe` / `ffplay` 三件套指纹。
- **安装、升级与回滚（`resolve` / `download` / `install` / `upgrade` / `uninstall` / `one-install` / `one-uninstall` / `journal`）**：全程强制 SHA-256 校验，支持自动识别系统代理（Windows/macOS）与标准代理环境变量（Linux）、动态测速镜像池（`--github-mirror fast`）、HTTP/3、断点续传、版本化目录与事务回滚。
- **环境集成与补全（`env` / `completion` / `doctor` / `update`）**：Windows 原生 NTFS 硬链接别名 + HKCU/HKLM `PATH`，
  Linux/macOS `~/.local/bin` shims + 多 Shell 配置，支持 `bash` / `zsh` / `fish` / `pwsh` / `powershell` 动态补全。
- **19 项能力与参数诊断（`capabilities`）**：完整可读标志表、原生表格解释、官方文档锚点、`topic` / `options` / `common-args` / `inspect` / `batch` / `check-args`。
- **硬件画像与短链预检（`hardware` / `preflight`）**：零 CGO 探测 CPU/SIMD 与多平台 GPU（Windows WDDM 内核级去重），短链实测编码器、封装格式、软硬字幕、封面图与 SMB2/3 输入。
- **安全与边界**：常规写入命令默认 **dry-run**（需 `--apply`），全局事务锁串行化写入；不接管第三方包管理器（Scoop / winget / apt），不提供 Go SDK / GUI / 后台常驻更新服务。

## 文档导航

完整分类索引见 [`docs/README.md`](docs/README.md)。

| 分类 | 核心文档 | 定位 |
|---|---|---|
| **上手指南** | [`INSTALL.md`](docs/guides/INSTALL.md) · [`HOWTO.md`](docs/guides/HOWTO.md) | 下载校验、一键安装与最短正确流程 |
| **详细手册** | [`USAGE.md`](docs/guides/USAGE.md) · [`MIGRATION.md`](docs/guides/MIGRATION.md) · [`INTEGRATION.md`](docs/guides/INTEGRATION.md) | 全命令教程、版本迁移与外部程序调用 |
| **权威契约** | [`CLI_SCHEMA.md`](docs/reference/CLI_SCHEMA.md) · [`WHERE_EXPRESSIONS.md`](docs/reference/WHERE_EXPRESSIONS.md) · [`ERROR_CODES.md`](docs/reference/ERROR_CODES.md) · [`schemas/`](docs/reference/schemas/README.md) | 命令契约、`--where` 表达式大全、错误码与样例 |
| **功能参考** | [`CAPABILITIES.md`](docs/reference/CAPABILITIES.md) · [`CONFIGURATION.md`](docs/reference/CONFIGURATION.md) · [`PROVIDERS.md`](docs/reference/PROVIDERS.md) | 能力规范、TOML 配置、上游渠道与自定义 URL |
| **系统与环境** | [`SYSTEM_REQUIREMENTS.md`](docs/reference/SYSTEM_REQUIREMENTS.md) · [`ENVIRONMENT.md`](docs/reference/ENVIRONMENT.md) · [`VERSIONING.md`](docs/reference/VERSIONING.md) | 平台基线、权限/事务锁、多 Shell 细则与发布规范 |
| **架构与测试** | [`ARCHITECTURE.md`](docs/development/ARCHITECTURE.md) · [`E2E_TESTING.md`](docs/development/E2E_TESTING.md) · [`DEVLOG_AND_RANTS.md`](docs/development/DEVLOG_AND_RANTS.md) | 分层架构、ADR、E2E 体系与踩坑录 |
| **变更日志** | [`CHANGELOG.md`](docs/releases/CHANGELOG.md)（按 `1.4` / `1.3` / `1.2` / `1.1` / `1.0` 分系列） | 统一查看各系列正式版与预览版变更 |

## 开发与验证

需要 Go 1.27（推荐使用 `mise` 管理工具链）：

```bash
mise exec -- go test -count=1 ./...
mise run quality
mise run e2e-all
```

四平台静态交叉编译（`CGO_ENABLED=0`）：`windows/amd64` 与 `linux/amd64` 使用 `GOAMD64=v2`，`linux/arm64` 与 `darwin/arm64` 使用 `GOARM64=v8.0`。

## 许可证与安全

- **许可证**：
  - `GPL-3.0-only`（[`LICENSE`](LICENSE) · [`ADR-0003`](docs/development/adr/0003-license.md)），仅覆盖本仓库源码与文档，不自动覆盖第三方 FFmpeg 二进制；
  - 依赖清单见 [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)。
- **安全反馈**：详见 [`SECURITY.md`](SECURITY.md)。
