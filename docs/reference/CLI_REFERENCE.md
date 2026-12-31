<!-- 本文件由 cmd/omf-docgen 自动生成（已按全局选项与父子命令继承关系去重折叠），请勿手工修改。 -->

# CLI 全量命令与参数参考（自动生成）

> 本文档直接从 Go 源码中的 `internal/cli` 命令树自动提取。
> - **全局选项**按职责分组展示在顶部，适用于所有支持结构化输出的命令，不再在子命令下重复展开。
> - **二级子命令**自动折叠与父命令相同的继承参数，仅列出该子命令独有的参数。

## 1. 基本用法

```text
one-more-ffmpeg [GLOBAL OPTIONS] <command> [COMMAND OPTIONS] [ARGUMENTS...]
```

Manage FFmpeg discovery, download, installation and environment。

## 2. 全局选项（GLOBAL OPTIONS）

### 输出与过滤（Output & Filtering）

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--output-format` | — | output format: text (default human) \| json\|ndjson (compact machine JSON for jq, jid, fx, scripts & CI) \| cbor\|cbor-seq (binary); --where requires json\|ndjson\|cbor\|cbor-seq |
| `--detail` | — | field richness level: compact\|standard\|full (default: compact; controls which fields are returned, distinct from --compact) |
| `--where` | — | [EXPERIMENTAL, LOCAL-ONLY] expr-lang predicate filter over structured output (json\|ndjson\|cbor\|cbor-seq; for RPC use the request payload "where" field) |
| `--limit` | — | maximum items to return for list/stream outputs |
| `--cursor` | — | pagination cursor for list/stream outputs |
| `--output-file` | — | write local CLI output atomically to file (recommended for binary cbor/cbor-seq; local-only) |
| `--no-cache` | — | bypass local probe and capability caches (do not read or write cache) |
| `--compact` | — | text-only: strip blank lines & extra indentation for line-oriented text tools (rg, grep, awk, cut, head, less); no-op on json/ndjson/cbor (for jq/jid use --output-format json\|ndjson) |
| `--raw` | — | include raw FFmpeg output fields (omitted by default) |

### 网络与镜像（Network & Mirror）

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--proxy` | — | HTTP/HTTPS/SOCKS5 proxy URL (auto-detects OS system proxy on Windows/macOS and HTTP_PROXY/HTTPS_PROXY/ALL_PROXY on Linux) |
| `--github-mirror` | — | GitHub download acceleration: auto (default: direct + dynamic mirror pool), fast (probe mirror pool first), off, or https:// mirror URL(s) |

