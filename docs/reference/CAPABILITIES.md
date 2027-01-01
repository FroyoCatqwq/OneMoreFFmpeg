# FFmpeg 能力检查契约（v1.4 / 契约 v2）

> **文档定位**：FFmpeg 能力探测与诊断权威规范（19 项入口 / `profile` / `options` / `common-args` / `topic` / `inspect` / `batch` / `check-args`） · **适用版本**：`v1.4.13`（契约 v2 `omf.capabilities/v2`） · **实现入口**：`internal/feature/capabilities/`
>
> **设计原则**：原样调用 FFmpeg（除 `-buildconf` 外统一附加 `-hide_banner`）、结构化解析、完整可读标志展开、保留原文哈希；
>
> 默认不输出 `raw`（`--raw` 开启），命令行默认隐藏并在 `--log-level info|debug|trace` 时写 stderr（结构化输出支持 `--output-format json|ndjson|cbor|cbor-seq`、`--detail compact|standard|full` 与实验性 `--where`）。
>
> 输出契约见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md) 与 [`schemas/README.md`](schemas/README.md)；历史 v1 契约见 [`archive/CLI_SCHEMA_V1.md`](archive/CLI_SCHEMA_V1.md)。

## 1. 公开能力命令（19 项）

| 参数 | 输出主题 | 结构化字段 | 对应 FFmpeg 官方文档 |
|---|---|---|---|
| `-hide_banner -L` | license | `license` | `https://ffmpeg.org/documentation.html` |
| `-hide_banner -license` | license | `license` | `https://ffmpeg.org/documentation.html` |
| `-hide_banner -h <topic>` | help topic | `help[topic]`（v2 `omf.capabilities/v2`） | 按 topic 映射（见 §3） |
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

注：默认输出精简结构化数据（不含 `raw` 字段）；仅当传入全局 `--raw` 标志时才输出 `raw`。

对于原生输出带真实列头的三类列表（`-pix_fmts` / `-sample_fmts` / `-layouts`），
人类模式下**默认无需 `--raw`** 即直接输出包含图例、列头、分隔线与解释说明的完整表格（`pix-fmts` 展开可读 `FLAGS`、`sample-fmts` 附带采样布局说明、`layouts` 展开声道数与声道名组合），
传入 `--raw` 则切换为 FFmpeg 原生未展开原始表（两者均完整支持 `--match`/`--flags` 过滤且保留图例与表头）；

v2 结构化输出（`--output-format json|ndjson|cbor|cbor-seq`，默认 `--detail compact`，按需 `--detail standard|full`）不暴露内部 `raw_stdout`；历史 v1 契约已归档至 [`archive/CLI_SCHEMA_V1.md`](archive/CLI_SCHEMA_V1.md)。

---

## 2. 完整可读标志说明

自 v1.2.4 起，所有能力列表与 `help` AVOptions 的 `flags` 字段不再输出难懂的单字母缩写（如 `VF...D`、`D.VI.S`、`IO..B`、`E..V.....T.`），而是依据 FFmpeg 官方图例展开为逗号分隔的完整可读标签：

- **Encoders / Decoders**：`Video` / `Audio` / `Subtitle` / `Data`、`Frame-level multithreading`、
  `Slice-level multithreading`、`Codec is experimental`、`Supports draw_horiz_band`、
  `Supports direct rendering method 1`；
- **Codecs**：`Decoding supported`、`Encoding supported`、
  `Video codec` / `Audio codec` / `Subtitle codec` / `Data codec` / `Attachment codec`、`Intra frame-only codec`、
  `Lossy compression`、`Lossless compression`；
- **Filters**：`Timeline support`、`Slice threading`、`Command support`（无标志时省略而非输出 `..`），
  并将首列流拓扑（如 `V->V`、`|->A`、`A->|`、`V->N`、`AA->A`）同步展开为 `(Video -> Video)`、`(Source -> Audio)`、`(Audio -> Sink)`、`(Video -> Dynamic)`、`(Audio+Audio -> Audio)`；
