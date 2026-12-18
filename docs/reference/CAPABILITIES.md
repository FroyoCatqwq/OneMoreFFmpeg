# FFmpeg 能力检查契约

> 状态：v1.3.4 现行（`inspect` / `batch` / `check-args` 均为正式子命令；`common-args` 同时支持 `|` 与 `,` 多参数分隔及 `-s`/`-i` 等隐藏 CLI 参数内置兜底）
> 范围：全量模式支持 19 个 FFmpeg 能力入口（含 `-formats` / `-hwaccels` / `-protocols` / `-bsfs` / `-codecs` / `-buildconf`；除 `-buildconf` 外所有 FFmpeg 调用统一附加 `-hide_banner`），支持单列表、常用参数清单（`options` / `basic` / `long` / `full`）、常用参数单/多表达式查询（`common-args <-arg | [-args1|-args2] | [-args1,-args2]>`）、单 `-h <topic>` 快速查询（含 `formats` / `format=<name>` / `topic -s`），以及复合参数/滤镜链解析（`inspect`）、全能力并发批量查询（`batch`）与并发命令实测纠错（`check-args`）；所有能力列表与帮助选项（含缩进枚举/标志可选值 `values` 与滤镜无 `-` AVOptions）均使用**完整可读标志**取代单字母代码，附带带锚点的 FFmpeg 官方文档页链接（参照 `https://ffmpeg.org/documentation.html` 与 `https://ffmpeg.org/ffmpeg-all.html`）；调用的 `ffmpeg` 命令行默认不展示，开启日志（`--log-level info|debug|trace`）时输出到 stderr，JSON 可选字段 `command_line` 始终可供下游读取；默认不输出 `raw`，指定 `--raw` 时附带 `raw`
> 原则：原样调用 FFmpeg、结构化解析、可读标志展开、保留原文哈希
> 实现入口：`internal/feature/capabilities/`；CLI：`capabilities` 及子命令（`all` / `list` / `options` / `common-args` / `topic` / `inspect` / `batch` / `check-args` / `encoders` / `decoders` / `codecs` / `filters` / `formats` / `muxers` / `demuxers` / `devices` / `hwaccels` / `protocols` / `bsfs` / `pix-fmts` / `layouts` / `sample-fmts` / `buildconf`）
> 输出契约：[`CLI_SCHEMA.md`](CLI_SCHEMA.md)、[`schemas/examples/capabilities.example.json`](schemas/examples/capabilities.example.json)、[`schemas/examples/capability-list.example.json`](schemas/examples/capability-list.example.json)、[`schemas/examples/capability-help.example.json`](schemas/examples/capability-help.example.json)、[`schemas/examples/capabilities-inspect.example.json`](schemas/examples/capabilities-inspect.example.json)、[`schemas/examples/capabilities-batch.example.json`](schemas/examples/capabilities-batch.example.json)、[`schemas/examples/capabilities-check-args.example.json`](schemas/examples/capabilities-check-args.example.json)

---

## 1. v1 公开能力命令（19 项）

