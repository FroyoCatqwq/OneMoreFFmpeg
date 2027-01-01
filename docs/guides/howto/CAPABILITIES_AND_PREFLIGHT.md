# 上手教程：能力查询、参数诊断与预检（Preflight）

> **所属系列**：[零基础教程总览（HOWTO）](../HOWTO.md) · **适用版本**：`v1.4.13`

装好 FFmpeg 之后，你可以直接把 OneMoreFFmpeg 当作**随身 FFmpeg 百科与命令质检员**，快速确认编码器、滤镜、参数写法、本机硬件加速与短链可播性。

---

## 1. 查能力：这台机器的 FFmpeg 支持什么？

`capabilities` 会自动发现当前生效的 FFmpeg（也可用 `--ffmpeg` / `--dir` 指定任意一份），首次采集后会写入 L1/L2 Zstd 缓存，后续秒开。

```bash
# 查看 19 项能力总览与轻量聚合画像
one-more-ffmpeg capabilities profile --output-format json
one-more-ffmpeg capabilities

# 查特定编码器 / 格式 / 滤镜 / 硬件加速
one-more-ffmpeg capabilities encoders --match h264
one-more-ffmpeg capabilities formats --match mkv
one-more-ffmpeg capabilities filters --flags Video,Timeline
one-more-ffmpeg capabilities hwaccels
```

---

## 2. 查参数：`options` / `common-args` / `topic`

记不清某个 FFmpeg 参数的作用或合法取值时，不用去翻长网页：

```bash
# 查常用参数分区清单
one-more-ffmpeg capabilities options basic --match pix_fmt

# 精确查单个或多个常用参数（必须带前导 '-'）
one-more-ffmpeg capabilities common-args -crf
one-more-ffmpeg capabilities common-args "[-bufsize,-crf]"
one-more-ffmpeg capabilities common-args -crf --help-topic libx264
one-more-ffmpeg capabilities common-args --help-topic encoder=libx264

# 查具体编码器 / 滤镜 / 复用器的详细帮助
one-more-ffmpeg capabilities topic encoder=libx264
one-more-ffmpeg capabilities topic filter=scale
```

---

## 3. 静态体检：`check-args` 检查你的 FFmpeg 命令

跑大型转码前，先用 `check-args` 静态检查命令行是否存在拼写错误、不兼容参数或无效滤镜链（无需真正跑完整转码）：

```bash
one-more-ffmpeg capabilities check-args -- -i input.mp4 -c:v libx264 -crf 23 -c:a aac output.mp4

# 含多路字幕滤镜（如 overlay）或指定合成字幕轨类型（auto|none|text|bitmap）；合成视频帧自动带 BT.709 色彩元数据，适配 zscale/colorspace 校验
one-more-ffmpeg capabilities check-args --probe-subtitle bitmap -- -i input.mp4 -filter_complex "[0:v][0:s:0]overlay[v]" -map "[v]" -c:v libx264 out.mp4

# 需要排查「封装成功但无法解码」的伪成功容器/编码组合时，附加 --verify-decode 做回环解码校验
one-more-ffmpeg capabilities check-args --verify-decode -- -i input.mp4 -c:v rv20 -f avi out.avi
```

也可以对复合参数/滤镜表达式做深度解析（`inspect`）或一次批量查询多项主题（`batch`）：

```bash
one-more-ffmpeg capabilities inspect -- -c:v libx264 -vf "yadif,crop=640:480"
one-more-ffmpeg capabilities batch --topic encoder=libx264 --topic filter=scale
one-more-ffmpeg capabilities batch --list encoders,filters --count-only --output-format json
```

---

## 4. 硬件画像：`hardware`

零 CGO 一键探测本机 CPU/SIMD、GPU（Windows WDDM / Linux DRM / macOS VideoToolbox）与推荐硬解/硬编能力：

```bash
one-more-ffmpeg hardware
one-more-ffmpeg hardware --output-format json --detail compact
```

---

## 5. 短链实测预检：`preflight`

静态看能力还不够放心？`preflight` 会自动生成极短测试流，实际跑一遍目标封装格式、视频/音频编码、硬件加速、软硬字幕或封面图，再回环验证输出文件真正可播：

```bash
# 零参数自动预检（默认 --scope auto：探测硬件目标 + 常用软编基线）
one-more-ffmpeg preflight

# 实测 H.264 + AAC 输出到 MP4 是否全链路可用
one-more-ffmpeg preflight --codecs libx264+aac --format mp4

# 以结构化 JSON 输出，方便脚本判断
one-more-ffmpeg preflight --codecs libx264+aac --format mp4 --output-format json
```

> 完整进阶用法见：[能力、硬件画像与预检手册](../usage/CAPABILITIES_HARDWARE_PREFLIGHT.md) · [能力探测权威参考](../../reference/CAPABILITIES.md)