- **Formats / Muxers / Demuxers / Devices**：`Demuxing supported`、`Muxing supported`、`Is a device`（并正确处理 `-formats` / `-demuxers` 中 `D d kmsgrab` / `D d dshow` 的空格分隔）；
- **Pixel formats**：`Supported input format`、`Supported output format`、`Hardware accelerated format`、`Paletted format`、`Bitstream format`；
- **Protocols**：`Input`、`Output`、`Input, Output`；
- **Help AVOptions（`-h <topic>`）**：`Encoding`、`Decoding`、`Filtering`、`Video`、`Audio`、`Subtitle`、`Export`、`Read-only`、`Bitstream filter`、`Runtime`、`Deprecated`。

`--flags` 过滤支持**逗号分隔 AND 组合**与不区分大小写的可读关键词、单字母简写与属性匹配：
- `encoders` / `decoders` / `codecs`：支持完整标签、位置代码（如 `VF...D`、`D.VI.S`）、单字母/紧凑简写（如 `V`、`A`、`F`、`S`、`X`、`B`、`D`、`E`、`I`、`L`、`VF`、`EVLS`、`Encoding,Video,Lossless`），以及 `encoders`/`decoders` 的 `Hardware`/`hw`/`Software`/`sw` 加速分类过滤（如 `--flags Video,Hardware`、`--flags Video,Software`）；
- `filters`：支持能力标志（`Timeline`/`Slice`/`Command`/`T`/`S`/`C`/`TSC`）、硬件/软件分类（`Hardware`/`hw`/`Software`/`sw`，覆盖 `_cuda`/`_opencl`/`_vaapi`/`_vulkan`/`hwupload`/`hwdownload`/`hwmap` 等）与流 I/O 拓扑（`Video`/`Audio`/`Source`/`Sink`/`Dynamic`/`V->V`/`A->A`/`|->V`/`V->|`，可组合如 `--flags Video,Timeline`、`--flags Video,Hardware`）；
- `formats` / `muxers` / `demuxers` / `devices`：精确区分 `Muxing`（`E`）与 `Demuxing`（`D`）、`Device`（`d`），避免 `muxing` 误命中 `Demuxing supported`；
- `protocols`：支持可读标签 `Input`/`Output`/`In`/`Out`/`Input,Output`/`both` 与不区分大小写紧凑简写 `I`/`O`/`IO`；
- `pixel_formats`：支持 `I`/`O`/`H`/`P`/`B`（`input`/`output`/`hardware`/`software`/`paletted`/`bitstream`）、
  精确位深模式（`8-8-8`、`10-10-10`、`8-8-8-8`）、单分量位深（`10bit`、`10`）、`12bpp` 与 `3ch`/`4ch`（可组合如 `--flags I,O,8-8-8`）；
- `sample_formats` / `channel_layouts`：支持 `planar`/`interleaved`/`float`/`signed`/`unsigned`/`16bit`/`32bit` 与声道名/声道数（`LFE`、`6ch`、`2ch`）；在契约 v2 `standard`/`full` 模式下，`pixel_formats`、`sample_formats` 与 `channel_layouts` 同步输出可读 `explained` 与结构化 `attributes` 字段；
- 无标志列的类别（`hwaccels`、`bsfs`、`buildconf`）传入 `--flags` 将返回明确的 `OMF-E7001` 提示（建议改用 `--match`）。

自 `v1.3.0-pre11` 起，
`formats` / `muxers` / `demuxers` 的 `--match` 同步支持常见容器、图像、音频、字幕及裸码流扩展名别名（如 `mkv`/`mka`/`mks`、`jpg`/`jpeg`、`png`、`jxl`/`jpegxl`、`ts`/`m2ts`/`mts`、`wmv`/`wma`、`rmvb`、`vtt`、`pgs`、`heic`、`y4m`、`h265`/`h266` 等），
在命中真实 FFmpeg 封装/解封装条目的同时通过人类 `hint:` 行与可选 JSON 字段 `match_hints[]` 说明实际 muxer/demuxer 及典型编码器。

传入 `--raw` 时仍可获取 FFmpeg 原始输出文本。

---

## 3. Help Topic、常用参数与 FFmpeg 官方文档锚点映射

`-h [topic]` 允许的 topic allowlist（含带锚点的官方文档链接）：

