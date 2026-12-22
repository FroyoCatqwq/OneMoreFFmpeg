# OneMoreFFmpeg 1.4.x 正式版更新日志

> 所属通道：`stable` · 分支系列：`1.4.x` · 返回总索引：[`CHANGELOG.md`](../../CHANGELOG.md) · 1.4.x 预览演进记录（`pre1`–`pre11`）：[`prerelease/1.4/CHANGELOG.md`](../../prerelease/1.4/CHANGELOG.md)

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
