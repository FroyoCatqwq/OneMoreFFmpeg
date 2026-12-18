# OneMoreFFmpeg 1.3.x 预览版（Prerelease）更新日志

> 所属通道：`prerelease` · 分支系列：`1.3.x` · 返回总索引：[`CHANGELOG.md`](../../CHANGELOG.md)

## [1.3.1-pre2] — 2026-12-17

`v1.3.1` 第二批预览版（Prerelease）：新增内置 **`martin-riedl`**（`https://ffmpeg.martin-riedl.de/`）上游渠道（macOS 14+ Apple Silicon 默认 GPLv3 渠道，Linux 可选 `--allow-nonfree`），
基于 `golang.org/x/net/html` + `github.com/PuerkitoBio/goquery` + `github.com/antchfx/htmlquery` 独立解析子包结构化解析上游历史/详情页 DOM，
打通多压缩包三件套（`ffmpeg.zip` + `ffprobe.zip` + `ffplay.zip`）原子校验与合并安装；

新增实验性上游稳定版轨道解析（`--track stable` / `--release-line stable|n9.1`）与 **每日构建版 / 稳定版互斥切换**（可切换，不可共存）。

### Added
- **内置 `martin-riedl` 上游 FFmpeg 渠道与独立 DOM 解析子包**（`internal/feature/provider/martinriedl/` & `martinriedl/parser/`）：
  - 引入最新版 `golang.org/x/net v0.65.0`、`github.com/PuerkitoBio/goquery v1.14.0`、`github.com/antchfx/htmlquery v1.4.0`（同步 `third_party/licenses/` 与 `THIRD_PARTY_NOTICES.md`），
    在专用解析子包 `martinriedl/parser` 中以 `x/net/html` 构建统一 DOM、`goquery` CSS 选择器解析 `/info/history/...` 构建表、`htmlquery` XPath 解析 `/info/detail/...` 下载/校验/元数据链接及回退锚点；
  - 支持 `macos-arm64`（macOS 14+ Apple Silicon 自动默认，GPLv3 可再分发）、
    `linux64` 与 `linuxarm64`（通过 `versions.txt` 自动检测 `--enable-nonfree`，未传 `--allow-nonfree` 时以 `OMF-E7001` 拦截，授权后附带 `OMF-W1006`）；
  - 优先探测 `/redirect/latest/...`（307），遇 404（如上游 `macos/arm64/release`）或显式指定版本号（如 `9.1` / `n9.0` / `9.0.2`）时自动回退 `/info/history/...` DOM 解析；
  - 扩展 `/v1` 契约向后兼容可选字段 `release.companion_assets`、`artifact.companion_paths`，
    使 `download` 与 `install` 原子下载、独立校验 `.sha256` 并合并提取 `ffmpeg.zip` + `ffprobe.zip` + 可选 `ffplay.zip` 至同一受管版本目录。
- **实验性上游稳定版轨道解析与 `daily` / `stable` 互斥切换**：
  - `provider/official` 新增 `StableAssetTemplate` 与动态版本发现：支持 `--track stable` / `--release-line stable` 自动选取 `FFmpeg-Builds` `latest` 发布中最新的 `n<major>.<minor>` 稳定资产（如 `n9.1`），
    或 `--release-line n9.1` / `n8.1` 精确指定；
  - CLI `resolve` / `download` / `install` / `one-install` / `upgrade` 新增 `--track daily|stable`（已纳入 `takesValue`、`rejectOfflineResolveFlags` 与 5-Shell 动态补全）；

    `upgrade` 默认自动继承当前安装来源与轨道；
  - 严格执行每日构建版与稳定版 **不可共存**（`internal/app/track.go`）：切换轨道时先完成新轨道下载、校验、安装、`current` 切换与环境刷新，
    再自动清除对立轨道目录（写入可选 `/v1` 字段 `channel`、`removed_opposing_tracks`、`previous_channel`、`new_channel`、`track_switched`）；

    跨轨道切换拒绝 `upgrade --save-old` 与 `install --no-current`（`OMF-E7001`）。

## [1.3.1-pre1] — 2026-12-17

`v1.3.1` 第一批预览版（Prerelease）：修复 `capabilities inspect` / `topic` / `batch` / `common-args` / `check-args` 无法识别 `-s` 等被 FFmpeg 8/9 `-h long` 省略的常用 CLI 参数；

正式扩展 `linux/arm64`（含官方 `FFmpeg-Builds` `linuxarm64` 自动解析）与 `darwin/arm64`（macOS 14 Sonoma+ Apple Silicon 启动期基线门禁、Apple Silicon/VideoToolbox 硬件画像、macOS SMB2/3 共享检测、`~/.zprofile` 支持、原生 GitHub Actions E2E 与 4 平台 GoReleaser 构建产物）。

### Fixed
- **修复 `capabilities` 全家桶不识别 `-s` 及其他被上游 FFmpeg 隐藏的 CLI 参数**：
  - 修复 `parser.go` 中 `helpCLIOptionLineRe` 遗漏 `-?` 的正则边界；
  - 新增 `internal/feature/capabilities/common_args_builtin.go` 兜底 CLI 参数目录（仅在当前 FFmpeg `-h long`/`-h full` 无精确命中时生效，绝不覆盖真实 FFmpeg 输出），
    完整识别 `-s`（含 `-s:v` 及 `640x360` / `hd720` / `hd1080` / `uhd2160` 等标准分辨率校验与提示）、`-i`、`-aq`、`-vq`、`-nostats`、`-nostdin`、`-noaccurate_seek`、`-noautorotate`、`-noautoscale`、`-noloop`、已弃用的 `-vsync`（提示改用 `-fps_mode`）以及动态 `-no<bool_flag>` 取反标志；
  - `capabilities topic -s` / `capabilities --help-topic -s` 自动归一化为 `common-args=-s`，`rewriteCapabilitiesCommonArgs` 同步纳入 `topic` / `help-topic`；

    `check-args` 增加 `-s` 尺寸格式校验与 `-vsync` 弃用告警。

### Added
- **`linux/arm64` 与 `darwin/arm64`（macOS 14 Sonoma+ Apple Silicon）全栈支持与 4 平台构建**：
  - **macOS 14 Sonoma+ 启动基线硬门禁**（`internal/infra/platform/requirements_darwin.go`）：仅支持 `darwin/arm64`（拒绝 Intel `darwin/amd64`），
    启动期通过 `kern.osproductversion` / `sw_vers` 强制校验 macOS `>= 14.0`，不满足返回 `OMF-E1004`；
  - **Apple Silicon 硬件画像与 VideoToolbox 后端**（`internal/feature/hardware/probe_darwin*.go`、`preflight/catalog.go`）：解析 `system_profiler SPDisplaysDataType -json`（回退 `machdep.cpu.brand_string`），
    通过 `purego` 动态探测 `VideoToolbox.framework` 与可选 Vulkan/MoltenVK，并在 `preflight` 中识别 `*_videotoolbox` 后端；
  - **macOS SMB2/SMB3 共享检测**（`internal/feature/preflight/input_smb_darwin*.go`）：通过 `smbutil statshares -a` 校验已挂载 SMB 共享协议版本（禁用 SMB1）与认证状态（禁用 Guest）；
  - **官方源启用 `linuxarm64`**：`provider/official` 自动将 `linux/arm64` 映射至 `FFmpeg-Builds` 的 `linuxarm64` 资产，并更新 `--target` 与补全项；
  - **macOS Shell 环境完善**：`env` 在 macOS 上同步管理 `~/.zprofile`（并加入 `rollback_guard` 白名单），数据目录统一沿用 `~/.local/share/onemoreffmpeg`；
  - **构建与 CI 升级**：
    - `.goreleaser.yaml` 与 `release.yml` 产出 4 平台裸二进制 + 便携包 + SBOM + Provenance（`windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`）；
    - `e2e.yml` 切换分支触发为 `[master, stable]` 并接入原生 `ubuntu-24.04-arm` 与 `macos-14` E2E 矩阵。

