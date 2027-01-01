# 版本与发布规范

> **文档定位**：版本语义、发布流程与分支维护规范 · **适用版本**：`v1.0+`（当前稳定版 `v1.4.13`） · **更新日志总览**：[`docs/releases/CHANGELOG.md`](../releases/CHANGELOG.md)

本项目遵循 [Semantic Versioning 2.0.0](https://semver.org/)；发布 tag 统一使用 `v` 前缀（例如 `v1.4.13`、`v1.4.12`、`v1.4.11`、`v1.4.5`、`v1.4.4`）。

## 1. 版本号与分支模型

- **MAJOR**：不兼容的 CLI 参数、退出码、JSON Schema 或安全默认变更（契约主版本如 `/v2` 随 MAJOR 递增，见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md)）；
- **MINOR**：向后兼容的新命令、新字段、新平台或新 provider 能力；
- **PATCH**：向后兼容的 bug 修复、安全加固、文档修正与测试/构建修复。

双分支维护模型：

- `master`：开发与集成主线；
- `stable`：经 CI 全平台门禁验证的稳定发布分支，仅从 `master` fast-forward 推进并打 annotated tag。

## 2. 发布流程

1. **质量与测试门禁**：依次完成 `gofmt -w .`、`mise run quality`（`vet` / `golangci-lint` 含 `gosec` / `test` / `fuzz`）、
   `govulncheck`、
   4 平台原生 E2E（`windows-2025` / `ubuntu-26.04` / `ubuntu-26.04-arm` / `xcode-27`；`pytest` / Robot / Bats）与 Docker 全新环境验证；
2. **文档对齐核查**：对照下方 §2.1 核对文档、man 页、JSON Schema、golden 示例与依赖清单；
3. **更新变更日志**：按通道与版本系列更新 `docs/releases/CHANGELOG.md`、对应 `docs/releases/{stable|prerelease}/<X.Y>/CHANGELOG.md`（GitHub Release 说明由工作流直接从此处按 `## [<version>]` 自动抽取，无需维护逐版本 `release-*.md`），
   以及本文件 §5 与 [`DEVLOG_AND_RANTS.md`](../development/DEVLOG_AND_RANTS.md)；
4. **合并与打标**：提交至 `master`，待 4 平台 CI 全绿后 fast-forward 至 `stable`，创建 annotated tag `git tag -a vX.Y.Z -m "vX.Y.Z"` 并推送 `stable` 与 tag；
5. **自动发布与验收**：tag 触发 `.github/workflows/release.yml` 构建 4 平台产物、`SHA256SUMS.txt`、Syft SBOM 与 provenance，随后核验资产完整性、文档外链 HTTP 200 及无 nonfree 二进制。

### 2.1 发布前文档对齐清单

- **入口与安全**：`README.md`、`SECURITY.md`、`THIRD_PARTY_NOTICES.md`（核对 `go list -m all`）、`docs/README.md`；
- **指南与示例**：`docs/guides/{INSTALL,HOWTO,USAGE,INTEGRATION,MIGRATION}.md`、`examples/external-caller/README.md`、`internal/cli/usage.go`；
- **参考与契约**：`docs/reference/*.md`、`docs/reference/man/one-more-ffmpeg.1`、
  `docs/reference/schemas/{contract.schema.json,README.md,examples/*.json}`（运行 `go test ./internal/core/contracts/...`）；
- **开发与测试**：`docs/development/{ARCHITECTURE,V14_TECH_DEEP_DIVE,E2E_TESTING,TECHNICAL_NOTES}.md`、`test/README.md`；
- **更新日志**：`docs/releases/CHANGELOG.md` 及对应 `docs/releases/{stable|prerelease}/<X.Y>/CHANGELOG.md`，确认无断链。

## 3. 产物命名

由 `.goreleaser.yaml` + Anchore Syft 生成并附带 GitHub Build Provenance：

```text
one-more-ffmpeg-vX.Y.Z-windows-amd64.exe
one-more-ffmpeg-vX.Y.Z-linux-amd64
one-more-ffmpeg-vX.Y.Z-linux-arm64
one-more-ffmpeg-vX.Y.Z-darwin-arm64
one-more-ffmpeg-vX.Y.Z-windows-amd64.zip
one-more-ffmpeg-vX.Y.Z-linux-amd64.tar.gz
one-more-ffmpeg-vX.Y.Z-linux-arm64.tar.gz
one-more-ffmpeg-vX.Y.Z-darwin-arm64.tar.gz
SHA256SUMS.txt
*.spdx.json
```

## 4. 兼容性保证

- CLI 人类输出可演进；`--output-format json` 字段以 [`CLI_SCHEMA.md`](CLI_SCHEMA.md) 为准；
- 错误码编号不复用、不改语义；新增错误码必须同步注册表与 [`ERROR_CODES.md`](ERROR_CODES.md)；
- 数据目录布局与 journal schema 破坏性变更必须升 MAJOR，并在 [`MIGRATION.md`](../guides/MIGRATION.md) 提供迁移/回滚说明；
- 外部集成只依赖 CLI 契约，见 [`INTEGRATION.md`](../guides/INTEGRATION.md)。

## 5. 版本系列里程碑

> 完整逐版本变更记录按通道与分支系列存放，点击下方对应系列链接查看即可。