| 参数 | 输出主题 | 结构化字段 | 对应 FFmpeg 官方文档 |
|---|---|---|---|
| `-hide_banner -L` | license | `license` | `https://ffmpeg.org/documentation.html` |
| `-hide_banner -license` | license | `license` | `https://ffmpeg.org/documentation.html` |
| `-hide_banner -h <topic>` | help topic | `help[topic]` / `capability-help/v1` | 按 topic 映射（见 §3） |
| `-hide_banner -version` | version | `version.*` | `https://ffmpeg.org/documentation.html` |
| `-hide_banner -formats` | formats | `formats[]` | `https://ffmpeg.org/ffmpeg-formats.html` |
| `-hide_banner -muxers` | muxers | `muxers[]` | `https://ffmpeg.org/ffmpeg-formats.html` |
| `-hide_banner -demuxers` | demuxers | `demuxers[]` | `https://ffmpeg.org/ffmpeg-formats.html` |
| `-hide_banner -devices` | devices | `devices[]` | `https://ffmpeg.org/ffmpeg-devices.html` |
| `-hide_banner -decoders` | decoders | `decoders[]` | `https://ffmpeg.org/ffmpeg-codecs.html` |
| `-hide_banner -encoders` | encoders | `encoders[]` | `https://ffmpeg.org/ffmpeg-codecs.html` |
| `-hide_banner -codecs` | codecs | `codecs[]` | `https://ffmpeg.org/ffmpeg-codecs.html` |
| `-hide_banner -filters` | filters | `filters[]` | `https://ffmpeg.org/ffmpeg-filters.html` |
| `-hide_banner -hwaccels` | hwaccels | `hwaccels[]` | `https://ffmpeg.org/ffmpeg.html` |
| `-hide_banner -protocols` | protocols | `protocols[]` | `https://ffmpeg.org/ffmpeg-protocols.html` |
| `-hide_banner -bsfs` | bsfs | `bsfs[]` | `https://ffmpeg.org/ffmpeg-bitstream-filters.html` |
| `-hide_banner -pix_fmts` | pixel_formats | `pixel_formats[]` | `https://ffmpeg.org/ffmpeg-scaler.html` |
| `-hide_banner -layouts` | channel_layouts | `channel_layouts[]` | `https://ffmpeg.org/ffmpeg-utils.html` |
| `-hide_banner -sample_fmts` | sample_formats | `sample_formats[]` | `https://ffmpeg.org/ffmpeg-utils.html` |
| `-buildconf` | buildconf | `buildconf[]` | `https://ffmpeg.org/general.html` |

注：默认输出精简结构化数据（不含 `raw` 字段）；仅当传入全局 `--raw` 标志时才输出 `raw`。对于原生输出带真实列头的三类列表（`-pix_fmts` / `-sample_fmts` / `-layouts`），人类模式下**默认无需 `--raw`** 即直接输出包含图例、列头、分隔线与解释说明的完整表格（`pix-fmts` 展开可读 `FLAGS`、`sample-fmts` 附带采样布局说明、`layouts` 展开声道数与声道名组合），传入 `--raw` 则切换为 FFmpeg 原生未展开原始表（两者均完整支持 `--match`/`--flags` 过滤且保留图例与表头）；JSON v1 契约保持不变，不暴露内部 `raw_stdout`。

---

## 2. 完整可读标志说明

自 v1.2.4 起，所有能力列表与 `help` AVOptions 的 `flags` 字段不再输出难懂的单字母缩写（如 `VF...D`、`D.VI.S`、`IO..B`、`E..V.....T.`），而是依据 FFmpeg 官方图例展开为逗号分隔的完整可读标签：

- **Encoders / Decoders**：`Video` / `Audio` / `Subtitle` / `Data`、`Frame-level multithreading`、`Slice-level multithreading`、`Codec is experimental`、`Supports draw_horiz_band`、`Supports direct rendering method 1`；
- **Codecs**：`Decoding supported`、`Encoding supported`、`Video codec` / `Audio codec` / `Subtitle codec` / `Data codec` / `Attachment codec`、`Intra frame-only codec`、`Lossy compression`、`Lossless compression`；
- **Filters**：`Timeline support`、`Slice threading`、`Command support`（无标志时省略而非输出 `..`），并将首列流拓扑（如 `V->V`、`|->A`、`A->|`、`V->N`、`AA->A`）同步展开为 `(Video -> Video)`、`(Source -> Audio)`、`(Audio -> Sink)`、`(Video -> Dynamic)`、`(Audio+Audio -> Audio)`；
- **Formats / Muxers / Demuxers / Devices**：`Demuxing supported`、`Muxing supported`、`Is a device`（并正确处理 `-formats` / `-demuxers` 中 `D d kmsgrab` / `D d dshow` 的空格分隔）；
- **Pixel formats**：`Supported input format`、`Supported output format`、`Hardware accelerated format`、`Paletted format`、`Bitstream format`；
- **Protocols**：`Input`、`Output`、`Input, Output`；
- **Help AVOptions（`-h <topic>`）**：`Encoding`、`Decoding`、`Filtering`、`Video`、`Audio`、`Subtitle`、`Export`、`Read-only`、`Bitstream filter`、`Runtime`、`Deprecated`。