## [1.3.0-pre11] — 2026-12-17

`v1.3.0` 第十一批预览版（Prerelease）：完善 `capabilities formats --match`（及 `topic format=<alias>`）对常用视频容器、图像、音频、字幕与裸码流扩展名的别名探测与关联编码器提示；

全面重构所有 `capabilities` 子命令的 `--flags` 过滤引擎（支持滤镜 I/O 拓扑、像素位深/分量、采样格式与声道属性、单字母简写与逗号 AND 组合）；

跨平台加固外部命令与管道调用（`jq`/`head`/`more`/`less`/`rg`/`grep`/`awk`/`cut`/`time`），解决 `jq` 错表达式等下游意外断管时的挂起、模板错误泄漏与虚假 `OMF-E7006` 报错。

### Fixed
- **修复 `capabilities formats --match` 查不到常见扩展名（`mkv`/`jpg`/`png`/`jxl` 等）**：
  - 新增 `internal/feature/capabilities/format_aliases.go`，依据 FFmpeg 真实封装/解封装器与标准视频容器格式扩展别名匹配，
    并在人类输出 `hint:` 与向后兼容可选 JSON 字段 `match_hints[]` 中提示实际 muxer/demuxer 及典型编码器（例如 `jpg -> image2 / mjpeg`、`png -> image2 / png`、`jxl -> image2 / jpegxl_anim / jpegxl_pipe (jpegxl / libjxl)`、`mkv -> matroska`）；
  - `capabilities topic format=<alias>` 同步支持扩展名回退解析。
- **修复 `capabilities filters --flags Video`、
  `capabilities pix-fmts --flags 8-8-8` 等全能力 `--flags` 返回 `0/N` 缺陷**：拆出 `internal/feature/capabilities/flags_filter.go` 统一重构全部 15 类能力列表的 `--flags` 过滤逻辑：
  - 支持逗号分隔 **AND** 组合（如 `filters --flags Video,Timeline`、`pix-fmts --flags I,O,8-8-8`、`codecs --flags Encoding,Video,Lossless`）；
  - `filters` 同步匹配流 I/O 拓扑（`Video`/`Audio`/`Source`/`Sink`/`Dynamic`/`V->V`/`A->A`/`|->V`/`V->|`）与 `T`/`S`/`C` 标志；
  - `pixel_formats` 同步匹配精确位深模式（`8-8-8` 不误命中 `8-8-8-8`）、单分量位深（`10bit`/`10`）、`12bpp`、`3ch`/`4ch` 与单字母 `I`/`O`/`H`/`P`/`B`；
  - `formats`/`muxers`/`demuxers`/`devices` 修复 `muxing`/`E` 误命中 `Demuxing supported` 的子串缺陷；
  - `encoders`/`decoders`/`codecs` 修复单字母与无点号简写（`F`/`E`/`V`/`L`/`X` 等）因位置解码失效的问题；
  - `sample_formats`/`channel_layouts` 支持 `planar`/`interleaved`/`float`/`signed`/`unsigned`/`16bit`/`32bit` 与 `LFE`/`6ch`；
  - 无标志列类别（`hwaccels`/`bsfs`/`buildconf`）传入 `--flags` 返回明确提示 `OMF-E7001`，同步完善 5 种 Shell 的 `--flags` 上下文自动补全。
- **加固外部命令与管道调用（`jq`/`head`/`more`/`less`/`rg`/`grep`/`awk`/`cut`/`time`）**：
  - 新增 `output.PipeSafeWriter` 统一包装所有 stdout 输出（含 `urfave/cli` `--help` 模板、`--usage`、`completion` 与 JSON），
    并修复 `writeFailure` 在下游 `jq` 语法错误断管时误向 stderr 输出 `OMF-E7006: stdout JSON write failed` 的缺陷；
  - 新增跨平台只读 `output.WatchStdoutPipe`（Unix `unix.Poll(POLLERR|POLLHUP|POLLNVAL)` / Windows `NtQueryInformationFile(FilePipeLocalInformation)`），
    下游管道提前关闭（如 `one-more-ffmpeg preflight --all --json | jq '.invalid['` 或 `| head -n 5`）时立即取消 `ctx` 终止在途 FFmpeg 探测、清理临时文件并静默退出 `0`（`set -o pipefail` 下 `head`/`rg`/`less` 干净返回 `0`，`jq` 错表达式仍由 `jq` 自身返回非 0 退出码）；
  - 当 stdout 接入管道时自动抑制 `download`/`install`/`one-install`/`upgrade`/`update`/`preflight` 的交互式 stderr 进度条（防止破坏 `less`/`more` 终端显示），
    并在 `logging` 自动颜色判定中遵守 `NO_COLOR` 与 `TERM=dumb`。

## [1.3.0-pre10] — 2026-12-17

`v1.3.0` 第十批预览版（Prerelease）：在 RHEL 8 / AlmaLinux 8.10 最低运行基线环境（`glibc 2.28`、`x86-64-v2`、`net.core.rmem_max=208 kiB`）全量实测并修复 `quic-go` UDP 缓冲区告警、`official` 上游偶发 `upstream not found`、`one-install` 已装最新版重复下载重装、下载中断/低速/国内镜像体验、纯 Go 解压安装提速与分阶段进度展示，
以及 `preflight` 对 Linux 无 NVIDIA 驱动时 `cuda`/`nvenc` 误报 `permission_denied` 与 `v4l2m2m` 归因缺陷。

### Fixed
- **消除 Linux 上 `quic-go` UDP 接收缓冲区刷屏告警**：在 `internal/infra/netpolicy/http3.go` 启动期默认设置 `QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING=true`（用户显式设置环境变量时优先尊重），
  并跳过已知不支持 HTTP/3 的 `api.github.com` / `github.com` / `uploads.github.com` 避免无谓 UDP 握手等待。