- `basic`（别名 `common`，对应 `ffmpeg -hide_banner -h` 基础常用参数）→ `https://ffmpeg.org/ffmpeg-all.html#Options`
- `long`（对应 `ffmpeg -hide_banner -h long` 常用与高级 CLI 参数）→ `https://ffmpeg.org/ffmpeg-all.html#Options`
- `full`（对应 `ffmpeg -hide_banner -h full` 全部 CLI 参数与 AVOptions）→ `https://ffmpeg.org/ffmpeg-all.html`
- `formats`（别名 `format`，从带缓存的 `ffmpeg -hide_banner -h full` 提取通用 `AVFormatContext AVOptions`）→ `https://ffmpeg.org/ffmpeg-formats.html#Format-Options`
- `format=<name>` / `formats=<name>`（自动合并查询 `muxer=<name>` + `demuxer=<name>`，因为 FFmpeg 原生 `-h` 不支持 `format=<name>`；
  亦支持 `mkv`/`jpg`/`png`/`jxl`/`ts`/`wmv`/`rmvb`/`vtt`/`pgs` 等常见扩展名别名回退解析）→ `https://ffmpeg.org/ffmpeg-formats.html#<resolved>`
- `encoder=<name>` / `decoder=<name>` → `https://ffmpeg.org/ffmpeg-codecs.html#<name>`
- `filter=<name>` → `https://ffmpeg.org/ffmpeg-filters.html#<name>`
- `muxer=<name>` / `demuxer=<name>` → `https://ffmpeg.org/ffmpeg-formats.html#<name>`
- `bsf=<name>` → `https://ffmpeg.org/ffmpeg-bitstream-filters.html#<name>`
- `protocol=<name>` → `https://ffmpeg.org/ffmpeg-protocols.html#<name>`
- `common-args=-<arg>` / `common-args=[-<arg1>|-<arg2>]` / `common-args=[-<arg1>,-<arg2>]`（参数专用 topic，需带前导 `-`，同时支持 `|` 与 `,` 分隔；另外 `topic -s` 等以 `-` 开头的输入会自动路由至 `common-args=-s`）→ 按命中的 CLI 分区、
  `AVCodecContext` / `AVFormatContext`、内置隐藏参数目录或组件自动映射对应手册与锚点；

  若仅传 `common-args` 未带 `=<expr>`，直接返回 `OMF-E2005` 提示补充具体参数

不在 allowlist 的 topic 直接拒绝（`OMF-E2005`），防止参数注入。

- `capabilities common-args [<-arg | [-args1|-args2] | [-args1,-args2]>] [--help-topic <topic|component>]` 支持直接传入带 `-` 的单个 FFmpeg 参数（免 `--`）或方括号 `|` / `,` 分隔的多参数列表（如 `[-bufsize|-crf]`、`[-bufsize,-crf]`、`[-c:v|-b:v|-ac]`），也支持在传入 `--help-topic <topic|component>` 时**省略 `arg`** 以返回该作用域的全部参数清单；
  暂不解析 `-vf yadif` 等带空格/值复合表达式，缺省参数、遗漏 `-`、空分段如 `[-bufsize,]` 或非法列表格式返回 `OMF-E7001` 明确提示）：
  1. 自动拆解并解释流限定符 `:<stream_spec>`（如 `-c:v` / `-b:a:0`）及常见别名关联（如 `-c:v`↔`-vcodec`、`-vf`↔`-filter:v`、`-vb`↔`-b:v`）；
  2. 先查询 `-h long`，
     若命中编码器/上下文专属参数（如 `-bufsize`、`-crf`、`-probesize`）或码控桥接参数（如 `-b:v`、`-profile`、`-g`）则自动从 `-h full`（带缓存）补充 `AVCodecContext` / `AVFormatContext` / 编码器专属 `AVOptions`，
     并过滤掉非 `-` 开头的滤镜局部参数避免混淆；

     对新版 FFmpeg `-h` 输出中省略的高频隐藏参数（如 `-s`、`-i`、`-aq`、`-vq`、`-vsync`、`-no<bool>` 等）由 `common_args_builtin.go` 自动兜底提供权威说明与文档锚点；
  3. 传入 `--help-topic <topic|component>` 时将检索**严格限定在作用域内**（绝不泄漏全局 `-h full` 噪声），同时支持显式前缀（如 `encoder=libx264`、`filter=scale`、`format=mp4`）与**6 命名空间裸组件名自动消歧**（`encoder` / `decoder` / `filter` / `muxer` / `demuxer` / `protocol`），并对同属双命名空间的组件自动合并（如 `mp4` 合并 `muxer=mp4` + `demuxer=mp4`、编解码同名组件合并 `encoder` + `decoder`）；

     v2 结构化输出（`omf.capabilities/v2`，`compact` 档位亦保留 `installation_id` 与 `fingerprint`）附带结构化 `scope_topic` / `matched_scopes` 以及可选 `query`/`queries`/`normalized_arg`/`stream_specifier`/`stream_target`/`aliases` 字段（历史 v1 对应 `capability-help/v1`）。
