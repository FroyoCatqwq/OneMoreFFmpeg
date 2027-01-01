# 更新日志总索引（CHANGELOG）

> 本项目遵循 [Semantic Versioning 2.0.0](../reference/VERSIONING.md)，格式基于 [Keep a Changelog](https://keepachangelog.com/)。
>
> **当前稳定版**：`v1.4.13`（2027-01-01） · **分支策略**：`stable` 承载稳定发布版，`master` 承载最新开发与预览版。

所有版本记录按 **通道（`stable/` / `prerelease/`）** 与 **版本系列（`1.4` / `1.3` / `1.2` / `1.1` / `1.0`）** 分开存放；

每个系列直接点开对应的 `CHANGELOG.md` 即可查看该系列全部版本（不再维护逐个小版本的独立 `release-v*.md` 文件，GitHub Release 正文由 CI 自动从对应系列 `CHANGELOG.md` 抽取）。

## 正式版（`stable/`）

| 版本系列 | 状态 | 变更日志（单一入口） | 系列主线摘要 |
|---|---|---|---|
| **1.4.x** | 当前稳定（`v1.4.13`） | [`stable/1.4/CHANGELOG.md`](stable/1.4/CHANGELOG.md) | 契约 v2（`omf.*/v2`、JSON/NDJSON/CBOR/CBOR-Seq、分页 `total`/`total_unfiltered`/`next_cursor` 守恒）、全仓 `encoding/json/v2`、`--where` 动态过滤、全栈强制 `x86-64-v2 + AVX` + Go 1.27 `GOEXPERIMENT=simd`（`simd/archsimd` + Plan 9 SSE4.2/AVX 汇编 + `bytedance/sonic` SIMD JSON）、`detect` 受管来源 `managed` 分离与 `--isolated`/`OMF_ISOLATED`、结构化能力分类/属性、FFmpeg 7.1+/8.x 数组型 `AVOption`（`[<type>]`）解析（`capability-commands-v10`）与 `capabilities profile` / `batch --count-only` / `common-args` 6 命名空间裸名消歧 / `check-args` 滤镜拓扑、BT.709 色彩标注 1:1 多轨合成探针（`probe_input_mode` / `--probe-subtitle` / `colorspace_mismatch`）、Connect-RPC v2（19 强类型接口含独立 `DetectParams` / 17 项 Unary JSON+CBOR `CallRaw` 全覆盖 / `--default-*` 服务端默认目标与每请求 `X-OMF-Default-*` Header 覆写 `rpc-header-target` / `CapabilitiesCheckArgs` 4096 B 命令行上限 / 智能局域网直连代理与分页元信息解包 / 本地 IPC `h2c` / 统一前缀 `https://`·`quic://`·`http://` 与 RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动升级 / `json`·`cbor`·`ndjson` 三线编码与 `Accept: application/x-ndjson` 直出流 / Bearer Token 鉴权与 `X-Request-Id` / `OMF-W1009`·`OMF-W1010` / 零内部依赖 `pkg/rpcclient` SDK 含 `DefaultTarget`·`WithDefaultTarget`·`WithRequestID`）、只读 MCP 服务端（14 只读工具 + 3 只读资源含 `omf://server/info` `resource_count`·`header_target_headers`；默认 stdio + `--listen` 纯只读 Streamable HTTP，支持 `X-OMF-Default-*` Header 覆写、显式局域网 IP 自动放行、`ngrok`/`frp` 与 `OMF-W1011`）、全仓纵深安全沙箱/并发解压/传输层加固、L1/L2 Zstd 缓存与探针缓存、全动态镜像池与 `--speed-test`、`--overwrite-system-ffmpeg`、Linux FHS `--system` 跨用户权限隔离 |
| **1.3.x** | 历史稳定（`v1.3.0` – `v1.3.5`） | [`stable/1.3/CHANGELOG.md`](stable/1.3/CHANGELOG.md) | `hardware` / `preflight` 转正、四平台支持（含 `linux/arm64` 与 macOS Apple Silicon）、`martin-riedl` 渠道、`daily`/`stable` 轨道互斥、WDDM GPU 去重、Windows 原生 NTFS 硬链接别名与安全加固、v1.4 架构收敛与依赖升级基线 |
| **1.2.x** | 历史稳定（`v1.2.0` – `v1.2.14`） | [`stable/1.2/CHANGELOG.md`](stable/1.2/CHANGELOG.md) | Go 1.27 模块化重构、`one-install`/`one-uninstall`、代理与镜像回退、19 项能力与 `inspect`/`batch`、5-Shell 动态补全、`upgrade`、GoReleaser v2 + Syft SBOM |
| **1.1.x** | 历史稳定（`v1.1.0` – `v1.1.2`） | [`stable/1.1/CHANGELOG.md`](stable/1.1/CHANGELOG.md) | `update` 自更新与进度条、默认 `official` 渠道、自定义 URL 目录模式 |
| **1.0.x** | 历史稳定（`v1.0.0` – `v1.0.3`） | [`stable/1.0/CHANGELOG.md`](stable/1.0/CHANGELOG.md) | 首个稳定版与早期契约/安全修复 |

## 预览版（`prerelease/`）

| 版本系列 | 覆盖范围 | 变更日志（单一入口） |
|---|---|---|
| **1.4.x** | `v1.4.0-pre1` – `v1.4.0-pre11`（已转正至 `v1.4.0`） | [`prerelease/1.4/CHANGELOG.md`](prerelease/1.4/CHANGELOG.md) |
| **1.3.x** | `v1.3.0-pre1` – `v1.3.1-pre2` | [`prerelease/1.3/CHANGELOG.md`](prerelease/1.3/CHANGELOG.md) |
| **1.2.x** | `v1.2.14-pre1` – `v1.2.14-pre2` | [`prerelease/1.2/CHANGELOG.md`](prerelease/1.2/CHANGELOG.md) |
| **1.1.x** | `v1.1.2-pre1` – `v1.1.2-pre4` | [`prerelease/1.1/CHANGELOG.md`](prerelease/1.1/CHANGELOG.md) |