### 日志与帮助（Logging & Help）

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--log-level` | — | error\|warn\|info\|debug\|trace |
| `--quiet` | — | only log errors |
| `--in-detail-usage`, `--usage` | — | print the detailed usage guide (global, or scoped to a top-level command) |

## 3. 命令参考（COMMANDS）

### `version`

show build and runtime information

### `detect`

discover existing FFmpeg trio installations (read-only)

| 参数 | 分组 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `--dir` | 目标定位 | — | explicit FFmpeg trio directory or executable path |
| `--probe-timeout` | 目标定位 | `5` | per-process probe timeout in seconds |
| `--no-path` | 发现来源 | — | skip PATH discovery |
| `--no-env` | 发现来源 | — | skip environment variable discovery |
| `--no-common` | 发现来源 | — | skip common directory discovery |
| `--no-managed` | 发现来源 | — | skip OneMoreFFmpeg managed installation discovery |
| `--isolated` | 发现来源 | — | portable isolation mode: skip host ONE_MORE_FFMPEG_DIR/FFMPEG_DIR and OS common directories (also enabled by OMF_ISOLATED=1) |
| `--recursive` | 深度扫描 | — | recursively scan --dir for ffmpeg-like binaries |
| `--scan` | 深度扫描 | — | explicitly scan configured/default roots |
| `--roots` | 深度扫描 | — | comma-separated scan roots; requires --scan |
| `--max-depth` | 深度扫描 | `8` | maximum scan depth |
| `--max-files` | 深度扫描 | `200000` | maximum files visited per scan |
| `--timeout` | 深度扫描 | `10` | discovery/scan budget in seconds (detect only requires >= --probe-timeout) |
| `--include-removable` | 深度扫描 | — | include removable Windows drives in default roots (requires --scan) |
| `--include-network` | 深度扫描 | — | include network Windows drives in default roots (requires --scan) |
| `--no-validate` | 深度扫描 | — | skip running ffmpeg validation commands |

### `validate`

validate one FFmpeg installation (read-only)

| 参数 | 分组 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `--dir` | 目标定位 | — | explicit FFmpeg trio directory or executable path |
| `--ffmpeg` | 目标定位 | — | explicit ffmpeg executable path (alternative to --dir) |
| `--installation-id` | 目标定位 | — | validate a previously detected installation id |
| `--probe-timeout` | 目标定位 | `5` | per-process probe timeout in seconds |
| `--no-path` | 发现来源 | — | skip PATH discovery |
| `--no-env` | 发现来源 | — | skip environment variable discovery |
| `--no-common` | 发现来源 | — | skip common directory discovery |
| `--no-managed` | 发现来源 | — | skip OneMoreFFmpeg managed installation discovery |
| `--isolated` | 发现来源 | — | portable isolation mode: skip host ONE_MORE_FFMPEG_DIR/FFMPEG_DIR and OS common directories (also enabled by OMF_ISOLATED=1) |

### `capabilities`

query FFmpeg capabilities from a detected or specified installation

| 参数 | 分组 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `--dir` | 目标定位 | — | explicit FFmpeg trio directory or executable path |
| `--ffmpeg` | 目标定位 | — | explicit ffmpeg executable path (alternative to --dir) |
| `--installation-id` | 目标定位 | — | capabilities target installation id |
| `--probe-timeout` | 目标定位 | `5` | per-process probe timeout in seconds |
| `--no-path` | 发现来源 | — | skip PATH discovery |
| `--no-env` | 发现来源 | — | skip environment variable discovery |
| `--no-common` | 发现来源 | — | skip common directory discovery |
| `--no-managed` | 发现来源 | — | skip OneMoreFFmpeg managed installation discovery |
| `--isolated` | 发现来源 | — | portable isolation mode: skip host ONE_MORE_FFMPEG_DIR/FFMPEG_DIR and OS common directories (also enabled by OMF_ISOLATED=1) |
| `--cache-dir` | 缓存控制 | — | capability cache directory |
| `--refresh` | 缓存控制 | — | ignore existing capability cache |
| `--help-topic` | 查询模式 | — | query only one FFmpeg help topic: basic\|common\|long\|full\|formats\|format=<name>\|decoder=<name>\|encoder=<name>\|filter=<name>\|muxer=<name>\|demuxer=<name>\|bsf=<name>\|protocol=<name>\|common-args=-<arg>\|common-args=[-<arg1>\|-<arg2>] |
| `--only` | 查询模式 | — | run and output only one list: formats\|muxers\|demuxers\|devices\|decoders\|encoders\|codecs\|filters\|hwaccels\|protocols\|bsfs\|pixel_formats\|channel_layouts\|sample_formats\|buildconf |
| `--match` | 结果过滤 | — | filter list entries or help options by case-insensitive substring |
| `--flags` | 结果过滤 | — | filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar) |

#### `capabilities all`

run all FFmpeg capability probes

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（11 项）。

#### `capabilities profile`

return a lightweight aggregated build profile (version, fingerprint, all 15 list counts, hardware presence)

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（11 项）。

#### `capabilities list`

query one capability list: formats|muxers|demuxers|devices|decoders|encoders|codecs|filters|hwaccels|protocols|bsfs|pixel_formats|channel_layouts|sample_formats|buildconf

- **参数**：`<kind>`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities topic`

query help for one FFmpeg topic (e.g. basic, long, full, formats, format=mp4, encoder=libx264, filter=scale)

- **别名**：`help-topic`
- **参数**：`<topic>`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（12 项）。

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--topic` | — | help topic: basic\|common\|long\|full\|formats\|format=<name>\|decoder=<name>\|encoder=<name>\|filter=<name>\|muxer=<name>\|demuxer=<name>\|bsf=<name>\|protocol=<name>\|common-args=-<arg>\|common-args=[-<arg1>\|-<arg2>] |

#### `capabilities options`

query and parse common FFmpeg CLI options (basic, long, or full; default: long)

- **别名**：`common`
- **参数**：`[basic|long|full]`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（12 项）。

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--scope` | — | common option scope: basic\|long\|full (default: long) |

#### `capabilities common-args`

query one FFmpeg argument, bracket list, or component scope (e.g. -bufsize, [-bufsize|-crf], or --help-topic libx264)

- **参数**：`[<-arg | [-args1|-args2]>]`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（12 项）。

#### `capabilities inspect`

inspect compound FFmpeg arguments and filter chains (e.g. -vf yadif,crop=640:480)

- **别名**：`expr`
- **参数**：`<ffmpeg-expr...>`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（11 项）。

#### `capabilities batch`

run multiple capability queries in one command (lists, topics, options, common-args, inspect, all)

