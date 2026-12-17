# OneMoreFFmpeg v1.3.0 正式版发布说明

> **发布日期**：2026-12-17 · **通道**：正式版（Stable） · **分支系列**：`1.3.x`
> **前置稳定版**：[`v1.2.14`](../1.2/release-v1.2.14.md) · **预览演进记录**：[`1.3.x Prerelease CHANGELOG`](../../prerelease/1.3/CHANGELOG.md)（`v1.3.0-pre1` – `v1.3.0-pre11`）

`v1.3.0` 是 OneMoreFFmpeg 的重要里程碑正式版，完整合入 `v1.3.0-pre1` 至 `v1.3.0-pre11` 的全部能力并完成审计加固与转正，将 OneMoreFFmpeg 从“FFmpeg 安装与能力查询工具”推进至**“硬件画像 + 能力解析 + 短链真可播预检 + 命令诊断 + 高可靠下载安装”**一体化 CLI 引擎。

---

## 核心亮点

### 1. `hardware` 与 `preflight` 正式转正（移出 `[experimental]`）

- **主机硬件画像（`one-more-ffmpeg hardware` / `onemoreffmpeg.hardware/v1`）**
  - 纯 Go 零 CGO 采集 CPU 厂商/品牌/核心拓扑/L2·L3 缓存/SIMD、物理与可用内存、OS/内核/WSL2/容器与挂载点 `noexec` 状态；
  - Windows 原生 `dxgi.dll` 枚举显存与 PCI ID 并去重 IDDCX 重复核显；Linux 结合 `/sys/class/drm`、`/dev/dri/renderD*`（含 `render`/`video` 组权限检查）、`/dev/dxg`（WSL2）与离线 PCI 名称识别虚拟 GPU（VirtIO/QXL/Bochs/VMware/VirtualBox/llvmpipe）；
  - 零 CGO `purego` 动态探查 NVML、CUDA、VAAPI、Vulkan 运行时版本，并输出 GPU 分类置信度（`confidence`）、依据（`evidence`）与来源（`source`），自动推导候选加速后端 `candidate_backends`。
- **真实可运行短链预检（`one-more-ffmpeg preflight` / `onemoreffmpeg.preflight/v1`）**
  - 严格要求显式目标（`--all`、`--scope hardware`、`--codec`、`--codecs`、`--decoder`、`--hwaccel`、`--filter` 或 `--format` 搭配编码器/`--all`），禁止无意义默认探测；
  - 全部编码器（视频/音频/图像/字幕）与输出格式均从当前 FFmpeg 构建动态解析，拒绝写死固定列表；
  - 升级合成测试素材为 **10 帧高噪 YUY2 视频 + 0.4s 1760Hz 高音音频**，支持自适应分辨率/帧率/像素格式/色彩空间/码率/位图字幕约束（覆盖 `h261`/`h263`/`mpeg1video`/`mpeg2video`/`libvvenc`/`dnxhd`/`g723_1`/`libopencore_amrnb`/`dvdsub`/`dvbsub`/`xsub` 等）；
  - 输出格式探针默认执行 **`ffprobe` + `ffmpeg` 全解码回环 + 真画（`blackdetect`）/真声（`volumedetect`）/多格式软硬字幕（SRT/ASS/VTT/mov_text/蓝光 HDMV PGS/DVD `dvdsub`/DVB `dvbsub`）真显画** 校验，可选 `--verify-play` 追加无头 `ffplay` 实播验证；支持音频容器内嵌封面图（`attached_pic`，如 `flac+mjpeg`、`mp3+png`）；
  - 支持 `--input` 本地素材与已认证 **SMB2/SMB3**（盘符或 Windows UNC `\\server\share\...`，严禁 SMB1/匿名，强制网络健康门禁与 1 帧解码体检，精准诊断 `libdavs2` 8-bit 无法解码 10-bit AVS2 等缺陷）；
  - 支持 `--status`（含 `verified` 真支持）与 `--tag` 双过滤、每项探测返回清晰的 `verification_stage`（`smoke_tested`/`input_decode_verified`/`output_verified`/`playback_verified`/`failed`/`not_declared`/`skipped`），以及分级输入内容指纹缓存（`full_sha256` / `sampled_sha256` / `params_only`）。

### 2. `capabilities` 深度增强与并发命令诊断