- `capabilities options [basic|long|full]`（别名 `common`，默认 `long`）、`capabilities topic <topic>` 与 `capabilities --help-topic <topic>` 仅执行单条 `ffmpeg -hide_banner -h [topic]` 命令，
  支持 `--match <子串>` 按分组/名称/类型/标志/说明/枚举值过滤，
  并在人类输出与 JSON `docs_url` 字段中给出对应的带锚点 FFmpeg 官方文档链接及总索引 `https://ffmpeg.org/documentation.html`。
- `parseHelpTopic` 同时解析：
  1. 通用 CLI 常用参数分区（如 `Global options`、`Per-file options`、`Per-stream options`、`Video options`、`Audio options`、`Subtitle options` 等）及其选项；
  2. 带 `-` 的组件 AVOptions（编码器/解码器/封装器/解封装器/协议/BSF/`AVCodecContext` 等）与不带 `-` 的滤镜 AVOptions（如 `filter=scale`、`filter=aformat`、`filter=buffersink`），原生兼容 FFmpeg 7.1+/8.x 新增数组型 `[<type>]` 语法（含尾随空白填充如 `[<int>     ]` 自动归一化为 `[<int>]`），并自动从说明中提取结构化 `default`、`min`、`max` 字段（保持原 `description` 完整不变）；
  3. 选项下缩进的枚举常量与位掩码可选值（`values[]`：名称 `name`、数值 `value`、完整可读标志 `flags`、说明 `description`），人类模式下缩进展示，v2 JSON `--detail full` 完整保留；
  4. 组件头部的结构化音视频约束与封装默认值（`supported_pixel_formats`、`supported_framerates`、`supported_hw_devices`、`supported_sample_rates`、`supported_sample_formats`、`supported_channel_layouts`、`muxer_defaults`）。

---

## 3.1 聚合画像（`capabilities profile`）、复合参数解析（`capabilities inspect`）、命令校验（`capabilities check-args`）与批量查询（`capabilities batch`）

以下四个独立能力子命令在 `v1.4` 中统一通过 `omf.capabilities/v2` 输出（支持 `--detail compact|standard|full` 与 `--where`；`compact` 档位仍保留 `installation_id` 与 `fingerprint`；历史 v1 schema 名称保留在括号内供归档对照）：

- **`capabilities profile`**（v2 `omf.capabilities/v2`，自 `v1.4.8` 新增；对应 RPC `/omf.v2.Service/CapabilitiesProfile` 与 MCP `ffmpeg_capabilities_profile`）：
  - 单次调用聚合返回目标 FFmpeg 的 `installation_id`、`fingerprint`、版本与可用状态（`status` / `usable`）、全部 15 类能力计数（`counts`）、硬件加速存在性与 `hwaccels` 列表，在 `standard`/`full` 档位附带代表性样例，适合脚本与 AI 代理以极低 token 快速摸清目标机 FFmpeg 构建画像；若全部 15 类底层探测均失败则直接返回真实错误（局部单项失败仍降级输出 `OMF-W1002`）。

