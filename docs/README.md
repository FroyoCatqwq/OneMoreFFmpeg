# 文档中心

OneMoreFFmpeg 文档总导航（在线文档站默认构建自 `master` 分支）。

- **当前稳定版**：`v1.4.11`
- **在线文档站**：<https://froyocatqwq.github.io/OneMoreFFmpeg/>

> **⚠️ v1.3 及更早版本升级/重装到 v1.4 必读**：不仅要卸载旧版，还**必须彻底删除 OneMoreFFmpeg 数据目录**（Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；Linux/macOS：`~/.local/share/onemoreffmpeg` 或 `$XDG_DATA_HOME/onemoreffmpeg`），再重新安装 `v1.4`。

文档按详略分为两类：

- **简明速查**：快速安装、外部集成、迁移指南、测试入口与版本索引。
- **详细参考**：新手教程、完整手册、`reference/` 全部契约规范与 `development/` 架构说明。

契约冲突时以 `reference/` 为准，实现细节以代码为准。

## 1. 上手与使用（`guides/`）

| 文档 | 详略 | 内容 |
|---|---|---|
| [`guides/INSTALL.md`](guides/INSTALL.md) | 简明 | 四平台二进制下载、SHA-256 校验与自更新 |
| [`guides/INTEGRATION.md`](guides/INTEGRATION.md) | 简明 | 外部程序调用 CLI 契约 v2 与 Connect-RPC v2（`[EXPERIMENTAL]`）规范 |
| [`guides/MIGRATION.md`](guides/MIGRATION.md) | 简明 | 版本升级、目录布局与事务回滚速查 |
| [`guides/HOWTO.md`](guides/HOWTO.md) | 详细（分主题） | 零基础教程总览与 6 篇专题上手（[安装与环境](guides/howto/INSTALL_AND_ENV.md) · [渠道 Provider](guides/howto/PROVIDERS.md) · [能力与预检](guides/howto/CAPABILITIES_AND_PREFLIGHT.md) · [Serve 与 MCP](guides/howto/SERVE_AND_MCP.md) · [MCP Streamable HTTP（ngrok/frp）](guides/howto/MCP_STREAMABLE_HTTP_GUIDE.md) · [第三方工具调 RPC](guides/howto/RPC_CLIENT_TOOLS.md)） |
| [`guides/USAGE.md`](guides/USAGE.md) | 详细（分功能） | 完整使用手册总览与 4 篇功能手册（[安装升级环境](guides/usage/INSTALL_UPGRADE_ENV.md) · [发现与渠道](guides/usage/DETECT_AND_PROVIDERS.md) · [能力硬件预检](guides/usage/CAPABILITIES_HARDWARE_PREFLIGHT.md) · [契约/where/RPC/MCP](guides/usage/CONTRACT_WHERE_RPC_MCP.md)） |

## 2. 权威契约与参考（`reference/`）