| 分支系列 | 版本范围 | 日期范围 | 核心里程碑 | 详细更新日志 |
|---|---|---|---|---|
| **1.4.x（当前稳定）** | `v1.4.0` – `v1.4.13`（含 `v1.4.0-pre1`–`pre11`） | 2026-12-18 – 2027-01-01 | 契约 v2（`omf.*/v2`、JSON/NDJSON/CBOR/CBOR-Seq、分页 `total`/`total_unfiltered`/`next_cursor` 守恒）、全仓 `encoding/json/v2`、`--where` 动态过滤、全栈强制 `x86-64-v2 + AVX` + Go 1.27 `GOEXPERIMENT=simd`、核心引擎解耦（`internal/engine`）、`detect` 受管来源 `managed` 分离与 `--isolated`/`OMF_ISOLATED`、结构化能力分类/`attributes`/`usable`/FFmpeg 7.1+/8.x `[<type>]` 数组选项解析（`capability-commands-v10`）/`capabilities profile`/`batch --count-only`/`common-args` 6 命名空间裸名消歧/`check-args` 滤镜拓扑与 BT.709 色彩标注 1:1 多轨合成探针（`probe_input_mode` / `--probe-subtitle` / `colorspace_mismatch`）、Connect-RPC v2（19 强类型接口含独立 `DetectParams` / 17 项 Unary JSON+CBOR `CallRaw` 全覆盖 / `--default-*` 默认目标与每请求 `X-OMF-Default-*` Header 覆写 `rpc-header-target` / `CapabilitiesCheckArgs` 4096 B 命令行上限 / 智能局域网直连代理与分页元信息解包 / 本地 IPC `h2c` / 统一前缀 `https://`·`quic://`·`http://` 与 RFC 7540 `Upgrade: h2c` 自动升级 / `json`·`cbor`·`ndjson` 三线编码与原始 NDJSON 流 / Bearer 鉴权与 `X-Request-Id` / `OMF-W1009`·`OMF-W1010` / 公开 `pkg/rpcclient` SDK 含 `DefaultTarget`·`WithDefaultTarget`·`WithRequestID`）、只读 MCP 服务端（14 只读工具 + 3 只读资源含 `omf://server/info` `resource_count`·`header_target_headers`；默认 stdio + `--listen` 纯只读 Streamable HTTP，支持 `X-OMF-Default-*` Header 覆写、显式局域网 IP 自动放行、`ngrok`/`frp` 与 `OMF-W1011`）、全仓纵深安全沙箱/并发解压/传输层加固、L1/L2 Zstd 缓存、全动态镜像池测速、`--overwrite-system-ffmpeg`、Linux FHS `--system` 跨用户权限隔离 | [`stable/1.4/CHANGELOG.md`](../releases/stable/1.4/CHANGELOG.md) · [`prerelease/1.4/CHANGELOG.md`](../releases/prerelease/1.4/CHANGELOG.md) |
| **1.3.x** | `v1.3.0` – `v1.3.5` | 2026-12-17 – 2026-12-18 | `hardware`/`preflight` 转正（23 命令 / 24 `/v1` schema）、4 平台（含 Linux ARM64 与 macOS Apple Silicon）、`martin-riedl` 与 `daily`/`stable` 轨道、WDDM `D3DKMT` 去重、Windows 受管 NTFS 硬链接与安全加固 | [`stable/1.3/CHANGELOG.md`](../releases/stable/1.3/CHANGELOG.md) · [`prerelease/1.3/CHANGELOG.md`](../releases/prerelease/1.3/CHANGELOG.md) |
| **1.2.x** | `v1.2.0` – `v1.2.14` | 2026-12-07 – 2026-12-14 | Go 1.27 模块化分层、一键安装/卸载、`capabilities` 19 项探测 / `common-args` / `inspect` / `batch`、5-Shell 动态补全、`upgrade` 自更新 FFmpeg、GoReleaser v2 + Syft SBOM | [`stable/1.2/CHANGELOG.md`](../releases/stable/1.2/CHANGELOG.md) · [`prerelease/1.2/CHANGELOG.md`](../releases/prerelease/1.2/CHANGELOG.md) |
| **1.1.x** | `v1.1.0` – `v1.1.2` | 2026-11-18 – 2026-11-21 | `update` 自更新命令与进度条、内置 `official` 渠道、自定义 URL 目录模式（历史版本） | [`stable/1.1/CHANGELOG.md`](../releases/stable/1.1/CHANGELOG.md) · [`prerelease/1.1/CHANGELOG.md`](../releases/prerelease/1.1/CHANGELOG.md) |
| **1.0.x** | `v1.0.0` – `v1.0.3` | 2026-11-16 – 2026-11-18 | 首个稳定版、完整 CI 门禁与源码审计修复（历史版本） | [`stable/1.0/CHANGELOG.md`](../releases/stable/1.0/CHANGELOG.md) |
| **0.x（历史）** | `v0.6.0` – `v0.9.0` | 2026-11-13 – 2026-11-14 | Phase 1–6 核心框架、全局事务锁、契约冻结与外部调用示例（已归档） | 见 Git 历史与 [`stable/1.0/CHANGELOG.md`](../releases/stable/1.0/CHANGELOG.md) |