- **修复 `one-install` / `resolve` 偶发 `upstream release not found` / `cannot be fetched`**：`official.Resolver` 接入 `hashicorp/go-retryablehttp` 幂等重试（默认 3 次）、自动读取 `GITHUB_TOKEN`/`GH_TOKEN` 提升 API 配额，
  并在每日构建窗口 `releases/tags/latest` 瞬时返回 404 或目标资产尚未上传完成时自动回退至 `GetLatestRelease` / `ListReleases` 选择最近完整发布（仍严格执行 SHA-256 锁定）。
- **修复 `preflight` 在无 NVIDIA 驱动的 Linux 主机上将 `cuda`/`nvenc` 误判为 `permission_denied`**：
  - 调整 `internal/feature/preflight/classify.go` 判定优先级，明确识别 `Cannot load libcuda.so.1`（伴随 FFmpeg `AVERROR(EPERM)` `Operation not permitted`）为 `missing_runtime`；
  - 同时补充 `v4l2m2m`（`Could not find a valid device`）归因为 `no_device`。

### Added
- **已安装最新托管版 FFmpeg 自动跳过重装**：
  - `one-install` / `install` 在下载前先校验托管目录是否已存在匹配最新 `AssetSHA256` 且二进制健康的安装，若已为最新且环境已就绪则零下载、零解压直接返回（新增向后兼容可选字段 `already_installed`，传 `--force` 可强制重装）；
  - 若 `PATH` 仅存在非托管系统 `ffmpeg` 则给出提示并继续安装托管版。
- **下载断点续传、`< 512 KiB/s` 自动切镜像与国内网络增强**：
  - 采用确定性 `.part` + `.part.meta` 记录并在 `Ctrl+C` 中断、网络断流或流不完整（`EOF < Content-Length`）时保留 `.part`，自动通过 HTTP `Range`（`206 Partial Content`）跨镜像断点续传并全量校验 SHA-256；
  - 新增滚动窗口速率监控与空闲卡死看门狗（默认 20s 无数据中断重试）：持续低于 `--min-speed`（默认 `512 KiB/s`，配置项 `[download].min_speed_kib`，`0` 关闭）时保留 `.part` 自动切下一个镜像并续传，全部候选源均低速时给出告警继续完成；

    `auto` 模式直连 GitHub 缩短首包探测超时（10s）加快国内自动切源。
- **纯 Go 安装/解压提速与分阶段进度展示**：
  - 纯 Go 解压链路全面提速：`.tar.xz`/`.tar.gz`/`.tar.zst` 接入 `512 KiB` `bufio.Reader` + `512 KiB` `io.CopyBuffer` 与 `klauspost/compress/gzip`，
    `.zip` 注册 `klauspost/compress/flate` 并启用有界并发解压；
  - 安装链路去重冗余磁盘 I/O：单遍 `copyAndHashFile` 合并私有归档拷贝与 SHA-256 校验、同文件系统 `os.Rename` O(1) 移入三件套、并发计算三件套 SHA-256 与并发执行 `ffmpeg`/`ffprobe` 验证，
    并在非 `--json`/`--quiet` 模式下完整展示下载 → 校验归档 → 解压进度条 → 二进制验证阶段进度。

## [1.3.0-pre9] — 2026-12-16

`v1.3.0` 第九批预览版（Prerelease）：全面审计并修复 `--verify-play` 在缓存命中与独立编码器场景下的校验/日志缺陷（缓存命中跳过重复 SMB 抽流并完整打印 cached `ffprobe`/`decode`/`ffplay` 阶段日志）；

将 17 个超长 Go 业务文件、5 个大型 Go 测试文件与 Python E2E 测试套件全面模块化拆分（全部非测试 `.go` 文件 ≤ 442 行）；

在保持 `onemoreffmpeg.config/v1` 向后兼容前提下完善全部 v1.3 TOML 配置节并新增配置参考文档。

### Fixed
- **`--verify-play` 缓存命中零重复拉流与完整阶段追踪**：
  - 将 `preflight --input` 拆分为缓存前轻量门禁（路径、SMB2/3 + 认证、实时 SMB 健康检查）与缓存未命中才执行的抽流/1 帧解码；
  - 新增可选 `/v1` 字段 `verify_stages[]` 与 `verify_commands[]`，
    缓存命中在 `--log-level trace` 下完整输出 cached `ffmpeg`/`ffprobe`/`decode`/`ffplay` 命令，`--raw` 展示校验阶段链，
    预检缓存升级为 `preflight-v8`。
- **独立编码器 `--verify-play` 校验补全与 `ffprobe` 缺失告警**：
  - 不带 `--format` 的独立编码器 `--verify-play` 现完整执行 `verify_encode -> ffprobe -> decode -> ffplay`，复用自适应重试参数与 `vaapi`/`vulkan`/`d3d12va` 硬件上传链并覆盖图像编码器；
  - 缺失 `ffprobe` 时发出 `OMF-W1002` 告警且不标记 `verified`。

### Added
- **完善 `onemoreffmpeg.config/v1` TOML 配置项与文档**：
  - 模块化拆分 `internal/infra/config/`（`config.go`/`parse.go`/`validate.go`），
    向后兼容增量新增 `[output]`、`[network].http3`、`[cache]`、`[capabilities]`、`[preflight]`（含 `[preflight.smb]`）与 `[update]` 配置节并完整接入 CLI 优先级链（CLI > Env > `config.toml` > 默认值）；
  - 重写 `config.example.toml` 并新增 `docs/reference/CONFIGURATION.md` 与 `test/e2e/test_config_toml_e2e.py`。

### Changed
- **全仓库大文件模块化重构**：无损拆分 17 个超长 Go 业务文件（48 个单一职责模块，全部 ≤ 442 行）、
  5 个大型 Go 测试文件（≤ 367 行）及 Python E2E（`fake_ffmpeg.py` / `runner.py` / `test_preflight_core_e2e.py` / `test_preflight_format_e2e.py`）。

## [1.3.0-pre8] — 2026-12-16

`v1.3.0` 第八批预览版（Prerelease）：全局修复 `--help`/`--usage` 在带值标志后被误解析为参数值的问题；

`preflight` 新增 `--status`（含 `verified` 真支持）/ `--tag` 双过滤、输入流 1 帧解码体检（精准归因 8-bit `libdavs2` 无法解码 10-bit AVS2）、已认证 Windows SMB2/SMB3 UNC 路径支持与 SMB 网络质量门禁；

全命令实现管道友好化（优雅 `SIGPIPE`/`EPIPE` + 实验性 `--compact` 适配 `jq`/`ripgrep`）；出于安全原因移除 `capabilities check-args --file`；

扩充 Go（`testing/synctest`）与 Python E2E（`anyio`/`hypothesis`/`pydantic`/`pytest-rerunfailures`）异步并发与属性测试，并完成 6 组真实 SMB 媒体库实测。

### Fixed
- **全局修复 `--help` / `-h` / `--usage` / `--in-detail-usage` 被误解析为参数值**：任意 `takesValue` 标志（如 `--input`、`--format`、`--codec`、`--help-topic`、`--provider`）后紧跟帮助/用法标志时不再将其吞作参数值，
  统一由 `normalizeHelpArgs` 路由至对应命令帮助或详细用法（`--input=--usage` 或 `--` 仍可传字面值）。
