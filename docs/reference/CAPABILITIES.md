# FFmpeg 能力检查契约

> 状态：v1.2.5 现行，契约已冻结
> 范围：全量模式支持 18 个 FFmpeg 能力入口（含 `-hwaccels` / `-protocols` / `-bsfs` / `-codecs` / `-buildconf`），支持单列表与单 `-h <topic>` 快速查询；所有能力列表与帮助选项均使用**完整可读标志**取代单字母代码，附带 FFmpeg 官方文档页链接（参照 `https://ffmpeg.org/documentation.html`）以及可直接复现的 `ffmpeg` 命令（人类模式 stderr 打印 `running:`、输出附 `command:` 行、JSON 附 `command_line`）；默认不输出 `raw`，指定 `--raw` 时附带 `raw`
> 原则：原样调用 FFmpeg、结构化解析、可读标志展开、保留原文哈希
> 实现入口：`internal/feature/capabilities/`；CLI：`capabilities` 及子命令（`all` / `list` / `topic` / `encoders` / `decoders` / `codecs` / `filters` / `hwaccels` / `protocols` / `bsfs` / `muxers` / `demuxers` / `devices` / `pix-fmts` / `layouts` / `sample-fmts` / `buildconf`）
> 输出契约：[`CLI_SCHEMA.md`](CLI_SCHEMA.md)、[`schemas/examples/capabilities.example.json`](schemas/examples/capabilities.example.json)、[`schemas/examples/capability-list.example.json`](schemas/examples/capability-list.example.json)、[`schemas/examples/capability-help.example.json`](schemas/examples/capability-help.example.json)

---

## 1. v1 公开能力命令（18 项）

| 参数 | 输出主题 | 结构化字段 | 对应 FFmpeg 官方文档 |
|---|---|---|---|
| `-L` | license | `license` | `https://ffmpeg.org/documentation.html` |
| `-license` | license | `license` | `https://ffmpeg.org/documentation.html` |
| `-h <topic>` | help topic | `help[topic]` / `capability-help/v1` | 按 topic 映射（见 §3） |
| `-version` | version | `version.*` | `https://ffmpeg.org/documentation.html` |
| `-muxers` | muxers | `muxers[]` | `https://ffmpeg.org/ffmpeg-formats.html` |
| `-demuxers` | demuxers | `demuxers[]` | `https://ffmpeg.org/ffmpeg-formats.html` |
| `-devices` | devices | `devices[]` | `https://ffmpeg.org/ffmpeg-devices.html` |
| `-decoders` | decoders | `decoders[]` | `https://ffmpeg.org/ffmpeg-codecs.html` |
| `-encoders` | encoders | `encoders[]` | `https://ffmpeg.org/ffmpeg-codecs.html` |
| `-codecs` | codecs | `codecs[]` | `https://ffmpeg.org/ffmpeg-codecs.html` |
| `-filters` | filters | `filters[]` | `https://ffmpeg.org/ffmpeg-filters.html` |
| `-hwaccels` | hwaccels | `hwaccels[]` | `https://ffmpeg.org/ffmpeg.html` |
| `-protocols` | protocols | `protocols[]` | `https://ffmpeg.org/ffmpeg-protocols.html` |
| `-bsfs` | bsfs | `bsfs[]` | `https://ffmpeg.org/ffmpeg-bitstream-filters.html` |
| `-pix_fmts` | pixel_formats | `pixel_formats[]` | `https://ffmpeg.org/ffmpeg-scaler.html` |
| `-layouts` | channel_layouts | `channel_layouts[]` | `https://ffmpeg.org/ffmpeg-utils.html` |
| `-sample_fmts` | sample_formats | `sample_formats[]` | `https://ffmpeg.org/ffmpeg-utils.html` |
| `-buildconf` | buildconf | `buildconf[]` | `https://ffmpeg.org/general.html` |

注：默认输出精简结构化数据（不含 `raw` 字段）；仅当传入全局 `--raw` 标志时才输出 `raw`。

---

## 2. 完整可读标志说明

自 v1.2.4 起，所有能力列表与 `help` AVOptions 的 `flags` 字段不再输出难懂的单字母缩写（如 `VF...D`、`D.VI.S`、`IO..B`、`E..V.....T.`），而是依据 FFmpeg 官方图例展开为逗号分隔的完整可读标签：

- **Encoders / Decoders**：`Video` / `Audio` / `Subtitle` / `Data`、`Frame-level multithreading`、`Slice-level multithreading`、`Codec is experimental`、`Supports draw_horiz_band`、`Supports direct rendering method 1`；
- **Codecs**：`Decoding supported`、`Encoding supported`、`Video codec` / `Audio codec` / `Subtitle codec` / `Data codec` / `Attachment codec`、`Intra frame-only codec`、`Lossy compression`、`Lossless compression`；
- **Filters**：`Timeline support`、`Slice threading`、`Command support`（无标志时省略而非输出 `..`），并将首列流拓扑（如 `V->V`、`|->A`、`A->|`、`V->N`、`AA->A`）同步展开为 `(Video -> Video)`、`(Source -> Audio)`、`(Audio -> Sink)`、`(Video -> Dynamic)`、`(Audio+Audio -> Audio)`；
- **Muxers / Demuxers / Devices**：`Demuxing supported`、`Muxing supported`、`Is a device`（并正确处理 `-demuxers` 中 `D d kmsgrab` 的空格分隔）；
- **Pixel formats**：`Supported input format`、`Supported output format`、`Hardware accelerated format`、`Paletted format`、`Bitstream format`；
- **Protocols**：`Input`、`Output`、`Input, Output`；
- **Help AVOptions（`-h <topic>`）**：`Encoding`、`Decoding`、`Filtering`、`Video`、`Audio`、`Subtitle`、`Export`、`Read-only`、`Bitstream filter`、`Runtime`、`Deprecated`。