- **参数**：`[query...]`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--list` | — | comma-separated capability list kind(s) (repeatable, e.g. encoders,decoders) |
| `--topic` | — | comma-separated help topic(s) (repeatable, e.g. encoder=libx264,decoder=wmv3) |
| `--options` | — | comma-separated option scope(s): basic\|long\|full (repeatable) |
| `--common-args` | — | common-args query expression (repeatable, e.g. -crf or [-bufsize\|-crf]) |
| `--inspect` | — | compound FFmpeg argument/filter expression to inspect (repeatable, e.g. "-vf yadif,crop=640:480") |
| `--all` | — | include the full capability set probe in the batch |
| `--fail-fast` | — | abort the batch on the first failing item instead of collecting per-item errors |
| `--count-only` | — | for list items, return only entry and hardware counts without individual rows |

#### `capabilities check-args`

validate full or partial FFmpeg command(s) via capabilities + live dry-run probe, with fix suggestions (concurrent)

- **别名**：`check`
- **参数**：`[ffmpeg-command...]`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（11 项）。

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--cmd` | — | FFmpeg command or argument snippet to check (repeatable for concurrent checking) |
| `--static-only` | — | skip live FFmpeg dry-run probe and run static capability analysis only |
| `--verify-decode` | — | after live dry-run encode succeeds, verify the muxed output can be decoded back via ffmpeg -i <tmp> -f null - |
| `--probe-subtitle` | `auto` | synthetic probe subtitle track profile: auto, none, text, or bitmap |
| `--concurrency` | — | maximum concurrent command checks (default: min(CPU, 8)) |

#### `capabilities encoders`

list supported encoders

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities decoders`

list supported decoders

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities codecs`

list supported codecs

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities filters`

list supported filters

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities formats`

list supported file formats (muxers and demuxers)

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities muxers`

list supported muxers

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities demuxers`

list supported demuxers

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities devices`

list supported devices

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities hwaccels`

list supported hardware acceleration methods

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities protocols`

list supported protocols

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities bsfs`

list supported bitstream filters

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities pix-fmts`

list supported pixel formats

- **别名**：`pixel-formats`、`pixel_formats`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities layouts`

list supported channel layouts

- **别名**：`channel-layouts`、`channel_layouts`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities sample-fmts`

list supported sample formats

- **别名**：`sample-formats`、`sample_formats`

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

#### `capabilities buildconf`

list FFmpeg build configuration flags

> 继承父命令 [`capabilities`](#capabilities) 的通用参数（13 项）。

### `hardware`

probe host CPU/SIMD, memory, GPUs (discrete vs integrated), and acceleration runtimes

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--include-virtual` | — | include virtual/software renderers (e.g. Microsoft Basic Render Driver, llvmpipe) |
| `--no-runtime-probe` | — | skip dynamic NVML/CUDA/VAAPI/Vulkan shared-library probes |

### `preflight`

run short-chain FFmpeg probes (declared vs runnable) and output format compatibility checks