- **并发 FFmpeg 命令校验与建议（`capabilities check-args` / `onemoreffmpeg.capability-check-args/v1`）**：基于 `mvdan.cc/sh/v3` 安全分词与 `alitto/pond/v2` 有界并发，对完整或部分 FFmpeg 命令执行静态分析 + 隔离实测，指出拼写/位置/滤镜/封装错误并给出 `suggested_command`。
- **格式扩展名别名与概念分层（`capabilities formats --match` / `topic format=<alias>`）**：支持 `mkv`/`jpg`/`png`/`jxl`/`ts`/`m2ts`/`wmv`/`rmvb`/`vtt`/`pgs`/`heic`/`y4m`/`m1v`/`m2v` 等别名匹配，模型严格分离容器、`Muxers`、`Demuxers` 与裸码流，并在人类输出 `hint:` 及可选 JSON `match_hints[]` 中给出关联编码器提示。
- **全能力 `--flags` 引擎升级与严格校验**：支持逗号分隔 **AND** 组合、滤镜 I/O 拓扑（`Video`/`Audio`/`Source`/`Sink`/`Dynamic`/`V->V` + `T`/`S`/`C`）、像素位深/分量（`8-8-8`/`10bit`/`12bpp`/`3ch`/`I`/`O`/`H`/`P`/`B`）、采样格式与声道属性；严格拒绝空逗号 token（如 `Video,,Timeline`、`,Video`、`Video,`）与无标志列类别（`hwaccels`/`bsfs`/`buildconf`）并返回 `OMF-E7001`。
- **组件帮助深度结构化**：`capabilities topic` 补充 `supported_pixel_formats`、`supported_framerates`、`supported_hw_devices`、`supported_sample_rates`、`supported_sample_formats`、`supported_channel_layouts`、`muxer_defaults` 以及选项 `default`/`min`/`max`。

### 3. 下载安装提速、网络高可靠与跨 Shell / 管道体验

- **平台运行基线与启动硬门禁**：全面采用 `GOAMD64=v2`（`x86-64-v2`）、Linux `glibc >= 2.28`（拒绝 musl）与 Windows 10 1809 / Windows Server 2019+（移除 `i386`），启动即校验并在不满足时返回结构化 `OMF-E1004`。
- **下载断点续传、低速自动切镜像与纯 Go 解压提速**：
  - 支持 HTTP/3（QUIC）自动回退 HTTP/2/1.1（默认静默 Linux UDP 缓冲区提示，跳过非 H3 GitHub 端点）；
  - `official` 解析接入 `hashicorp/go-retryablehttp` 重试与每日构建窗口回退；已安装最新托管版自动跳过重复下载重装；
  - 中断/断流保留 `.part` 自动 HTTP `Range` 续传，持续低于 `--min-speed`（默认 `512 KiB/s`）自动切镜像续传；
  - 纯 Go 解压接入 512 KiB 缓冲、`klauspost/compress` 并发 `.zip` 与同文件系统 O(1) 移入，并展示分阶段安装进度。
- **全局 CLI 与管道加固**：
  - 一级命令按需 `--help` / `--usage`，彻底修复 `--input --usage` 等带值标志吞没帮助参数的问题；
  - `completion update` 与 `update --apply` 自动同步刷新全部已安装的 5-Shell 动态补全钩子；
  - 新增全局 `--compact` 输出与跨平台只读管道关闭监听（Linux `unix.Poll` / Windows `NtQueryInformationFile`，区分查询失败与确认断管），对接 `jq`/`head`/`more`/`less`/`rg`/`grep`/`awk`/`cut`/`time` 时下游断管立即取消在途探测并静默退出 `0`；
  - 完善 `onemoreffmpeg.config/v1` TOML 配置节（`[output]`、`[network].http3`、`[cache]`、`[capabilities]`、`[preflight]`、`[update]`）及配置参考文档 [`CONFIGURATION.md`](../../../reference/CONFIGURATION.md)。

---

## 升级与校验

- **从 `v1.2.14` 升级**：执行 `one-more-ffmpeg update --apply`（自更新后自动刷新已安装的 Shell 补全钩子），或从下方下载对应平台二进制/便携压缩包并校验 `SHA256SUMS.txt`。
- **契约兼容性**：`v1.3.0` 保持全部 `/v1` JSON 信封与既有命令向后兼容（23 个冻结一级命令 / 24 个 `/v1` data schema，全部由 `freeze_test.go` 与 `contract.schema.json` 守护）。
- **便携压缩包内容**：`.zip` / `.tar.gz` 均内置 `LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml`、`docs/{USAGE,HOWTO,CONFIGURATION,CHANGELOG,release-v1.3.0}.md` 与 `man/one-more-ffmpeg.1`，并随附 Anchore Syft SPDX SBOM（`*.spdx.json`）及 GitHub Build Provenance 证明。

---

## 完整变更明细

- 1.3.x 正式版变更日志：[`docs/releases/stable/1.3/CHANGELOG.md`](CHANGELOG.md)
- 1.3.x 预览版演进记录（`pre1`–`pre11`）：[`docs/releases/prerelease/1.3/CHANGELOG.md`](../../prerelease/1.3/CHANGELOG.md)
- 全系列总索引：[`docs/releases/CHANGELOG.md`](../../CHANGELOG.md)
