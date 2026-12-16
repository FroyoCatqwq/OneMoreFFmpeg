# OneMoreFFmpeg v1.3.0-pre6 Release Notes

> Prerelease · `2026-12-16` · Built with Go `1.27.5` (`CGO_ENABLED=0`, `GOAMD64=v2`)

`v1.3.0-pre6` 是 `v1.3.0` 的第六批预览版（Prerelease）：确立现代 64 位运行基线（强制 **`x86-64-v2`**、`glibc >= 2.28`、`Windows 10 1809 / Windows Server 2019+`，移除 `i386` 支持），新增 `preflight` 媒体类型行内标签输出、高噪 YUY2 视频与高音可听音频合成压测素材、音频/视频码率约束自适应探测、软字幕（外嵌/封装）与硬字幕（压制）真显画校验（覆盖 **SRT / ASS / WebVTT / mov_text / 蓝光 HDMV PGS / DVD `dvdsub` / DVB `dvbsub`**），完善临时文件即时清理与残留清扫机制，引入 `go-astisub` / `mimetype` / `golang.org/x/mod` 并升级全部 Go / Python / mise 依赖。

## 重点变更

### 1. 平台基线升级与启动期硬门禁
- **强制 `x86-64-v2` 指令集**：GoReleaser、CI 工作流与 `mise.toml` 统一以 `GOAMD64=v2` 编译；启动期由 Go 运行时与 `klauspost/cpuid/v2` 双重校验，拒绝 `x86-64-v1` 与 `i386` 处理器；
- **系统最低基线硬拒绝（`OMF-E1004`）**：
  - Linux 通过 `ebitengine/purego` 零子进程调用 `libc.so.6` 的 `gnu_get_libc_version()`（回退 `ldd --version`）并结合 `golang.org/x/mod/semver` 校验，严格要求 **`glibc >= 2.28`**（与上游 FFmpeg 一致，拒绝低于 2.28 或 musl）；
  - Windows 通过 `golang.org/x/sys/windows` 的 `RtlGetNtVersionNumbers()` 校验，严格要求 **Windows 10 1809 / Windows Server 2019（build 17763）及以上**；
  - 移除 `i386` 架构支持；未来 ARM 仅规划提供 `arm64`（本版本暂不构建 ARM 产物）；
- **`hardware` 与 `doctor` 增强**：`hardware` 展示 `isa=x86-64-v*`、`glibc=<ver>` 或 `build=<num>`；`doctor` 新增 `platform_baseline` 健康检查项。

### 2. `preflight` 媒体类型标签格式化输出
- 人类终端输出采用**行内紧凑媒体标签**并自动计算动态列宽对齐，清晰标示每个编码器属于视频、音频、图像还是字幕：
  ```text
  format compatibility:
    mp4       [video] libx264 + [audio] libmp3lame  supported             617ms
    mp4       [video] libx264 + [audio] aac         supported             615ms
  ```
- `--json` 在 `format_probes[]` 新增向后兼容的 `encoder_details`（`name` / `media_type` / `codec_family`），完整保留既有 `encoders` 与 `media_types`。

### 3. 高噪 YUY2 视频、高音音频与码率约束自适应探测
- **高熵合成压测素材**：视频探针升级为 `testsrc2 + noise=alls=20:allf=t+u + format=yuyv422`（YUY2 4:2:2 噪点画面，无 `noise` 滤镜时优雅回退至 `testsrc2,format=yuyv422`）；音频探针由静音 `anullsrc` 升级为 **1760Hz 高音满幅正弦波**（兼容从 8kHz 窄带语音到 48kHz 全带宽的全部编码器）；
- **编码器码率要求覆盖与动态重试**：内置 `g723_1`（`6300`）、`libopencore_amrnb`（`12.2k`）、`libvo_amrwbenc`（`23.85k`）、`libgsm`/`libgsm_ms`（`13k`）、`libilbc`（`15.2k`）、`sbc`（`328k`）、`dca`（`384k`）、`real_144`（`8k`）、`ac3`/`ac3_fixed`/`eac3`（`192k`）、`mp2`/`mp2fixed`/`libtwolame`（`192k`）、`dnxhd`（`90M`）、`libopenh264`（`500k`）等标准码率画像；失败时自动从 FFmpeg stderr 提取合法码率并重试，在 `note:` 透明标注约束。

