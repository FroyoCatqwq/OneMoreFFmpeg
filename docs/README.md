# 文档索引

> OneMoreFFmpeg — 统一管理 FFmpeg 的发现、校验、下载、安装、环境变量与能力检查的 Go CLI。
> 当前版本 **v1.3.4**（唯一受支持稳定版）；CLI 外部契约（23 个命令 / 24 个 `/v1` schema）由契约测试守护。
> 仓库：<https://github.com/FroyoCatqwq/OneMoreFFmpeg>

本目录按用途分为五类（guides / reference / deployment / development / releases）；描述当前 `stable`（稳定发布）与 `master`（开发预览）分支的现行实现。

## 1. 上手与使用（guides/）

| 文档 | 用途 |
|---|---|
| [`guides/INSTALL.md`](guides/INSTALL.md) | 安装：手动二进制下载与 SHA-256 校验（无包管理器） |
| [`guides/HOWTO.md`](guides/HOWTO.md) | 新手上手：一键安装（`one-install`）、下载代理与镜像加速、开新终端、`ffmpeg` 可用与排错 |
| [`guides/USAGE.md`](guides/USAGE.md) | 详细教程：provider、resolve、download、install、upgrade、uninstall、one-install/one-uninstall、capabilities、hardware、preflight、env、completion、journal、update 的完整流程 |
| [`guides/INTEGRATION.md`](guides/INTEGRATION.md) | 外部项目如何调用 CLI（Python / PowerShell 示例） |
| [`guides/MIGRATION.md`](guides/MIGRATION.md) | 版本间数据目录 / journal / 配置的迁移与回滚说明 |

## 2. 对外契约与参考（reference/）

冲突时以本节文档为准；实现细节以代码为准。

| 文档 | 权威范围 |
|---|---|
| [`reference/CLI_SCHEMA.md`](reference/CLI_SCHEMA.md) | 唯一对外契约：CLI JSON v1（23 个命令 / 24 个 `/v1` schema / 字段） |
| [`reference/ERROR_CODES.md`](reference/ERROR_CODES.md) | 错误码 / 警告码 / 退出码映射 |
| [`reference/CAPABILITIES.md`](reference/CAPABILITIES.md) | 19 项能力检查、完整可读标志、格式别名、`--flags`、`inspect`/`batch`/`check-args` 与官方文档映射 |
| [`reference/CONFIGURATION.md`](reference/CONFIGURATION.md) | `onemoreffmpeg.config/v1` TOML 全量配置项与优先级 |
| [`reference/PROVIDERS.md`](reference/PROVIDERS.md) | 来源、channel/track、release pin、解析细则与安全校验 |
| [`reference/CUSTOM_URL_SPEC.md`](reference/CUSTOM_URL_SPEC.md) | 自定义 URL 直链模式与目录模式规范 |
| [`reference/DETECTION_AND_VALIDATION.md`](reference/DETECTION_AND_VALIDATION.md) | 发现（含受管目录与 POSIX shim 去重）与校验规则 |
| [`reference/ENVIRONMENT.md`](reference/ENVIRONMENT.md) / [`PLATFORM_ENVIRONMENT.md`](reference/PLATFORM_ENVIRONMENT.md) | 多 Shell PATH / 环境变量 / current / journal 的跨平台细则 |
| [`reference/SYSTEM_REQUIREMENTS.md`](reference/SYSTEM_REQUIREMENTS.md) | 系统要求、权限与提权、事务锁 |
| [`reference/VERSIONING.md`](reference/VERSIONING.md) | SemVer 版本与发布规范 |
| [`reference/schemas/`](reference/schemas/README.md) | 24 个 `/v1` data schema 的 JSON Schema 与 29 份 golden 示例 |
| [`reference/man/one-more-ffmpeg.1`](reference/man/one-more-ffmpeg.1) | Linux man 页 |

## 3. 自建镜像与部署（deployment/）

- [`deployment/README.md`](deployment/README.md) — 自定义 URL 目录模式静态文件服务器配置样例（Nginx / Apache httpd / Caddy / `nginx.repo`）。

## 4. 开发与决策（development/）

| 文档 | 用途 |
|---|---|
| [`development/ARCHITECTURE.md`](development/ARCHITECTURE.md) | 模块划分、依赖方向、CLI-first 分层架构 |
| [`development/TECHNICAL_NOTES.md`](development/TECHNICAL_NOTES.md) | 并发、安全、测试与已知取舍 |
| [`development/E2E_TESTING.md`](development/E2E_TESTING.md) | 本机 / 远程 / Docker / CI 测试方式 |
| [`development/DEVLOG_AND_RANTS.md`](development/DEVLOG_AND_RANTS.md) | 踩坑实录、修复笔记与版本吐槽录（`v1.2.0` 起每版持续更新） |
| [`development/adr/`](development/adr/) | 架构决策记录（依赖、许可证、provider pin、模块化架构） |