- **AVS2 10-bit（`libdavs2`）解码位深限制诊断与输入流归因**：
  - `input_stage.go` 增加 1 帧视频 / 0.2s 音频快速解码体检，`classify.go`/`verify.go` 识别 `Un-supported bit-depth 10 in this version` 为 `decoder_bitdepth_unsupported`；
  - 依赖不可解码输入流的编码探测如实标记失败并归因为 `input_decode_failed`，不误报为编码器 `unknown_error` 且不波及独立 `hwaccel`/音频项；新增 `libxavs2` 探针约束画像。

### Added
- **`preflight` 状态/标签双过滤与 `verified`（真支持）标识（新增 `internal/feature/preflight/filter.go`）**：
  - 新增 `--status`（`supported` / `verified` / `declared_but_failed` / `not_declared` / `skipped`）与 `--tag`（`hwaccel` / `video` / `audio` / `image` / `subtitle` / `decoder` / `filter` / `encoder` / `format`）；
  - JSON 向后兼容新增 `verified`、`summary.verified`、`status_filter`、`tag_filter`、`unfiltered_total`；缓存命中后即时过滤。
- **已认证 Windows SMB2/SMB3 UNC 支持与 SMB 网络条件健康门禁（新增 `internal/feature/preflight/smb_health.go`）**：
  - Windows `--input` 支持已认证 `\\server\share\...` UNC 路径（零提权 `GetFileInformationByHandleEx` + `NetUseGetInfo`/`NetUseEnum` 校验 SMB2/3 与非 Guest 认证）；
  - SMB 读取前执行预热 + 5 次分散延迟/抖动采样与吞吐测试（默认 0 丢包、P95 RTT ≤ 150ms、RFC 样本间抖动 ≤ 80ms、吞吐 ≥ 5 MiB/s，支持 `--smb-max-rtt-ms`/`--smb-max-jitter-ms`/`--smb-min-mbps` 与 `OMF_SMB_*` 调整），
    不达标即以 `OMF-E1004` 禁止使用 SMB；分片读取附带单分片超时保护。
- **全命令实验性管道友好化与 `--compact`（新增 `internal/infra/output/pipe*.go`、`internal/cli/pipe_*.go`）**：优雅处理 `SIGPIPE`/`EPIPE`/`ERROR_BROKEN_PIPE`（提前关管静默退出 0，不污染 `stderr`）；

  非 TTY 管道输出自动抑制 `preflight` 的 `stderr` 等待提示；新增全局 `--compact` 预览标志输出紧凑无空行文本便于对接 `ripgrep`/`grep`/`awk`。
- **测试体系扩充**：
  - Go 引入 Go 1.27 标准库 `testing/synctest` 确定性测试计时器；
  - Python E2E 引入 `anyio>=4.16`、`hypothesis>=6.173`、`pydantic>=2.14`、`pytest-rerunfailures>=16.7`，
    新增 `test/e2e/test_async_pipe_and_filters_e2e.py` 实现结构化异步并发、Pydantic v2 契约校验、属性测试与真实 `jq`/`rg` 管道测试。

### Removed
- **安全移除 `capabilities check-args --file`**：避免从外部文件/标准输入直接批量解析命令带来的潜在命令注入与任意文件读取风险（保留位置参数与可重复 `--cmd` 并发校验）。

## [1.3.0-pre7] — 2026-12-16

`v1.3.0` 第七批预览版（Prerelease）：新增并发 FFmpeg 命令静态分析 + 实测诊断子命令 **`capabilities check-args`**；

新增 **`preflight --input`** 本地与实验性已挂载 **SMB2/SMB3** 素材分片暂存测试（强制认证、严禁 SMB1）；

支持音频容器内嵌封面图（**`attached_pic`**，如 FLAC/MP3/M4A 音频 + MJPEG/PNG 图像）预检；

引入 `mvdan.cc/sh/v3`、`alitto/pond/v2` 与 `quic-go/quic-go`（HTTP/3 自动回退 HTTP/2/1.1 传输）；

便携 Release 压缩包自动打包 `USAGE.md`、`HOWTO.md`、`CHANGELOG.md`、当前版本 Release Notes 与 `man/one-more-ffmpeg.1`。

### Added
- **并发 FFmpeg 命令校验与建议（`capabilities check-args`，别名 `check`）**：
  - 新增 JSON 契约 `onemoreffmpeg.capability-check-args/v1`（24 个 `/v1` schema，同步至 `contract.schema.json` 与 golden example）；
  - 使用 `mvdan.cc/sh/v3`（禁用环境变量展开并兼容 Windows 盘符/UNC 反斜杠路径）分词、`alitto/pond/v2` 有界并发执行多条 `--cmd` / `--file` / 位置参数命令；
  - 默认执行静态能力分析 + 临时目录零副作用短链实测预检（`--static-only` 可跳过实测），定位拼写错误参数、位置放错的输入/解码参数、滤镜参数错误、编码器参数不兼容及容器/编码不兼容并生成 `suggested_command`。
- **`preflight --input` 本地与实验性 SMB2/SMB3 共享素材分片预检**：
  - 新增 `--input <path>` 与 `--chunk-size-mib <1..64>`（默认 4 MiB），JSON 新增可选 `input_source` 字段；
  - Windows 通过零提权 Win32 API（`GetDriveType` / `WNetGetConnectionW` / `GetFileInformationByHandleEx(FileRemoteProtocolInfo)` / `NetUseGetInfo`）、
    Linux 通过 `moby/sys/mountinfo` 强制校验 SMB 已挂载、协议为 SMB2/SMB3（拒绝 SMB1）且已认证（拒绝 guest/匿名）；
  - `<= 64 MiB` SMB 文件并发分片读入本地临时目录（`chunked_copy`），`> 64 MiB` 超大文件头尾分片校验后一次性提取 2 秒流拷贝短片（`chunked_clip_extract`），结束后彻底清理。
- **音频格式封面图（`attached_pic` / 音频 + 图像）预检**：
  - `format_resolve.go` 动态结合 FFmpeg muxer `Default video codec` 与 MIME 识别支持封面图的音频格式（如 `flac`、`mp3`、`m4a`、`mka`、`wma`），
    支持 `flac+mjpeg`、`mp3+png` 与 `--all` 自动附带 `-disposition:v:0 attached_pic` 及音频+封面双路解码校验。
- **HTTP/3（QUIC）自动回退传输（`internal/infra/netpolicy/http3.go`）**：
  - 引入 `github.com/quic-go/quic-go v0.66.0`，直连 HTTPS `GET`/`HEAD` 优先尝试 HTTP/3，失败自动回退 HTTP/2/1.1 并缓存主机状态，代理/回环/`OMF_DISABLE_HTTP3=1` 自动绕过。
- **Release 压缩包内置手册与文档**：
  - `.goreleaser.yaml` 打包 `docs/USAGE.md`、`docs/HOWTO.md`、`docs/CHANGELOG.md`、`docs/release-<tag>.md` 与 `man/one-more-ffmpeg.1`，
    并在 `.github/workflows/release.yml` 增加 `.tar.gz`/`.zip` 内容守卫。
