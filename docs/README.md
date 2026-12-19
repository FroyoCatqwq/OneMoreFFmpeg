# 文档中心

> OneMoreFFmpeg 文档总导航。
>
> **当前稳定版**：`v1.3.5` · **最新预览版（`master`）**：`v1.4.0-pre4` · **在线文档站**：<https://froyocatqwq.github.io/OneMoreFFmpeg/> · **仓库**：<https://github.com/FroyoCatqwq/OneMoreFFmpeg>

本目录按用途分为五类：**使用指南（`guides/`）**、**权威参考（`reference/`）**、**部署样例（`deployment/`）**、**开发文档（`development/`）** 与 **版本变更（`releases/`）**。

契约冲突时以 `reference/` 为准，实现细节以代码为准。

## 1. 上手与使用（`guides/`）

| 文档 | 详略定位 | 内容 |
|---|---|---|
| [`guides/INSTALL.md`](guides/INSTALL.md) | 简明 | 四平台二进制下载、SHA-256 校验、SBOM/Provenance 与自更新 |
| [`guides/HOWTO.md`](guides/HOWTO.md) | 详细 | 零基础上手：`one-install`、代理/镜像、开新终端验证与排错 |
| [`guides/USAGE.md`](guides/USAGE.md) | 详细 | 全命令完整使用手册（安装、能力查询、硬件画像、预检、补全、配置） |
| [`guides/INTEGRATION.md`](guides/INTEGRATION.md) | 简明 | 外部程序（Python / PowerShell）调用 CLI 与 JSON 契约规范 |
| [`guides/MIGRATION.md`](guides/MIGRATION.md) | 简明 | 版本升级、数据目录/journal 迁移与完整卸载回滚说明 |

## 2. 权威契约与参考（`reference/`）

| 文档 | 权威范围 |
|---|---|
| [`reference/CLI_SCHEMA.md`](reference/CLI_SCHEMA.md) | 对外契约：23 个一级命令 / 契约 v2（`omf.*/v2`）与历史 v1 字段归档说明 |
| [`reference/WHERE_EXPRESSIONS.md`](reference/WHERE_EXPRESSIONS.md) | `v1.4+` `[EXPERIMENTAL]` `--where`（`expr-lang`）全命令动态 JSON/NDJSON 过滤（支持 `compact`/`standard`/`full` 与子字段/Truthy/扩展语法）与排错 |
| [`reference/schemas/`](reference/schemas/README.md) | 机器可读 `contract.schema.json` 与 29 份 golden 示例 |
| [`reference/ERROR_CODES.md`](reference/ERROR_CODES.md) | 错误码（`OMF-E*`）、警告码（`OMF-W*`）与退出码映射 |
| [`reference/CAPABILITIES.md`](reference/CAPABILITIES.md) | 19 项能力探测、可读标志、`--flags`、格式别名与 `inspect`/`batch`/`check-args` |
| [`reference/CONFIGURATION.md`](reference/CONFIGURATION.md) | `onemoreffmpeg.config/v1` TOML 全量配置项与优先级 |
| [`reference/PROVIDERS.md`](reference/PROVIDERS.md) | 内置渠道（`official` / `martin-riedl`）、轨道规则、解析与安全校验 |
| [`reference/CUSTOM_URL_SPEC.md`](reference/CUSTOM_URL_SPEC.md) | 自定义 URL 直链模式、目录模式及安全边界 |
| [`reference/DETECTION_AND_VALIDATION.md`](reference/DETECTION_AND_VALIDATION.md) | FFmpeg 发现顺序、去重逻辑与三件套校验规则 |
| [`reference/ENVIRONMENT.md`](reference/ENVIRONMENT.md) | 跨平台环境变量、PATH、shim、`current` 与 journal 设计 |
| [`reference/PLATFORM_ENVIRONMENT.md`](reference/PLATFORM_ENVIRONMENT.md) | Windows 注册表/硬链接与 Linux/macOS Shell RC 平台细则 |
| [`reference/SYSTEM_REQUIREMENTS.md`](reference/SYSTEM_REQUIREMENTS.md) | 四平台运行基线、权限与提权授权、事务锁 |
| [`reference/VERSIONING.md`](reference/VERSIONING.md) | SemVer 版本规范、发布流程与发布前核查清单 |
| [`reference/man/one-more-ffmpeg.1`](reference/man/one-more-ffmpeg.1) | Linux / macOS `man` 手册页 |

## 3. 镜像部署样例（`deployment/`）

- [`deployment/README.md`](deployment/README.md) — 自定义 URL 目录模式静态文件服务器配置样例（Nginx / Apache httpd / Caddy）。

## 4. 开发与架构决策（`development/`）

| 文档 | 用途 |
|---|---|
| [`development/ARCHITECTURE.md`](development/ARCHITECTURE.md) | 模块分层、40 个 Go Package 依赖边界与目录结构 |
| [`development/TECHNICAL_NOTES.md`](development/TECHNICAL_NOTES.md) | 并发模型、安全防护、测试策略与工程取舍 |
| [`development/E2E_TESTING.md`](development/E2E_TESTING.md) | 本机、Docker 与 GitHub Actions 四平台 E2E 测试说明 |
| [`development/DEVLOG_AND_RANTS.md`](development/DEVLOG_AND_RANTS.md) | `v1.2.0` 起各版本踩坑实录与修复笔记 |
| [`development/adr/`](development/adr/) | 架构决策记录（依赖、许可证、provider pin、模块化重构） |

## 5. 版本变更日志（`releases/`）

所有版本变更按 **通道（`stable/` · `prerelease/`）** 与 **版本系列（`1.4` / `1.3` / `1.2` / `1.1` / `1.0`）** 分目录维护，每个系列只需查看对应的单个 `CHANGELOG.md`（总索引见 [`releases/CHANGELOG.md`](releases/CHANGELOG.md)）：

| 系列 | 正式版（`stable`） | 预览版（`prerelease`） |
|---|---|---|
| **1.4.x**（最新预览） | — | [`prerelease/1.4/CHANGELOG.md`](releases/prerelease/1.4/CHANGELOG.md) |
| **1.3.x**（当前稳定） | [`stable/1.3/CHANGELOG.md`](releases/stable/1.3/CHANGELOG.md) | [`prerelease/1.3/CHANGELOG.md`](releases/prerelease/1.3/CHANGELOG.md) |
| **1.2.x**（历史稳定） | [`stable/1.2/CHANGELOG.md`](releases/stable/1.2/CHANGELOG.md) | [`prerelease/1.2/CHANGELOG.md`](releases/prerelease/1.2/CHANGELOG.md) |
| **1.1.x**（历史稳定） | [`stable/1.1/CHANGELOG.md`](releases/stable/1.1/CHANGELOG.md) | [`prerelease/1.1/CHANGELOG.md`](releases/prerelease/1.1/CHANGELOG.md) |
| **1.0.x**（历史稳定） | [`stable/1.0/CHANGELOG.md`](releases/stable/1.0/CHANGELOG.md) | — |