`--flags` 过滤支持**逗号分隔 AND 组合**与不区分大小写的可读关键词、单字母简写与属性匹配：
- `encoders` / `decoders` / `codecs`：支持完整标签、位置代码（如 `VF...D`、`D.VI.S`）及单字母/紧凑简写（如 `V`、`A`、`F`、`S`、`X`、`B`、`D`、`E`、`I`、`L`、`VF`、`EVLS`、`Encoding,Video,Lossless`）；
- `filters`：支持能力标志（`Timeline`/`Slice`/`Command`/`T`/`S`/`C`/`TSC`）与流 I/O 拓扑（`Video`/`Audio`/`Source`/`Sink`/`Dynamic`/`V->V`/`A->A`/`|->V`/`V->|`，可组合如 `--flags Video,Timeline`）；
- `formats` / `muxers` / `demuxers` / `devices`：精确区分 `Muxing`（`E`）与 `Demuxing`（`D`）、`Device`（`d`），避免 `muxing` 误命中 `Demuxing supported`；
- `pixel_formats`：支持 `I`/`O`/`H`/`P`/`B`（`input`/`output`/`hardware`/`paletted`/`bitstream`）、精确位深模式（`8-8-8`、`10-10-10`、`8-8-8-8`）、单分量位深（`10bit`、`10`）、`12bpp` 与 `3ch`/`4ch`（可组合如 `--flags I,O,8-8-8`）；
- `sample_formats` / `channel_layouts`：支持 `planar`/`interleaved`/`float`/`signed`/`unsigned`/`16bit`/`32bit` 与声道名/声道数（`LFE`、`6ch`、`2ch`）；
- 无标志列的类别（`hwaccels`、`bsfs`、`buildconf`）传入 `--flags` 将返回明确的 `OMF-E7001` 提示（建议改用 `--match`）。

自 `v1.3.0-pre11` 起，`formats` / `muxers` / `demuxers` 的 `--match` 同步支持常见容器、图像、音频、字幕及裸码流扩展名别名（如 `mkv`/`mka`/`mks`、`jpg`/`jpeg`、`png`、`jxl`/`jpegxl`、`ts`/`m2ts`/`mts`、`wmv`/`wma`、`rmvb`、`vtt`、`pgs`、`heic`、`y4m`、`h265`/`h266` 等），在命中真实 FFmpeg 封装/解封装条目的同时通过人类 `hint:` 行与可选 JSON 字段 `match_hints[]` 说明实际 muxer/demuxer 及典型编码器。传入 `--raw` 时仍可获取 FFmpeg 原始输出文本。

---

## 3. Help Topic、常用参数与 FFmpeg 官方文档锚点映射

`-h [topic]` 允许的 topic allowlist（含带锚点的官方文档链接）：

- `basic`（别名 `common`，对应 `ffmpeg -hide_banner -h` 基础常用参数）→ `https://ffmpeg.org/ffmpeg-all.html#Options`
- `long`（对应 `ffmpeg -hide_banner -h long` 常用与高级 CLI 参数）→ `https://ffmpeg.org/ffmpeg-all.html#Options`
- `full`（对应 `ffmpeg -hide_banner -h full` 全部 CLI 参数与 AVOptions）→ `https://ffmpeg.org/ffmpeg-all.html`
- `formats`（别名 `format`，从带缓存的 `ffmpeg -hide_banner -h full` 提取通用 `AVFormatContext AVOptions`）→ `https://ffmpeg.org/ffmpeg-formats.html#Format-Options`
- `format=<name>` / `formats=<name>`（自动合并查询 `muxer=<name>` + `demuxer=<name>`，因为 FFmpeg 原生 `-h` 不支持 `format=<name>`；亦支持 `mkv`/`jpg`/`png`/`jxl`/`ts`/`wmv`/`rmvb`/`vtt`/`pgs` 等常见扩展名别名回退解析）→ `https://ffmpeg.org/ffmpeg-formats.html#<resolved>`
- `encoder=<name>` / `decoder=<name>` → `https://ffmpeg.org/ffmpeg-codecs.html#<name>`
- `filter=<name>` → `https://ffmpeg.org/ffmpeg-filters.html#<name>`
- `muxer=<name>` / `demuxer=<name>` → `https://ffmpeg.org/ffmpeg-formats.html#<name>`
- `bsf=<name>` → `https://ffmpeg.org/ffmpeg-bitstream-filters.html#<name>`
- `protocol=<name>` → `https://ffmpeg.org/ffmpeg-protocols.html#<name>`
- `common-args=-<arg>` / `common-args=[-<arg1>|-<arg2>]` / `common-args=[-<arg1>,-<arg2>]`（参数专用 topic，需带前导 `-`，同时支持 `|` 与 `,` 分隔；另外 `topic -s` 等以 `-` 开头的输入会自动路由至 `common-args=-s`）→ 按命中的 CLI 分区、`AVCodecContext` / `AVFormatContext`、内置隐藏参数目录或组件自动映射对应手册与锚点；若仅传 `common-args` 未带 `=<expr>`，直接返回 `OMF-E2005` 提示补充具体参数