| 参数 | 分组 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `--dir` | 目标定位 | — | explicit FFmpeg trio directory or executable path |
| `--ffmpeg` | 目标定位 | — | explicit ffmpeg executable path (alternative to --dir) |
| `--installation-id` | 目标定位 | — | preflight target installation id |
| `--probe-timeout` | 目标定位 | `5` | per-process probe timeout in seconds |
| `--no-path` | 发现来源 | — | skip PATH discovery |
| `--no-env` | 发现来源 | — | skip environment variable discovery |
| `--no-common` | 发现来源 | — | skip common directory discovery |
| `--no-managed` | 发现来源 | — | skip OneMoreFFmpeg managed installation discovery |
| `--isolated` | 发现来源 | — | portable isolation mode: skip host ONE_MORE_FFMPEG_DIR/FFMPEG_DIR and OS common directories (also enabled by OMF_ISOLATED=1) |
| `--cache-dir` | 缓存控制 | — | capability cache directory |
| `--refresh` | 缓存控制 | — | ignore existing capability cache |
| `--all` | 探测目标 | — | probe all declared non-experimental encoders (video, audio, image, subtitle) + hwaccels; with --format, probes all matching-media encoders |
| `--scope` | 探测目标 | — | preset scope: auto (default when no targets given: hardware + common software baseline encoders) \| hardware \| all |
| `--media-type` | 探测目标 | — | filter encoder media types (comma-separated or repeatable): video, audio, image, subtitle |
| `--codec` | 探测目标 | — | single real FFmpeg encoder to probe (video/audio/image/subtitle, e.g. h264_nvenc, h261, aac, png) |
| `--codecs`, `--encoder` | 探测目标 | — | multiple real FFmpeg encoders (comma-separated or repeatable; supports '+' combos with --format and 'all') |
| `--decoder` | 探测目标 | — | targeted decoder name(s) to probe (repeatable or comma-separated) |
| `--hwaccel` | 探测目标 | — | targeted hwaccel backend(s) to probe (repeatable or comma-separated) |
| `--filter` | 探测目标 | — | targeted filter name(s) to probe (repeatable or comma-separated) |
| `--format` | 封装与字幕 | — | output container/format or image extension (e.g. mp4, matroska, webm, webp, jpg, png, mp3, srt); requires --codec/--codecs/--all |
| `--subtitle-mode` | 封装与字幕 | — | subtitle verification mode for format probes: soft (default) \| burn \| both \| none |
| `--subtitle-format` | 封装与字幕 | — | synthetic subtitle fixture format: auto (default) \| srt \| ass \| vtt \| pgs \| dvdsub \| dvbsub |
| `--verify-play` | 封装与字幕 | — | additionally verify muxed format outputs with headless ffplay playback (requires ffplay binary) |
| `--no-hardware` | 封装与字幕 | — | skip host hardware probing before running short-chain FFmpeg checks |
| `--input` | 输入源与 SMB | — | optional local or authenticated SMB2/SMB3 media file (mapped drive or Windows UNC; SMB1 and unmounted smb:// are rejected) |
| `--chunk-size-mib` | 输入源与 SMB | `4` | chunk size in MiB for SMB/large input staged reads (default: 4) |
| `--smb-max-rtt-ms` | 输入源与 SMB | — | maximum allowed SMB P95 probe latency in ms before forbidding SMB reads (default: 150, env: OMF_SMB_MAX_RTT_MS) |
| `--smb-max-jitter-ms` | 输入源与 SMB | — | maximum allowed SMB probe jitter in ms before forbidding SMB reads (default: 80, env: OMF_SMB_MAX_JITTER_MS) |
| `--smb-min-mbps` | 输入源与 SMB | — | minimum required SMB probe read throughput in MiB/s (default: 5, env: OMF_SMB_MIN_MBPS) |
| `--status` | 结果过滤 | — | filter results by status (comma-separated or repeatable): supported, verified, declared_but_failed, not_declared, skipped |
| `--tag` | 结果过滤 | — | filter results by tag (comma-separated or repeatable): hwaccel, video, audio, image, subtitle, decoder, filter, encoder, format |

### `provider`

inspect and register FFmpeg release providers

#### `provider list`

list registered custom providers (offline)

#### `provider add`

register a custom direct-asset provider

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--id` | — | provider id (lowercase) |
| `--url` | — | https asset url |
| `--sha256` | — | asset sha256 pin (64 hex) |
| `--checksums-url` | — | optional https checksums url |
| `--license-hint` | — | gpl\|lgpl\|nonfree\|custom |
| `--mode` | `direct` | direct (default, --sha256 required) \| directory (URL base, checksum.sha256 + naming convention) |
| `--name` | — | software name in artifact file names (directory mode, e.g. ffmpeg) |
| `--apply` | — | actually write providers.toml (default is dry-run) |
| `--dry-run` | — | force a preview without writing providers.toml |

### `resolve`

resolve one provider release into a pinned asset

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--provider` | — | provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id |
| `--track` | — | release track: daily (default) \| stable (experimental; mutually exclusive with daily; switch via upgrade --track) |
| `--target` | — | win64\|linux64\|linuxarm64\|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform) |
| `--variant` | `gpl` | gpl\|lgpl\|nonfree |
| `--linkage` | `static` | static\|shared |
| `--allow-nonfree` | — | accept nonfree binaries (local use only) |
| `--release-line` | — | release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1) |

### `download`