- **后续演进说明**：自 `v1.3.0-pre7` 起至 `v1.3.0` 正式版暂停添加新功能，聚焦 Bug 修复与诊断日志输出优化；后续新功能合入 `1.3.x` 分支，大功能与 Breaking Change 规划在 `1.4` 分支。

## [1.3.0-pre6] — 2026-12-16

`v1.3.0` 第六批预览版（Prerelease）：升级运行基线至 **`x86-64-v2` + `glibc >= 2.28` + `Windows 10 1809 / Windows Server 2019+`**（移除 `i386`，未来 ARM 仅规划 `arm64`）并加入启动期硬门禁；

优化 `preflight` 媒体类型行内标签对齐输出；升级合成素材为**高噪 YUY2 视频 + 1760Hz 高音音频**并纳入编码器码率约束；

实现视频出画、音频有声与多格式软/硬字幕（SRT/ASS/VTT/mov_text/蓝光 HDMV PGS/DVD `dvdsub`/DVB `dvbsub`）真显示校验；完善临时文件即时清理与残留清扫；

引入 `go-astisub`/`mimetype`/`golang.org/x/mod` 并升级全部 Go/Python/mise 依赖。

### Added
- **平台运行基线启动期硬门禁（新增 `internal/infra/platform/requirements*.go`）**：
  - GoReleaser、CI 与 `mise.toml` 全面启用 `GOAMD64=v2`，
    启动期叠加 `cpuid.CPU.X64Level() >= 2`、Linux `purego` 零子进程 `gnu_get_libc_version()`（`glibc >= 2.28`，拒绝 musl 与低版本 glibc）及 Windows `RtlGetNtVersionNumbers()`（build `>= 17763`，Windows 10 1809 / Windows Server 2019+）校验，
    不满足时直接返回结构化 `OMF-E1004` 退出；
  - `hardware` 与 `doctor` 同步输出 `isa=x86-64-v*`、`glibc` / `build` 与 `platform_baseline` 检查项。
- **`preflight` 媒体类型行内标签输出与 `encoder_details`**：
  - `format compatibility:` 以自动对齐的行内标签输出（如 `mp4  [video] libx264 + [audio] libmp3lame  supported  617ms`），`checks:` 同步标注 `[video]`/`[audio]`/`[image]`/`[subtitle]`；

    JSON 新增向后兼容 `encoder_details[]`。
- **编码器码率约束画像与动态重试**：
  - 扩展 `knownEncoderProfile` 与 `deriveRetryProfileFromFailure`，
    覆盖 `g723_1`、`libopencore_amrnb`、`libvo_amrwbenc`、`libgsm`/`libgsm_ms`、`libilbc`、`sbc`、`dca`、`real_144`、`ac3`/`ac3_fixed`/`eac3`、`mp2`/`mp2fixed`/`libtwolame`、`dnxhd`、`libopenh264` 等码率敏感编码器并自动解析 stderr 合法码率重试。
- **多格式软/硬字幕真显示校验（新增 `internal/feature/preflight/subtitle.go`）与真画/真声校验**：
  - 新增 `--subtitle-mode soft|burn|both|none` 与 `--subtitle-format auto|srt|ass|vtt|pgs|dvdsub|dvbsub`（覆盖 SRT、ASS、WebVTT、mov_text、蓝光 HDMV PGS `.sup`、DVD `dvdsub`、DVB `dvbsub`）；
  - 视频解码附加 `blackdetect` 拦截全黑画面；

    音频改用 1760Hz 高音正弦波并附加 `volumedetect` 验证 `n_samples > 0` 且 `max_volume > -60 dB`；

    文本软字幕经 `go-astisub` 抽取解析校验非空字幕条，位图软字幕经 `overlay + blackdetect` 校验显画，硬字幕压制经 `subtitles`/`ass`/`overlay` + `psnr` 对比无字幕参考帧验证像素真实变化。
- **临时文件即时清理与残留清扫（新增 `internal/feature/preflight/tempcleanup.go`）**：
  - 单探针完成后立即删除各自临时媒体与字幕文件（含 Windows 句柄释放重试），退出时重试清理目录，启动时自动清扫超过 1 小时的残留 `omf-preflight-*` 目录。

### Changed
- **高噪 YUY2 合成素材与滤镜能力预采集**：视频源升级为 `testsrc2 + noise=alls=20:allf=t+u + format=yuyv422`（缓存版本升级至 `preflight-v5`），
  `catalog.go` 统一预采 `-filters` 列表确保 `noise`/`blackdetect`/`volumedetect`/`overlay`/`subtitles`/`ass`/`psnr` 准确生效；
- **移除 `i386` 架构枚举**（`customurl/naming` 等）；
- **依赖升级**：新增 `github.com/asticode/go-astisub v0.45.0`、`github.com/gabriel-vasile/mimetype v1.4.16`、`golang.org/x/mod v0.44.0`，
  升级 `go-ole v1.3.0`、`plan9stats` 与全部 Python E2E 依赖（`pytest>=9.2`、`pytest-asyncio>=1.5`、`pytest-xdist>=3.9`、`pytest-timeout>=2.4`、`robotframework>=7.5`、`paramiko>=5.1`）。

## [1.3.0-pre5] — 2026-12-16

`v1.3.0` 第五批预览版（Prerelease）：基于真实 Linux 虚拟机（Ubuntu 20.04.6 ESM / QEMU）实测反馈，
彻底消除虚拟机 `hardware` 的 `numa_node` stderr 警告并识别虚拟 GPU PCI 厂商、修复 `lavapipe` 软 Vulkan 误判并扩展像素格式与色彩空间约束自适应、升级 `preflight` 为 **10 帧视频 / 0.4s 音频 + 多流伴随封装 + `ffprobe` & `ffmpeg` 解码回环真可播校验**（可选 `--verify-play` 追加无头 `ffplay` 实播验证）、新增慢探测 >2s `stderr` 等待提醒，
以及完善 `hardware`/`capabilities`/`preflight` 的结构化系统与 FFmpeg 全家桶指令日志。

### Added
- **输出格式“真可播”回环验证引擎（新增模块 `internal/feature/preflight/verify.go`）**：
  - 每次 `--format` 探测在 FFmpeg 封装退出 0 后，默认追加执行：
    1. 非空文件大小检查；
    2. **`ffprobe -count_frames -of json`**：校验容器可正常解复用、
       主编码器对应的 `codec_name` 与期望编码族一致（直接拦截 FFmpeg `rm` 封装器将 `libx264`/`libaom-av1`/`libvvenc` 等静默打标为 `rv20` 产出坏文件的假兼容问题）、
       且视频/图像/音频流实际可读帧数 > 0、无解码/头错误；
    3. **`ffmpeg -v error -xerror -i <out> -f null -`** 完整解码回环（纯字幕容器走 `-map 0 -c copy` 验证）；
  - 实测 `preflight --format rm --all` 从误报 64 个编码器收敛为精准的 7 个真可播 RealMedia 编码器（`aac`/`aac_mf`/`ac3`/`ac3_fixed`/`real_144`/`rv10`/`rv20`）；
  - 新增 **`--verify-play`** 标志：按需追加无头 `ffplay` 实播验证（自动注入 `SDL_VIDEODRIVER=dummy SDL_AUDIODRIVER=dummy`，不弹桌面窗口，同时检查退出码与 stderr 解码错误；若安装包不含 `ffplay` 则优雅降级并附带 `OMF-W1002` 警告）。