不在 allowlist 的 topic 直接拒绝（`OMF-E2005`），防止参数注入。

- `capabilities common-args <-arg | [-args1|-args2] | [-args1,-args2]> [--help-topic <topic>]` 支持直接传入带 `-` 的单个 FFmpeg 参数（免 `--`）或方括号 `|` / `,` 分隔的多参数列表（如 `[-bufsize|-crf]`、`[-bufsize,-crf]`、`[-c:v|-b:v|-ac]`；暂不解析 `-vf yadif` 等带空格/值复合表达式，缺省参数、遗漏 `-`、空分段如 `[-bufsize,]` 或非法列表格式返回 `OMF-E7001` 明确提示）：
  1. 自动拆解并解释流限定符 `:<stream_spec>`（如 `-c:v` / `-b:a:0`）及常见别名关联（如 `-c:v`↔`-vcodec`、`-vf`↔`-filter:v`、`-vb`↔`-b:v`）；
  2. 先查询 `-h long`，若命中编码器/上下文专属参数（如 `-bufsize`、`-crf`、`-probesize`）或码控桥接参数（如 `-b:v`、`-profile`、`-g`）则自动从 `-h full`（带缓存）补充 `AVCodecContext` / `AVFormatContext` / 编码器专属 `AVOptions`，并过滤掉非 `-` 开头的滤镜局部参数避免混淆；对新版 FFmpeg `-h` 输出中省略的高频隐藏参数（如 `-s`、`-i`、`-aq`、`-vq`、`-vsync`、`-no<bool>` 等）由 `common_args_builtin.go` 自动兜底提供权威说明与文档锚点；
  3. 可选 `--help-topic <topic>` 将检索收窄至单一上下文（如 `capabilities common-args -crf --help-topic encoder=libx264`）；JSON 输出继续沿用冻结的 `capability-help/v1` 契约，附带可选 `query`/`queries`/`normalized_arg`/`stream_specifier`/`stream_target`/`aliases` 字段。
- `capabilities options [basic|long|full]`（别名 `common`，默认 `long`）、`capabilities topic <topic>` 与 `capabilities --help-topic <topic>` 仅执行单条 `ffmpeg -hide_banner -h [topic]` 命令，支持 `--match <子串>` 按分组/名称/类型/标志/说明/枚举值过滤，并在人类输出与 JSON `docs_url` 字段中给出对应的带锚点 FFmpeg 官方文档链接及总索引 `https://ffmpeg.org/documentation.html`。
- `parseHelpTopic` 同时解析：
  1. 通用 CLI 常用参数分区（如 `Global options`、`Per-file options`、`Per-stream options`、`Video options`、`Audio options`、`Subtitle options` 等）及其选项；
  2. 带 `-` 的组件 AVOptions（编码器/解码器/封装器/解封装器/协议/BSF/`AVCodecContext` 等）与不带 `-` 的滤镜 AVOptions（如 `filter=scale`），并自动从说明中提取结构化 `default`、`min`、`max` 字段（保持原 `description` 完整不变）；
  3. 选项下缩进的枚举常量与位掩码可选值（`values[]`：名称 `name`、数值 `value`、完整可读标志 `flags`、说明 `description`），人类模式下缩进展示，JSON 模式下以可选字段兼容冻结 v1 契约；
  4. 组件头部的结构化音视频约束与封装默认值（`supported_pixel_formats`、`supported_framerates`、`supported_hw_devices`、`supported_sample_rates`、`supported_sample_formats`、`supported_channel_layouts`、`muxer_defaults`）。