`--flags` 过滤支持不区分大小写的可读关键词（如 `--flags video`、`--flags "Frame-level"`、`--flags hardware`、`--flags timeline`），同时也兼容传统紧凑代码（如 `--flags IO`、`--flags DE`）。传入 `--raw` 时仍可获取 FFmpeg 原始输出文本。

---

## 3. Help Topic 与 FFmpeg 官方文档映射

`-h <topic>` 允许的 topic allowlist：

- `full` / `long` → `https://ffmpeg.org/ffmpeg-all.html`
- `encoder=<name>` / `decoder=<name>` → `https://ffmpeg.org/ffmpeg-codecs.html`
- `filter=<name>` → `https://ffmpeg.org/ffmpeg-filters.html`
- `muxer=<name>` / `demuxer=<name>` → `https://ffmpeg.org/ffmpeg-formats.html`
- `bsf=<name>` → `https://ffmpeg.org/ffmpeg-bitstream-filters.html`
- `protocol=<name>` → `https://ffmpeg.org/ffmpeg-protocols.html`

不在 allowlist 的 topic 直接拒绝（`OMF-E2005`），防止参数注入。`capabilities --help-topic <topic>` 或 `capabilities topic <topic>` 仅执行单条 `ffmpeg -h <topic>` 命令，并在人类输出与 JSON `docs_url` 字段中给出对应的 FFmpeg 官方文档链接及总索引 `https://ffmpeg.org/documentation.html`。

---

## 4. 调用规则与解析原则

- 未指定 `--installation-id`/`--dir`/`--ffmpeg` 时自动发现已验证的 `ffmpeg`；存在多个 FFmpeg 时交互终端提示选择，非交互/CI/`--json` 返回候选列表与可执行命令指引；
- 人类非 `--quiet` 模式下，实际调用每个 `ffmpeg` 命令前会在 stderr 打印 `running: <shell-quoted command>`，能力输出（包括缓存命中）也会展示 `command: <shell-quoted command>`，JSON 模式下通过可选 `command_line` 字段提供可复现命令且 stderr 保持干净；
- 不通过 shell，参数数组直接传递；每个命令独立 timeout 与 context；stdout/stderr 分离；stdout 默认上限 8 MiB；
- 宽松解析、未知行计入 `OMF-W1002`、去重稳定排序、跳过 `-pix_fmts` 表头、`-layouts` 只保留 `Standard channel layouts`、识别 `-h` 退出码 0 时的“未命中”文本为 `found=false`。

---

## 5. 缓存

缓存路径：`<data-root>/cache/capabilities/`（Windows 默认 `%LOCALAPPDATA%\OneMoreFFmpeg\cache\capabilities`，Linux 默认 `~/.local/share/onemoreffmpeg/cache/capabilities`，可用 `--cache-dir` 覆盖）。

- 缓存规格版本：`capability-commands-v6`（纳入 18 项命令、完整可读标志、可复现 `command_line` 与官方文档链接；缓存命中时会按当前 `ffmpeg` 路径刷新 `command_line`，旧缓存因 fingerprint 变化自动刷新）；
- `--no-cache` 完全不读不写缓存；`--refresh` 忽略旧缓存并重写；
- 父 context 取消/超时或全部命令失败、部分命令异常失败时不写入污染缓存；
- 缓存仍保留 `raw`，使无 `--raw` 与 `--raw` 查询可无缝复用同一份缓存。

---

## 6. 超时与资源限制

| 命令 | 默认超时 |
|---|---:|
| `-version` / `-L` / `-license` / `-hwaccels` / `-buildconf` / `-h <topic>` | 5s |
| 其余列表类命令 | 15s |

全量 18 项探测默认以最多 4 个并发进程执行（`Collector.MaxParallel`）；显式 `--probe-timeout <秒>` 可覆盖所有单命令超时。

---

## 7. CLI 示例

```text
one-more-ffmpeg capabilities                                       # 自动发现并输出 18 项能力摘要
one-more-ffmpeg capabilities encoders --match h264 --flags video   # 单列表查询 + 可读标志过滤
one-more-ffmpeg capabilities topic encoder=libx264                 # 单 topic 查询 + AVOptions 可读标志 + 官方文档链接
one-more-ffmpeg capabilities --help-topic filter=scale_cuda --json # JSON 模式（capability-help/v1）
one-more-ffmpeg capabilities --raw topic encoder=libx264           # 附带 FFmpeg 原始输出
```