- **慢探测自动等待提醒（新增模块 `internal/feature/preflight/progress.go`）**：
  - `preflight` 探测耗时超过 **2 秒** 自动向 `stderr` 输出实时进度与当前慢编码器等待提示（之后每 3 秒刷新一次，完成时汇总总耗时），防止用户与下游程序误判卡死；

    支持 `--quiet` 关闭，且永不污染 `--json` 的 `stdout`。
- **完整系统探测与 `ffmpeg`/`ffprobe`/`ffplay` 指令日志**：
  - 在 `internal/infra/logging` 与 `internal/infra/ffexec` 新增统一探针上下文与执行完成回调（`WithVerboseCommands` / `LogProbe` / `WithCommandPhase` / `WithCommandResultReporter`）；
  - 传入 `--log-level info` / `debug` / `trace` 时，
    在 `stderr` 完整输出：`hardware` 执行的系统调用/sysfs/DXGI/dlopen 探测、`capabilities` 的 `ffmpeg` 与缓存命中命令，
    以及 `preflight` 的 `encode`/`ffprobe`/`decode`/`ffplay`/`retry` 工具名、阶段、完整命令、退出码与耗时。

### Changed
- **10 帧与多流测试素材升级（缓存版本 `preflight-v4`，默认超时升至 `8s`）**：
  - 视频编码器/解码器/滤镜探测延长至 **10 帧**（`-frames:v 10`，静态图编码器保持 1 帧），音频探测延长至 **0.4 秒**（`-t 0.4`）；
  - 多流容器单视频编码探测自动附带容器默认兼容的伴随音频流与伴随字幕流（如 `mp4` 自动附带 `aac` + `mov_text`，`matroska` 附带音频 + `subrip`）联合封装与回环校验；

    若伴随流引发容器异常，则自动降级至视频+音频或纯视频重试，确保绝不误伤主视频编码结论。
- **像素格式与色彩空间自适应探测 + `lavapipe` 精准归因**：
  - `encoderProbeProfile` 新增 `-colorspace` / `-color_primaries` / `-color_trc` / `-color_range` 支持，
    为 `libvvenc`（10-bit `yuv420p10le` + BT.709）、`libx264rgb`（`rgb24`）、`prores`/`prores_aw`/`prores_ks`/`cfhd`/`liboapv`（`yuv422p10le`）提供标准探针与清晰 `note:` 约束说明；
  - 动态重试引擎新增 10-bit/色彩空间/色彩范围识别，且从 `-h encoder=<name>` 选取像素格式时自动跳过硬件专用像素格式；
  - 修复虚拟机 Mesa `lavapipe` 软件 Vulkan 下 `av1_vulkan` 失败被误归因为 `pixel_format_mismatch` 的问题，现精准归因为 `hardware_feature_unsupported` 并明确提示 `lavapipe` 不支持 Vulkan Video 硬件编码。

### Fixed
- **修复 Linux 虚拟机 `hardware` 命令的 `WARN: failed to read int from file: ... numa_node` 噪音与虚拟 GPU 识别**：
  - `ghw.GPU` 补充 `ghw.WithDisableTopology()`、`ghw.WithDisableTools()` 与 `ghw.WithLogger(slog.New(slog.DiscardHandler))`，彻底消除无 NUMA 节点的 QEMU/KVM/云主机上的 stderr 警告污染；
  - `ClassifyGPUKind` 新增识别常见虚拟化显卡 PCI 厂商 ID（`0x1af4` VirtIO、`0x1b36` Red Hat QXL、`0x1234` QEMU/Bochs、`0x15ad` VMware、`0x80ee` VirtualBox、`0x1013` Cirrus），
    使 `hardware` 与 `preflight` 对虚拟机显卡状态判定完全一致（传 `--include-virtual` 仍可显式查看）。

## [1.3.0-pre4] — 2026-12-15

`v1.3.0` 第四批预览版（Prerelease）：实现自更新同步刷新 Shell 自动补全、重设 `preflight` 强制显式目标参数与 `--all` 全量探测、按输出格式媒体类型精准筛选与图像/容器扩展名映射（`jpg`/`png`/`mkv` 等），
以及针对 H.261/H.263/MPEG-1/MPEG-2/DV/DNxHD/音频/位图字幕等有参数约束编码器的自适应探测与动态重试引擎。

### Added
- **Shell 自动补全自动同步与 `completion update`**：
  - 新增 `internal/feature/completion/refresh.go` 与子命令 `one-more-ffmpeg completion update`（别名 `refresh`），
    扫描 `bash`、`zsh`、`fish`、`pwsh`、`powershell` 默认配置路径，仅刷新**已安装** OneMoreFFmpeg 托管块的 Shell 配置，不擅自改动未安装的 Shell；
  - `one-more-ffmpeg update --apply` 替换新版二进制后，自动调用新版本执行 `completion update --quiet` 同步更新全部已安装的 Shell 补全钩子，
    并输出当前活动 Shell 的 reload 提示（新增 `--no-completion-refresh` 可按需跳过；刷新异常仅发非致命 warning，不影响升级成功）；
  - 5-Shell 动态补全新增 `completion update`、`preflight --all`、`preflight --media-type` 及 `jpg`/`png`/`mp3`/`srt`/`mkv` 等格式补全候选。
- **`preflight` 媒体类型筛选与格式/扩展名动态解析**（新增模块 `internal/feature/preflight/format_resolve.go`）：
  - 新增 `--all` 标志与 `--media-type video,audio,image,subtitle` 组合筛选标志；
  - 支持常见图像扩展名（动态读取当前 FFmpeg `image2` muxer 的 `Common extensions`，如 `jpg`、`jpeg`、`png`、`bmp`、`tiff`、`exr`、`qoi`、`jxl` 等）与常见容器扩展名（`mkv`/`mka`/`mks`/`ts`/`m4a`/`m4v`/`vtt`/`ssa` 等），
    自动映射到真实 FFmpeg muxer 并补全 `-update 1` 与对应扩展名；

    对单编码器图像扩展名（如 `jpg`→`mjpeg`、`png`→`png`）额外校验编码族匹配，防止 FFmpeg `image2` 裸帧写盘返回假成功；
  - 结合 `muxer=<fmt>` 的 `MimeType` 与默认视频/音频/字幕编码器动态识别格式类别：图像格式仅测 `image`、音频格式仅测 `audio`、字幕格式仅测 `subtitle`、视频/多流容器测 `video+audio+subtitle`（支持 `--media-type` 任选其一、其二或全部）。