---

## 3.1 复合参数解析（`capabilities inspect`）与批量查询（`capabilities batch`）

自 `v1.2.14` 起正式提供两个独立能力子命令（不改动原有单条查询命令与已有 `/v1` 契约）：

- **`capabilities inspect <ffmpeg-expr...>`**（别名 `expr`，JSON schema `onemoreffmpeg.capability-inspect/v1`）：
  - 支持直接传入不带 `--` 的复合 FFmpeg 参数片段或单个带引号字符串（内部通过 `github.com/mattn/go-shellwords` 安全分词，禁用环境变量展开与反引号执行），例如 `-vf yadif`、`-vf yadif,crop=640:480,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p -b:v 512k`；
  - **滤镜链拆解与严格参数校验**：完整解析 `;` 多链、`,` 滤镜节点、`[in]`/`[out]` pad 标签、`name@instance` 实例名、`key=value` 与位置参数（自动归并同描述别名槽位，如 `crop` 的 `out_w`/`w` 与 `out_h`/`h`），逐节点调用 `filter=<name>` 匹配选项与枚举值（如 `fps=15:round=down` 命中 `down = 2`）；当某滤镜收到真实 FFmpeg 不接受的参数（如 `crop=640:480:round=down` 或位置参数超界）时，严格对齐真实 FFmpeg 将 `found` 置为 `false`、发出 `OMF-W1002` 警告，并动态查询真实所属滤镜（如 `fps` 的 `round` 定义与 `down = 2` 枚举说明）给出可直接修正的示例；当误用 `,` 分隔滤镜选项（如 `yadif,crop=640:480,round=down` 或 `fps=15,round=down`）时同样自动联动反查并提示改用 `:`；
  - **组件与列表联动**：自动将 `-c:v`/`-vcodec` 路由至 `encoder=<v>`（未命中回退 `decoder=<v>`，特殊识别 `copy`）、`-f` 路由至 `format=<v>`、`-bsf:*` 路由至 `bsf=<v>`、`-pix_fmt`/`-hwaccel`/`-sample_fmt`/`-ch_layout` 路由至对应能力列表查询，其余通用参数回落 `common-args` 并校验枚举值。
- **`capabilities check-args [cmd...] [--cmd C]... [--static-only] [--concurrency N]`**（别名 `check`，JSON schema `onemoreffmpeg.capability-check-args/v1`，自 `v1.3.0-pre7` 新增，`v1.3.0-pre8` 出于安全考虑移除 `--file`）：
  - 基于 `mvdan.cc/sh/v3`（禁用环境变量展开并兼容 Windows 路径）与 `alitto/pond/v2` 有界并发池，对完整或部分 FFmpeg 命令执行静态能力检查（未知参数模糊候选、输入/输出参数位置错放、滤镜链选项错误、编码器专属参数不兼容）+ 默认零副作用临时目录短链实测预检（`--static-only` 仅跑静态校验），并自动生成修正后的 `suggested_command`。
- **`capabilities batch [query...]`**（JSON schema `onemoreffmpeg.capability-batch/v1`）：
  - 覆盖全部能力查询种类，支持位置速写（`encoders,decoders`、`encoder=libx264,decoder=wmv3`、`[-bufsize|-crf]`、`"-vf yadif"`）、显式前缀（`list:`、`topic:`、`options:`、`common-args:`、`inspect:`、`all`）及可重复参数（`--list`、`--topic`、`--options`、`--common-args`、`--inspect`、`--all`），并保留 `demuxer=mov,mp4` 等名称内逗号；
  - 底层结合 `golang.org/x/sync/errgroup`（并发上限 `MaxParallel`）与 `golang.org/x/sync/singleflight` 并发执行并合并重复在途查询，结果严格保持输入顺序；默认容忍局部单项失败并结构化写入 `items[].error`，传入 `--fail-fast` 可在首个错误时立即中止。

