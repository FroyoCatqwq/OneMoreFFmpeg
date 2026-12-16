# OneMoreFFmpeg v1.3.0-pre5（预览版 / Prerelease）

> **发布日期**：2026-12-16  
> **状态**：Prerelease（`v1.3.0` 第五批预览版；包含实验性一级命令 `hardware` 与 `preflight`）  
> **升级方式**：`one-more-ffmpeg update --prerelease --apply`

本预览版聚焦真实 Linux 虚拟机（Ubuntu 20.04.6 ESM / QEMU）与 Windows 实测中暴露的 5 类核心体验与准确性问题：消除虚拟机 `hardware` 警告噪音、强化像素格式/色彩空间约束自适应与 `lavapipe` 精准归因、引入 **`ffprobe` + `ffmpeg` 解码回环 + 可选 `--verify-play` 无头 `ffplay` 真可播校验**、将测试素材升级为 **10 帧视频 / 0.4s 音频 + 多流伴随封装**、增加 **>2 秒慢探测等待提醒**，以及补齐全链路系统与 FFmpeg 全家桶指令日志。

---

## 核心变更

### 1. 输出格式“真可播”回环校验（解决 `rm` 等封装器假兼容）
- **根因解决**：FFmpeg 部分老旧封装器（如 `rm`）不会拒绝未知视频编码，而是静默将其打标为 `rv20` 并返回退出码 `0`，产出无法解码播放的损坏文件。
- **默认回环验证（`internal/feature/preflight/verify.go`）**：所有 `--format` 探测在 FFmpeg 封装成功后，自动追加：
  1. 输出文件非空检查；
  2. **`ffprobe -count_frames -of json`**：校验容器可正常解复用、主编码器对应的 `codec_name` 与期望编码族一致、可读帧数 > 0 且无头/解码错误；
  3. **`ffmpeg -v error -xerror -i <out> -f null -`** 完整解码回环（纯字幕容器走 `-map 0 -c copy` 验证）。
- **实测效果**：`one-more-ffmpeg preflight --format rm --all` 从误报 64 个编码器精准收敛为真正可解码播放的 **7 个 RealMedia 编码器**（`aac`、`aac_mf`、`ac3`、`ac3_fixed`、`real_144`、`rv10`、`rv20`）。
- **可选 `--verify-play`（无头 `ffplay` 实播校验）**：追加使用 `SDL_VIDEODRIVER=dummy SDL_AUDIODRIVER=dummy` 无头运行 `ffplay` 实播校验（不弹窗口，同时检测退出码与 stderr 解码错误；若当前安装缺少 `ffplay`，自动发出 `OMF-W1002` 警告并保留 `ffprobe` + `ffmpeg` 解码结果）。

### 2. 10 帧多流测试素材 & 像素格式 / 色彩空间自适应
- **测试素材延长**：视频编码器/解码器/滤镜实测升级为 **10 帧**（`-frames:v 10`，静态图保持 1 帧），音频延长至 **0.4 秒**（`-t 0.4`），默认单探针超时提升至 **8 秒**（缓存版本升至 `preflight-v4`）。
- **多流容器伴随封装**：单视频编码做多流容器兼容探测时，自动附带容器默认兼容的伴随音频流与伴随字幕流（如 `mp4` 自动附带 `aac` + `mov_text`）联合测试；若伴随流导致异常会自动回退至视频+音频或纯视频，绝不误伤主视频编码结论。
- **色彩空间与像素格式约束**：新增 `-colorspace` / `-color_primaries` / `-color_trc` / `-color_range` 探针支持，内置 `libvvenc`（10-bit `yuv420p10le` + BT.709）、`libx264rgb`（`rgb24`）、`prores`/`prores_aw`/`prores_ks`/`cfhd`/`liboapv`（`yuv422p10le`）约束与 `note:` 说明；动态重试跳过硬件专用像素格式。
- **修复 `lavapipe` 软 Vulkan 误判**：虚拟机 Mesa `lavapipe` 环境下 `av1_vulkan` 不再误报 `pixel_format_mismatch`，而是精准归因 `hardware_feature_unsupported` 并提示缺少 `VK_KHR_video_encode_queue`。

### 3. 慢探测等待提醒 & 全链路指令/系统日志
- **>2s 自动等待提醒（`internal/feature/preflight/progress.go`）**：批量/慢编码探测运行超过 2 秒后自动向 `stderr` 周期性打印进度与当前耗时编码器，提醒用户与下游程序耐心等待（`--quiet` 可静默，`--json` 下 `stdout` 保持 100% 纯净）。
- **完整系统与 FFmpeg 指令日志**：传入 `--log-level info` / `debug` / `trace` 可在 `stderr` 完整追踪 `hardware` 的系统调用/sysfs/DXGI/dlopen 探测、`capabilities` 的 `ffmpeg` 与缓存命令，以及 `preflight` 的 `encode`/`ffprobe`/`decode`/`ffplay`/`retry` 工具名、阶段、完整命令行、退出码与耗时。

### 4. 修复虚拟机 `hardware` `numa_node` 警告与虚拟 GPU 分类
- `ghw.GPU` 新增 `WithDisableTopology()`、`WithDisableTools()` 与 `WithLogger(slog.New(slog.DiscardHandler))`，彻底消除 QEMU/KVM/云主机上的 `WARN: failed to read int from file: open /sys/class/drm/card0/device/numa_node` 噪音；
- 新增 QEMU/VirtIO（`0x1af4`）、Red Hat QXL（`0x1b36`）、Bochs（`0x1234`）、VMware（`0x15ad`）、VirtualBox（`0x80ee`）、Cirrus（`0x1013`）虚拟 GPU 识别，统一 `hardware` 与 `preflight` 的物理/虚拟显卡口径（`hardware --include-virtual` 仍可查看）。

---

## 快速体验

```bash
# 从 v1.3.0-pre4 直接升级到 v1.3.0-pre5（自动同步刷新已安装的 Shell 自动补全）
one-more-ffmpeg update --prerelease --apply

# 1. 验证虚拟机无 WARN 噪音与硬件系统探测日志
one-more-ffmpeg hardware
one-more-ffmpeg --log-level info hardware

# 2. 验证像素格式/色彩空间自适应与 lavapipe 精准归因
one-more-ffmpeg preflight --codecs libvvenc,libx264rgb,av1_vulkan --raw

# 3. 验证 RealMedia 真可播校验（自动剔除静默改标假兼容）与 >2s 等待提醒
one-more-ffmpeg preflight --format rm --all

# 4. 10 帧多流 + ffprobe/解码回环 + 无头 ffplay 实播校验 + 全链路命令日志
one-more-ffmpeg --log-level info preflight --format mp4 --codecs libx264,mpeg1video+mp2,flv+aac --verify-play
```

---

## 验证记录
- `go test -count=1 ./...` 全包通过；`go test -race`（`hardware`/`preflight`/`ffexec`/`logging`）0 竞态；
- Windows + Linux 交叉 `go vet ./...`、`golangci-lint`（0 issues）、`govulncheck`（0 vulns）、`actionlint`（0 issues）、`goreleaser check` 全部通过；
- Python `pytest` E2E（66 passed, 5 skipped）+ Robot Framework（5/5 passed）全绿；
- Windows 11 + WSL2 Arch Linux 真实 FFmpeg 实测通过（`--format rm --all` 精准收敛至 7 个真可播编码器，`--verify-play` 与 `--log-level info` 全链路日志 verified）。