## 5. 发布记录（releases/）

- [`releases/CHANGELOG.md`](releases/CHANGELOG.md) — 按通道（`stable/` / `prerelease/`）与分支系列（`1.0` / `1.1` / `1.2` / `1.3`）拆分的总索引；
- [`releases/stable/1.3/release-v1.3.4.md`](releases/stable/1.3/release-v1.3.4.md) — 当前稳定版 `v1.3.4` 发布说明；
- [`releases/stable/1.3/release-v1.3.3.md`](releases/stable/1.3/release-v1.3.3.md) — 历史稳定版 `v1.3.3` 发布说明；
- [`releases/stable/1.3/release-v1.3.2.md`](releases/stable/1.3/release-v1.3.2.md) — 历史稳定版 `v1.3.2` 发布说明；
- [`releases/stable/1.3/release-v1.3.1.md`](releases/stable/1.3/release-v1.3.1.md) — 历史稳定版 `v1.3.1` 发布说明；
- [`releases/stable/1.3/release-v1.3.0.md`](releases/stable/1.3/release-v1.3.0.md) — 历史稳定版 `v1.3.0` 发布说明；
- [`releases/stable/1.3/CHANGELOG.md`](releases/stable/1.3/CHANGELOG.md) — 1.3.x 正式版变更日志；
- [`releases/prerelease/1.3/CHANGELOG.md`](releases/prerelease/1.3/CHANGELOG.md) — 1.3.x 预览版演进记录。

## 6. 决策快照

| 项 | 值 |
|---|---|
| 语言 / 工具链 | Go only；`go.mod` 声明 `go 1.27.5`，CI 使用 `1.27.x` 最新补丁版本 |
| 平台 | Windows 10 1809 / Server 2019+ x64 + Linux `amd64`/`arm64`（`glibc >= 2.28`）+ macOS 14 Sonoma+ Apple Silicon（`darwin/arm64`）；`CGO_ENABLED=0`（`GOAMD64=v2` / `GOARM64=v8.0`）纯 Go 交叉编译 |
| CLI | `one-more-ffmpeg`（一键命令提供 `one-install`/`one-key-install` 与 `one-uninstall`/`one-key-uninstall` 子命令别名） |
| 安装来源 | Windows/Linux 默认 `official`（FFmpeg-Builds `daily` 快照与实验性 `stable` `nX.Y`）、macOS 默认 `martin-riedl`（GPLv3 静态构建，Linux 可选 `--allow-nonfree`）+ 可选自定义 URL |
| 下载网络 | 原生支持 `--proxy`（http/https/socks5/socks5h 与 `ONE_MORE_FFMPEG_PROXY`/`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`）与 `--github-mirror`（`ONE_MORE_FFMPEG_GITHUB_MIRROR`，默认 `auto` 自动回退 `gh-proxy.com` / `gh-proxy.org`） |
| 能力命令 | 19 项 FFmpeg 探测（含 `-hide_banner -formats`；除 `-buildconf` 外统一 `-hide_banner`；完整可读标志 + 原生表格默认解释 + `topic formats`/`format=<name>` + 带锚点 `ffmpeg.org` 文档 + 常用参数/兜底隐藏 CLI 参数与枚举 `values` 解析） |
| 对外契约 | 23 个冻结命令 / 24 个 `/v1` data schema（含 `hardware/v1`、`preflight/v1`、`capability-inspect/v1`、`capability-batch/v1`、`capability-check-args/v1`） / 退出码 0/1/2/130；`internal/core/contracts/freeze_test.go` 守护 |
| 外部集成 | 只调用 CLI 可执行文件；不提供 Go API / 插件 / JSON-RPC / C ABI |
| 明确不做 | 包管理器识别（第三方 FFmpeg）、GUI/TUI、FFmpeg 自构建、私有制品库、后台自动更新服务（支持用户主动 `update`） |
| 许可证 | GPL-3.0-only；nonfree FFmpeg 元数据可公开，二进制不可随公开 Release 分发 |
| 质量门禁 | 独立 `lint`（gofmt / vet / actionlint v1.7.12 / goreleaser check / golangci-lint v2.16.0 含 gosec）+ `quality`（`gotestsum v1.13.0` / `testscript` / govulncheck v1.11.0 / fuzz）+ 4 平台原生 e2e（`windows-latest`/`ubuntu-latest`/`ubuntu-24.04-arm`/`macos-15`；pytest + syrupy + pyfakefs + pytest-mock + Faker + Robot + Bats）+ Syft SPDX SBOM + Build Provenance |
| 当前基线 | **v1.3.4**（唯一受支持稳定版） |