---

## 4. 调用规则与解析原则

- 未指定 `--installation-id`/`--dir`/`--ffmpeg` 时自动发现已验证的 `ffmpeg`；存在多个 FFmpeg 时交互终端提示选择，非交互/CI/`--json` 返回候选列表与可执行命令指引；
- 调用 `ffmpeg`/`ffprobe`/`ffplay` 的具体命令行**默认不展示**以保持输出整洁；仅在开启日志（`--log-level info|debug|trace` 或 `config.toml` 配置 `log.level = "debug"|"trace"`，且未指定 `--quiet`）时通过结构化日志写入 stderr（缓存命中也会记录 `exec ffmpeg (cached)`）；JSON 模式下可选字段 `command_line` 始终提供可复现命令且 stderr 默认保持干净；
- 不通过 shell，参数数组直接传递；每个命令独立 timeout 与 context；stdout/stderr 分离；stdout 默认上限 8 MiB；
- 宽松解析、未知行计入 `OMF-W1002`、去重稳定排序、跳过 `-pix_fmts` 表头、`-layouts` 只保留 `Standard channel layouts`、`-buildconf` 采用 Shell 引号感知分词（保持 `--extra-libs='-lgomp -ldl'` 完整不拆裂、多 flag 同行在 `--raw` 中不重复输出）、识别 `-h` 退出码 0 时的“未命中”文本为 `found=false`。
- 除 `-buildconf` 外，所有 `ffmpeg`/`ffprobe`/`ffplay` 调用统一传递 `-hide_banner`；`capabilities` 全量 JSON 的 `commands` 键名仍保持稳定的短键（如 `"-formats"`、`"-encoders"`），`command_line` 字段输出完整可复现命令。

---

## 5. 缓存

缓存路径：`<data-root>/cache/capabilities/`（Windows 默认 `%LOCALAPPDATA%\OneMoreFFmpeg\cache\capabilities`，Linux 默认 `~/.local/share/onemoreffmpeg/cache/capabilities`，可用 `--cache-dir` 覆盖）。

- 缓存规格版本：`capability-commands-v9`（单列表缓存前缀 `list-v2:<kind>:<fingerprint>`，help topic 缓存前缀 `help-v2:<topic>:<fingerprint>`；单列表缓存内部持久化完整 FFmpeg stdout 使缓存命中后 `--raw` 仍可渲染完整原生表格，同时对外部 JSON v1 契约完全透明；旧缓存自动刷新）；
- `--no-cache` 完全不读不写缓存；`--refresh` 忽略旧缓存并重写；
- 父 context 取消/超时或全部命令失败、部分命令异常失败时不写入污染缓存；
- 缓存仍保留 `raw`，使无 `--raw` 与 `--raw` 查询可无缝复用同一份缓存。

---

## 6. 超时与资源限制

| 命令 | 默认超时 |
|---|---:|
| `-version` / `-L` / `-license` / `-hwaccels` / `-buildconf` / `-h` / `-h <topic>`（非 `full`） | 5s |
| `-h full` 及列表类命令 | 15s |

全量 19 项探测默认以最多 4 个并发进程执行（`Collector.MaxParallel`）；显式 `--probe-timeout <秒>` 可覆盖所有单命令超时。

---

## 7. CLI 示例