download and verify one pinned asset

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--provider` | — | provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id |
| `--track` | — | release track: daily (default) \| stable (experimental; mutually exclusive with daily; switch via upgrade --track) |
| `--target` | — | win64\|linux64\|linuxarm64\|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform) |
| `--variant` | `gpl` | gpl\|lgpl\|nonfree |
| `--linkage` | `static` | static\|shared |
| `--allow-nonfree` | — | accept nonfree binaries (local use only) |
| `--release-line` | — | release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1) |
| `--release` | — | offline release JSON (skips resolve) |
| `--dir` | — | download directory (absolute) |
| `--max-bytes` | — | per-asset size limit |
| `--min-speed` | — | minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables) |
| `--speed-test` | — | probe live GitHub mirrors and direct connection by real download throughput before downloading |

### `install`

extract a downloaded archive and configure PATH for ffmpeg & one-more-ffmpeg (dry-run by default)

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--provider` | — | provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id |
| `--track` | — | release track: daily (default) \| stable (experimental; mutually exclusive with daily; switch via upgrade --track) |
| `--target` | — | win64\|linux64\|linuxarm64\|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform) |
| `--variant` | `gpl` | gpl\|lgpl\|nonfree |
| `--linkage` | `static` | static\|shared |
| `--allow-nonfree` | — | accept nonfree binaries (local use only) |
| `--release-line` | — | release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1) |
| `--release` | — | offline release JSON (skips resolve) |
| `--artifact` | — | downloaded archive path (absolute) |
| `--min-speed` | — | minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables) |
| `--speed-test` | — | probe live GitHub mirrors and direct connection by real download throughput before downloading |
| `--apply` | — | actually install and configure PATH/env (default is dry-run) |
| `--force` | — | replace an existing install directory |
| `--no-current` | — | do not update the current pointer (also skips env updates) |
| `--emit-trio-lock` | — | write ffmpeg-trio.lock inside the install directory |
| `--no-env` | — | skip PATH, variable, shim and shell rc updates |
| `--no-path` | — | do not modify PATH during environment setup |
| `--no-variables` | — | do not set ONE_MORE_FFMPEG_* variables |
| `--no-shell-rc` | — | do not update shell profiles on POSIX |
| `--system` | — | write system-level environment scope (requires Administrator/root) |
| `--authorize-system` | — | permit system-scope dry-run preview when not elevated |
| `--overwrite-system-ffmpeg` | — | replace system-level ffmpeg/ffprobe/ffplay binaries after backup (requires --system --authorize-system and Administrator/root) |

### `env`

inspect or update managed environment and PATH

#### `env status`

show current pointer, PATH and key variables

#### `env set`

add current/bin to user PATH and set FFmpeg variables

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--apply` | — | actually write (default is dry-run) |
| `--no-path` | — | do not touch PATH |
| `--no-variables` | — | do not touch FFmpeg variables |
| `--no-shell-rc` | — | do not touch ~/.profile (Linux) |
| `--system` | — | write system scope (HKLM / /usr/local/bin + /etc/profile.d); requires elevation |
| `--authorize-system` | — | explicit user consent for system scope when not already elevated |

#### `env unset`

remove managed PATH entries and variables

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--apply` | — | actually write (default is dry-run) |
| `--no-path` | — | do not touch PATH |
| `--no-variables` | — | do not touch FFmpeg variables |
| `--no-shell-rc` | — | do not touch ~/.profile (Linux) |
| `--system` | — | write system scope (HKLM / /usr/local/bin + /etc/profile.d); requires elevation |
| `--authorize-system` | — | explicit user consent for system scope when not already elevated |

#### `env rollback`

restore the previous env state from a journal id

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--journal` | — | journal id |
| `--apply` | — | actually roll back (default is dry-run) |

### `doctor`

check current pointer, trio, PATH and journals (read-only)

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--strict` | — | exit non-zero (OMF-E6006) when the report is unhealthy |

### `uninstall`

remove one managed installation (defaults to current or sole install; dry-run by default)

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--root` | — | installation root under <data-root>/apps |
| `--release` | — | release JSON used to locate the install directory |
| `--provider` | — | provider id (with --release-tag) |
| `--release-tag` | — | release tag (with --provider) |
| `--installation-id` | — | installation_id reported by detect or install |
| `--current` | — | uninstall the active current installation |
| `--unset-env` | — | also unset managed PATH, variables and shims (skipped when another current install remains) |
| `--purge` | — | permanently delete the installation instead of moving it to quarantine (cannot be rolled back) |
| `--apply` | — | actually delete (default is dry-run) |

### `upgrade`

upgrade managed FFmpeg to the latest release (deletes old version unless --save-old)

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--provider` | — | provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id |
| `--track` | — | release track: daily (default) \| stable (experimental; mutually exclusive with daily; switch via upgrade --track) |
| `--target` | — | win64\|linux64\|linuxarm64\|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform) |
| `--variant` | `gpl` | gpl\|lgpl\|nonfree |
| `--linkage` | `static` | static\|shared |
| `--allow-nonfree` | — | accept nonfree binaries (local use only) |
| `--release-line` | — | release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1) |
| `--save-old` | — | keep the previous FFmpeg installation directory instead of deleting it |
| `--dry-run` | — | preview upgrade without downloading, installing, or deleting the previous version |
| `--check` | — | only check whether a newer FFmpeg release is available (no changes) |
| `--force` | — | reinstall even if the latest release matches the current asset sha256 |
| `--root` | — | explicit managed installation root to upgrade from (defaults to current or sole install) |
| `--installation-id` | — | installation_id (from detect or install) to upgrade from |
| `--release` | — | offline release JSON (skips online resolve) |
| `--artifact` | — | downloaded archive path (absolute) |
| `--min-speed` | — | minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables) |
| `--speed-test` | — | probe live GitHub mirrors and direct connection by real download throughput before downloading |
| `--emit-trio-lock` | — | write ffmpeg-trio.lock inside the new install directory |
| `--no-env` | — | skip PATH, variable, shim and shell rc refresh |
| `--no-path` | — | do not modify PATH during environment refresh |
| `--no-variables` | — | do not update ONE_MORE_FFMPEG_* variables |
| `--no-shell-rc` | — | do not update shell profile on Unix |
| `--system` | — | write system environment scope (requires elevation) |
| `--authorize-system` | — | permit system-scope dry-run preview when not elevated |
| `--overwrite-system-ffmpeg` | — | replace system-level ffmpeg/ffprobe/ffplay binaries after backup (requires --system --authorize-system and Administrator/root) |

