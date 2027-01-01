# 使用手册：能力探测、硬件画像与短链预检

> **所属系列**：[完整使用手册总览（USAGE）](../USAGE.md) · **适用版本**：`v1.4.13`

本篇详述 `capabilities` 全部子命令、L1/L2 Zstd 缓存控制、零 CGO 硬件画像（`hardware`）与短链实测预检（`preflight`）。

---

## 1. 能力探测（`capabilities`）

所有 `capabilities` 子命令均支持 `--dir` / `--ffmpeg` / `--installation-id` 指定目标，并共享全局缓存参数（`--cache-dir`、`--no-cache`、`--refresh`、`--probe-timeout`）。

### 1.1 全量摘要与 15 类单列表

支持 15 类单列表：`formats`、`encoders`、`decoders`、`codecs`、`filters`、`hwaccels`、`protocols`、`bsfs`、`muxers`、`demuxers`、`devices`、`pix-fmts`、`layouts`、`sample-fmts`、`buildconf`。

```bash
# 19 项能力全量摘要与轻量聚合画像（15 类计数 + 指纹 + 硬件存在性）
one-more-ffmpeg capabilities profile --output-format json
one-more-ffmpeg capabilities

# 关键字匹配与可读标志过滤（支持逗号 AND 组合与单字母简写）
one-more-ffmpeg capabilities formats --match jpg
one-more-ffmpeg capabilities encoders --match h264 --flags video
one-more-ffmpeg capabilities filters --flags Video,Timeline
one-more-ffmpeg capabilities pix-fmts --flags I,O,8-8-8
one-more-ffmpeg capabilities sample-fmts --flags planar,32bit

# 保留 FFmpeg 原生表格输出（pix-fmts / sample-fmts / layouts）
one-more-ffmpeg capabilities pix-fmts --raw

# 单列表 JSON 输出
one-more-ffmpeg capabilities --only encoders --output-format json
```

### 1.2 参数清单（`options`）、常用参数（`common-args`）与主题帮助（`topic`）

```bash
# 分区查看常用参数（basic / long / full）
one-more-ffmpeg capabilities options
one-more-ffmpeg capabilities options basic --match pix_fmt

# 精确查单个或多个参数（必须带前导 '-'）
one-more-ffmpeg capabilities common-args -bufsize
one-more-ffmpeg capabilities common-args "[-bufsize,-crf]"
one-more-ffmpeg capabilities common-args -c:v
one-more-ffmpeg capabilities common-args -crf --help-topic libx264
one-more-ffmpeg capabilities common-args --help-topic encoder=libx264

# 查看特定编码器 / 滤镜 / 复用器 / 协议的详细选项
one-more-ffmpeg capabilities topic encoder=libx264
one-more-ffmpeg capabilities topic filter=scale
```

### 1.3 深度剖析（`inspect`）、批量查询（`batch`）与命令行诊断（`check-args`）

```bash
# 复合参数与滤镜链深度剖析
one-more-ffmpeg capabilities inspect -- -c:v libx264 -vf "yadif,crop=640:480"

# 一次请求批量查询多项主题
one-more-ffmpeg capabilities batch --topic encoder=libx264 --topic filter=scale --output-format json
one-more-ffmpeg capabilities batch --list encoders,filters --count-only --output-format json

# 静态 + BT.709 色彩标注 1:1 多轨合成短链实测诊断完整 FFmpeg 命令行（含参数拼写、FFmpeg 7.1+/8.x 数组选项、滤镜拓扑、colorspace_mismatch 与 probe_input_mode）
one-more-ffmpeg capabilities check-args -- -i in.mp4 -c:v libx264 -crf 23 -vf "scale=1920:-2" out.mp4

# 显式指定合成字幕轨类型（auto|none|text|bitmap，例如检验 PGS 位图字幕 overlay）
one-more-ffmpeg capabilities check-args --probe-subtitle bitmap -- -i in.mp4 -filter_complex "[0:v][0:s:0]overlay[v]" -map "[v]" -c:v libx264 out.mp4

# 追加解码回环校验（捕获如 rv20 + avi 这类写盘退出码为 0 但无法回读解码的组合）
one-more-ffmpeg capabilities check-args --verify-decode -- -i in.mp4 -c:v rv20 -f avi out.avi
```

### 1.4 L1/L2 Zstd 缓存行为

- **L2 磁盘缓存**：以原子 `.json.zst`（约 30× 压缩比，64 MiB 解压炸弹防护）写入 `<DataRoot>/cache/capabilities/`，按 FFmpeg 二进制内容指纹自动失效。
- **L1 内存缓存**：在常驻进程（`serve` / `mcp serve`）中叠加 `otter/v2` 内存池，热命中比冷读快约 **165–543×**。
- 需要绕过或强制重建时，使用全局 `--no-cache` 或 `--refresh`。

---

## 2. 零 CGO 硬件画像（`hardware`）

`hardware` 在不依赖 CGO 或外部 GPU CLI（如 `nvidia-smi`）的前提下探测 CPU/SIMD、GPU 与平台硬件加速基线：

```bash
one-more-ffmpeg hardware
one-more-ffmpeg hardware --output-format json --detail standard
```

- **Windows**：WDDM `D3DKMT` + PCI/LUID 物理设备去重；
- **Linux**：DRM / sysfs / `ghw`；
- **macOS**：Apple Silicon / VideoToolbox 基线。

---

## 3. 短链实测预检（`preflight`）

`preflight` 通过构造极短合成测试流实际运行 FFmpeg 编码/复用，并回环验证输出文件真正可播，支持视频/音频编码、封装格式、硬件加速、软硬字幕、封面图与 SMB2/3 路径门禁：

```bash
# 零参数自动预检（默认 --scope auto：硬件目标 + 常用软编基线）
one-more-ffmpeg preflight

# 基础软编与封装可播性实测
one-more-ffmpeg preflight --codecs libx264+aac --format mp4

# 结构化 JSON 输出（含探针耗时、实测命令与回环校验结论）
one-more-ffmpeg preflight --codecs libx264+aac --format mp4 --output-format json

# 查看完整预检参数（含硬件加速、字幕、封面图与 SMB 选项）
one-more-ffmpeg preflight --help
```

> 完整能力字段与预检规范见：[能力探测权威参考](../../reference/CAPABILITIES.md) · [CLI 全量参考](../../reference/CLI_REFERENCE.md)