```text
one-more-ffmpeg capabilities                                       # 自动发现并输出 19 项能力摘要
one-more-ffmpeg capabilities formats --match mp4                   # 查询封装/解封装格式（ffmpeg -hide_banner -formats）
one-more-ffmpeg capabilities encoders --match h264 --flags video   # 单列表查询 + 可读标志过滤
one-more-ffmpeg capabilities options                               # 常用与高级 FFmpeg CLI 参数（ffmpeg -hide_banner -h long）
one-more-ffmpeg capabilities options basic                         # 基础常用 FFmpeg CLI 参数（ffmpeg -hide_banner -h）
one-more-ffmpeg capabilities options --match pix_fmt               # 按关键字搜索常用参数
one-more-ffmpeg capabilities common-args -bufsize                  # 精确查询单个 FFmpeg 参数（自动回落 -h full 命中 AVCodecContext）
one-more-ffmpeg capabilities common-args -s                        # 内置隐藏 CLI 参数兜底（覆盖 -s/-i/-aq/-vsync/-no<bool>）
one-more-ffmpeg capabilities common-args "[-bufsize|-crf]"         # 多参数对比查询（同时支持 [-a|-b] 与 [-a,-b]）
one-more-ffmpeg capabilities common-args "[-bufsize,-crf]"         # 逗号分隔兼容写法（无管道符转义困扰）
one-more-ffmpeg capabilities common-args -c:v                      # 查询带流限定符与别名的常用参数
one-more-ffmpeg capabilities common-args -crf --help-topic encoder=libx264  # 限定编码器上下文查询 -crf
one-more-ffmpeg capabilities --help-topic common-args=-bufsize     # 通过 --help-topic 直接查询单个常用参数
one-more-ffmpeg capabilities topic formats --match probesize       # 通用封装/解封装选项（AVFormatContext AVOptions）
one-more-ffmpeg capabilities topic format=mp4                      # 自动合并查询 muxer=mp4 + demuxer=mp4 与 #mp4 文档锚点
one-more-ffmpeg capabilities --help-topic formats=mp4 --match editlist  # --help-topic 同样支持 formats / format=<name>
one-more-ffmpeg capabilities topic encoder=libopenh264             # 编码器 AVOptions + 缩进枚举值 + #libopenh264 文档锚点
one-more-ffmpeg capabilities topic filter=scale --match matrix     # 滤镜 AVOptions（无 - 前缀）+ 枚举值过滤
one-more-ffmpeg --log-level debug capabilities topic encoder=libx264  # 开启日志查看所执行的 ffmpeg 命令
one-more-ffmpeg capabilities pix-fmts                              # 直接输出含图例、列头、分隔线与可读标志说明的像素格式表
one-more-ffmpeg capabilities pix-fmts --raw                        # 输出 FFmpeg 原生未展开原始表格（含单字母标志）
one-more-ffmpeg capabilities sample-fmts                           # 直接输出含 planar/interleaved 解释的采样格式表
one-more-ffmpeg capabilities layouts                               # 直接输出含声道展开解释的声道布局表
one-more-ffmpeg capabilities --raw topic encoder=libx264           # 附带 FFmpeg 原始输出
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480:round=down   # 检测非法滤镜参数并反查 fps.round=down
one-more-ffmpeg capabilities batch encoders,decoders encoder=libx264,decoder=wmv3   # 并发批量多能力查询
one-more-ffmpeg capabilities batch --list encoders,formats --topic format=mp4 --inspect "-vf yadif"
```

> **提示（静态声明 vs 运行时可运行）**：`capabilities` 反映 FFmpeg 二进制在编译期声明的能力清单；若需验证硬件/软件编解码器、滤镜或输出格式组合在当前主机驱动与硬件下是否**真正可运行、正常出画/出声且字幕正常显示（软字幕与压制硬字幕）**，请使用正式一级命令 `one-more-ffmpeg hardware` 与 `one-more-ffmpeg preflight`（需显式指定 `--all`、`--scope hardware`、`--codec`/`--codecs` 或 `--format <fmt> --codec/--codecs/--all`，默认执行 10 帧高噪 YUY2/高音音频 + `ffprobe`/`ffmpeg` 真画/真声/字幕解码回环验证，支持 `--subtitle-mode` / `--subtitle-format` / `--verify-play` 与码率/分辨率/帧率/像素格式/色彩空间自适应约束，详见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md) 与 [`../guides/USAGE.md`](../guides/USAGE.md)）。