### `one-key-install-ffmpeg`

resolve, download, install FFmpeg and configure environment in one command

- **别名**：`one-install`、`one-key-install`

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--provider` | — | provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id |
| `--track` | — | release track: daily (default) \| stable (experimental; mutually exclusive with daily; switch via upgrade --track) |
| `--target` | — | win64\|linux64\|linuxarm64\|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform) |
| `--variant` | `gpl` | gpl\|lgpl\|nonfree |
| `--linkage` | `static` | static\|shared |
| `--allow-nonfree` | — | accept nonfree binaries (local use only) |
| `--release-line` | — | release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1) |
| `--release` | — | offline release JSON (skips resolve) |
| `--artifact` | — | downloaded archive path (absolute) |
| `--min-speed` | — | minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables) |
| `--speed-test` | — | probe live GitHub mirrors and direct connection by real download throughput before downloading |
| `--force` | — | replace an existing install directory |
| `--emit-trio-lock` | — | write ffmpeg-trio.lock inside the install directory |
| `--dry-run` | — | preview changes without downloading, installing, or modifying environment |
| `--no-env` | — | skip PATH, variable, shim and shell rc updates |
| `--no-path` | — | do not modify PATH during environment setup |
| `--no-variables` | — | do not set ONE_MORE_FFMPEG_* variables |
| `--no-shell-rc` | — | do not update shell profile on Unix |
| `--system` | — | write system environment scope (requires elevation) |
| `--authorize-system` | — | permit system-scope dry-run preview when not elevated |
| `--overwrite-system-ffmpeg` | — | replace system-level ffmpeg/ffprobe/ffplay binaries after backup (requires --system --authorize-system and Administrator/root) |

### `one-key-uninstall-ffmpeg`

unset environment and uninstall the active managed FFmpeg in one command

- **别名**：`one-uninstall`、`one-key-uninstall`

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--root` | — | explicit installation root under <data-root>/apps (defaults to current or sole install) |
| `--installation-id` | — | installation_id reported by detect or install |
| `--purge` | — | permanently delete the installation instead of moving it to quarantine (cannot be rolled back) |
| `--dry-run` | — | preview environment cleanup and uninstall without modifying files |
| `--no-env` | — | skip removing PATH, variables, shims and shell rc entries |
| `--no-path` | — | do not modify PATH during cleanup |
| `--no-variables` | — | do not unset ONE_MORE_FFMPEG_* variables |
| `--no-shell-rc` | — | do not update shell profile on Unix |
| `--system` | — | remove system environment scope (requires elevation) |
| `--authorize-system` | — | permit system-scope dry-run preview when not elevated |

### `journal`

inspect and roll back install/environment transactions

#### `journal list`

list transaction journals

#### `journal rollback`

roll back one install/uninstall/env transaction

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--journal` | — | journal id |
| `--apply` | — | actually roll back (default is dry-run) |

### `update`

check for a newer OneMoreFFmpeg and optionally self-update (default: dry-run)

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--check` | — | only check for updates without applying (default) |
| `--apply` | — | actually download and install the update |
| `--recover` | — | recover from a self-update interrupted by a crash |
| `--prerelease` | — | include preview/prerelease builds (e.g. v1.2.14-pre1) alongside stable releases |
| `--channel` | — | release channel: stable or prerelease (default: auto; stable builds follow stable, prerelease builds follow prerelease+stable) |
| `--no-completion-refresh` | — | skip automatic refresh of installed shell completions after --apply |