- **`capabilities inspect <ffmpeg-expr...>`**（别名 `expr`，v2 `omf.capabilities/v2`，历史 v1：`onemoreffmpeg.capability-inspect/v1`）：
  - 支持直接传入不带 `--` 的复合 FFmpeg 参数片段或单个带引号字符串（内部通过 `github.com/mattn/go-shellwords` 安全分词，禁用环境变量展开与反引号执行），
    例如 `-vf yadif`、`-vf yadif,crop=640:480,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p -b:v 512k`；
  - **滤镜链拆解与严格参数校验**：
    - 完整解析 `;` 多链、`,` 滤镜节点、`[in]`/`[out]` pad 标签、`name@instance` 实例名、`key=value` 与位置参数（自动归并同描述别名槽位，如 `crop` 的 `out_w`/`w` 与 `out_h`/`h`），
      逐节点调用 `filter=<name>` 匹配选项与枚举值（如 `fps=15:round=down` 命中 `down = 2`）；
    - 当某滤镜收到真实 FFmpeg 不接受的参数（如 `crop=640:480:round=down` 或位置参数超界）时，严格对齐真实 FFmpeg 将 `found` 置为 `false`、发出 `OMF-W1002` 警告，
      并动态查询真实所属滤镜（如 `fps` 的 `round` 定义与 `down = 2` 枚举说明）给出可直接修正的示例；
    - 当误用 `,` 分隔滤镜选项（如 `yadif,crop=640:480,round=down` 或 `fps=15,round=down`）时同样自动联动反查并提示改用 `:`；
  - **组件与列表联动**：自动将 `-c:v`/`-vcodec` 路由至 `encoder=<v>`（未命中回退 `decoder=<v>`，特殊识别 `copy`）、`-f` 路由至 `format=<v>`、`-bsf:*` 路由至 `bsf=<v>`、`-pix_fmt`/`-hwaccel`/`-sample_fmt`/`-ch_layout` 路由至对应能力列表查询，
    其余通用参数回落 `common-args` 并校验枚举值。