### 4. 真画/真声/真字幕（软字幕 + 压制硬字幕 + 多格式字幕）验证
- **视频真出画**：`ffprobe` 校验分辨率 `width > 0 && height > 0` 与可读帧数，`ffmpeg -xerror` 解码附加 `blackdetect` 拦截全黑坏画面；
- **音频真输出**：`ffmpeg -xerror` 解码附加 `volumedetect` 校验实际解码采样数 `n_samples > 0` 且峰值音量 `max_volume > -60 dB`（正确处理滤镜重初始化首条 `n_samples: 0`）；
- **多格式软字幕与压制硬字幕校验**：
  - 新增 `--subtitle-mode soft|burn|both|none`（默认 `soft`）与 `--subtitle-format auto|srt|ass|vtt|pgs|dvdsub|dvbsub`；
  - 文本字幕（**SRT / ASS / WebVTT / mov_text**）由 `github.com/asticode/go-astisub` 合成与解析：软字幕抽取验证非空可显示字幕条，压制硬字幕经 `subtitles`/`ass`（libass）渲染并以 `psnr` 对比无字幕参考流验证像素真实变化；
  - 位图字幕（**蓝光 HDMV PGS `.sup` / DVD `dvdsub` / DVB `dvbsub` / `xsub`**）生成 96×24 可见亮白字幕位图（配合 `-fix_sub_duration` 精准对齐时长）：软字幕经 `overlay + blackdetect` 验证真实显画，压制硬字幕经 `overlay + psnr` 像素差异验证真实压入画面。

### 5. 临时文件即时清理与残留清扫
- 新增 `internal/feature/preflight/tempcleanup.go`：每个并发探针验证完成后立即删除各自临时输出与字幕文件（含 Windows 句柄释放短暂退避重试），退出时 `defer cleanupProbeDir`，并在每次 `preflight` 启动时自动清扫超过 1 小时的历史残留 `omf-preflight-*` 目录。

### 6. 依赖与工具链升级
- 引入 3 个持续维护的纯 Go 库（均满足 `CGO_ENABLED=0`、GPL-3.0 兼容且 6 个月内有新版本）：
  - `github.com/asticode/go-astisub v0.45.0`（MIT）：SRT/ASS/WebVTT 字幕合成与软字幕抽取校验；
  - `github.com/gabriel-vasile/mimetype v1.4.16`（MIT）：字幕/媒体夹具 MIME 检测；
  - `golang.org/x/mod v0.44.0`（BSD-3-Clause）：`semver` 比较 Linux `glibc >= 2.28`；
- 升级 `go-ole v1.3.0`、`lufia/plan9stats` 及全部 Python E2E 依赖（`pytest>=9.2`、`pytest-asyncio>=1.5`、`pytest-xdist>=3.9`、`pytest-timeout>=2.4`、`robotframework>=7.5`、`paramiko>=5.1`），同步更新 `THIRD_PARTY_NOTICES.md`、`third_party/licenses/` 与 ADR 0002。

## 产物与校验

- 裸二进制：`one-more-ffmpeg-v1.3.0-pre6-windows-amd64.exe`、`one-more-ffmpeg-v1.3.0-pre6-linux-amd64`（`GOAMD64=v2`）
- 便携压缩包：`one-more-ffmpeg-v1.3.0-pre6-windows-amd64.zip`、`one-more-ffmpeg-v1.3.0-pre6-linux-amd64.tar.gz`
- 校验与供应链：`SHA256SUMS.txt`、Syft SPDX SBOM（`*.spdx.json`）及 GitHub Build Provenance Attestation