### `serve`

[EXPERIMENTAL] Run Connect-RPC v2 server over local IPC (h2c over Named Pipe / UDS), plaintext http:// (h2c default + HTTP/1.1 Upgrade: h2c; HTTP/1.1 deprecated), or TLS 1.3 https:// / quic:// (Linux & Windows; macOS is client-only)

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--listen` | `local` | listen endpoint: local (Named Pipe/UDS), unix:///path, pipe://name, https://host:port (TLS 1.3 H3+H2), quic://host:port (strict QUIC H3), or http://host:port (h2c default + HTTP/1.1 Upgrade: h2c; requires --insecure-http; legacy aliases h3://, h2://, h2c:// normalized with OMF-W1010) |
| `--insecure-http` | — | explicitly allow plaintext HTTP TCP server (development/LAN testing only; DO NOT expose on public internet) |
| `--tls-cert` | — | path to PEM TLS certificate file for https:// server |
| `--tls-key` | — | path to PEM TLS private key file for https:// server |
| `--tls-self-signed` | — | generate an ephemeral self-signed ECDSA P-256 TLS 1.3 certificate for https:// testing |
| `--tls-ca-out` | — | write generated self-signed PEM certificate to this path so clients can trust it via --tls-ca |
| `--disable-http3` | — | disable UDP/QUIC HTTP/3 listener on https:// server (serve TCP HTTP/2 only) |
| `--disable-http2` | — | [DEPRECATED] disable HTTP/2 (and h2c) listener (forces deprecated HTTP/1.1; will be removed in a future release) |
| `--disable-http1` | — | disable deprecated HTTP/1.1 listener (serve HTTP/3 + HTTP/2 or h2c only) |
| `--auth-token` | — | require Bearer token authentication on /omf.v2.Service/* (prefer env OMF_RPC_TOKEN to avoid shell history exposure) |
| `--max-concurrent` | `16` | maximum concurrent RPC requests |
| `--request-timeout` | `60s` | per-request execution timeout (Go duration, e.g. 30s, 2m) |
| `--idle-timeout` | — | optional auto-shutdown after inactivity (Go duration, e.g. 5m; disabled when empty) |
| `--ready-file` | — | atomically write JSON readiness metadata (endpoint, pid, transport, protocols, codecs) once bound |
| `--default-ffmpeg` | — | default ffmpeg executable path used when a request omits target selectors (env: OMF_DEFAULT_FFMPEG) |
| `--default-dir` | — | default directory containing FFmpeg used when a request omits target selectors (env: OMF_DEFAULT_DIR) |
| `--default-installation-id` | — | default FFmpeg installation ID used when a request omits target selectors (env: OMF_DEFAULT_INSTALLATION_ID) |
| `--default-from-env` | — | resolve default target from ONE_MORE_FFMPEG_DIR, FFMPEG_DIR, or managed current pointer when a request omits target selectors (env: OMF_DEFAULT_FROM_ENV) |

### `client`

[EXPERIMENTAL] Call a running OneMoreFFmpeg Connect-RPC v2 server over local IPC (h2c), h2c/HTTP, or TLS 1.3 QUIC/HTTP/3 -> HTTP/2

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--endpoint` | `local` | server endpoint: local, unix:///path, pipe://name, https://host:port, quic://host:port, or http://host:port (env: OMF_RPC_ENDPOINT; legacy aliases h3://, h2://, h2c:// normalized with OMF-W1010) |
| `--timeout` | `30s` | client request timeout (Go duration, e.g. 10s, 1m) |
| `--rpc-codec` | `json` | Connect-RPC v2 wire codec: json (default), cbor, or ndjson |
| `--auth-token` | — | Bearer token sent via Authorization header (prefer env OMF_RPC_TOKEN to avoid shell history exposure) |
| `--tls-ca` | — | path to PEM CA certificate file to trust for https:// server |
| `--tls-insecure-skip-verify` | — | skip TLS certificate verification (development self-signed testing only) |
| `--disable-http3` | — | disable HTTP/3 (QUIC) and connect over TCP HTTP/2 |
| `--disable-http2` | — | [DEPRECATED] disable HTTP/2 / h2c (forces deprecated HTTP/1.1 fallback; will be removed in a future release) |
| `--disable-http1` | — | disable deprecated HTTP/1.1 fallback (strictly require HTTP/3, HTTP/2, or h2c) |

#### `client ping`

Check server health, negotiated protocol, and metadata via /omf.v2.Service/Ping

#### `client methods`

