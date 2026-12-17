# OneMoreFFmpeg v1.3.0-pre2 (Prerelease)

> 发布日期：2026-12-15
> 类型：PRERELEASE（`v1.3.0` 第二批预览版；新增实验性 `one-more-ffmpeg preflight` 短链实测预检、容器 × 编码兼容性校验与 `expr-lang/expr` 声明式硬件加速推荐引擎，欢迎通过 `one-more-ffmpeg update --prerelease --apply` 下载实测反馈）

---

## 核心变更

### 1. `[experimental]` 新增独立一级命令 `one-more-ffmpeg preflight`
- **“声明 vs 真实可运行”短链实测预检**（JSON 契约 `onemoreffmpeg.preflight/v1`，预览期标记 `experimental: true`，人类输出标注 `[experimental]`，稳定后将于 `v1.3.0` 正式版与 `hardware` 一并转正冻结）：
  - **零外部文件、1～2 帧 `lavfi` 短链探测**：所有底层调用严格携带 `-hide_banner`、`256×256` 合成源（音频使用 `anullsrc`）、`-init_hw_device` 真实设备初始化（避免 `lavfi` 下 `-hwaccel` 静默空过）、有界并发（默认 4 并发）与单条默认 3 秒超时；
  - **灵活范围控制**：
    - 默认 `--scope auto`：结合 `hardware` 画像仅实测本机匹配硬件生态 + 核心基线软编（约 1～4 秒）；
    - `--scope hardware`：遍历 FFmpeg 声明的全部硬件加速后端与硬件编码器；
    - `--scope all`：全量覆盖硬件后端、硬件编码器、常用基线软编与关键 GPU/CPU 滤镜；
    - 单点实测：`--encoder` / `--decoder` / `--hwaccel` / `--filter`（支持逗号分隔或重复传参，严格标识符校验防注入）；
  - **四态状态与结构化失败归因**：精确输出 `supported` / `declared_but_failed` / `not_declared` / `skipped` 计数，并联动 `hardware` 运行时探针、Linux 渲染节点权限与 GPU 驱动崩溃退出码分类为 `no_device`、`permission_denied`、`driver_version_unsupported`、`missing_runtime`、`hardware_feature_unsupported`、`pixel_format_mismatch`、`filter_init_failed`、`muxer_incompatible`、`timeout` 或 `unknown_error`（默认精简 `stderr_summary`，传入 `--raw` 查看完整原始 stderr）；
  - **可复用的智能缓存**：基于安装指纹与主机 GPU/驱动状态计算 64 位 SHA-256 缓存键（10 分钟 TTL），支持 `--refresh` / `--no-cache` / `--cache-dir`。

### 2. 容器 × 编码兼容性短链实测（`Muxer × Codec`）
- 内置于 `preflight`，使用自动清理的可 seek 临时文件（兼容 `mp4`/`mov`/`avi`/`mkv`/`webm`/`flv` 等容器，并在受限系统临时目录环境下自动回退至受管缓存目录）：
  - 指定组合实测：`one-more-ffmpeg preflight --muxer mp4 --encoder flv --audio-encoder aac`（数十毫秒级精准捕获 `muxer_incompatible`）；
  - 常用编码矩阵实测：`one-more-ffmpeg preflight --muxer mp4 --codecs common`（按规范 codec ID 去重并择优选择快速编码器）。

### 3. 基于 `github.com/expr-lang/expr` 的声明式硬件加速推荐引擎
- 新增 `github.com/expr-lang/expr v1.18.2`（MIT，许可证全文已归档至 `third_party/licenses/`），在编译期对全部推荐规则执行静态类型检查；
- 独立评估**硬件解码**（`decode_hwaccel`）与**视频编码器**（`video_encoder`），支持 `--prefer balanced|speed|quality` 与 `--codecs h264,hevc,av1,vp9`：
  - 返回命中的可审计 `rule_id`、首选编码器、硬件解码推荐、CPU 软编回退（`software_fallback`）、滤镜链提示（`filter_chain_hint`）、备选编码器（`alternatives`）与极限低码率软编提示（`low_bitrate_note`）。

### 4. 5-Shell 动态补全与双平台实机验证
- 同步扩展 `bash` / `zsh` / `fish` / `pwsh` / `powershell` 动态补全，覆盖 `preflight` 及 `--scope` / `--prefer` / `--codecs` / `--muxer` / `--encoder` / `--audio-encoder` / `--decoder` / `--hwaccel` / `--filter`；
- 已完成 Windows 11（NVIDIA RTX 4060 + AMD Radeon 610M 混合双卡，成功捕获 `av1_amf` 硬件特性不支持、`hevc_vulkan` 驱动崩溃与 `mp4+flv` 容器不兼容）与 WSL2 Arch Linux（`/dev/dxg` + `purego` 零 CGO NVML 直通 + CUDA/NVENC 实测）双平台全量验证。

---

## 快速体验示例

```bash
# 1. 默认自动短链预检 + 硬件加速推荐（balanced）
one-more-ffmpeg preflight

# 2. 画质优先模式（高核数/AVX2 CPU 下自动推荐 libx264/libx265/libsvtav1 + 硬件解码）
one-more-ffmpeg preflight --prefer quality --codecs h264,hevc,av1

# 3. 容器 x 编码兼容性实测（单组合 & 常用矩阵）
one-more-ffmpeg preflight --muxer mp4 --encoder flv --audio-encoder aac
one-more-ffmpeg preflight --muxer mp4 --codecs common

# 4. 单点实测解码器、GPU 滤镜与编码器（--json 供 CodecPilot 等下游程序消费）
one-more-ffmpeg preflight --decoder h264_cuvid,h264 --filter bwdif_cuda,yadif --json
```

---

## 下一步计划（`v1.3.0` 正式稳定版）
- 根据 `v1.3.0-pre1` / `v1.3.0-pre2` 的实测反馈收敛细节后，移除 `hardware` 与 `preflight` 的 `[experimental]` 标注与 `experimental` JSON 字段，正式冻结全部 23 个一级命令与 23 个 `/v1` JSON 契约，合并至 `main` 并发布 `v1.3.0` 正式版。

> 本仓库公开 Release 不包含任何 `nonfree` FFmpeg 二进制；详细变更见 [`CHANGELOG.md`](../../CHANGELOG.md)。
