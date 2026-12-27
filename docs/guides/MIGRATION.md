# 迁移与回滚指南

数据目录布局、跨版本升级注意事项与异常恢复速查。

- **适用版本**：`v1.3.x` / `v1.4.0–v1.4.10` → `v1.4.11`
- **相关参考**：[`VERSIONING.md`](../reference/VERSIONING.md) · [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)

## 1. 数据目录布局

优先级：`ONE_MORE_FFMPEG_HOME`（须绝对路径）→ POSIX `--system` 默认 `/usr/local/share/onemoreffmpeg` → Windows `LOCALAPPDATA/OneMoreFFmpeg` → Unix `XDG_DATA_HOME/onemoreffmpeg` 或 `~/.local/share/onemoreffmpeg`。

```text
<data-root>/
├─ apps/<provider>/<tag>/<sha16>/   # 版本化安装 + install.json
├─ current                          # symlink / Windows junction / current.pointer 兜底
├─ downloads/  cache/  journal/  quarantine/  tmp/
├─ .transaction.lock
└─ providers.toml
```

该目录布局在 `v0.6`–`v1.4.11` 保持兼容（其中 `cache/` 自 `v1.4.0` 起默认使用 `.json.zst` 透明压缩并兼容读取旧 `.json`）。

旧版 `config.toml`（`--config` / `-c`）已于 `v1.4.0-pre5` 移除，当前请使用 CLI 参数与环境变量。

## 2. 事务与环境异常恢复

所有写操作（`install` / `uninstall` / `upgrade` / `env set|unset`）均写入 journal，并由 `.transaction.lock` 串行化。

无正在运行的写命令前，不要手工删除锁文件。

当 `doctor` 异常或存在 `pending` 记录时，按顺序执行：

```bash
omf doctor                                      # 1. 诊断现状
omf journal list                                # 2. 查看是否存在 pending 记录
omf journal rollback --journal <id> --apply     # 3. 回滚 pending（uninstall --purge 不可回滚）
omf one-install --force                         # 4. 干净重装并重建环境
# 5. 重开终端验证
ffmpeg -version && omf doctor
```

如需彻底清理数据目录：

1. 先运行 `omf one-uninstall`（或 `omf uninstall --unset-env --apply`）和 `omf completion uninstall`。
2. 再删除 `%LOCALAPPDATA%\OneMoreFFmpeg`（Windows）或 `~/.local/share/onemoreffmpeg`（Linux / macOS）。

## 3. `v1.4.0` – `v1.4.10` → `v1.4.11` 升级要点（平滑升级）

- **无需清理数据目录**：`v1.4.x` 系列内的数据目录与契约 v2 保持向后兼容，直接下载 `v1.4.11` 替换二进制或运行 `one-more-ffmpeg update --apply` 即可。
- **RPC 19 接口 / MCP 14 只读工具与 Streamable HTTP**：`/omf.v2.Service/*` 现提供 19 个强类型 Procedure（含 `CapabilitiesProfile`、`CapabilitiesOptions`、Bearer Token 鉴权、`--default-*` 服务端默认目标与 `X-Request-Id`），`mcp serve` 暴露 14 个严格只读工具与 3 个只读资源（默认 stdio，传 `--listen` 开启纯只读 Streamable HTTP，绝不暴露 Connect-RPC）。
- **HTTP/1.1 RPC 弃用预警（`OMF-W1009`）与统一前缀（`OMF-W1010`）**：若外部客户端仍通过 HTTP/1.1 连接 `one-more-ffmpeg serve`，服务端将返回 `Deprecation: true`、`Warning` 与 `X-OMF-Deprecated-Protocol: http/1.1` 响应头，且服务端/CLI 客户端将输出 `OMF-W1009` 告警；规范前缀已统一为 `https://`、`quic://` 与 `http://`（旧别名 `h3://`/`h2://`/`h2c://` 自动归一化并提示 `OMF-W1010`），建议迁移并用 `--disable-http1` 提前验证无 HTTP/1.1 依赖。
- **能力结构化与安全加固**：新增 `capabilities profile`、`capabilities common-args` 6 命名空间裸名消歧、`batch --count-only`、`detect`/`validate` `usable` 布尔字段与 `attributes`/`explained`；`v1.4.9`–`v1.4.11` 补全 `check-args` UNC/SMB 沙箱拦截、ZIP 并发解压去重与实时字节预算、HTTP/1.1 `Upgrade: h2c` 413 限流与 `32 MiB` NDJSON 单帧上限。

## 4. `v1.3 → v1.4`（`v1.4.11` 正式版）迁移要点