- **特殊条件编码器自适应探测与动态重试**（新增模块 `internal/feature/preflight/adaptive.go`）：
  - 为有严格规范约束的编码器配置标准探针参数：`h261`（`352x288@30000/1001`）、`h263`/`h263p`、`mpeg1video`（`352x288@25`）、
    `mpeg2video`/`mpeg2_qsv`/`mpeg2_vaapi`（`720x576@25`）、`dvvideo`、`dnxhd`、`xface`（`48x48`）、`vbn`（`rgba`）、
    `ljpeg`（`yuvj420p` + `-strict unofficial`）、`g726`/`g726le`/`g723_1`/`libopencore_amrnb`（`8000Hz mono`）、
    `libvo_amrwbenc`/`g722`（`16000Hz mono`）、`nellymoser`（`44100Hz mono`）、`roq_dpcm`（`22050Hz`）；
  - 内置零外部依赖的 ~120 字节合法 2×2 PGS `.sup` 位图字幕样本与 `xsub` 4 色 `dvdsub` 转换链，实测打通 `dvdsub`、`dvbsub`、`xsub` 全部位图字幕编码器；

    对 `dsd_msbf` 等无法从合成 PCM 转换的原生 DSD 编码器精准标注 `skipped`；
  - 探针失败时动态解析 FFmpeg `stderr` 与 `-h encoder=<name>` 中的合法尺寸、帧率、像素格式、采样率、声道或位图字幕要求并自动重试一次；成功后在 `hint`（终端 `note:` 行）透明注明生效约束条件。

### Changed
- **`preflight` 必填参数约束与缓存版本升级（`preflight-v3`）**：
  - 取消无意义的部分默认 `auto` 探测：无参数运行 `one-more-ffmpeg preflight` 以及只传 `one-more-ffmpeg preflight --format <fmt>` 不带编码器/`--all` 均直接返回 `OMF-E7001` 与清晰用法示例；

    `--scope auto` 同步移除（返回 `OMF-E7005`），保留 `--scope hardware` 快捷测硬件；
  - `preflight --all` 探测全部声明的非实验性编码器（覆盖 `video`、`audio`、`image`、`subtitle`）+ 全部 `hwaccels`，默认并行度随 CPU 核数弹性提升至 4–10（230+ 探针实测 ~2.4 秒完成）；
  - `preflight --format <fmt> --all` 人类终端输出默认仅显示 `supported`（与 `not_declared`），将大量不兼容/不可用编码器折叠为一行清晰计数（`--raw` 与 `--json` 仍返回全量明细）；

    显式 `--codec`/`--codecs` 继续逐条完整输出。
- **修复 `isExperimentalEncoder` 标志判定 bug**：适配 `capabilities` 已解码的可读标志字符串（如 `"Audio, Experimental"`），彻底准确排除 `avui`/`pdv`/`dca`/`mlp`/`opus`/`s302m`/`truehd`/`vorbis` 等实验性编码器。

## [1.3.0-pre3] — 2026-12-15

`v1.3.0` 第三批预览版（Prerelease）：按实测反馈重构实验性 `preflight` CLI 与数据契约（取消 `--prefer` 与推荐引擎、统一 `--codec` 单编码器与 `--codecs` / `--encoder` 多编码器真实名称探测、全面支持视频/音频/图像/字幕编码器动态识别、以 `--format` 替代 `--muxer` 并支持 `+` 同容器组合与动态抽样），
完成 `hardware` 与 `preflight` 核心包模块化拆分，并实现一级命令按需 `--help` / `--usage` / `--in-detail-usage` 路由。

### Changed
- **`[experimental]` `preflight` 重构与聚焦实测**（`onemoreffmpeg.preflight/v1`，缓存版本升至 `preflight-v2`）：
  - **取消 `--prefer` 与 `recommendations`**：
    - 移除 `Prefer` / `Recommendations` 与 `recommend.go`，`preflight` 聚焦“声明 vs 真实可运行”短链实测与输出格式兼容性验证；
    - 未使用的 `github.com/expr-lang/expr` 暂移出 `go.mod`（延后至 `v1.4.0-pre1` `--where` 表达式过滤）；
  - **统一真实编码器参数（动态读取 FFmpeg 声明列表，拒绝写死固定清单）**：
    - 新增 `--codec <encoder>` 严格查询单个真实 FFmpeg 编码器（如 `h264_nvenc`、`png`、`aac`、`mov_text`，含 `,` 或 `+` 时返回 `OMF-E7005` 提示改用 `--codecs`）；
    - `--codecs <e1,e2|all>` 查询多个真实编码器（或 `all`），`--encoder` 作为 `--codecs` 的兼容别名，移除 `--audio-encoder`；
    - 所有编码器的媒体类型（`video` / `audio` / `image` / `subtitle`）、规范编码族与实验标志均直接由当前 FFmpeg 构建的 `capabilities encoders` 实时解析，软件/图像编码器不再强制 `-pix_fmt yuv420p`；
  - **`--format` 替代 `--muxer`（`format_probes`）**：
    - 支持 `+` 表示同容器多流组合探测（如 `--format mp4 --codecs flv+aac,libx264+aac,png`），`,` 表示逐个独立探测；
    - 只传 `--format <fmt>` 时结合 `capabilities topic muxer=<fmt>` 的 `MuxerDefaults` 与当前 FFmpeg 声明列表动态抽样（自动适配 `image2` 等图像格式 `-update 1`），`--codecs all` 可探测全部非实验性声明编码器；
  - **精准崩溃归因**：区分 GPU 驱动崩溃（非 CPU 后端归因 `hardware_feature_unsupported`）与 CPU 软编进程异常崩溃（归因 `unknown_error`）。
- **模块化代码拆分（控制单文件体积、提升可维护性）**：
  - `internal/feature/preflight` 由单文件 1,219 行拆分为 `preflight.go`、`catalog.go`、`planner.go`、`probe.go`、`format.go`、`classify.go`、`cache.go` 7 个职责清晰模块；
  - `internal/feature/hardware` 拆分为 `hardware.go`、`host.go`、`gpu.go`、
    `runtime_common.go`（消除 Linux/Windows NVML/CUDA/Vulkan 重复 `purego` 注册逻辑）、`probe_linux.go`、`probe_windows.go`、`probe_other.go`。
- **一级命令按需 `--help` / `--usage` / `--in-detail-usage`**：
  - 新增 `--usage` 作为 `--in-detail-usage` 的简短别名；
  - 支持 `<cmd> --help`、`--help <cmd>`、`help <cmd>`、`<cmd> --usage`、`--usage <cmd>`、`<cmd> --in-detail-usage`、`--in-detail-usage <cmd>`（含 `one-install` / `one-uninstall` 等别名），
    指定一级命令时仅输出该命令对应帮助/详细用法，省略命令时输出全局帮助/总览；

    与 `--json` 组合继续返回 `OMF-E1001`。
- **5-Shell 动态自动补全与契约/测试同步**：更新 `completion.go` 补全 `--codec` / `--codecs` / `--encoder` / `--format` 候选值，
  同步 `contract.schema.json`、`preflight.example.json`、`validate_capabilities.go` 与全套 Go 单测 / Python 模块化 E2E。