| 文档 | 权威范围 |
|---|---|
| [`reference/CLI_REFERENCE.md`](reference/CLI_REFERENCE.md) | 全量 CLI 命令与参数参考（由 `omf-docgen` 自动生成） |
| [`reference/CLI_SCHEMA.md`](reference/CLI_SCHEMA.md) | 对外契约：21 个一级命令 / 57 个可见命令与契约 v2（`omf.*/v2`） |
| [`reference/RPC_AND_NETWORKING.md`](reference/RPC_AND_NETWORKING.md) | `[EXPERIMENTAL]` 网络通信与 Connect-RPC v2 专篇（`serve`/`client`、`pkg/rpcclient`、统一前缀 `https://`/`quic://`/`http://` 与 `http_url`、HTTP/1.1 `Upgrade: h2c` 自动升级、`json`/`cbor`/`ndjson` 三线编码、原始 NDJSON 直出流与 `OMF-W1009`/`OMF-W1010`） |
| [`reference/WHERE_EXPRESSIONS.md`](reference/WHERE_EXPRESSIONS.md) | `[EXPERIMENTAL]` `--where` 全命令动态 `json`/`ndjson`/`cbor`/`cbor-seq` 过滤语法 |
| [`reference/schemas/`](reference/schemas/README.md) | 契约 v2 JSON Schema / CDDL / 向量，及历史 v1 归档目录 |
| [`reference/ERROR_CODES.md`](reference/ERROR_CODES.md) | 错误码（`OMF-E*`）、警告码（`OMF-W*`）与退出码映射 |
| [`reference/CAPABILITIES.md`](reference/CAPABILITIES.md) | 19 项能力探测、标志、格式别名与 `inspect` / `batch` / `check-args` |
| [`reference/PROVIDERS.md`](reference/PROVIDERS.md) | 内置渠道（`official` / `martin-riedl`）与轨道规则 |
| [`reference/CUSTOM_URL_SPEC.md`](reference/CUSTOM_URL_SPEC.md) | 自定义 URL 直链模式、目录模式及安全边界 |
| [`reference/DETECTION_AND_VALIDATION.md`](reference/DETECTION_AND_VALIDATION.md) | FFmpeg 发现顺序、去重逻辑与三件套校验规则 |
| [`reference/ENVIRONMENT.md`](reference/ENVIRONMENT.md) | 环境变量、PATH、shim、`current` 与 journal 设计 |
| [`reference/PLATFORM_ENVIRONMENT.md`](reference/PLATFORM_ENVIRONMENT.md) | Windows 注册表/硬链接与 Linux/macOS Shell RC 平台细则 |
| [`reference/SYSTEM_REQUIREMENTS.md`](reference/SYSTEM_REQUIREMENTS.md) | 四平台运行基线、权限模型与事务锁 |
| [`reference/TESTED_ENVIRONMENTS.md`](reference/TESTED_ENVIRONMENTS.md) | 实测可用系统环境清单（真机/虚拟机/CI 回归与边界免责声明） |
| [`reference/PVE_OPENEULER_22_TEST_REPORT.md`](reference/PVE_OPENEULER_22_TEST_REPORT.md) | PVE openEuler 22.03 虚拟机全链路实测与复测审计报告 |
| [`reference/VERSIONING.md`](reference/VERSIONING.md) | SemVer 版本规范与发布核查清单 |
| [`reference/man/one-more-ffmpeg.1`](reference/man/one-more-ffmpeg.1) | Linux / macOS `man` 手册页 |

## 3. 镜像部署样例（`deployment/`）

- [`deployment/README.md`](deployment/README.md)：自定义 URL 目录模式静态文件服务器配置样例（Nginx / Apache / Caddy）。

## 4. 开发与架构（`development/`）

| 文档 | 用途 |
|---|---|
| [`development/ARCHITECTURE.md`](development/ARCHITECTURE.md) | 模块分层、52 个 Go Package 依赖边界（含 `internal/engine` / `internal/infra/simd` / `internal/mcp` / `pkg/rpcclient`）与 AST 门禁 |
| [`development/V14_TECH_DEEP_DIVE.md`](development/V14_TECH_DEEP_DIVE.md) | `v1.4` 新版技术栈、工程痛点、测试方法与架构决策复盘 |
| [`development/TECHNICAL_NOTES.md`](development/TECHNICAL_NOTES.md) | 并发模型、安全防护与工程取舍 |
| [`development/E2E_TESTING.md`](development/E2E_TESTING.md) | 本地、WSL2、Docker 与 CI 四平台测试指南 |
| [`development/DEVLOG_AND_RANTS.md`](development/DEVLOG_AND_RANTS.md) | `v1.2.0` 起各版本踩坑实录 |
| [`development/adr/`](development/adr/) | 架构决策记录（ADR 目录） |

## 5. 版本变更日志（`releases/`）

所有版本变更按 `stable/`（正式版）与 `prerelease/`（预览版）分目录存放：

- 总索引：[`releases/CHANGELOG.md`](releases/CHANGELOG.md)
- 目录浏览：[`releases/`](releases/)
- 当前活跃系列：[`v1.4.x 稳定版`](releases/stable/1.4/CHANGELOG.md) · [`v1.4.x 预览演进`](releases/prerelease/1.4/CHANGELOG.md)

## 6. 历史与归档文档（`archive/`）

- 统一归档入口：[`archive/README.md`](archive/README.md)（收录已退役的 v1 CLI/契约 Schema、早期架构决策 ADR-0001 / ADR-0004 与 `v1.0`–`v1.2` 历史变更日志）。