> **升级提醒（必读）**：
> - **彻底清理旧数据目录**：从 **`v1.3.x` 或更早版本**升级/重装到 `v1.4.11` 时，**不仅要卸载旧版，还必须彻底删除 OneMoreFFmpeg 数据目录**，避免旧版 `config.toml`、旧版缓存或历史状态残留导致异常：
>   1. 用旧版执行 `omf one-uninstall` 与 `omf completion uninstall`；
>   2. **彻底删除数据目录**：Windows 删除 `%LOCALAPPDATA%\OneMoreFFmpeg`，Linux/macOS 删除 `~/.local/share/onemoreffmpeg`（或 `$XDG_DATA_HOME/onemoreffmpeg`），若设置了 `ONE_MORE_FFMPEG_HOME` 则删除对应目录；
>   3. 重新下载 `v1.4.11` 二进制并执行 `one-install` 与 `doctor`。

- **重新安装与更新**
  下载 `v1.4.11` 对应平台二进制，或在已有版本上运行 `one-more-ffmpeg update --apply`。
- **移除项（Breaking）**
  - `v1.4.0-pre4` 移除旧版 `--json`（`onemoreffmpeg.result/v1`）与 `--lae-compat` / `LAE_FFMPEG_DIR`。
  - `v1.4.0-pre5` 暂时移除旧版 TOML 配置文件（`--config` / `-c` 与 `config.toml`），计划在未来版本重新设计。
- **全面转向契约 v2（`--output-format`）**
  - 支持 `json`、`ndjson`、`cbor`、`cbor-seq`，统一顶层 `omf.<domain>/v2` 与 `omf.error/v2`。
  - 配套 `--detail compact|standard|full`、`--limit`、`--cursor`、`--output-file`、`--no-cache`。
  - 向 TTY 直接输出 `cbor` / `cbor-seq` 会返回 `OMF-E1001`，请改用管道或 `--output-file`。
- **`[EXPERIMENTAL]` `--where` 动态过滤**
  - 支持所有 v2 命令的 `json` / `ndjson` / `cbor` / `cbor-seq` 输出与全部三档 `--detail`（默认 `compact`）。
  - 详细语法与排错见 [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)。
- **`[EXPERIMENTAL]` `serve` / `client` / `pkg/rpcclient` 升级至 Connect-RPC v2（`omf.rpc/v2`，Breaking）**
  - 原 `v1.4.0-pre5` 的 JSON-RPC 2.0（`omf.rpc/v1`，`/rpc`、`/stream`）已替换为 **Connect-RPC v2**（`/omf.v2.Service/*`，共 19 个 Unary / Server-Streaming Procedure），原生支持 `json` / `cbor` / `ndjson` 三线编码与 `Accept: application/x-ndjson` 原始流式响应。
  - Windows / Linux 支持本地 IPC（Named Pipe / UDS `0600`，优先 `h2c`）、**TLS 1.3（HTTP/3 → HTTP/2 自动回退，严格 `h3://`/`quic://`）** 与明文 `h2c://`/`http://`（需 `--insecure-http`，支持 `--auth-token`/`OMF_RPC_TOKEN` Bearer 鉴权，禁止公网裸露；HTTP/1.1 已弃用 `OMF-W1009`）；macOS 仅作为 `client` 使用。
  - 新增公开实验性 Go 客户端包 `pkg/rpcclient`。详情见 [`RPC_AND_NETWORKING.md`](../reference/RPC_AND_NETWORKING.md)。
- **可选外部工具**
  - `jq`、`jid` 与 `ripgrep`（`rg`）不再内置下载器；如需使用，请自行安装并加入 `PATH`。

## 5. `v1.2 → v1.3`（`v1.3.1`–`v1.3.5`）历史要点

- **运行基线**：`amd64` 需 `x86-64-v2`，Linux 需 `glibc >= 2.28`，Windows 需 Win10 1809+，macOS 仅支持 14.0+ Apple Silicon（不满足返回 `OMF-E1004`）。
- **轨道与平台校验**：`daily` 与 `--track stable` 互斥（冲突返回 `OMF-E7001`，切轨请用 `upgrade --track`）；`--target` 须与宿主机一致（否则 `OMF-E3003`）。
- **Windows 硬链接别名**：`v1.3.3+` 在 NTFS 上使用硬链接 `one-more-ffmpeg.exe` 替代 `.cmd`；升级后运行 `update --apply` 或 `env set --apply` 即可自动迁移。
- **HTTP/3 自动回退**：直连 HTTPS 默认优先 HTTP/3 并自动回退；屏蔽 UDP/443 的网络可设置 `OMF_DISABLE_HTTP3=1`。