## [1.3.0-pre2] — 2026-12-15

`v1.3.0` 第二批预览版（Prerelease）：新增实验性一级命令 `preflight`（零外部文件 1～2 帧 `lavfi` 短链实测“声明 vs 真实可运行”、容器 × 编码 `Muxer × Codec` 兼容性实测、结构化失败归因，以及基于 `github.com/expr-lang/expr v1.18.2` 的声明式硬件加速决策引擎），
并同步扩展 5-Shell 动态补全与模块化 E2E。

### Added
- **`[experimental]` 独立一级命令 `preflight`**（JSON schema `onemoreffmpeg.preflight/v1`，标记 `experimental: true`，一级冻结命令数由 22 增至 23）：
  - **四态实测与结构化失败归因**：
    - 支持默认 `--scope auto`（仅实测主机匹配硬件生态 + 核心基线软编，约 1～4 秒）、`--scope hardware`（全部已声明硬件后端与硬件编码器）、
      `--scope all`（含硬件/CPU 关键滤镜）及单点 `--encoder` / `--decoder` / `--hwaccel` / `--filter`；
    - 所有短链探测均使用 `-hide_banner`、`lavfi` 合成源、有界并发与 3s 默认超时，
      返回 `supported` / `declared_but_failed` / `not_declared` / `skipped` 四态计数，
      并结合 `hardware` 探针与驱动崩溃退出码精确归因（`no_device`、`permission_denied`、`driver_version_unsupported`、`missing_runtime`、`hardware_feature_unsupported`、`pixel_format_mismatch`、`filter_init_failed`、`muxer_incompatible`、`timeout`、`unknown_error`）；
  - **容器 × 编码短链兼容性实测（`Muxer × Codec`）**：支持 `--muxer <fmt> --encoder <v> [--audio-encoder <a>]` 与 `--muxer <fmt> --codecs common`（按规范 codec ID 去重并择优选择快速编码器，自动使用可 seek 临时文件并在结束后清理，受限环境下自动回退至 `cache`/`data-root` 临时目录）；
  - **`expr-lang/expr` 声明式硬件加速决策引擎**：引入 `github.com/expr-lang/expr v1.18.2`（MIT），在编译期对规则表达式执行静态类型检查，
    结合实测通过的硬件解码/硬编/软编与 CPU 核数/SIMD 产出带 `rule_id` 的独立解码推荐、编码首选、软编回退、滤镜链路提示与极限低码率软编建议（支持 `--prefer balanced|speed|quality` 与 `--codecs h264,hevc,av1,vp9`）；
  - **缓存与原始 stderr 控制**：
    - 内置 10 分钟 TTL 预检缓存（绑定安装指纹与主机 GPU/驱动状态，支持 `--refresh` / `--no-cache` / `--cache-dir`）；
    - 默认精简 `stderr_summary`，传入 `--raw` 保留完整 `raw_stderr`。
- **5-Shell 动态自动补全与测试扩充**：新增 `preflight` 全部标志及 `--scope` / `--prefer` / `--codecs` / `--muxer` / `--encoder` / `--audio-encoder` / `--decoder` / `--hwaccel` / `--filter` 动态补全，
  新增 `internal/feature/preflight/preflight_test.go`、`internal/cli/preflight_test.go`、`test/e2e/test_preflight_e2e.py` 与 golden example `docs/reference/schemas/examples/preflight.example.json`。

## [1.3.0-pre1] — 2026-12-15

`v1.3.0` 第一批预览版（Prerelease）：新增实验性一级命令 `hardware`（零 CGO 采集 CPU/SIMD、内存、核显/独显与运行时驱动库），
完成 `capabilities topic` 组件帮助深度结构化，落地契约单次序列化去重，
并引入 `gopsutil/v4`、`cpuid/v2`、`purego`、`ghw`（仅 Linux）、`go-winio`（仅 Windows）与 `moby/sys/{mountinfo,sequential,symlink,user}` 强化底层能力。

### Added
- **`[experimental]` 独立一级命令 `hardware`**（JSON schema `onemoreffmpeg.hardware/v1`，标记 `experimental: true`，一级冻结命令数由 21 增至 22）：
  - 基于 `klauspost/cpuid/v2 v2.4.2` 采集 CPU 厂商、品牌、物理/逻辑核、L2/L3 缓存、混合大小核与 SIMD 指令集；
  - 基于 `shirou/gopsutil/v4 v4.26.11` 与 `moby/sys/mountinfo v0.8.0` 采集 OS/内核/WSL2/容器、内存与挂载点 `noexec` 状态；
  - Windows 纯原生 `dxgi.dll` COM 枚举 64 位显存、PCI ID 与 `DXGI_ADAPTER_FLAG_SOFTWARE` 虚拟渲染器过滤（自动去重 IDDCX 重复核显条目，支持 `--include-virtual`）；
  - Linux 读取 `/sys/class/drm`、`/dev/dri/renderD*` 与 WSL2 `/dev/dxg`，
    结合 `golang.org/x/sys/unix`、`moby/sys/user v0.5.1`（检测 `video`/`render` 组权限）与 Linux-only `jaypipes/ghw v0.27.0` 离线补全 PCI 设备名；
  - 基于 `ebitengine/purego v0.11.3` 零 CGO 动态探查 NVML、CUDA、VAAPI、Vulkan 运行时版本与 WSL2 GPU-PV 直通卡信息（支持 `--no-runtime-probe`），自动推导 `candidate_backends`。
- **`capabilities topic` 组件帮助深度结构化**（非实验，向后兼容 `onemoreffmpeg.capability-help/v1`）：
  - 新增 `supported_pixel_formats`、`supported_framerates`、`supported_hw_devices`、`supported_sample_rates`、
    `supported_sample_formats`、`supported_channel_layouts`、`muxer_defaults` 以及 `HelpOption` 的 `default`、`min`、`max` 字段；

    帮助缓存前缀升为 `help-v2:` 自动刷新。
- **模块化 E2E 扩充**：新增 `test/e2e/test_hardware_e2e.py`。

### Changed
- **契约单次序列化减重**：新增 `contracts.ValidateResult`，消除 `writeResult` 与 `ValidateDataFields` 路径的重复 `json.Marshal`/`json.Unmarshal`。
- **底层平台库加固**：
  - 引入 `Microsoft/go-winio v0.6.4`（仅 Windows）重构 `internal/infra/platform/link_windows.go` 的 Reparse Point 编码与 `ReadLinkTarget` 读取；
  - 引入 `moby/sys/symlink v0.3.1` 提供 `platform.ResolveInScope`，引入 `moby/sys/sequential v0.8.0` 优化下载校验顺序读，
    引入 `moby/sys/mountinfo v0.8.0` 使 `doctor` 检测 `data-root` 的 `noexec` 挂载；
  - 使用 `gopsutil/v4/process` 统一 `completion detect` 父进程链遍历，移除 3 个平台专用 `detect_*.go` 文件。