- **`capabilities check-args [cmd...] [--cmd C]... [--static-only] [--verify-decode] [--probe-subtitle auto|none|text|bitmap] [--concurrency N]`**（别名 `check`，v2 `omf.capabilities/v2`，历史 v1：`onemoreffmpeg.capability-check-args/v1`，自 `v1.3.0-pre7` 新增，`v1.3.0-pre8` 出于安全考虑移除 `--file`，`v1.4.1` 新增 `--verify-decode` 与动态容器建议）：
  - 基于 `mvdan.cc/sh/v3`（禁用环境变量展开并兼容 Windows 路径）与 `alitto/pond/v2` 有界并发池，
    对完整或部分 FFmpeg 命令执行静态能力检查（未知参数模糊候选、输入/输出参数位置错放、滤镜链选项错误、`-filter_complex`/`-lavfi` 引号感知拓扑校验：`invalid_stream_index` / `duplicate_filter_pad` / `unbound_filter_pad`、负向 `-map -0:a` 解析与编码器专属参数不兼容）+ 默认零副作用临时目录短链实测预检（`--static-only` 仅跑静态校验），
    并按编码器原生封装容器动态生成无自相矛盾的 `format_codec_mismatch` 建议与修正后的 `suggested_command`（例如 `rv20` 在 `-f matroska` 失败时不再反向推荐 `.mkv / -f matroska`，而是推荐 `-f rm` / `.rm`）。
  - **1:1 单文件多轨合成探针（BT.709 色彩标注）与 `probe_input_mode` 透明化**：对缺失输入或部分片段（无 `-i`）不再展开为 2 个独立 `lavfi` 输入，而是按批次通过 `singleflight` 复用单文件多轨 `.mkv`（`v:0` + `a:0` + 按 `--probe-subtitle auto|none|text|bitmap` 可选 `s:0` SRT 文本或 PGS 位图字幕），保持输入索引严格 1:1 对齐；合成视频与兜底 `lavfi` 输入均显式附带 BT.709 TV-range 色彩元数据（`setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv` 及输出 `-color_primaries`/`-color_trc`/`-colorspace`/`-color_range`），确保 `zscale` HDR→SDR 色调映射与 `colorspace=all=bt709:trc=bt709` 滤镜链不会因无色彩标签误报 `code 3074`；当实测仍出现色彩空间转换失败（如 `code 3074` / `no path between colorspaces` / `unsupported input primaries/transfer/color`）时，优先归类为专用诊断码 **`colorspace_mismatch`**（高于 `pixel_format_mismatch` 与 `invalid_filter_option`）；每条结果显式输出 `probe_input_mode`（`real_input` / `synthetic` / `mixed` / `lavfi` / `none`，在 `compact` 档位亦可见，支持 `--where` 过滤）。
  - **`--` 参数顺序防呆**：对 `capabilities check-args`/`inspect`/`common-args` 等支持 `--` 的子命令，若将 `--output-format`、`--detail`、`--where` 等 OMF 专属双横线全局标志误置于 `--` 之后，将直接返回 `OMF-E7001` 并附带正确顺序示例，避免被静默当作 FFmpeg 参数吞掉。
  - **分页计数守恒（`capabilities list` / `check-args`）**：`CapabilityListView.total` 恒等于所有激活筛选（`--match` / `--flags` / `--where`）后的命中总数（0 命中显式序列化 `total: 0`），筛选前原始总数由 `total_unfiltered` 独立给出；`CapabilityCheckArgsView` 在分页/筛选时保持 `total == valid + invalid` 并同步输出 `next_cursor`。
  - **`--verify-decode`（可选，v1.4.1 新增）**：在编码探针退出码为 0 后，自动追加第二段解码回环校验（`ffmpeg -hide_banner -loglevel error -xerror -i <outFile> -f null -`），捕获「封装成功但因缺失 FourCC/extradata 导致无法解码」的伪成功组合（如 `-c:v rv20 -f avi`），返回 `decode_status=failed` 与诊断码 `decode_roundtrip_failed`；对 `null`/`md5`/`pcm_*` 等不可解码 sink 封装器自动标记 `decode_status=skipped`。同步支持 MCP `verify_decode` 参数及 `--where` 字段 `decode_status` / `decode_duration_ms`。
  - **实测沙箱防护（v1.4.9–v1.4.13 加固）**：默认实测探针自动拦截会写盘或发起外联的危险参数与操作符，包括写文件标志（`-report`/`-progress`/`-vstats_file`/`-passlogfile`/`-hls_*`/`-init_seg_name`/`-media_seg_name` 等）、FFmpeg 7+ `-/<opt>` 读文件标志与 `-filter_complex_script`/`-filter_script`、外部输出复用器（`tee`/`fifo`）、网络与嵌套协议（`http(s)://`/`rtmp(s)://`/`smb://`/`cifs://`/`pipe:`/`file://`/`concat:` 等）、Windows/SMB UNC 及混合斜杠路径（`\\`/`//`/`\/`/`/\`，防止 `os.Stat` 触发 Windows NTLM 握手）以及滤镜文件/IPC 操作符（`movie=`/`amovie=`/`textfile=`/`subtitles=`/`ass=`/`lut3d=`/`sendcmd`/`zmq`）。
- **`capabilities batch [query...] [--count-only]`**（v2 `omf.capabilities/v2`，历史 v1：`onemoreffmpeg.capability-batch/v1`）：
  - 传入 `--count-only`（RPC/MCP 为 `count_only: true`）时，批量中的 `list` 类查询仅返回总条目数与硬件条目数而不展开逐行明细，且在响应 `fingerprint` 中区分 `count_only=1`；
  - 覆盖全部能力查询种类，
    支持位置速写（`encoders,decoders`、`encoder=libx264,decoder=wmv3`、`[-bufsize|-crf]`、`"-vf yadif"`）、显式前缀（`list:`、`topic:`、`options:`、`common-args:`、`inspect:`、`all`）及可重复参数（`--list`、`--topic`、`--options`、`--common-args`、`--inspect`、`--all`），
    并保留 `demuxer=mov,mp4` 等名称内逗号；
  - 底层结合 `golang.org/x/sync/errgroup`（并发上限 `MaxParallel`）与 `golang.org/x/sync/singleflight` 并发执行并合并重复在途查询，结果严格保持输入顺序；

    默认容忍局部单项失败并结构化写入 `items[].error`，传入 `--fail-fast` 可在首个错误时立即中止。

---

## 4. 调用规则与解析原则

- 未指定 `--installation-id`/`--dir`/`--ffmpeg` 时自动发现已验证的 `ffmpeg`；存在多个 FFmpeg 时交互终端提示选择，非交互/CI/`--output-format json` 返回候选列表与可执行命令指引；
- 调用 `ffmpeg`/`ffprobe`/`ffplay` 的具体命令行**默认不展示**以保持输出整洁；

  仅在开启日志（`--log-level info|debug|trace`，且未指定 `--quiet`）时通过结构化日志写入 stderr（缓存命中也会记录 `exec ffmpeg (cached)`）；

  JSON 模式下可选字段 `command_line` 始终提供可复现命令且 stderr 默认保持干净；
- 不通过 shell，参数数组直接传递；每个命令独立 timeout 与 context；stdout/stderr 分离；stdout 默认上限 8 MiB；
- 宽松解析、未知行计入 `OMF-W1002`、去重稳定排序、跳过 `-pix_fmts` 表头、`-layouts` 只保留 `Standard channel layouts`、
  `-buildconf` 采用 Shell 引号感知分词（保持 `--extra-libs='-lgomp -ldl'` 完整不拆裂、多 flag 同行在 `--raw` 中不重复输出）、
  识别 `-h` 退出码 0 时的“未命中”文本为 `found=false`。
- 除 `-buildconf` 外，所有 `ffmpeg`/`ffprobe`/`ffplay` 调用统一传递 `-hide_banner`；

  `capabilities` 全量 JSON 的 `commands` 键名仍保持稳定的短键（如 `"-formats"`、`"-encoders"`），`command_line` 字段输出完整可复现命令。

---

## 5. 缓存

缓存路径：`<data-root>/cache/capabilities/`（能力清单，Windows 默认 `%LOCALAPPDATA%\OneMoreFFmpeg\cache\capabilities`，Linux 默认 `~/.local/share/onemoreffmpeg/cache/capabilities`，可用 `--cache-dir` 覆盖）；配套的 FFmpeg 二进制元数据探针缓存位于 `<cache-dir>/detect-probes/`（L1 内存 5m + L2 `.json.zst` 24h，按 `os.Stat` + `EvalSymlinks` 实时失效，并由 `singleflight` 防止并发缓存击穿，详见 [`DETECTION_AND_VALIDATION.md`](DETECTION_AND_VALIDATION.md) 第 8.1 节）。

- 缓存规格版本：`capability-commands-v10`（单列表缓存前缀 `list-v2:<kind>:<fingerprint>`，help topic 缓存前缀 `help-v2:<topic>:<fingerprint>`；单列表缓存内部持久化完整 FFmpeg stdout 使缓存命中后 `--raw` 仍可渲染完整原生表格，同时对外部 v2 契约完全透明；升级后旧缓存自动失效刷新，以吸收 FFmpeg 7.1+/8.x `[<type>]` 数组选项修复）；
- `--no-cache` 同时绕过探测缓存与能力缓存（完全不读不写）；`--refresh` 同样跳过旧探测缓存与能力缓存并重写最新能力结果；
- 父 context 取消/超时、探测结果为 `unusable`、`help` 查询未命中（`found=false`）或全部/部分命令异常失败时不写入负缓存，防止缓存污染与磁盘膨胀；L1 内存池读取返回防御性切片拷贝，保证并发安全；
- 缓存仍保留 `raw`，使无 `--raw` 与 `--raw` 查询可无缝复用同一份缓存；
- `preflight` 的 10 帧短链真实编解码/硬件探测始终实时执行，绝不复用静态缓存结果。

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
one-more-ffmpeg capabilities profile --output-format json          # 单次聚合 15 类能力计数、指纹与硬件画像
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
one-more-ffmpeg capabilities common-args -crf --help-topic libx264 # 支持裸组件名自动消歧，零全局噪声泄漏
one-more-ffmpeg capabilities common-args --help-topic encoder=libx264  # 空 arg 范围查询：列出该作用域全部参数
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
one-more-ffmpeg capabilities batch --list encoders,filters --count-only --output-format json  # 仅返回列表计数
one-more-ffmpeg capabilities batch --list encoders,formats --topic format=mp4 --inspect "-vf yadif"
```

> **提示（静态声明 vs 运行时可运行）**：`capabilities` 反映 FFmpeg 二进制在编译期声明的能力清单；
>
> 若需验证硬件/软件编解码器、滤镜或输出格式组合在当前主机驱动与硬件下是否**真正可运行、正常出画/出声且字幕正常显示（软字幕与压制硬字幕）**，
> 请使用正式一级命令 `one-more-ffmpeg hardware` 与 `one-more-ffmpeg preflight`（自 `v1.4.1` 起零参数直接运行默认 `--scope auto`，探测全部硬件目标 + 常用软件编码基线；也可显式指定 `--all`、`--scope hardware|all`、`--codec`/`--codecs` 或 `--format <fmt> --codec/--codecs/--all`，默认执行 10 帧高噪 YUY2/高音音频 + `ffprobe`/`ffmpeg` 真画/真声/字幕解码回环验证，支持 `--subtitle-mode` / `--subtitle-format` / `--verify-play` 与码率/分辨率/帧率/像素格式/色彩空间自适应约束，详见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md) 与 [`../guides/USAGE.md`](../guides/USAGE.md)）。