List Connect-RPC v2 procedures exported by the server

#### `client call`

Invoke any unary Connect-RPC v2 procedure by name, alias, or full path

- **参数**：`<procedure>`

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--params` | — | JSON object passed as request payload, or '-' to read JSON from stdin (on PowerShell prefer --params-file or stdin) |
| `--params-file` | — | read JSON object request payload from a UTF-8 file (recommended on PowerShell to avoid quote stripping) |

#### `client exec`

Execute a OneMoreFFmpeg command on the server (pass args after --)

- **参数**：`-- <command> [args...]`

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--stream` | — | server-stream live NDJSON frames over /omf.v2.Service/ExecStream |

### `mcp`

[EXPERIMENTAL] Read-only Model Context Protocol (MCP) server for AI assistants (stdio or Streamable HTTP)

#### `mcp serve`

[EXPERIMENTAL] Run read-only MCP server over stdio (default) or Streamable HTTP (--listen, pure read-only without Connect-RPC)

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--request-timeout` | `60s` | per-tool execution timeout (Go duration, e.g. 30s, 2m) |
| `--listen` | — | enable pure read-only MCP Streamable HTTP on this endpoint (empty = stdio): local, unix:///path, pipe://name, https://host:port, quic://host:port, or http://host:port (requires --insecure-http) |
| `--mcp-path` | `/mcp` | HTTP route path for MCP Streamable HTTP (default: /mcp; requires --listen) |
| `--stateless` | — | run MCP Streamable HTTP in stateless mode without Mcp-Session-Id (SEP-2567; requires --listen) |
| `--response-format` | `sse` | MCP Streamable HTTP POST response format: sse (text/event-stream, default) or json (application/json; requires --listen) |
| `--session-timeout` | `30m` | idle timeout for stateful MCP HTTP sessions (Go duration, e.g. 30m, 1h; requires --listen) |
| `--stream-keepalive` | `15s` | SSE keep-alive comment interval for long tool calls behind reverse proxies/ngrok/frp (Go duration; requires --listen) |
| `--allowed-hosts` | — | comma-separated Host header allowlist for reverse proxies/tunnels (e.g. '*.ngrok-free.app,mcp.example.com' or '*'; loopback always allowed; requires --listen) |
| `--trusted-origins` | — | comma-separated trusted browser Origins for Cross-Origin Protection (e.g. 'http://localhost:6274'; requires --listen) |
| `--insecure-http` | — | explicitly allow plaintext http:// MCP Streamable HTTP listener (for localhost behind ngrok/frp or LAN testing; requires --listen) |
| `--tls-cert` | — | path to PEM TLS certificate file for https:// MCP listener (requires --listen) |
| `--tls-key` | — | path to PEM TLS private key file for https:// MCP listener (requires --listen) |
| `--tls-self-signed` | — | generate an ephemeral self-signed ECDSA P-256 TLS 1.3 certificate for https:// MCP testing (requires --listen) |
| `--tls-ca-out` | — | write generated self-signed PEM certificate to this path (requires --listen) |
| `--disable-http3` | — | disable UDP/QUIC HTTP/3 listener on https:// MCP server (requires --listen) |
| `--disable-http2` | — | disable HTTP/2 (and h2c) listener on MCP HTTP server (requires --listen) |
| `--disable-http1` | — | disable HTTP/1.1 listener on MCP HTTP server (requires --listen) |
| `--auth-token` | — | require Bearer token authentication on MCP Streamable HTTP (prefer env OMF_MCP_TOKEN or OMF_RPC_TOKEN; requires --listen) |
| `--max-concurrent` | `16` | maximum concurrent MCP HTTP POST tool executions (requires --listen) |
| `--idle-timeout` | — | optional auto-shutdown after HTTP inactivity (Go duration, e.g. 10m; requires --listen) |
| `--ready-file` | — | atomically write JSON readiness metadata (endpoint, mcp_url, mcp_mode, pid, auth_required) once bound (requires --listen) |
| `--default-ffmpeg` | — | default ffmpeg executable path used when a request omits target selectors (env: OMF_DEFAULT_FFMPEG) |
| `--default-dir` | — | default directory containing FFmpeg used when a request omits target selectors (env: OMF_DEFAULT_DIR) |
| `--default-installation-id` | — | default FFmpeg installation ID used when a request omits target selectors (env: OMF_DEFAULT_INSTALLATION_ID) |
| `--default-from-env` | — | resolve default target from ONE_MORE_FFMPEG_DIR, FFMPEG_DIR, or managed current pointer when a request omits target selectors (env: OMF_DEFAULT_FROM_ENV) |

