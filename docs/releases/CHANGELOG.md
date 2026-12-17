# 更新日志

本项目遵循 [Semantic Versioning 2.0.0](../reference/VERSIONING.md)。格式基于 [Keep a Changelog](https://keepachangelog.com/)。

## [1.3.0-pre11] — 2026-12-17

`v1.3.0` 第十一批预览版（Prerelease）：完善 `capabilities formats --match`（及 `topic format=<alias>`）对常用视频容器、图像、音频、字幕与裸码流扩展名的别名探测与关联编码器提示；全面重构所有 `capabilities` 子命令的 `--flags` 过滤引擎（支持滤镜 I/O 拓扑、像素位深/分量、采样格式与声道属性、单字母简写与逗号 AND 组合）；跨平台加固外部命令与管道调用（`jq`/`head`/`more`/`less`/`rg`/`grep`/`awk`/`cut`/`time`），解决 `jq` 错表达式等下游意外断管时的挂起、模板错误泄漏与虚假 `OMF-E7006` 报错。

### Fixed
- **修复 `capabilities formats --match` 查不到常见扩展名（`mkv`/`jpg`/`png`/`jxl` 等）**：新增 `internal/feature/capabilities/format_aliases.go`，依据 FFmpeg 真实封装/解封装器与标准视频容器格式扩展别名匹配，并在人类输出 `hint:` 与向后兼容可选 JSON 字段 `match_hints[]` 中提示实际 muxer/demuxer 及典型编码器（例如 `jpg -> image2 / mjpeg`、`png -> image2 / png`、`jxl -> image2 / jpegxl_anim / jpegxl_pipe (jpegxl / libjxl)`、`mkv -> matroska`）；`capabilities topic format=<alias>` 同步支持扩展名回退解析。
- **修复 `capabilities filters --flags Video`、`capabilities pix-fmts --flags 8-8-8` 等全能力 `--flags` 返回 `0/N` 缺陷**：拆出 `internal/feature/capabilities/flags_filter.go` 统一重构全部 15 类能力列表的 `--flags` 过滤逻辑：
  - 支持逗号分隔 **AND** 组合（如 `filters --flags Video,Timeline`、`pix-fmts --flags I,O,8-8-8`、`codecs --flags Encoding,Video,Lossless`）；
  - `filters` 同步匹配流 I/O 拓扑（`Video`/`Audio`/`Source`/`Sink`/`Dynamic`/`V->V`/`A->A`/`|->V`/`V->|`）与 `T`/`S`/`C` 标志；
  - `pixel_formats` 同步匹配精确位深模式（`8-8-8` 不误命中 `8-8-8-8`）、单分量位深（`10bit`/`10`）、`12bpp`、`3ch`/`4ch` 与单字母 `I`/`O`/`H`/`P`/`B`；
  - `formats`/`muxers`/`demuxers`/`devices` 修复 `muxing`/`E` 误命中 `Demuxing supported` 的子串缺陷；
  - `encoders`/`decoders`/`codecs` 修复单字母与无点号简写（`F`/`E`/`V`/`L`/`X` 等）因位置解码失效的问题；
  - `sample_formats`/`channel_layouts` 支持 `planar`/`interleaved`/`float`/`signed`/`unsigned`/`16bit`/`32bit` 与 `LFE`/`6ch`；
  - 无标志列类别（`hwaccels`/`bsfs`/`buildconf`）传入 `--flags` 返回明确提示 `OMF-E7001`，同步完善 5 种 Shell 的 `--flags` 上下文自动补全。
- **加固外部命令与管道调用（`jq`/`head`/`more`/`less`/`rg`/`grep`/`awk`/`cut`/`time`）**：
  - 新增 `output.PipeSafeWriter` 统一包装所有 stdout 输出（含 `urfave/cli` `--help` 模板、`--usage`、`completion` 与 JSON），并修复 `writeFailure` 在下游 `jq` 语法错误断管时误向 stderr 输出 `OMF-E7006: stdout JSON write failed` 的缺陷；
  - 新增跨平台只读 `output.WatchStdoutPipe`（Unix `unix.Poll(POLLERR|POLLHUP|POLLNVAL)` / Windows `NtQueryInformationFile(FilePipeLocalInformation)`），下游管道提前关闭（如 `one-more-ffmpeg preflight --all --json | jq '.invalid['` 或 `| head -n 5`）时立即取消 `ctx` 终止在途 FFmpeg 探测、清理临时文件并静默退出 `0`（`set -o pipefail` 下 `head`/`rg`/`less` 干净返回 `0`，`jq` 错表达式仍由 `jq` 自身返回非 0 退出码）；
  - 当 stdout 接入管道时自动抑制 `download`/`install`/`one-install`/`upgrade`/`update`/`preflight` 的交互式 stderr 进度条（防止破坏 `less`/`more` 终端显示），并在 `logging` 自动颜色判定中遵守 `NO_COLOR` 与 `TERM=dumb`。

## [1.3.0-pre10] — 2026-12-17

`v1.3.0` 第十批预览版（Prerelease）：在 RHEL 8 / AlmaLinux 8.10 最低运行基线环境（`glibc 2.28`、`x86-64-v2`、`net.core.rmem_max=208 kiB`）全量实测并修复 `quic-go` UDP 缓冲区告警、`official` 上游偶发 `upstream not found`、`one-install` 已装最新版重复下载重装、下载中断/低速/国内镜像体验、纯 Go 解压安装提速与分阶段进度展示，以及 `preflight` 对 Linux 无 NVIDIA 驱动时 `cuda`/`nvenc` 误报 `permission_denied` 与 `v4l2m2m` 归因缺陷。

### Fixed
- **消除 Linux 上 `quic-go` UDP 接收缓冲区刷屏告警**：在 `internal/infra/netpolicy/http3.go` 启动期默认设置 `QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING=true`（用户显式设置环境变量时优先尊重），并跳过已知不支持 HTTP/3 的 `api.github.com` / `github.com` / `uploads.github.com` 避免无谓 UDP 握手等待。
- **修复 `one-install` / `resolve` 偶发 `upstream release not found` / `cannot be fetched`**：`official.Resolver` 接入 `hashicorp/go-retryablehttp` 幂等重试（默认 3 次）、自动读取 `GITHUB_TOKEN`/`GH_TOKEN` 提升 API 配额，并在每日构建窗口 `releases/tags/latest` 瞬时返回 404 或目标资产尚未上传完成时自动回退至 `GetLatestRelease` / `ListReleases` 选择最近完整发布（仍严格执行 SHA-256 锁定）。
- **修复 `preflight` 在无 NVIDIA 驱动的 Linux 主机上将 `cuda`/`nvenc` 误判为 `permission_denied`**：调整 `internal/feature/preflight/classify.go` 判定优先级，明确识别 `Cannot load libcuda.so.1`（伴随 FFmpeg `AVERROR(EPERM)` `Operation not permitted`）为 `missing_runtime`；同时补充 `v4l2m2m`（`Could not find a valid device`）归因为 `no_device`。

### Added
- **已安装最新托管版 FFmpeg 自动跳过重装**：`one-install` / `install` 在下载前先校验托管目录是否已存在匹配最新 `AssetSHA256` 且二进制健康的安装，若已为最新且环境已就绪则零下载、零解压直接返回（新增向后兼容可选字段 `already_installed`，传 `--force` 可强制重装）；若 `PATH` 仅存在非托管系统 `ffmpeg` 则给出提示并继续安装托管版。
- **下载断点续传、`< 512 KiB/s` 自动切镜像与国内网络增强**：
  - 采用确定性 `.part` + `.part.meta` 记录并在 `Ctrl+C` 中断、网络断流或流不完整（`EOF < Content-Length`）时保留 `.part`，自动通过 HTTP `Range`（`206 Partial Content`）跨镜像断点续传并全量校验 SHA-256；
  - 新增滚动窗口速率监控与空闲卡死看门狗（默认 20s 无数据中断重试）：持续低于 `--min-speed`（默认 `512 KiB/s`，配置项 `[download].min_speed_kib`，`0` 关闭）时保留 `.part` 自动切下一个镜像并续传，全部候选源均低速时给出告警继续完成；`auto` 模式直连 GitHub 缩短首包探测超时（10s）加快国内自动切源。
- **纯 Go 安装/解压提速与分阶段进度展示**：
  - 纯 Go 解压链路全面提速：`.tar.xz`/`.tar.gz`/`.tar.zst` 接入 `512 KiB` `bufio.Reader` + `512 KiB` `io.CopyBuffer` 与 `klauspost/compress/gzip`，`.zip` 注册 `klauspost/compress/flate` 并启用有界并发解压；
  - 安装链路去重冗余磁盘 I/O：单遍 `copyAndHashFile` 合并私有归档拷贝与 SHA-256 校验、同文件系统 `os.Rename` O(1) 移入三件套、并发计算三件套 SHA-256 与并发执行 `ffmpeg`/`ffprobe` 验证，并在非 `--json`/`--quiet` 模式下完整展示下载 → 校验归档 → 解压进度条 → 二进制验证阶段进度。

## [1.3.0-pre9] — 2026-12-16

`v1.3.0` 第九批预览版（Prerelease）：全面审计并修复 `--verify-play` 在缓存命中与独立编码器场景下的校验/日志缺陷（缓存命中跳过重复 SMB 抽流并完整打印 cached `ffprobe`/`decode`/`ffplay` 阶段日志）；将 17 个超长 Go 业务文件、5 个大型 Go 测试文件与 Python E2E 测试套件全面模块化拆分（全部非测试 `.go` 文件 ≤ 442 行）；在保持 `onemoreffmpeg.config/v1` 向后兼容前提下完善全部 v1.3 TOML 配置节并新增配置参考文档。

### Fixed
- **`--verify-play` 缓存命中零重复拉流与完整阶段追踪**：将 `preflight --input` 拆分为缓存前轻量门禁（路径、SMB2/3 + 认证、实时 SMB 健康检查）与缓存未命中才执行的抽流/1 帧解码；新增可选 `/v1` 字段 `verify_stages[]` 与 `verify_commands[]`，缓存命中在 `--log-level trace` 下完整输出 cached `ffmpeg`/`ffprobe`/`decode`/`ffplay` 命令，`--raw` 展示校验阶段链，预检缓存升级为 `preflight-v8`。
- **独立编码器 `--verify-play` 校验补全与 `ffprobe` 缺失告警**：不带 `--format` 的独立编码器 `--verify-play` 现完整执行 `verify_encode -> ffprobe -> decode -> ffplay`，复用自适应重试参数与 `vaapi`/`vulkan`/`d3d12va` 硬件上传链并覆盖图像编码器；缺失 `ffprobe` 时发出 `OMF-W1002` 告警且不标记 `verified`。

### Added
- **完善 `onemoreffmpeg.config/v1` TOML 配置项与文档**：模块化拆分 `internal/infra/config/`（`config.go`/`parse.go`/`validate.go`），向后兼容增量新增 `[output]`、`[network].http3`、`[cache]`、`[capabilities]`、`[preflight]`（含 `[preflight.smb]`）与 `[update]` 配置节并完整接入 CLI 优先级链（CLI > Env > `config.toml` > 默认值）；重写 `config.example.toml` 并新增 `docs/reference/CONFIGURATION.md` 与 `test/e2e/test_config_toml_e2e.py`。

### Changed
- **全仓库大文件模块化重构**：无损拆分 17 个超长 Go 业务文件（48 个单一职责模块，全部 ≤ 442 行）、5 个大型 Go 测试文件（≤ 367 行）及 Python E2E（`fake_ffmpeg.py` / `runner.py` / `test_preflight_core_e2e.py` / `test_preflight_format_e2e.py`）。

## [1.3.0-pre8] — 2026-12-16

`v1.3.0` 第八批预览版（Prerelease）：全局修复 `--help`/`--usage` 在带值标志后被误解析为参数值的问题；`preflight` 新增 `--status`（含 `verified` 真支持）/ `--tag` 双过滤、输入流 1 帧解码体检（精准归因 8-bit `libdavs2` 无法解码 10-bit AVS2）、已认证 Windows SMB2/SMB3 UNC 路径支持与 SMB 网络质量门禁；全命令实现管道友好化（优雅 `SIGPIPE`/`EPIPE` + 实验性 `--compact` 适配 `jq`/`ripgrep`）；出于安全原因移除 `capabilities check-args --file`；扩充 Go（`testing/synctest`）与 Python E2E（`anyio`/`hypothesis`/`pydantic`/`pytest-rerunfailures`）异步并发与属性测试，并完成 6 组真实 SMB 媒体库实测。

### Fixed
- **全局修复 `--help` / `-h` / `--usage` / `--in-detail-usage` 被误解析为参数值**：任意 `takesValue` 标志（如 `--input`、`--format`、`--codec`、`--help-topic`、`--provider`）后紧跟帮助/用法标志时不再将其吞作参数值，统一由 `normalizeHelpArgs` 路由至对应命令帮助或详细用法（`--input=--usage` 或 `--` 仍可传字面值）。
- **AVS2 10-bit（`libdavs2`）解码位深限制诊断与输入流归因**：`input_stage.go` 增加 1 帧视频 / 0.2s 音频快速解码体检，`classify.go`/`verify.go` 识别 `Un-supported bit-depth 10 in this version` 为 `decoder_bitdepth_unsupported`；依赖不可解码输入流的编码探测如实标记失败并归因为 `input_decode_failed`，不误报为编码器 `unknown_error` 且不波及独立 `hwaccel`/音频项；新增 `libxavs2` 探针约束画像。

### Added
- **`preflight` 状态/标签双过滤与 `verified`（真支持）标识（新增 `internal/feature/preflight/filter.go`）**：新增 `--status`（`supported` / `verified` / `declared_but_failed` / `not_declared` / `skipped`）与 `--tag`（`hwaccel` / `video` / `audio` / `image` / `subtitle` / `decoder` / `filter` / `encoder` / `format`）；JSON 向后兼容新增 `verified`、`summary.verified`、`status_filter`、`tag_filter`、`unfiltered_total`；缓存命中后即时过滤。
- **已认证 Windows SMB2/SMB3 UNC 支持与 SMB 网络条件健康门禁（新增 `internal/feature/preflight/smb_health.go`）**：Windows `--input` 支持已认证 `\\server\share\...` UNC 路径（零提权 `GetFileInformationByHandleEx` + `NetUseGetInfo`/`NetUseEnum` 校验 SMB2/3 与非 Guest 认证）；SMB 读取前执行预热 + 5 次分散延迟/抖动采样与吞吐测试（默认 0 丢包、P95 RTT ≤ 150ms、RFC 样本间抖动 ≤ 80ms、吞吐 ≥ 5 MiB/s，支持 `--smb-max-rtt-ms`/`--smb-max-jitter-ms`/`--smb-min-mbps` 与 `OMF_SMB_*` 调整），不达标即以 `OMF-E1004` 禁止使用 SMB；分片读取附带单分片超时保护。
- **全命令实验性管道友好化与 `--compact`（新增 `internal/infra/output/pipe*.go`、`internal/cli/pipe_*.go`）**：优雅处理 `SIGPIPE`/`EPIPE`/`ERROR_BROKEN_PIPE`（提前关管静默退出 0，不污染 `stderr`）；非 TTY 管道输出自动抑制 `preflight` 的 `stderr` 等待提示；新增全局 `--compact` 预览标志输出紧凑无空行文本便于对接 `ripgrep`/`grep`/`awk`。
- **测试体系扩充**：Go 引入 Go 1.27 标准库 `testing/synctest` 确定性测试计时器；Python E2E 引入 `anyio>=4.16`、`hypothesis>=6.173`、`pydantic>=2.14`、`pytest-rerunfailures>=16.7`，新增 `test/e2e/test_async_pipe_and_filters_e2e.py` 实现结构化异步并发、Pydantic v2 契约校验、属性测试与真实 `jq`/`rg` 管道测试。

### Removed
- **安全移除 `capabilities check-args --file`**：避免从外部文件/标准输入直接批量解析命令带来的潜在命令注入与任意文件读取风险（保留位置参数与可重复 `--cmd` 并发校验）。

## [1.3.0-pre7] — 2026-12-16

`v1.3.0` 第七批预览版（Prerelease）：新增并发 FFmpeg 命令静态分析 + 实测诊断子命令 **`capabilities check-args`**；新增 **`preflight --input`** 本地与实验性已挂载 **SMB2/SMB3** 素材分片暂存测试（强制认证、严禁 SMB1）；支持音频容器内嵌封面图（**`attached_pic`**，如 FLAC/MP3/M4A 音频 + MJPEG/PNG 图像）预检；引入 `mvdan.cc/sh/v3`、`alitto/pond/v2` 与 `quic-go/quic-go`（HTTP/3 自动回退 HTTP/2/1.1 传输）；便携 Release 压缩包自动打包 `USAGE.md`、`HOWTO.md`、`CHANGELOG.md`、当前版本 Release Notes 与 `man/one-more-ffmpeg.1`。

### Added
- **并发 FFmpeg 命令校验与建议（`capabilities check-args`，别名 `check`）**：
  - 新增 JSON 契约 `onemoreffmpeg.capability-check-args/v1`（24 个 `/v1` schema，同步至 `contract.schema.json` 与 golden example）；
  - 使用 `mvdan.cc/sh/v3`（禁用环境变量展开并兼容 Windows 盘符/UNC 反斜杠路径）分词、`alitto/pond/v2` 有界并发执行多条 `--cmd` / `--file` / 位置参数命令；
  - 默认执行静态能力分析 + 临时目录零副作用短链实测预检（`--static-only` 可跳过实测），定位拼写错误参数、位置放错的输入/解码参数、滤镜参数错误、编码器参数不兼容及容器/编码不兼容并生成 `suggested_command`。
- **`preflight --input` 本地与实验性 SMB2/SMB3 共享素材分片预检**：
  - 新增 `--input <path>` 与 `--chunk-size-mib <1..64>`（默认 4 MiB），JSON 新增可选 `input_source` 字段；
  - Windows 通过零提权 Win32 API（`GetDriveType` / `WNetGetConnectionW` / `GetFileInformationByHandleEx(FileRemoteProtocolInfo)` / `NetUseGetInfo`）、Linux 通过 `moby/sys/mountinfo` 强制校验 SMB 已挂载、协议为 SMB2/SMB3（拒绝 SMB1）且已认证（拒绝 guest/匿名）；
  - `<= 64 MiB` SMB 文件并发分片读入本地临时目录（`chunked_copy`），`> 64 MiB` 超大文件头尾分片校验后一次性提取 2 秒流拷贝短片（`chunked_clip_extract`），结束后彻底清理。
- **音频格式封面图（`attached_pic` / 音频 + 图像）预检**：
  - `format_resolve.go` 动态结合 FFmpeg muxer `Default video codec` 与 MIME 识别支持封面图的音频格式（如 `flac`、`mp3`、`m4a`、`mka`、`wma`），支持 `flac+mjpeg`、`mp3+png` 与 `--all` 自动附带 `-disposition:v:0 attached_pic` 及音频+封面双路解码校验。
- **HTTP/3（QUIC）自动回退传输（`internal/infra/netpolicy/http3.go`）**：
  - 引入 `github.com/quic-go/quic-go v0.66.0`，直连 HTTPS `GET`/`HEAD` 优先尝试 HTTP/3，失败自动回退 HTTP/2/1.1 并缓存主机状态，代理/回环/`OMF_DISABLE_HTTP3=1` 自动绕过。
- **Release 压缩包内置手册与文档**：
  - `.goreleaser.yaml` 打包 `docs/USAGE.md`、`docs/HOWTO.md`、`docs/CHANGELOG.md`、`docs/release-<tag>.md` 与 `man/one-more-ffmpeg.1`，并在 `.github/workflows/release.yml` 增加 `.tar.gz`/`.zip` 内容守卫。
- **后续演进说明**：自 `v1.3.0-pre7` 起至 `v1.3.0` 正式版暂停添加新功能，聚焦 Bug 修复与诊断日志输出优化；后续新功能合入 `1.3.x` 分支，大功能与 Breaking Change 规划在 `1.4` 分支。

## [1.3.0-pre6] — 2026-12-16

`v1.3.0` 第六批预览版（Prerelease）：升级运行基线至 **`x86-64-v2` + `glibc >= 2.28` + `Windows 10 1809 / Windows Server 2019+`**（移除 `i386`，未来 ARM 仅规划 `arm64`）并加入启动期硬门禁；优化 `preflight` 媒体类型行内标签对齐输出；升级合成素材为**高噪 YUY2 视频 + 1760Hz 高音音频**并纳入编码器码率约束；实现视频出画、音频有声与多格式软/硬字幕（SRT/ASS/VTT/mov_text/蓝光 HDMV PGS/DVD `dvdsub`/DVB `dvbsub`）真显示校验；完善临时文件即时清理与残留清扫；引入 `go-astisub`/`mimetype`/`golang.org/x/mod` 并升级全部 Go/Python/mise 依赖。

### Added
- **平台运行基线启动期硬门禁（新增 `internal/infra/platform/requirements*.go`）**：
  - GoReleaser、CI 与 `mise.toml` 全面启用 `GOAMD64=v2`，启动期叠加 `cpuid.CPU.X64Level() >= 2`、Linux `purego` 零子进程 `gnu_get_libc_version()`（`glibc >= 2.28`，拒绝 musl 与低版本 glibc）及 Windows `RtlGetNtVersionNumbers()`（build `>= 17763`，Windows 10 1809 / Windows Server 2019+）校验，不满足时直接返回结构化 `OMF-E1004` 退出；
  - `hardware` 与 `doctor` 同步输出 `isa=x86-64-v*`、`glibc` / `build` 与 `platform_baseline` 检查项。
- **`preflight` 媒体类型行内标签输出与 `encoder_details`**：
  - `format compatibility:` 以自动对齐的行内标签输出（如 `mp4  [video] libx264 + [audio] libmp3lame  supported  617ms`），`checks:` 同步标注 `[video]`/`[audio]`/`[image]`/`[subtitle]`；JSON 新增向后兼容 `encoder_details[]`。
- **编码器码率约束画像与动态重试**：
  - 扩展 `knownEncoderProfile` 与 `deriveRetryProfileFromFailure`，覆盖 `g723_1`、`libopencore_amrnb`、`libvo_amrwbenc`、`libgsm`/`libgsm_ms`、`libilbc`、`sbc`、`dca`、`real_144`、`ac3`/`ac3_fixed`/`eac3`、`mp2`/`mp2fixed`/`libtwolame`、`dnxhd`、`libopenh264` 等码率敏感编码器并自动解析 stderr 合法码率重试。
- **多格式软/硬字幕真显示校验（新增 `internal/feature/preflight/subtitle.go`）与真画/真声校验**：
  - 新增 `--subtitle-mode soft|burn|both|none` 与 `--subtitle-format auto|srt|ass|vtt|pgs|dvdsub|dvbsub`（覆盖 SRT、ASS、WebVTT、mov_text、蓝光 HDMV PGS `.sup`、DVD `dvdsub`、DVB `dvbsub`）；
  - 视频解码附加 `blackdetect` 拦截全黑画面；音频改用 1760Hz 高音正弦波并附加 `volumedetect` 验证 `n_samples > 0` 且 `max_volume > -60 dB`；文本软字幕经 `go-astisub` 抽取解析校验非空字幕条，位图软字幕经 `overlay + blackdetect` 校验显画，硬字幕压制经 `subtitles`/`ass`/`overlay` + `psnr` 对比无字幕参考帧验证像素真实变化。
- **临时文件即时清理与残留清扫（新增 `internal/feature/preflight/tempcleanup.go`）**：
  - 单探针完成后立即删除各自临时媒体与字幕文件（含 Windows 句柄释放重试），退出时重试清理目录，启动时自动清扫超过 1 小时的残留 `omf-preflight-*` 目录。

### Changed
- **高噪 YUY2 合成素材与滤镜能力预采集**：视频源升级为 `testsrc2 + noise=alls=20:allf=t+u + format=yuyv422`（缓存版本升级至 `preflight-v5`），`catalog.go` 统一预采 `-filters` 列表确保 `noise`/`blackdetect`/`volumedetect`/`overlay`/`subtitles`/`ass`/`psnr` 准确生效；
- **移除 `i386` 架构枚举**（`customurl/naming` 等）；
- **依赖升级**：新增 `github.com/asticode/go-astisub v0.45.0`、`github.com/gabriel-vasile/mimetype v1.4.16`、`golang.org/x/mod v0.44.0`，升级 `go-ole v1.3.0`、`plan9stats` 与全部 Python E2E 依赖（`pytest>=9.2`、`pytest-asyncio>=1.5`、`pytest-xdist>=3.9`、`pytest-timeout>=2.4`、`robotframework>=7.5`、`paramiko>=5.1`）。

## [1.3.0-pre5] — 2026-12-16

`v1.3.0` 第五批预览版（Prerelease）：基于真实 Linux 虚拟机（Ubuntu 20.04.6 ESM / QEMU）实测反馈，彻底消除虚拟机 `hardware` 的 `numa_node` stderr 警告并识别虚拟 GPU PCI 厂商、修复 `lavapipe` 软 Vulkan 误判并扩展像素格式与色彩空间约束自适应、升级 `preflight` 为 **10 帧视频 / 0.4s 音频 + 多流伴随封装 + `ffprobe` & `ffmpeg` 解码回环真可播校验**（可选 `--verify-play` 追加无头 `ffplay` 实播验证）、新增慢探测 >2s `stderr` 等待提醒，以及完善 `hardware`/`capabilities`/`preflight` 的结构化系统与 FFmpeg 全家桶指令日志。

### Added
- **输出格式“真可播”回环验证引擎（新增模块 `internal/feature/preflight/verify.go`）**：
  - 每次 `--format` 探测在 FFmpeg 封装退出 0 后，默认追加执行：
    1. 非空文件大小检查；
    2. **`ffprobe -count_frames -of json`**：校验容器可正常解复用、主编码器对应的 `codec_name` 与期望编码族一致（直接拦截 FFmpeg `rm` 封装器将 `libx264`/`libaom-av1`/`libvvenc` 等静默打标为 `rv20` 产出坏文件的假兼容问题）、且视频/图像/音频流实际可读帧数 > 0、无解码/头错误；
    3. **`ffmpeg -v error -xerror -i <out> -f null -`** 完整解码回环（纯字幕容器走 `-map 0 -c copy` 验证）；
  - 实测 `preflight --format rm --all` 从误报 64 个编码器收敛为精准的 7 个真可播 RealMedia 编码器（`aac`/`aac_mf`/`ac3`/`ac3_fixed`/`real_144`/`rv10`/`rv20`）；
  - 新增 **`--verify-play`** 标志：按需追加无头 `ffplay` 实播验证（自动注入 `SDL_VIDEODRIVER=dummy SDL_AUDIODRIVER=dummy`，不弹桌面窗口，同时检查退出码与 stderr 解码错误；若安装包不含 `ffplay` 则优雅降级并附带 `OMF-W1002` 警告）。
- **慢探测自动等待提醒（新增模块 `internal/feature/preflight/progress.go`）**：
  - `preflight` 探测耗时超过 **2 秒** 自动向 `stderr` 输出实时进度与当前慢编码器等待提示（之后每 3 秒刷新一次，完成时汇总总耗时），防止用户与下游程序误判卡死；支持 `--quiet` 关闭，且永不污染 `--json` 的 `stdout`。
- **完整系统探测与 `ffmpeg`/`ffprobe`/`ffplay` 指令日志**：
  - 在 `internal/infra/logging` 与 `internal/infra/ffexec` 新增统一探针上下文与执行完成回调（`WithVerboseCommands` / `LogProbe` / `WithCommandPhase` / `WithCommandResultReporter`）；
  - 传入 `--log-level info` / `debug` / `trace` 时，在 `stderr` 完整输出：`hardware` 执行的系统调用/sysfs/DXGI/dlopen 探测、`capabilities` 的 `ffmpeg` 与缓存命中命令，以及 `preflight` 的 `encode`/`ffprobe`/`decode`/`ffplay`/`retry` 工具名、阶段、完整命令、退出码与耗时。

### Changed
- **10 帧与多流测试素材升级（缓存版本 `preflight-v4`，默认超时升至 `8s`）**：
  - 视频编码器/解码器/滤镜探测延长至 **10 帧**（`-frames:v 10`，静态图编码器保持 1 帧），音频探测延长至 **0.4 秒**（`-t 0.4`）；
  - 多流容器单视频编码探测自动附带容器默认兼容的伴随音频流与伴随字幕流（如 `mp4` 自动附带 `aac` + `mov_text`，`matroska` 附带音频 + `subrip`）联合封装与回环校验；若伴随流引发容器异常，则自动降级至视频+音频或纯视频重试，确保绝不误伤主视频编码结论。
- **像素格式与色彩空间自适应探测 + `lavapipe` 精准归因**：
  - `encoderProbeProfile` 新增 `-colorspace` / `-color_primaries` / `-color_trc` / `-color_range` 支持，为 `libvvenc`（10-bit `yuv420p10le` + BT.709）、`libx264rgb`（`rgb24`）、`prores`/`prores_aw`/`prores_ks`/`cfhd`/`liboapv`（`yuv422p10le`）提供标准探针与清晰 `note:` 约束说明；
  - 动态重试引擎新增 10-bit/色彩空间/色彩范围识别，且从 `-h encoder=<name>` 选取像素格式时自动跳过硬件专用像素格式；
  - 修复虚拟机 Mesa `lavapipe` 软件 Vulkan 下 `av1_vulkan` 失败被误归因为 `pixel_format_mismatch` 的问题，现精准归因为 `hardware_feature_unsupported` 并明确提示 `lavapipe` 不支持 Vulkan Video 硬件编码。

### Fixed
- **修复 Linux 虚拟机 `hardware` 命令的 `WARN: failed to read int from file: ... numa_node` 噪音与虚拟 GPU 识别**：
  - `ghw.GPU` 补充 `ghw.WithDisableTopology()`、`ghw.WithDisableTools()` 与 `ghw.WithLogger(slog.New(slog.DiscardHandler))`，彻底消除无 NUMA 节点的 QEMU/KVM/云主机上的 stderr 警告污染；
  - `ClassifyGPUKind` 新增识别常见虚拟化显卡 PCI 厂商 ID（`0x1af4` VirtIO、`0x1b36` Red Hat QXL、`0x1234` QEMU/Bochs、`0x15ad` VMware、`0x80ee` VirtualBox、`0x1013` Cirrus），使 `hardware` 与 `preflight` 对虚拟机显卡状态判定完全一致（传 `--include-virtual` 仍可显式查看）。

## [1.3.0-pre4] — 2026-12-15

`v1.3.0` 第四批预览版（Prerelease）：实现自更新同步刷新 Shell 自动补全、重设 `preflight` 强制显式目标参数与 `--all` 全量探测、按输出格式媒体类型精准筛选与图像/容器扩展名映射（`jpg`/`png`/`mkv` 等），以及针对 H.261/H.263/MPEG-1/MPEG-2/DV/DNxHD/音频/位图字幕等有参数约束编码器的自适应探测与动态重试引擎。

### Added
- **Shell 自动补全自动同步与 `completion update`**：
  - 新增 `internal/feature/completion/refresh.go` 与子命令 `one-more-ffmpeg completion update`（别名 `refresh`），扫描 `bash`、`zsh`、`fish`、`pwsh`、`powershell` 默认配置路径，仅刷新**已安装** OneMoreFFmpeg 托管块的 Shell 配置，不擅自改动未安装的 Shell；
  - `one-more-ffmpeg update --apply` 替换新版二进制后，自动调用新版本执行 `completion update --quiet` 同步更新全部已安装的 Shell 补全钩子，并输出当前活动 Shell 的 reload 提示（新增 `--no-completion-refresh` 可按需跳过；刷新异常仅发非致命 warning，不影响升级成功）；
  - 5-Shell 动态补全新增 `completion update`、`preflight --all`、`preflight --media-type` 及 `jpg`/`png`/`mp3`/`srt`/`mkv` 等格式补全候选。
- **`preflight` 媒体类型筛选与格式/扩展名动态解析**（新增模块 `internal/feature/preflight/format_resolve.go`）：
  - 新增 `--all` 标志与 `--media-type video,audio,image,subtitle` 组合筛选标志；
  - 支持常见图像扩展名（动态读取当前 FFmpeg `image2` muxer 的 `Common extensions`，如 `jpg`、`jpeg`、`png`、`bmp`、`tiff`、`exr`、`qoi`、`jxl` 等）与常见容器扩展名（`mkv`/`mka`/`mks`/`ts`/`m4a`/`m4v`/`vtt`/`ssa` 等），自动映射到真实 FFmpeg muxer 并补全 `-update 1` 与对应扩展名；对单编码器图像扩展名（如 `jpg`→`mjpeg`、`png`→`png`）额外校验编码族匹配，防止 FFmpeg `image2` 裸帧写盘返回假成功；
  - 结合 `muxer=<fmt>` 的 `MimeType` 与默认视频/音频/字幕编码器动态识别格式类别：图像格式仅测 `image`、音频格式仅测 `audio`、字幕格式仅测 `subtitle`、视频/多流容器测 `video+audio+subtitle`（支持 `--media-type` 任选其一、其二或全部）。
- **特殊条件编码器自适应探测与动态重试**（新增模块 `internal/feature/preflight/adaptive.go`）：
  - 为有严格规范约束的编码器配置标准探针参数：`h261`（`352x288@30000/1001`）、`h263`/`h263p`、`mpeg1video`（`352x288@25`）、`mpeg2video`/`mpeg2_qsv`/`mpeg2_vaapi`（`720x576@25`）、`dvvideo`、`dnxhd`、`xface`（`48x48`）、`vbn`（`rgba`）、`ljpeg`（`yuvj420p` + `-strict unofficial`）、`g726`/`g726le`/`g723_1`/`libopencore_amrnb`（`8000Hz mono`）、`libvo_amrwbenc`/`g722`（`16000Hz mono`）、`nellymoser`（`44100Hz mono`）、`roq_dpcm`（`22050Hz`）；
  - 内置零外部依赖的 ~120 字节合法 2×2 PGS `.sup` 位图字幕样本与 `xsub` 4 色 `dvdsub` 转换链，实测打通 `dvdsub`、`dvbsub`、`xsub` 全部位图字幕编码器；对 `dsd_msbf` 等无法从合成 PCM 转换的原生 DSD 编码器精准标注 `skipped`；
  - 探针失败时动态解析 FFmpeg `stderr` 与 `-h encoder=<name>` 中的合法尺寸、帧率、像素格式、采样率、声道或位图字幕要求并自动重试一次；成功后在 `hint`（终端 `note:` 行）透明注明生效约束条件。

### Changed
- **`preflight` 必填参数约束与缓存版本升级（`preflight-v3`）**：
  - 取消无意义的部分默认 `auto` 探测：无参数运行 `one-more-ffmpeg preflight` 以及只传 `one-more-ffmpeg preflight --format <fmt>` 不带编码器/`--all` 均直接返回 `OMF-E7001` 与清晰用法示例；`--scope auto` 同步移除（返回 `OMF-E7005`），保留 `--scope hardware` 快捷测硬件；
  - `preflight --all` 探测全部声明的非实验性编码器（覆盖 `video`、`audio`、`image`、`subtitle`）+ 全部 `hwaccels`，默认并行度随 CPU 核数弹性提升至 4–10（230+ 探针实测 ~2.4 秒完成）；
  - `preflight --format <fmt> --all` 人类终端输出默认仅显示 `supported`（与 `not_declared`），将大量不兼容/不可用编码器折叠为一行清晰计数（`--raw` 与 `--json` 仍返回全量明细）；显式 `--codec`/`--codecs` 继续逐条完整输出。
- **修复 `isExperimentalEncoder` 标志判定 bug**：适配 `capabilities` 已解码的可读标志字符串（如 `"Audio, Experimental"`），彻底准确排除 `avui`/`pdv`/`dca`/`mlp`/`opus`/`s302m`/`truehd`/`vorbis` 等实验性编码器。

## [1.3.0-pre3] — 2026-12-15

`v1.3.0` 第三批预览版（Prerelease）：按实测反馈重构实验性 `preflight` CLI 与数据契约（取消 `--prefer` 与推荐引擎、统一 `--codec` 单编码器与 `--codecs` / `--encoder` 多编码器真实名称探测、全面支持视频/音频/图像/字幕编码器动态识别、以 `--format` 替代 `--muxer` 并支持 `+` 同容器组合与动态抽样），完成 `hardware` 与 `preflight` 核心包模块化拆分，并实现一级命令按需 `--help` / `--usage` / `--in-detail-usage` 路由。

### Changed
- **`[experimental]` `preflight` 重构与聚焦实测**（`onemoreffmpeg.preflight/v1`，缓存版本升至 `preflight-v2`）：
  - **取消 `--prefer` 与 `recommendations`**：移除 `Prefer` / `Recommendations` 与 `recommend.go`，`preflight` 聚焦“声明 vs 真实可运行”短链实测与输出格式兼容性验证；未使用的 `github.com/expr-lang/expr` 暂移出 `go.mod`（延后至 `v1.4.0-pre1` `--where` 表达式过滤）；
  - **统一真实编码器参数（动态读取 FFmpeg 声明列表，拒绝写死固定清单）**：新增 `--codec <encoder>` 严格查询单个真实 FFmpeg 编码器（如 `h264_nvenc`、`png`、`aac`、`mov_text`，含 `,` 或 `+` 时返回 `OMF-E7005` 提示改用 `--codecs`）；`--codecs <e1,e2|all>` 查询多个真实编码器（或 `all`），`--encoder` 作为 `--codecs` 的兼容别名，移除 `--audio-encoder`；所有编码器的媒体类型（`video` / `audio` / `image` / `subtitle`）、规范编码族与实验标志均直接由当前 FFmpeg 构建的 `capabilities encoders` 实时解析，软件/图像编码器不再强制 `-pix_fmt yuv420p`；
  - **`--format` 替代 `--muxer`（`format_probes`）**：支持 `+` 表示同容器多流组合探测（如 `--format mp4 --codecs flv+aac,libx264+aac,png`），`,` 表示逐个独立探测；只传 `--format <fmt>` 时结合 `capabilities topic muxer=<fmt>` 的 `MuxerDefaults` 与当前 FFmpeg 声明列表动态抽样（自动适配 `image2` 等图像格式 `-update 1`），`--codecs all` 可探测全部非实验性声明编码器；
  - **精准崩溃归因**：区分 GPU 驱动崩溃（非 CPU 后端归因 `hardware_feature_unsupported`）与 CPU 软编进程异常崩溃（归因 `unknown_error`）。
- **模块化代码拆分（控制单文件体积、提升可维护性）**：
  - `internal/feature/preflight` 由单文件 1,219 行拆分为 `preflight.go`、`catalog.go`、`planner.go`、`probe.go`、`format.go`、`classify.go`、`cache.go` 7 个职责清晰模块；
  - `internal/feature/hardware` 拆分为 `hardware.go`、`host.go`、`gpu.go`、`runtime_common.go`（消除 Linux/Windows NVML/CUDA/Vulkan 重复 `purego` 注册逻辑）、`probe_linux.go`、`probe_windows.go`、`probe_other.go`。
- **一级命令按需 `--help` / `--usage` / `--in-detail-usage`**：
  - 新增 `--usage` 作为 `--in-detail-usage` 的简短别名；
  - 支持 `<cmd> --help`、`--help <cmd>`、`help <cmd>`、`<cmd> --usage`、`--usage <cmd>`、`<cmd> --in-detail-usage`、`--in-detail-usage <cmd>`（含 `one-install` / `one-uninstall` 等别名），指定一级命令时仅输出该命令对应帮助/详细用法，省略命令时输出全局帮助/总览；与 `--json` 组合继续返回 `OMF-E1001`。
- **5-Shell 动态自动补全与契约/测试同步**：更新 `completion.go` 补全 `--codec` / `--codecs` / `--encoder` / `--format` 候选值，同步 `contract.schema.json`、`preflight.example.json`、`validate_capabilities.go` 与全套 Go 单测 / Python 模块化 E2E。

## [1.3.0-pre2] — 2026-12-15

`v1.3.0` 第二批预览版（Prerelease）：新增实验性一级命令 `preflight`（零外部文件 1～2 帧 `lavfi` 短链实测“声明 vs 真实可运行”、容器 × 编码 `Muxer × Codec` 兼容性实测、结构化失败归因，以及基于 `github.com/expr-lang/expr v1.18.2` 的声明式硬件加速决策引擎），并同步扩展 5-Shell 动态补全与模块化 E2E。

### Added
- **`[experimental]` 独立一级命令 `preflight`**（JSON schema `onemoreffmpeg.preflight/v1`，标记 `experimental: true`，一级冻结命令数由 22 增至 23）：
  - **四态实测与结构化失败归因**：支持默认 `--scope auto`（仅实测主机匹配硬件生态 + 核心基线软编，约 1～4 秒）、`--scope hardware`（全部已声明硬件后端与硬件编码器）、`--scope all`（含硬件/CPU 关键滤镜）及单点 `--encoder` / `--decoder` / `--hwaccel` / `--filter`；所有短链探测均使用 `-hide_banner`、`lavfi` 合成源、有界并发与 3s 默认超时，返回 `supported` / `declared_but_failed` / `not_declared` / `skipped` 四态计数，并结合 `hardware` 探针与驱动崩溃退出码精确归因（`no_device`、`permission_denied`、`driver_version_unsupported`、`missing_runtime`、`hardware_feature_unsupported`、`pixel_format_mismatch`、`filter_init_failed`、`muxer_incompatible`、`timeout`、`unknown_error`）；
  - **容器 × 编码短链兼容性实测（`Muxer × Codec`）**：支持 `--muxer <fmt> --encoder <v> [--audio-encoder <a>]` 与 `--muxer <fmt> --codecs common`（按规范 codec ID 去重并择优选择快速编码器，自动使用可 seek 临时文件并在结束后清理，受限环境下自动回退至 `cache`/`data-root` 临时目录）；
  - **`expr-lang/expr` 声明式硬件加速决策引擎**：引入 `github.com/expr-lang/expr v1.18.2`（MIT），在编译期对规则表达式执行静态类型检查，结合实测通过的硬件解码/硬编/软编与 CPU 核数/SIMD 产出带 `rule_id` 的独立解码推荐、编码首选、软编回退、滤镜链路提示与极限低码率软编建议（支持 `--prefer balanced|speed|quality` 与 `--codecs h264,hevc,av1,vp9`）；
  - **缓存与原始 stderr 控制**：内置 10 分钟 TTL 预检缓存（绑定安装指纹与主机 GPU/驱动状态，支持 `--refresh` / `--no-cache` / `--cache-dir`）；默认精简 `stderr_summary`，传入 `--raw` 保留完整 `raw_stderr`。
- **5-Shell 动态自动补全与测试扩充**：新增 `preflight` 全部标志及 `--scope` / `--prefer` / `--codecs` / `--muxer` / `--encoder` / `--audio-encoder` / `--decoder` / `--hwaccel` / `--filter` 动态补全，新增 `internal/feature/preflight/preflight_test.go`、`internal/cli/preflight_test.go`、`test/e2e/test_preflight_e2e.py` 与 golden example `docs/reference/schemas/examples/preflight.example.json`。

## [1.3.0-pre1] — 2026-12-15

`v1.3.0` 第一批预览版（Prerelease）：新增实验性一级命令 `hardware`（零 CGO 采集 CPU/SIMD、内存、核显/独显与运行时驱动库），完成 `capabilities topic` 组件帮助深度结构化，落地契约单次序列化去重，并引入 `gopsutil/v4`、`cpuid/v2`、`purego`、`ghw`（仅 Linux）、`go-winio`（仅 Windows）与 `moby/sys/{mountinfo,sequential,symlink,user}` 强化底层能力。

### Added
- **`[experimental]` 独立一级命令 `hardware`**（JSON schema `onemoreffmpeg.hardware/v1`，标记 `experimental: true`，一级冻结命令数由 21 增至 22）：
  - 基于 `klauspost/cpuid/v2 v2.4.2` 采集 CPU 厂商、品牌、物理/逻辑核、L2/L3 缓存、混合大小核与 SIMD 指令集；
  - 基于 `shirou/gopsutil/v4 v4.26.11` 与 `moby/sys/mountinfo v0.8.0` 采集 OS/内核/WSL2/容器、内存与挂载点 `noexec` 状态；
  - Windows 纯原生 `dxgi.dll` COM 枚举 64 位显存、PCI ID 与 `DXGI_ADAPTER_FLAG_SOFTWARE` 虚拟渲染器过滤（自动去重 IDDCX 重复核显条目，支持 `--include-virtual`）；
  - Linux 读取 `/sys/class/drm`、`/dev/dri/renderD*` 与 WSL2 `/dev/dxg`，结合 `golang.org/x/sys/unix`、`moby/sys/user v0.5.1`（检测 `video`/`render` 组权限）与 Linux-only `jaypipes/ghw v0.27.0` 离线补全 PCI 设备名；
  - 基于 `ebitengine/purego v0.11.3` 零 CGO 动态探查 NVML、CUDA、VAAPI、Vulkan 运行时版本与 WSL2 GPU-PV 直通卡信息（支持 `--no-runtime-probe`），自动推导 `candidate_backends`。
- **`capabilities topic` 组件帮助深度结构化**（非实验，向后兼容 `onemoreffmpeg.capability-help/v1`）：
  - 新增 `supported_pixel_formats`、`supported_framerates`、`supported_hw_devices`、`supported_sample_rates`、`supported_sample_formats`、`supported_channel_layouts`、`muxer_defaults` 以及 `HelpOption` 的 `default`、`min`、`max` 字段；帮助缓存前缀升为 `help-v2:` 自动刷新。
- **模块化 E2E 扩充**：新增 `test/e2e/test_hardware_e2e.py`。

### Changed
- **契约单次序列化减重**：新增 `contracts.ValidateResult`，消除 `writeResult` 与 `ValidateDataFields` 路径的重复 `json.Marshal`/`json.Unmarshal`。
- **底层平台库加固**：
  - 引入 `Microsoft/go-winio v0.6.4`（仅 Windows）重构 `internal/infra/platform/link_windows.go` 的 Reparse Point 编码与 `ReadLinkTarget` 读取；
  - 引入 `moby/sys/symlink v0.3.1` 提供 `platform.ResolveInScope`，引入 `moby/sys/sequential v0.8.0` 优化下载校验顺序读，引入 `moby/sys/mountinfo v0.8.0` 使 `doctor` 检测 `data-root` 的 `noexec` 挂载；
  - 使用 `gopsutil/v4/process` 统一 `completion detect` 父进程链遍历，移除 3 个平台专用 `detect_*.go` 文件。

## [1.2.14] — 2026-12-14

`v1.2.14` 正式版：汇总 `v1.2.14-pre1` / `v1.2.14-pre2` 的全部新能力并将 `capabilities inspect` 与 `capabilities batch` 正式转正，修复滤镜非法参数判定与跨滤镜反查（如 `crop=640:480:round=down` → `fps.round=down`）、全面升级 5 种 Shell 全命令树动态自动补全、引入 `hashicorp/go-retryablehttp` 幂等重试、拆分模块化 E2E 测试，并接入 `GoReleaser v2` + `Anchore Syft` SPDX SBOM + `actionlint` 及最新 GitHub Actions / `mise.toml` 工具链。

### Added
- **主程序 `update` 预览版与正式版通道支持**（自 `v1.2.14-pre1` 纳入）：
  - 严格 SemVer 2.0.0 比较（`X.Y.Z` 与 `X.Y.Z-<prerelease>`，同号正式版 > 预览版），支持 `--prerelease` 与 `--channel stable|prerelease`；`onemoreffmpeg.update/v1` 新增可选 `channel`、`prerelease` 字段。
- **`capabilities topic` / `--help-topic` 支持 `formats` 与 `format=<name>` / `formats=<name>`**（自 `v1.2.14-pre1` 纳入）：
  - `topic formats` 提取 `AVFormatContext AVOptions`；`topic format=<name>` 自动合并 `muxer=<name>` 与 `demuxer=<name>`，附带 `#<name>` 文档锚点。
- **正式版 `capabilities inspect`（别名 `expr`）与 `capabilities batch`**（自 `v1.2.14-pre2` 转正）：
  - 移除 `[experimental]` 标记与 JSON `experimental` 字段，源码整理至 `internal/core/model/capability_inspect_batch.go`、`internal/feature/capabilities/inspect_batch.go` 与 `internal/cli/capabilities_inspect_batch.go`；
  - `capabilities inspect` 支持复合 FFmpeg 参数/滤镜链解析（`mattn/go-shellwords v1.0.17` 安全分词、多链/pad/实例名、位置槽位归并、枚举值精确匹配、`-c:*`/`-f`/`-bsf:*`/`-pix_fmt`/`-hwaccel` 联动）；
  - `capabilities batch` 支持全能力并发批量查询（位置速写、显式前缀、可重复标志，`errgroup` + `singleflight` 并发去重保序，支持 `--match`/`--flags`/`--fail-fast`）。
- **5 种 Shell 全命令树动态自动补全全面扩展**：
  - 升级 `bash` / `zsh` / `fish` / `pwsh`（PowerShell 7+） / `powershell`（Windows PowerShell 5.1）动态补全脚本，始终传递当前待补全词（含空格后空词）；
  - 在 `internal/cli/completion.go` 引入统一 `prepareCompletionArgs` 与 `smartShellComplete`，全自动覆盖全部子命令、叶子命令标志、`--flag <value>` 与 `--flag=val` 内联值补全（`--channel`、`--provider`、`--variant`、`--linkage`、`--target`、`--mode`、`--license-hint`、`--scope`、`--shell`、`--only`/`--list`、`--help-topic`/`--topic`、`--options`、`--common-args`、`--inspect`、`--log-level`、`--github-mirror`、`--installation-id` 等）。
- **集成 `hashicorp/go-retryablehttp v0.7.8` 幂等 HTTP 重试**：
  - 在 `internal/infra/netpolicy/retry.go` 统一封装 `WrapRetryClient`（仅重试幂等 `GET`/`HEAD` 瞬时网络/5xx/429 错误，绝不重试非幂等请求、context 取消或重定向安全策略拒绝），接入 `selfupdate`、`provider` 与 `download`（多镜像回退场景保持即时切镜）；同步将 `klauspost/compress` 升级至 `v1.21.0` 并补齐 `MPL-2.0` 许可证声明。
- **发布与 CI 供应链升级（GoReleaser v2 + Anchore Syft + actionlint）**：
  - 新增 `.goreleaser.yaml`，由 `goreleaser/goreleaser-action@v7`（`v2.20.6`）+ `Anchore Syft v1.57.2` 统一产出双平台裸二进制（100% 兼容旧版 `update` 自更新）、`.zip`/`.tar.gz` 压缩包、`SHA256SUMS.txt`、SPDX SBOM（`*.spdx.json`）与 `actions/attest-build-provenance@v4` 构建来源证明；
  - 升级 `.github/workflows/{e2e,release}.yml` 全部 Actions 至最新版本（`checkout@v7`、`setup-go@v7`、`setup-uv@v10.4.2`、`upload-artifact@v7`、`attest-build-provenance@v4`、`goreleaser-action@v7`），新增 `actionlint@v1.7.12`、`goreleaser check` 与每周定时 `govulncheck` 巡检；同步升级 `mise.toml`（新增 `test`/`vet`/`race`/`vuln`/`workflow-lint`/`goreleaser-check`/`goreleaser-snapshot`）。

### Changed
- **拆分模块化 E2E 测试套件**：将原先 683 行的 `test/e2e/test_cli_full_e2e.py` 拆分为 `helpers.py`、`test_envelope_and_core_e2e.py`、`test_capabilities_e2e.py`、`test_capabilities_inspect_batch_e2e.py`、`test_completion_e2e.py` 与 `test_lifecycle_e2e.py`，并在 `mise.toml`、CI、`Dockerfile` 与 `test/infra/remote_linux.py` 启用 `test/e2e` 自动发现。

### Fixed
- **修复 `capabilities inspect` 滤镜非法参数仍返回 `found=true` 且缺少跨滤镜提示的缺陷**：
  - 严格对齐真实 FFmpeg 行为：当滤镜收到其不支持的参数（如 `crop=640:480:round=down`，真实 FFmpeg 会报错 `Error applying option 'round' to filter 'crop': Option not found`）或位置参数超界时，将顶层与条目 `found` 置为 `false`（人类输出标注 `(invalid parameters)`）、发出 `OMF-W1002` 警告，并动态查询真实所属滤镜（如 `fps` 的 `round <int>` 与枚举 `down = 2 — round towards -infty`）给出可直接执行的修正建议（如 `crop=640:480,fps=15:round=down`）；
  - 同步增强误用 `,` 分隔场景（如 `-vf yadif,crop=640:480,round=down` / `-vf fps=15,round=down`）动态附带真实枚举值说明。

## [1.2.14-pre2] — 2026-12-14

`v1.2.14` 第二批预览版（Prerelease）：在不改动原有单条查询命令与已有冻结 `/v1` 契约的前提下，新增两个独立 `[experimental]` 能力子命令——复合 FFmpeg 参数/滤镜链解析（`capabilities inspect`）与全能力并发批量查询（`capabilities batch`），并引入 `github.com/mattn/go-shellwords` `v1.0.17`（2026-11-18）与 `golang.org/x/sync/singleflight` 简化维护、结合 Go 1.27 现代特性保持代码精简模块化。

### Added
- **`[experimental]` 复合 FFmpeg 参数与滤镜链解析（`capabilities inspect` / 别名 `expr`）**：
  - 新增独立子命令 `capabilities inspect <ffmpeg-expr...>` 及结构化 JSON 契约 `onemoreffmpeg.capability-inspect/v1`（标记 `experimental: true`，附 `contract.schema.json` 与 golden example）；
  - 支持免 `--` 透传单横杠 FFmpeg 参数（如 `-vf yadif`、`-vf yadif,crop=640:480,round=down`、`-vf yadif,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p -b:v 512k`）及单字符串引号安全分词（由 `github.com/mattn/go-shellwords` 解析，禁用环境变量展开与反引号执行）；
  - 滤镜链解析支持 `;` 多链、`,` 节点、`[in]`/`[out]` pad 标签、`name@instance`、`key=value` 与位置参数槽位自动归并（如 `crop` 的 `out_w`/`w` 与 `out_h`/`h`）、枚举值精确匹配（如 `fps=15:round=down` → `down = 2`），并对误将滤镜选项以 `,` 分隔（如 `yadif,crop=640:480,round=down` 或 `fps=15,round=down`）给出明确的 `:` 修正提示；
  - 组件与列表联动：自动解析 `-c:*`/`-vcodec`/`-acodec`（含 `copy` 及 `encoder=`→`decoder=` 回退）、`-f`（`format=<name>`）、`-bsf:*`（`bsf=<name>`）、`-pix_fmt`/`-hwaccel`/`-sample_fmt`/`-ch_layout`（对应列表校验）与通用参数。
- **`[experimental]` 全能力并发批量查询（`capabilities batch`）**：
  - 新增独立子命令 `capabilities batch` 及结构化 JSON 契约 `onemoreffmpeg.capability-batch/v1`（标记 `experimental: true`，附 `contract.schema.json` 与 golden example）；
  - 支持覆盖 `capabilities` 全部能力类别的批量组合：位置速写（`encoders,decoders`、`encoder=libx264,decoder=wmv3`、`[-bufsize|-crf]`、`"-vf yadif"`）、显式前缀（`list:`、`topic:`、`options:`、`common-args:`、`inspect:`、`all`）及可重复参数（`--list`、`--topic`、`--options`、`--common-args`、`--inspect`、`--all`），保留 `demuxer=mov,mp4` 名称内逗号；
  - 结合 `golang.org/x/sync/errgroup`（并发上限 `MaxParallel`）与 `golang.org/x/sync/singleflight` 并发去重执行并严格保持输出顺序；默认容忍局部失败记录在 `items[].error`，支持 `--match`、`--flags`、`--fail-fast` 与动态 Shell 自动补全。

### Fixed
- 将 `--channel`、`--list`、`--options`、`--common-args`、`--inspect` 同步登记进 `internal/cli/root.go` 的 `takesValue` 表，避免标志值误判。
- 为 `capabilities batch` 启用 `urfave/cli/v3` 的 `DisableSliceFlagSeparator`，防止 `--inspect "-vf yadif,crop=640:480"` 等含逗号滤镜链在 CLI 解析层被误拆。

## [1.2.14-pre1] — 2026-12-14

`v1.2.14` 第一批预览版（Prerelease）：新增 `update` 预览版与正式版通道支持（`--prerelease` / `--channel stable|prerelease`，严格 SemVer 2.0.0 比较），并新增 `capabilities topic` / `--help-topic` 对 `formats`（`AVFormatContext` 通用选项）与 `format=<name>` / `formats=<name>`（自动合并 `muxer=<name>` + `demuxer=<name>`）的查询支持。

### Added
- **主程序 `update` 支持预览版与正式版通道**：
  - `internal/feature/selfupdate` 新增严格 SemVer 2.0.0 解析与比较（支持 `X.Y.Z` 与 `X.Y.Z-<prerelease>`，同号正式版 > 预览版）；
  - `update` 新增 `--prerelease` 与 `--channel stable|prerelease`（别名 `pre`/`preview`）：稳定版默认仅检查正式版，预览版默认自动跟踪更新预览版或正式版（`--channel stable` 可强制切回仅查正式版）；
  - `onemoreffmpeg.update/v1` 新增向后兼容可选字段 `channel` 与 `prerelease`，同步更新 `contract.schema.json` 与 `contracts` 校验。
- **`capabilities topic` 与 `--help-topic` 支持 `formats` 与 `format=<name>` / `formats=<name>`**：
  - `topic formats`（别名 `format`）复用带缓存的 `ffmpeg -hide_banner -h full` 提取 `AVFormatContext AVOptions`，文档链接映射至 `https://ffmpeg.org/ffmpeg-formats.html#Format-Options`；
  - `topic format=<name>` / `formats=<name>` 自动合并 `muxer=<name>` 与 `demuxer=<name>` 的摘要、能力（带 `[muxer]`/`[demuxer]` 标识）、AVOptions 分组与原始输出，文档链接自动附带 `#<name>` 锚点；同步支持动态补全与 `common-args --help-topic`。

### Fixed
- 加固 `parseHelpTopic` 对首行直接以 `<Name> AVOptions:` 开头时的分组头识别。

## [1.2.13] — 2026-12-14

新增 `ffmpeg -hide_banner -formats` 能力探测（全量 19 项 / 15 类单列表）、除 `-buildconf` 外全部 FFmpeg 调用统一附加 `-hide_banner`、修复 `capabilities buildconf` 引号含空格与多 flag 同行解析 Bug，并升级 Go 依赖、Python 3.15 与 CI 工具链至最新版本。

### Added
- **新增 `formats` 能力探测（`ffmpeg -hide_banner -formats`）**：
  - 在 `internal/core/model`、`internal/feature/capabilities`、`internal/cli` 与 `internal/core/contracts` 新增 `formats` 单列表类别（快捷子命令 `capabilities formats`、别名 `format`、`capabilities list formats`、`capabilities --only formats`，并纳入全量 `capabilities` 19 项探测的 `formats[]` 与 `commands["-formats"]`）；
  - 复用 `decodeFormatFlags` 将 `D`/`E`/`d`（含 `D d <device>` 空格分隔行）展开为完整可读标签（`Demuxing supported`、`Muxing supported`、`Is a device`），文档链接映射至 `https://ffmpeg.org/ffmpeg-formats.html`。

### Changed
- **除 `-buildconf` 外，所有 FFmpeg 调用统一附加 `-hide_banner`**：
  - 统一在 `capabilities`（除 `-buildconf` 外的全部 18 个探测与 `-h [topic]` 帮助命令）、`detect`（`-version` / `-L`）、`doctor`（三件套 `-version`）与 `install`（`ffmpeg` / `ffprobe` `-version` 校验）调用中传入 `-hide_banner`；`-buildconf` 显式保持不加 `-hide_banner`；
  - 能力缓存规格升级至 `capability-commands-v9`，确保旧缓存自动失效刷新。
- **升级 Go 依赖、Python 版本与 CI 工具链至最新版本**：
  - 基于 Go `1.27.5` 升级全部 Go 模块至最新版本（`urfave/cli/v3` `v3.15.2`、`go-pretty/v6` `v6.9.6`、`mattn/go-runewidth` `v0.0.33`、`golang.org/x/sys` `v0.51.0`、`golang.org/x/text` `v0.45.0`、`golang.org/x/tools` `v0.54.0`），同步更新 `THIRD_PARTY_NOTICES.md`；
  - E2E 与 Docker / `mise.toml` / CI 环境 Python 版本升级至 `3.15`，质量门禁工具升级至 `golangci-lint@v2.16.0` 与 `govulncheck@v1.11.0`（含 `actions/setup-go` `check-latest: true`）。

### Fixed
- **修复 `capabilities buildconf` 对含空格引号参数与多 flag 同行的解析缺陷**：
  - 在 `internal/feature/capabilities/parser.go` 新增 Shell 引号感知分词 `splitBuildConfTokens` 与外层引号清理 `unquoteBuildConfValue`；
  - 修复 `--extra-libs='-lgomp -ldl'` 被 `strings.Fields` 拆成 `--extra-libs`（`'-lgomp`）与错误条目 `-ldl'` 的问题，现正确解析为单条 `--extra-libs`（值 `-lgomp -ldl`，`--raw` 保留 `    --extra-libs='-lgomp -ldl'`）；
  - 修复同行多 flag（如 `    --pkg-config=pkg-config --cross-prefix=x86_64-ffbuild-linux-gnu-`）在 `--raw` 输出中整行重复出现两次的问题，每个条目现各自持有独立干净的原始行。
- **修复自定义目录模式 URL 拼接安全告警（`gosec G125`）**：在 `internal/feature/provider/directory.go` 中对 `base.JoinPath` 的路径段统一执行 `url.PathEscape`。

## [1.2.12] — 2026-12-13

完善 `uninstall --installation-id`（双 ID 识别、`--purge` 彻底删除、非 `current` 环境保护与动态补全）并新增 `upgrade` FFmpeg 自更新命令（默认删旧、`--save-old` 保留上一版本）。

### Added
- **新增 `upgrade` 命令（受管 FFmpeg 自更新，默认直接执行）**：
  - 新增 `internal/app/upgrade.go`、`internal/cli/upgrade.go` 与冻结 JSON 契约 `onemoreffmpeg.upgrade/v1`（配套 `contract.schema.json` 与 `docs/reference/schemas/examples/upgrade.example.json`）；
  - 直接运行 `one-more-ffmpeg upgrade` 自动继承当前受管安装的 `provider` / `variant` / `linkage` / `target`（也可通过显式参数覆盖；新安装的 `install.json` 同步持久化 `variant`/`linkage`/`target` 字段），严格按“下载校验新归档 → 解压验证新三件套 → 原子切换 `current` 与刷新环境 → 最后彻底删除上一版本目录并清理 `<data-root>/apps` 下空父目录”顺序执行；任一步失败时原有 FFmpeg 与 `current` 指针完好无损；
  - 新增 `--save-old`：切换至新版本后完整保留上一版本目录（可继续由 `detect` 发现并随时通过 `uninstall --installation-id` 卸载）；
  - 支持 `--dry-run` / `--check` 只读预览与检查、同资产 SHA-256 幂等提示 `already up to date`、`--force` 强制重装以及离线 `--release` / `--artifact` 升级。
- **完善 `uninstall` / `one-key-uninstall-ffmpeg`**：
  - 新增 `--purge` 参数：允许跳过 quarantine 隔离区直接彻底删除安装目录释放空间（`model.UninstallData` 新增可选 `installation_id` 与 `purged` 字段；`journal rollback` 对已 purge 记录返回明确 `OMF-E6005` 拒绝提示）；
  - 为 `uninstall --installation-id`、`one-key-uninstall-ffmpeg --installation-id` 与 `upgrade --installation-id` 注册动态 Shell 补全（自动列出受管安装 ID 与来源/当前标记），并清理卸载后的 `<data-root>/apps` 空父目录。

### Fixed
- **修复 `uninstall --installation-id` 无法识别 `detect` 输出 ID 的缺陷**：
  - `install.json` 中的 `installation_id` 与 `detect` 基于路径+二进制哈希生成的指纹 ID 计算规则不同，导致直接复制 `detect` 报告的 `inst-...` 传入 `uninstall --installation-id` 时误报 `OMF-E1002`；
  - 新增 `internal/app/managed.go` 与 `detect.InstallationIDFor`，使 `uninstall --installation-id` 与 `one-key-uninstall-ffmpeg --installation-id` 同时识别 `detect` ID 与 `install.json` ID（反向同步修复 `validate` / `capabilities --installation-id` 兼容 `install.json` ID）；若传入的是受管目录外的外部 FFmpeg ID，明确返回 `OMF-E6007` 拒绝卸载，未命中时返回 `OMF-E1002` 并附受管候选列表。
- **修复卸载非 `current` 旧版本时误清理激活环境的问题**：
  - 当卸载的并非当前激活的 `current` 版本且另一激活 `current` 仍有效时，`uninstall --unset-env` 与 `one-key-uninstall-ffmpeg` 自动跳过环境清理并给出明确提示，保护现有可用 PATH/shim。
- **修复 `completion` 在 Windows 下对 POSIX 绝对路径（如 `/opt/bin/...`）测试误判的问题**。

## [1.2.11] — 2026-12-10

新增 `capabilities common-args [-args1|-args2]` 多参数列表查询及 `update` 更新日志引导链接，并保持 `-vf yadif` 等复合滤镜值拒绝不变。

### Added
- **`capabilities common-args [-args1|-args2]` 多参数查询**：
  - 在 `internal/feature/capabilities/common_args.go` 新增 `ParseCommonArgQueries` 与 `collectMultiCommonArgs`，支持传入方括号与 `|` 分隔的多参数列表（如 `[-bufsize|-crf]`、`[-c:v|-b:v|-ac]`）并兼容 `--help-topic "common-args=[-bufsize|-crf]"`；
  - 复用单次 `-h long` / `-h full`（带缓存）读取并按查询参数顺序归集结果，保持滤镜无 `-` 局部参数屏蔽，JSON 输出复用 `onemoreffmpeg.capability-help/v1` 并附带可选 `queries[]` 字段；
  - `-vf yadif`、`[-vf yadif|-crf]`、`[]`、`[bufsize|-crf]` 等复合表达式或非法格式继续返回 `OMF-E7001`（或 topic 入口 `OMF-E2005`）。
- **`update` 更新日志与发布页引导链接**：
  - 在 `internal/feature/selfupdate/selfupdate.go` 新增 `ChangelogURL()` / `ReleasesURL()`，在 `model.UpdateData` 增加可选 `changelog_url` 字段；`update --help`、检查更新（发现新版 / 已是最新）及 `--recover` 输出中直接提供 `changelog` 与 `release notes` 链接引导用户查看更新日志。
- **测试覆盖**：扩展 `common_args_test.go`、`capabilities_common_args_test.go`、`selfupdate_test.go`、`common_args.txtar`、`test_cli_full_e2e.py` 与 `test_update_e2e.py`。

## [1.2.10] — 2026-12-10

新增 5 类 Shell 动态自动补全（`bash` / `zsh` / `fish` / `pwsh` / `powershell`，显式拒绝 `cmd` 等其他 Shell）与当前 Shell 自动检测一键安装能力。

### Added
- **5 类 Shell 动态自动补全与自动检测一键安装（`completion`）**：
  - 新增 `internal/feature/completion/`（跨平台父进程树 + 环境变量 Shell 检测、严格 5-Shell 白名单、动态 `--generate-shell-completion` 脚本渲染与幂等一键安装/卸载）及 `internal/cli/completion.go`；
  - 仅支持 `bash`、`zsh`、`fish`、`pwsh`（PowerShell 7+）与 `powershell`（Windows PowerShell 5.1）；传入或检测到 `cmd`、`nu`/`nushell`、`elvish`、`sh` 等时返回 `OMF-E7005` 明确拒绝（`cmd is not supported`）；
  - 在 `internal/cli/root.go` 启用 `urfave/cli/v3` 动态补全（`EnableShellCompletion: true`），修复内置 PowerShell 模板缺少 `$commandAst` 子命令支持及 `bash` 含 `-` 函数名兼容性问题，并为 `capabilities list`/`options`/`topic`/`common-args` 及 `completion` 注册动态候选 `ShellComplete`（兼容带冒号参数如 `-b:v` / `-c:v`）；
  - 新增 `completion install [--shell <shell>] [--path <file>] [--dry-run]`（自动识别当前终端 Shell 并写入 `~/.bashrc`、`~/.zshrc`、`~/.config/fish/completions/one-more-ffmpeg.fish` 或对应 PowerShell 5/7 `$PROFILE`，默认立即生效且幂等）、`completion detect` 与 `completion uninstall`，`one-install` 安装完成后同步提示一键补全命令；
  - **测试覆盖**：新增 `internal/feature/completion/completion_test.go`、`internal/cli/completion_test.go`、`cmd/one-more-ffmpeg/testdata/completion.txtar` 与 `test/e2e/test_cli_full_e2e.py`（`test_shell_completion_dynamic_and_install`）。

## [1.2.9] — 2026-12-10

新增 `capabilities common-args` 常用 FFmpeg 参数精准查询（免 `--` 带 `-` 直传、严格单参数、支持 `--help-topic`）并同步全套单元测试与 E2E 覆盖版本。

### Added
- **`capabilities common-args <-arg>` 单参数智能查询与 `--help-topic` 集成**：
  - 新增 `internal/feature/capabilities/common_args.go`（`ParseCommonArgQuery`、`CollectCommonArg`、`DocsURLForCommonArg`）及 `capabilities common-args` 子命令（`internal/cli/capabilities.go`、`internal/cli/root.go`），支持直接以带 `-` 形式查询单个常用 FFmpeg CLI 参数或 AVOption（如 `-bufsize`、`-crf`、`-c:v`、`-c`、`-b:v`、`-ac`、`-vf`、`-probesize`、`-flags`、`-preset`）；
  - **严格单参数与前导 `-` 约束**：缺省参数、遗漏前导 `-`（如 `bufsize`）或传入多段/带空格表达式（如 `-vf yadif`，暂不解析滤镜值）时返回 `OMF-E7001` 明确提示；
  - **多源分级检索与去噪**：优先检索 `-h long`，对 `-bufsize`/`-crf`/`-preset`/`-probesize` 及桥接选项 `-b:v`/`-profile`/`-g` 自动从缓存的 `-h full` 补充 `AVCodecContext`/`AVFormatContext`/编码器 `AVOptions`，并过滤非 `filter=<name>` 作用域下的无 `-` 滤镜局部参数避免污染（`bandpass b`、`avectorscope ac`）；
  - **流限定符与别名解析**：自动拆解 `:<stream_spec>`（如 `:v`、`a:0`）及常见别名（`-vcodec`↔`-c:v`、`-vf`↔`-filter:v`、`-vb`↔`-b:v` 等），映射至精准 `ffmpeg.org` 文档页与锚点；
  - **双向打通 `--help-topic`**：支持 `capabilities common-args -crf --help-topic encoder=libx264` 与 `capabilities --help-topic common-args=-bufsize`（裸 `common-args` 未带 `=-<arg>` 时返回 `OMF-E2005` 提示）；JSON 输出沿用冻结的 `onemoreffmpeg.capability-help/v1` 契约，在 `model.CapabilityHelpData` 新增向后兼容 `omitempty` 字段（`query`、`normalized_arg`、`stream_specifier`、`stream_target`、`aliases`）；
  - **测试覆盖**：新增 `common_args_test.go`、`capabilities_common_args_test.go`、`cmd/one-more-ffmpeg/testdata/common_args.txtar` 与 `test/e2e/test_cli_full_e2e.py` E2E 用例（同步增强 `test/e2e/conftest.py` fake FFmpeg 模拟）。

## [1.2.8] — 2026-12-10

`capabilities` 原生带列头三类列表（`pix-fmts` / `sample-fmts` / `layouts`）默认直接输出完整解释表格（无需 `--raw`），`--raw` 保留原始表输出版本。

### Changed
- **默认人类输出即展示完整解释表格，无需 `--raw`**：
  - 新增 `internal/feature/capabilities/native_table.go`（`FormatNativeTableExplained`），为带真实列头的三类列表（`pixel_formats`/`pix-fmts`、`sample_formats`/`sample-fmts`、`channel_layouts`/`layouts`）在默认（不加 `--raw`）人类模式下直接输出完整表格（含图例、对齐列头、分隔线与解释后的数据行）：
    - `pix-fmts`：保留五项图例并对齐输出 `NAME / NB_COMPONENTS / BITS_PER_PIXEL / BIT_DEPTHS / FLAGS`（`FLAGS` 使用完整可读标签而非单字母）；
    - `sample-fmts`：提供 planar/interleaved 图例并对齐输出 `NAME / DEPTH / DESCRIPTION`（解释位深、有/无符号/浮点及 planar/interleaved 布局）；
    - `layouts`：默认展示 `Individual channels` 与 `Standard channel layouts`，对齐输出 `NAME / DECOMPOSITION / DESCRIPTION`（自动基于 FFmpeg 声道定义展开如 `2 ch (front left + front right)`）。
  - 传入 `--raw` 时切换输出 FFmpeg 原生未展开的原始表格；两种模式均支持 `--match`/`--flags` 过滤保留图例与表头，支持 `list-v2:` 缓存命中完整渲染，JSON v1 契约完全保持不变。

## [1.2.7] — 2026-12-09

`capabilities --raw` 原生完整表格展示完善（含过滤保留列头与缓存持久化）及 Windows 受限沙盒 NTFS junction 遍历回退修复版本。

### Added
- **`capabilities --raw` 原生完整表格输出（含过滤与缓存支持）**：
  - 针对 FFmpeg 原生输出自带列头的三类列表（`pixel_formats`/`pix-fmts`、`sample_formats`/`sample-fmts`、`channel_layouts`/`layouts`），在 `--raw` 人类输出模式下直接展示完整 FFmpeg 原生表格（含图例、列头、分隔线与列对齐数据行），并自动剥离可能泄漏至 stdout 的版本横幅；
  - `CapabilityListData` 新增非导出内部字段 `rawStdout`（配 `NativeRaw()` / `SetNativeRaw()`，`StripRaw()` 自动清除），`CollectList` 改用 `cachedListData` 包装与 `list-v2:` 缓存键（能力缓存规格升至 `capability-commands-v8`），确保缓存命中后 `--raw` 依然能展示完整表头，且默认输出（完整可读标志）与冻结 JSON v1 契约完全不变。

### Fixed
- **`--raw` 原生表格与 `--match`/`--flags` 组合过滤修复**：修复对 `pix-fmts`、`sample-fmts`、`layouts` 同时传入 `--raw` 与 `--match`/`--flags` 时忽略过滤条件输出全量未过滤表格的缺陷；现保留原生图例与列头，仅输出过滤命中的原始列对齐数据行，并在 `readListCache` 中校验原生表输出非空、在 `CollectList` 统一执行 `Normalize()`。
- **Windows 受限沙盒 `ERROR_UNTRUSTED_MOUNT_POINT` 修复（同时解决 `platform` 与 `doctor` 沙盒失败）**：
  - 在 `internal/infra/platform/link_windows.go` 的 `createJunction` 中关闭句柄后立即执行 `os.Stat` 遍历校验：当受限令牌沙盒允许写入 `FSCTL_SET_REPARSE_POINT` 但 NTFS 以 `ERROR_UNTRUSTED_MOUNT_POINT` 拒绝遍历该挂载点时，立即清理该不可用 junction，使 `CreateLink` 正常回退至 `os.Symlink`（开发者模式）或 `install` 的 `current.pointer`，并在无链接权限沙盒下优雅跳过链接测试；
  - 在 `internal/feature/doctor/doctor.go` 的 `checkTrio` 中增加 `current` 链接可遍历性显式检查与清晰诊断信息。

## [1.2.6] — 2026-12-09

按需日志展示 FFmpeg 命令行、`parseHelpTopic` 缩进枚举/标志可选值与滤镜 AVOptions 解析、官方文档锚点与常用参数查询解析版本。

### Added
- **枚举/位掩码可选值解析（`values`）与滤镜无 `-` AVOptions 修复**：
  - 在 `internal/core/model` 新增 `HelpOptionValue` 结构体，并为 `HelpOption` 增加可选字段 `section` 与 `values`（`omitempty`，完全兼容冻结的 `onemoreffmpeg.capability-help/v1` 契约）；
  - 升级 `parseHelpTopic`：完整解析缩进的 `<int>` 数值枚举（名称、数值、完整可读标志、说明，如 `libopenh264` 的 `-profile` / `-coder` / `-rc_mode`）与 `<flags>` 位掩码常量（如 `mp4` 的 `-movflags faststart`），同时修复滤镜 AVOptions（如 `filter=scale` 无前导 `-` 的选项与枚举值）无法解析的问题；人类模式缩进展示，JSON 模式输出于可选 `values` 字段。
- **FFmpeg 官方文档链接自动附带锚点**：
  - `DocsURLForTopic` 为 `encoder=<name>`、`decoder=<name>`、`filter=<name>`、`muxer=<name>`、`demuxer=<name>`、`bsf=<name>`、`protocol=<name>` 自动附加 `#<name>` 锚点（例如 `https://ffmpeg.org/ffmpeg-codecs.html#libopenh264`、`https://ffmpeg.org/ffmpeg-filters.html#scale`）；`basic`/`common`/`long` 指向 `https://ffmpeg.org/ffmpeg-all.html#Options`，`full` 指向 `https://ffmpeg.org/ffmpeg-all.html`。
- **FFmpeg 常用参数查询与解析**：
  - `ValidateHelpTopic` / `NormalizeHelpTopic` 新增 `basic`（别名 `common`，调用 `ffmpeg -h`）支持，并与 `long`（`ffmpeg -h long`）、`full`（`ffmpeg -h full`）共用结构化分区选项解析（`Global options`、`Per-file options`、`Per-stream options`、`Video options`、`Audio options`、`Subtitle options`、`AVCodecContext AVOptions` 等）；
  - 新增 `capabilities options [basic|long|full]`（别名 `common`，默认 `long`）子命令，并为 `capabilities options`、`capabilities topic` 与 `capabilities --help-topic` 增加 `--match <子串>` 过滤（匹配分区、名称、类型、标志、说明及枚举值，JSON 附可选 `match`/`total_options`）；能力缓存规格升至 `capability-commands-v7`。

### Changed
- **FFmpeg 命令行改为默认隐藏、开启日志时展示**：
  - 移除默认人类模式 stderr `running:` 回显及能力输出中的默认 `command:` 行，保持终端输出简洁；
  - 开启日志（`--log-level info|debug|trace` 或 `config.toml` 配置 `log.level = "debug"|"trace"`，且未启用 `--quiet`）时，通过结构化日志在 stderr 输出所执行的 `ffmpeg`/`ffprobe`/`ffplay` 完整可复现命令（含能力缓存命中时的 `exec ffmpeg (cached)`）；JSON 模式下可选 `command_line` 字段仍保持输出且默认不污染 stderr。

## [1.2.5] — 2026-12-09

调用 FFmpeg 可复现命令透明展示、全量代码审查缺陷修复与全套文档对齐版本。

### Added
- **调用 FFmpeg 时展示可复现命令**：
  - 在 `internal/infra/ffexec` 新增 `CommandReporter`、`WithCommandReporter` 与跨平台命令格式化 `FormatCommand`（POSIX 单引号转义与 Windows `CommandLineToArgvW` 兼容双引号转义）；
  - 人类非 `--quiet` 模式下，每次实际调用 `ffmpeg`/`ffprobe`/`ffplay` 前会在 stderr 线程安全地打印 `running: <完整命令>`，方便用户直接复制复现；`--json` 与 `--quiet` 下静默不污染 stderr，`--log-level debug|trace` 下同步写入结构化调试日志；
  - `capabilities` 全量/单列表/单 topic 人类输出附带 `command: <完整命令>` 行（缓存命中同样展示并按当前路径刷新）；JSON 输出新增可选字段 `command_line`（`CapabilityListData`、`CapabilityHelpData`、`CapabilityCommand`），能力缓存规格升至 `capability-commands-v6`。

### Fixed
- **受管目录 3 级路径发现**：修复 `detect` 的 `managedDirs()` 仅扫描 2 级目录（`apps/<provider>/<tag>`）而漏掉实际安装目录 `apps/<provider>/<tag>/<short-sha>/bin` 的 Bug。
- **代理环境变量与 `NO_PROXY` 端口修复**：修复 `networkConfigFor` 中 `ONE_MORE_FFMPEG_PROXY` 无法覆盖 `config.toml` `[network].proxy` 的优先级缺陷；修复 `bypassNoProxy` 在默认端口（80/443）省略时被带显式非默认端口（如 `example.com:8443`）的 `NO_PROXY` 误命中的 Bug。
- **`ca_path` 私密 CA 全链路透传**：新增 `netpolicy.ApplyCAPath` / `NewTransportWithCA` / `NewHTTPClientWithCA`，将 `config.toml` `[network].ca_path` 透传至 `resolve`、`download`、`install`、`one-key-install-ffmpeg` 与 `update` 全链路；`urlpolicy` 不可读 CA 文件改为返回规范错误码 `OMF-E7007`。
- **自更新可靠性修复**：修复 `update --apply` 复用 30 秒整包请求超时导致慢网速下大二进制下载中断的问题（改为仅连接阶段超时）；修复镜像回退时 `selfupdate` 进度条资源未关闭重置的缺陷；默认无参数 `update` 恢复严格只读（仅 `--apply`/`--recover` 清理 `.old` 备份）。
- **Provider / CLI / 缓存 / 测试稳定性修复**：保留 `"official"` provider ID 防止 `provider add --id official` 遮蔽内置官方源；`--quiet` 同步抑制 `download`/`install`/`one-install`/`update` 进度条；同步 `capabilities list` / `<kind>` 的 `--flags` 帮助文案；`readListCache` 补齐 `installation_id` 校验与 `cacheWarnings` 合并；放宽 Windows 负载下 `TestRunnerGrandchildPipeDoesNotHang` 的耗时上限避免偶发误报。
- **全套文档与内置 Detail Usage 对齐**：更新 `internal/cli/usage.go`（`--in-detail-usage`）、`README.md`、`docs/README.md`、`docs/guides/*`、`docs/reference/*`（含 man 页、`contract.schema.json` 与 golden 示例）、`config.example.toml`、`SECURITY.md` 与 `examples/external-caller/README.md` 至 `v1.2.5`。

## [1.2.4] — 2026-12-08

能力探测标志全面可读化、FFmpeg 官方文档指引、HTTP/SOCKS5 代理与 `gh-proxy` 加速回退、Linux `.tar.xz` 大字典修复与一键命令转正版本。

### Added
- **完整可读能力标志**：将 `encoders`/`decoders`/`codecs`/`filters`/`muxers`/`demuxers`/`devices`/`pixel_formats`/`protocols` 与 `help` 选项（AVOptions）的单字母标志全部解析为完整可读标签（并解码滤镜流拓扑 `V->V`/`|->A` 等）；`--flags` 支持不区分大小写的可读关键词过滤并兼容简写代码；能力缓存规格升至 `capability-commands-v5`。
- **FFmpeg 官方文档页指引**：参照 `https://ffmpeg.org/documentation.html`，为所有 `capabilities` 列表、`all` 与 `topic`/`--help-topic` 输出（含人类输出与可选 JSON `docs_url` 字段）附带对应官方文档页链接。
- **HTTP/HTTPS/SOCKS5 代理与 `gh-proxy` 加速下载**：新增全局 `--proxy`、`--github-mirror` 参数、`ONE_MORE_FFMPEG_PROXY` / `ONE_MORE_FFMPEG_GITHUB_MIRROR` 环境变量与 `config.toml` `[network].proxy` / `github_mirror` 配置；支持 `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`（含 `*.domain` 与 CIDR）及 `gh-proxy.com` / `gh-proxy.org` 自动回退加速（仅公开下载链接，不传 API Token，全程强制 SHA-256 校验）。
- **一键命令正式转正与增强**：`one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` 移除实验状态，新增别名 `one-install` / `one-key-install` 与 `one-uninstall` / `one-key-uninstall`，补齐 `--emit-trio-lock` 与 `--installation-id`。

### Fixed
- 修复 Linux `.tar.xz` 官方构建（256 MiB LZMA2 字典）超过 `ulikunitz/xz` 默认 128 MiB 上限导致 `OMF-E5001: archive is corrupt` 的 Bug（`DictCap` 提升至 `512 MiB`）。
- 修复 `ffmpeg -demuxers` 中设备解封装器标志带空格（`D d kmsgrab`）被误解析为名称 `"d"` 的 Bug。
- 修复 Linux 上 `detect` 将 `~/.local/bin/ffmpeg` 受管 POSIX shim 与底层 `<data-root>/apps/.../bin` 识别为两个独立安装的问题。
- 补全 `contract.schema.json` 的 `capabilityHelp` 与扩展能力列表字段，同步更新全部文档并清理历史已废弃文档。

## [1.2.3] — 2026-12-08

能力探测体系全面升级、默认精简可读输出、自动多版本选择与多 Shell 环境变量集成版本。

### Added
- **全局 `--raw` 开关**：默认省略 FFmpeg 原始输出（`raw` 字段），仅在指定 `--raw` 时包含；缓存仍保存完整数据，无 `--raw` 与 `--raw` 可无缝共享缓存。
- **完善 `capabilities` 及子命令与 18 项探测**：
  - 新增 5 项 FFmpeg 能力探测与专用解析器：`-hwaccels`、`-protocols`（含 `I`/`O`/`IO` 标记）、`-bsfs`、`-codecs`、`-buildconf`（全量增至 18 项）；
  - 新增子命令：`capabilities all`、`capabilities list <kind>`、`capabilities topic <topic>` 及 14 个快捷子命令（`encoders`/`decoders`/`codecs`/`filters`/`hwaccels`/`protocols`/`bsfs`/`muxers`/`demuxers`/`devices`/`pix-fmts`/`layouts`/`sample-fmts`/`buildconf`），支持 `--match` 与 `--flags` 过滤；
  - 新增 schema `onemoreffmpeg.capability-help/v1`（共 18 个 `/v1` schema），`ValidateHelpTopic` 扩展支持 `long`、`bsf=<name>`、`protocol=<name>`。
- **FFmpeg 自动发现与多版本选择 / CI & Agent 指引**：
  - `detect` 自动纳入受管安装目录（`<data-root>/current` 与 `<data-root>/apps/*/*`）并经 `platform.ResolveLink` 正确去重 NTFS junction；
  - `capabilities` 与 `validate` 支持省略目标参数自动查找及 `--ffmpeg <exe>` 参数；检测到多个 FFmpeg 时，交互式 TTY 提示编号选择，非交互场景（`--json` / CI / 管道 / Agent）不阻塞，直接返回含完整候选清单、`hint` 与可执行示例命令的结构化错误与人类提示。
- **安装时自动写入 `one-more-ffmpeg` 与 `ffmpeg` 目录至多 Shell 环境变量**：
  - `install --apply`（以及 `one-key-install-ffmpeg`、`env set --apply`）一并将 `ffmpeg`（`<data-root>/current/bin`）与当前 `one-more-ffmpeg` 所在目录加入环境变量（提供 `--no-env` 跳过，`--system` 强制要求 Administrator/root 权限否则返回 `OMF-E6003`）；
  - **Windows**：写入用户/系统 `PATH`，并在带版本后缀的 release 二进制旁生成受管 `one-more-ffmpeg.cmd` 包装脚本，使 `cmd`、`Windows PowerShell 5`、`PowerShell 7` 均可直接运行 `one-more-ffmpeg` 与 `ffmpeg`；
  - **Linux / POSIX**：生成 `ffmpeg`/`ffprobe`/`ffplay`/`one-more-ffmpeg` 受管 shims，并自动维护 `~/.profile`、`~/.bashrc`、`~/.zshrc` 与 `~/.config/fish/conf.d/onemoreffmpeg.fish`（系统级 `/etc/profile.d/onemoreffmpeg.sh`、`/etc/fish/conf.d/onemoreffmpeg.fish`、`/etc/zsh/zshenv`），覆盖 `bash`、`zsh`、`fish`，全部纳入 journal 支持完整 `unset` 与原子回滚。

### Changed
- 全命令默认输出精简的人类可读文本（增强 `detect`、`validate`、`capabilities`、`journal list` 的可读展示），仅指定 `--json` 时输出 JSON。

### Fixed
- 修复 `capabilities --installation-id <id> --help-topic encoder=libx264 --json` 实际运行并输出全量能力探测的 Bug：显式指定 `--help-topic`（或 `capabilities topic`）时仅执行 `ffmpeg -h <topic>` 单条命令并输出结构化 `capability-help/v1` 结果。

## [1.2.2] — 2026-12-07

全量代码审查安全与可靠性修复版本，集成 `vbauerster/mpb/v8` 进度条并完善 `uninstall` 易用性。

### Added
- 引入 `github.com/vbauerster/mpb/v8`（`v8.17.0`）并在 `internal/infra/output` 中实现基于 `mpb` 的 TTY 动画进度条与确定大小/未知大小下载进度渲染，配合 `mpb.WithAutoRefresh()`、互斥终态保护与 `sync.Once` 收尾刷新；明确暂缓引入 `bytedance/sonic`（继续使用 Go 1.27 标准库 `encoding/json/v2`）。
- 完善 `uninstall` 易用性：新增 `--current`、`--installation-id`（基于 `os.OpenRoot` 安全扫描与多匹配歧义报错）、`--unset-env` 参数，并支持在省略定位参数时自动选择激活的 `current` 或 `<data-root>/apps` 下唯一受管安装。
- 扩充 `cmd/one-more-ffmpeg/testdata/onekey.txtar`、`internal/cli/onekey_test.go`、`internal/app/app_test.go`、`install_test.go`、安全回归测试与全套项目文档。

### Fixed
- **Windows 注册表与 Junction 关键修复**：修复 `registryEnvStore.Set` 仅以 `SET_VALUE` 打开注册表键导致 `REG_EXPAND_SZ` 类型 `PATH` 被静默改写为 `REG_SZ` 的严重缺陷；修复 Windows NTFS Junction `PrintNameOffset` 偏移 2 字节缺陷与扩展路径/相对路径处理，新增 `platform.ResolveLink` 并在 `NoSymlinkComponents`/`install` 中兼容 Go 1.23+ NTFS Junction。
- **安装、解压、下载与自更新关键修复**：
  - 修复 `install.Run` 私有归档命名仅使用 `filepath.Ext` 导致 `.tar.xz`/`.tar.gz`/`.tar.zst` 安装必败的问题；隔离 `extract` 与 `stage` 目录；移除重复回滚块避免误删已恢复旧版；修复同 SHA-256 复用 journal 契约、`--force` 覆盖重装、`--no-current` 回滚、文件读写权限与 `os.ReadDir` 替代 `filepath.Glob`；
  - 修复 Windows `update --apply` 备份清理与进度条串行冲突、崩溃恢复状态防覆盖（写前日志 `backup_created`）、回滚后残留清理、只读 `--check` 避免创建 `.update.lock`、最高 SemVer 选择与 `retryTransport` 取消响应；
  - 修复 `archive` zip 声明大小限制/符号链接先于 `IsDir`/只读权限/DOS 保留名空格；修复 `download` `artifact.json` 冲突、`failProgress` 取消判定、连接复用与 `.owner-*` 清理。
- **环境、发现、能力、诊断与 Journal 关键修复**：
  - 修复 `env/shell.go` `validManagedShimBody` 命令注入绕过漏洞与 `env` 回滚备份/scope 边界检查；修复 POSIX `env.Status`/`doctor` 的 `path_contains_current` 判定、shell RC 块边界解析与保留权限、Windows `PATH` 分号/引号处理；
  - 修复 `journal.Write` 改用 `fsatomic` 原子写（避免原地截断与并发读写冲突）并校验 `Schema`/`ID`、保留 `CreatedAt`；
  - 修复 `cache.Store` 内存层 TTL 生效与 `Prune()` 加锁读取；修复 `detect` 稳定指纹与根排序/提权校验；修复 `capabilities` nil ctx panic、部分命令失败不污染缓存、W1003 不写入重建缓存与解析器补充；
  - 修复 `provider`（`official`、`urlpolicy`、`directory`、`github`、`naming`、`custom`）URL/重定向/TLS 代理策略与错误码映射；修复 `app`/`cli` 锁内重读 `journal rollback`、`one-key-*` 预授权与部分失败回滚、`--json h`/`--help=true` 拦截、`mise.toml` 失效 fuzz 路径等。

## [1.2.1] — 2026-12-07

Bug 修复与实验性一键安装/卸载命令。

### Fixed
- 修复 `official.Request.Normalize()` 未在 `Target` 为空时按宿主平台（`windows/amd64` -> `win64`、`linux/amd64` -> `linux64`）设置默认值导致直接运行 `resolve` 报 `OMF-E3003` 的问题。
- 在 `official.Resolver.Resolve()` 中校验并透传 `--allow-nonfree` 与 `OMF-W1006` 警告。

### Added
- 新增实验性命令 `one-key-install-ffmpeg`（一键 resolve/download/install/env）与 `one-key-uninstall-ffmpeg`（自动识别当前或唯一受管安装并完成 env 清理 + 隔离卸载），均默认直接应用且提供 `--dry-run` 与 `--no-env` 等选项。
- 补充 `internal/app/onekey_test.go`、`internal/cli/onekey_test.go`、`official_test.go` 回归测试及两项命令 golden 示例。

## [1.2.0] — 2026-12-07

架构模块化重整、安全硬化与 Go 1.20–1.27 全量现代化的正式版本，CLI 外部契约（18 命令 / 17 `/v1` schema / 退出码 / `<data-root>` 布局）保持完全兼容。

### Added
- `internal/app` 跨模块写事务层（`install` / `uninstall` / `env` / `journal`），作为生产路径中唯一的 `lock.DataRoot` 持有者。
- `internal/infra/netpolicy`（Strict HTTPS vs Custom HTTP/HTTPS 策略、redirect 目标预检、全链防降级与回调后校验）与 `internal/infra/fsatomic`。

### Changed
- 重组源码为 `internal/{core,infra,app,feature,cli,testutil}` 分层结构（35 个 package），CLI 内部直接依赖由 22 降至 19；消除 `platform -> model`、`contracts -> capabilities` 与 `download/selfupdate -> output` 逆向依赖。
- 将 `cache.Store`（`otter/v2`）真实接入 `capabilities` 缓存路径；升级 `go-pretty/v6 v6.9.5`、`klauspost/compress v1.20.5`、`tidwall/pretty v1.3.1`、`ulikunitz/xz v0.5.18`。
- 使用 Go 1.20–1.27 特性与标准库全量重写：`errors.AsType`、Go 1.26 `new(expr)`、`os.OpenRoot` / `*os.Root` 解压沙箱、`slices`/`maps`/`cmp.Or`、`strings.SplitSeq`/`Cut`/`CutPrefix`/`CutSuffix`、`sync.OnceFunc`、`errors.Join` 与测试集 `t.Context()`。
- 同步更新架构文档、man 页、reference 与 `.golangci.yml` 路径映射。

### Fixed
- 修复 Windows 8.3 短/长路径单测断言，并在 `cmd/one-more-ffmpeg` `script_test.go` 中按工作目录隔离 `GOCOVERDIR`。
- 修复 `netpolicy` 重定向检查顺序与回调绕过风险；为 `selfupdate` 增加 `.update.lock` 互斥锁、`crypto/rand` 临时文件名与 `OMF-E*` 错误包装。
- 修正 `PROVIDER_RESOLVER.md`、`README.md`、`MIGRATION.md`、`CLI_SCHEMA.md` 与示例 JSON 中的过时描述。

### Removed
- 删除 dead code `internal/deps`、冗余 `cache/fileio.go`，以及未使用的 `selfupdate.Options.Now`、`platform.LinkKind` 与 `github.LatestRelease`/`ReleaseByTag`。

## [1.1.2] — 2026-11-21

首个包含自定义 URL 目录模式的稳定版本。

### Fixed
- `--release-line` 保留大小写（`YYYYMMDDTHHMMSSZ` 时间戳快照可正确解析）。
- official provider `Rules` 逐字段覆盖生效；`SnapshotLine` 从规则读取；`StableLinePattern` 安全编译；digest 严格 hex 校验。
- GitHub Enterprise API base 不再二次追加 `/api/v3`。
- directory 模式 nonfree 需 `--allow-nonfree` 并输出 `W1006`。

### Changed
- 全量文档更新到 v1.1.2；HOWTO 清除已删除的 `--channel stable`/`release list` 等过时命令。

## [1.1.2-pre4] — 2026-11-20

新功能：自定义 URL 目录模式（静态文件托管，不锁死版本）。

### Added
- `internal/customurl`：`naming`（7 字段文件名解析/生成/枚举校验）、`checksum`（checksum.sha256 推导+严格解析）、`latest`（纯文本 latest.txt）、`urlpolicy`（TLS≥1.2、可选 CA、重定向链防降级）。
- `provider add --mode directory --name <软件名>`：URL 指向目录（无需文件名），resolve 时读 latest.txt / `--release-line`，按命名规则生成资产名与同目录 checksum.sha256。
- 三款服务器官方最小配置与来源说明：`docs/deployment/`（httpd 2.4.71 / nginx 1.30.7 / Caddy 2.11.9，均官方最新版实测）。
- 规范文档：[`CUSTOM_URL_SPEC.md`](../reference/CUSTOM_URL_SPEC.md)。

### Changed
- 契约放宽：`release` 允许单独 `checksums_url`（checksum.sha256 不做自身校验）。
- config 新增 `[network] ca_path`（可选私有 CA）。
- 明确不支持 7z（Go 标准库无原生支持、无稳定依赖）、不做 SSRF 过滤。

## [1.1.2-pre3] — 2026-11-21

新功能：默认 FFmpeg-Builds 官方 latest 快照 provider。

### Added
- **official provider（默认）**：`resolve` 不带 `--provider` 时查询 FFmpeg-Builds/FFmpeg-Builds 的 `latest` release，按可配置命名规则选资产。默认 `master` 快照 / `gpl` / `static` / x86_64（win64、linux64）。
- 命名规则数据驱动：集中在 `internal/provider/official` 的 `Rules` 结构（Owner/Repo/Tag/AssetTemplate/TargetDir/Extensions/SnapshotLine/StableLinePattern），上游改名只需改数据不改逻辑。
- 系统要求提示：resolve 结果给出上游 README 链接（不解析 README 内容，避免上游改版导致解析失败）。
- `provider list` 显示内置 official + 自定义 provider。

### Changed
- 稳定版（`n*`）明确拒绝（`OMF-E3004`），待其命名规则确定后再支持；非 x86_64 架构拒绝（`OMF-E3003`）。
- 自定义 URL provider 保留为可选补充（支持 http/https）。

## [1.1.2-pre2] — 2026-11-20

预发布版本：第二轮细致排查后修复更深层 bug，并补文档/CI 一致性。

### Fixed
- **自更新崩溃恢复**：`Recover()` 此前是死代码（CLI 无入口），且把 `replaced`（新二进制已就位）误判为需回滚；现接线 `update --recover`，并修正状态机（`replaced` 提交新版本、`backup_created` 才回滚）。错误消息指向恢复命令。
- **panic**：`fetchURL` 在检查 `url.Parse` 错误前解引用 `parsed`，畸形 URL（控制字符/坏转义）会 panic；现先判错。
- **TOCTOU**：下载缓存版本目录新增符号链接防护（此前 archive/install/journal 有、download 缺）。
- **重试配置**：`[network] max_attempts` 通过 retry transport 真正作用于 go-github 自更新查询（此前死配置）。
- **竞态/隔离**：progress terminal state 读写锁；testscript 隔离 Windows `LOCALAPPDATA`；cache 读写统一使用同一把 `lockedfile` 锁（`<path>.lock`），消除锁不一致。
- `doctor --help`/内置 usage 修正退出码描述并补 `--strict`；usage 补 `update --recover`。

### Changed
- CI pin `govulncheck@v1.10.0`（此前 `@latest` 不可复现）。
- 文档一致性：依赖清单/版本（THIRD_PARTY_NOTICES、ADR-0002）、`channel=daily`、命令数 18、`update.example.json`、schema `$id`、E1001 多语义、E2E 测试描述。

## [1.1.2-pre1] — 2026-11-18

预发布版本：全量审查后修复 16+ 项 bug/缺陷，并引入 go-github 与 testscript。

### Security / Correctness
- 自更新读取 `[network] github_api` / `max_attempts` 配置（此前为死配置）；URL 校验拒绝 userinfo、重定向禁止 https→http 降级；digest 校验完整 hex。
- 自定义 URL（provider add / asset_url / checksums_url / download / resolve）**允许 http 与 https**，便于自建镜像服务器；仍拒绝 URL 内嵌凭据，禁止 https→http 重定向降级。
- checksums 抓取真正使用 `Resolver.Timeout` / `MaxRedirects`（此前硬编码 30s）。
- `provider add --json` dry-run 输出规范化后的 provider ID，与 `--apply` 一致。
- `env rollback` / `journal rollback` 缺 `--journal` 返回 `E6005`（对齐文档），不再误报用法错误。
- release pin 契约只接受 `channel=daily`（无内置 provider 后 stable catalog 已移除）。
- 进度渲染终态读取加锁，消除 `Close()` 与 `Complete()/Fail()` 的竞态；journal ID 回退防跨天碰撞。

### Added / Refactor
- 引入 `github.com/google/go-github/v93` 并用于自更新的 GitHub Releases 查询（为将来从 GitHub 获取 FFmpeg release 资产打基础）。
- 引入 `github.com/rogpeppe/go-internal/testscript`，新增 `cmd/one-more-ffmpeg/testdata/*.txtar` 脚本化 CLI 测试（version / provider list / JSON 契约）。
- 移除死依赖 `sethvargo/go-retry` 与空导入保活文件；`provider list` variants 与 resolve 校验统一为 `gpl/lgpl/nonfree`。
- 清理已删除 flag 的 argv 扫描表；`takesValue` 不再包含 release 时代 flag。
- 所有依赖更新至最新版本（直接依赖 + 间接依赖）。
- 文档：清理 README/man/CLI_SCHEMA 中内置 provider 与 released 命令残留；修正 http URL 说明。

## [1.1.1] — 2026-11-18

v1.1.0 bugfix：聚焦自更新可靠性、进度语义与缓存正确性。本版同时移除了内置 provider 与 Scoop/dnf 支持，CLI 契约调整为 18 命令 / 17 schema。

### Fixed
- **自更新回滚**：失败时不再忽略恢复错误；`errors.Join` 同时报告"新程序安装失败"与"旧程序恢复失败"，保留唯一可恢复备份及其路径；新增 staged/verified/backup_created/replaced/committed 阶段 journal 与 `Recover()` 崩溃恢复；保留原可执行文件权限；备份清理失败记录诊断。
- **进度语义**：`Progress` 拆为 `Update/Complete/Fail/Abort/Close` 四态互斥幂等；失败/取消/校验失败/提交失败不再显示 100%/completed；未知 Content-Length 不伪造百分比；TTY 与非 TTY 语义一致；进度只写 stderr。
- **缓存**：key 文件名改为 SHA-256 稳定摘要（消除 `a/b` 与 `a_b` 碰撞），entry 保存 key digest 与 schema 并校验；读写错误真实传播；新增 `Prune()` 过期/损坏文件清理（限制在 cache root、不跟随 symlink）；`InvalidateErr` 不吞 I/O 错误。
- **capabilities**：缓存读写统一走 `internal/cache` 的 JSON/锁/原子写辅助，业务层只保留 fingerprint 与有效性判断。
- **版本校验**：自更新只接受严格 `X.Y.Z`（拒绝缺/多/空字段、非数字、前导零、溢出、prerelease），数值语义比较；`v` 前缀由 Check 规范化。
- **Windows 测试**：自更新替换/恢复用可注入 `FileOps` 在临时文件上测试，Windows CI 不再跳过核心替换路径。

### Changed
- 文档：README 澄清"用户主动 update"与"后台自动更新"的区别；CHANGELOG/VERSIONING/安装指南/第三方声明同步到 v1.1.1。
- 新增：全盘扫描（`detect --scan` / `--dir --recursive`）要求 elevated 权限（Linux root/sudo，Windows Administrator/SYSTEM），防止普通权限下无效的全盘遍历。

## [1.1.0] — 2026-11-18

首个 MINOR 版本：新增自更新与下载进度条两个功能，并保持 CLI 契约稳定扩充。

### Added
- **`update` 命令（自更新）**：默认 dry-run 检查 GitHub Releases 最新稳定版，`--apply` 下载并校验 SHA-256 后原子替换当前可执行文件；Windows 采用旧文件改名策略，失败自动回滚。新增 `onemoreffmpeg.update/v1` schema。
- **下载进度条**：TTY 显示进度条+百分比+ETA；CI/重定向输出阶段日志（无动画字符）；`--json` 仅 stdout JSON；进度走 stderr 不污染数据。
- **日志框架接入业务层**：`log/slog` + `lmittmann/tint`，install/download/capabilities 等通过 `logging.FromContext(ctx)` 输出调试日志，`--log-level` / `--quiet` 控制。
- **独立 `internal/output` 层**：CLI 与下载层不再直接使用 JSON/表格/进度第三方库（encoding/json/v2、go-pretty、tidwall/pretty 封装在 output 包内）。
- **独立 `internal/cache` 层**：基于 otter 的内存缓存 + 磁盘持久化（TTL、原子写），调用方不直接接触缓存库。

### Changed
- 能力缓存写入改为原子写 + `internal/lock` 的 OS 级跨进程锁；fingerprint 含 FFmpeg 二进制内容 hash，替换二进制自动失效。
- 引入依赖：`jedib0t/go-pretty/v6`、`tidwall/pretty`、`maypok86/otter/v2`、标准库 `encoding/json/v2`；`gofrs/flock` 继续作为文件并发锁。

## [1.0.3] — 2026-11-19

Bugfix 版本。全量审查核心包（provider/download/capabilities/install/env）后修复潜在 bug。

### Fixed
- 重装同一 SHA 并加 `--emit-trio-lock` 时不再静默忽略该 flag（reuse 分支补写 lock 并回写 `install.json` 的 `LockPath`）。
- `capabilities list <kind>` 缓存命中时按当前 trio 状态补 `W1001 ffplay is missing`，与全量收集结果一致。
- `--days` 极大正数不再因 `time.Duration` 溢出导致 daily catalog 过滤为空（clamp 100 年上界 + `AddDate`）。
- Linux 下 `env status` 的 PATH 变量名比较改为平台敏感（`envNameKey`），小写 `path` 不再被误判为 PATH。

四项均附回归测试；CLI 外部契约不变。

## [1.0.2] — 2026-11-18

Bugfix 版本。全量审查每个包与每份文档后修复确认的缺陷。

### Security
- `--json provider|env|journal|release help`（嵌套内置 help 子命令）不再绕过 stdout JSON-only 契约，统一返回 E1001 错误信封。
- 事务锁文件不再在加锁前被写入（避免符号链接锁路径把 data-root 外的文件截断）；锁路径为符号链接时显式拒绝；锁文件内容保持为空，正确性完全来自 OS 锁身份。
- `env rollback` 的 shim 目录白名单增加 scope/提权一致性校验的说明；`--system` scope 回滚强制提权。

### Fixed
- `--max-bytes` CLI flag 加上与 config 一致的 8 GiB 上限，防止 flag 绕过配置硬限制。
- `doctor --strict` 在 human 模式的错误里输出失败检查项，不再丢失诊断信息。
- checksums 资产按文档优先 `checksums.sha256` → `*checksums*.sha256` → `*.sha256` 查找，不再只认精确文件名。
- GitHub `ListReleases(nil, ...)` 在满页时不再 panic；`Retry-After` 超大整数不再溢出绕过 60s 上限；officialVersions 重定向限制 10 次。
- `provider add` 的 `gpl-shared`/`nonfree-shared` 不再覆盖用户显式 `--linkage static`。
- 一次 detect 中 `--dir --recursive` 与 `--scan` 共享 `MaxFiles` 预算；重叠 roots 按父目录优先扫描避免重复遍历。
- 文档修正：journal schema 字段、shell rc 托管块标记、删除 data-root 的影响、变量覆盖语义、锁错误码 E6009、latest pin 表述、Go 工具链 1.27.x 等。

### Added

## [1.0.1] — 2026-11-17

Bugfix 版本。对全项目做源码级审计（CLI/契约、网络/provider、检测/进程、CI/测试基础设施），修复全部确认缺陷。

### Security
- `--json help [cmd]` 不再绕过 stdout JSON-only 契约：内置 `help` 子命令纳入纯文本请求拦截，返回 E1001 错误信封。
- `network.github_api` 与 GitHub 客户端拒绝 URL userinfo（如 `https://api.github.com@evil.example`），防止 Bearer token 发往错误主机；错误信息不再回显含凭据的原始 URL。
- 下载/GitHub API/catalog 重定向禁止 HTTPS→HTTP 降级；下载 URL 拒绝 userinfo。
- 回滚路径符号链接防护：journal 路径解析后包含性校验、逐级 symlink 拒绝；shim body 模板校验；system scope 提权检查；archive 预置 symlink 拒绝。
- 远程 e2e 优先使用 known_hosts 严格校验 SSH 主机密钥（缺失时告警回退）；远程命令加空闲/总体看门狗。
- `officialVersions` 校验 releases 页 URL scheme、禁止降级跳转、限制响应体 4 MiB。

### Fixed
- `uninstall` 多个定位 flag（`--root`/`--release`/`--provider`）同时给出时改为显式报错，不再静默选优先级。
- `provider add` 的 `--apply` 与 `--dry-run` 同时给出时显式报错。
- GitHub Releases 列表支持最多 5 页抓取（此前只取第一页，静默漏掉旧版本）。
- `doctor` 的 `trio_valid` 现在校验 `-version` 的 banner，exit-0 假二进制（如 `/bin/true`）不再被判为健康。
- ffexec 中进程已成功退出后才到达的 context 取消不再把成功结果改写成取消错误。
- 全盘扫描把目录也计入 `MaxFiles` 预算，防止大量空目录绕过资源上限。
- `-h <topic>` 缺失检测扫描全部输出行，版本 banner 不再掩盖 `Unknown ...` 诊断。
- Windows 下 `binaryNames` 增加 `.com`，与扫描器的可执行名识别一致。
- `commitProvidersFile` 回滚失败时报告备份路径，不再静默丢失 providers.toml。
- config：`timeout` 上限 5 分钟、`max_bytes` 上限 8 GiB、配置文件读取上限 1 MiB。
- release：commit 元数据改用实际 checkout 的 ref；quality gate 补齐 gofmt/vet/fuzz；严格 SemVer tag 校验；provenance 覆盖 SHA256SUMS.txt。

### Added
- 环境变量真实修改（`--apply`）的完整 e2e：Linux 临时 HOME 隔离、Windows marker 控制的 HKCU 注册表；CI 的 Windows job 现在执行注册表 e2e。
- 针对本轮全部修复的回归测试；新增 `.dockerignore` 避免测试产物进入镜像。

### Changed
- 源码拆分提升可维护性：`contracts`→`validation.go`、`env`→`shell.go`、`capabilities`→`cache.go`；本轮行为与 CLI 契约不变。
- 文档全量审查：删除 archive 历史快照与旧版 release notes，余下文档与 v1.0.1 源码对齐。
