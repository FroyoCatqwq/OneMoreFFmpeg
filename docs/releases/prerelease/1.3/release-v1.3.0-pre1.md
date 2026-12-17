# OneMoreFFmpeg v1.3.0-pre1 (Prerelease)

> 发布日期：2026-12-15
> 类型：PRERELEASE（`v1.3.0` 第一批预览版；包含实验性 `hardware` 一级命令、组件帮助深度结构化、契约单次序列化去重与多模块平台底层加固，欢迎通过 `one-more-ffmpeg update --prerelease --apply` 下载实测反馈）

---

## 核心变更

### 1. `[experimental]` 新增独立一级命令 `one-more-ffmpeg hardware`
- **零 CGO、零外部 CLI 强依赖的本机硬件画像探测**（JSON 契约 `onemoreffmpeg.hardware/v1`，预览期标记 `experimental: true`，人类输出标注 `[experimental]`，稳定后将于 `v1.3.0` 正式版转正冻结）：
  - **CPU 与 SIMD 指令集**：基于 `github.com/klauspost/cpuid/v2 v2.4.2` 微秒级采集厂商、品牌名、物理/逻辑核数、L2/L3 缓存、混合大小核标志与 `SSE4.2` / `AVX` / `AVX2` / `FMA3` / `AVX-512` / `AES-NI` / `SHA` / `VPCLMULQDQ` / `NEON` 指令集；
  - **主机、内存与挂载诊断**：基于 `github.com/shirou/gopsutil/v4 v4.26.11` 与 `github.com/moby/sys/mountinfo v0.8.0` 识别 OS/发行版/内核/WSL2/容器、物理总内存与可用内存、以及工作目录/数据目录所在挂载点文件系统类型与 `noexec` 标志；
  - **Windows GPU 探测**：纯原生调用 `dxgi.dll`（`CreateDXGIFactory1` → `EnumAdapters1` → `GetDesc1`）精确采集 64 位专用显存/共享内存、PCI `VendorId`/`DeviceId`、`DXGI_ADAPTER_FLAG_SOFTWARE` 软渲染标记，自动过滤虚拟渲染器（传入 `--include-virtual` 可查看）并去重间接显示驱动（IDDCX）造成的核显重复条目；
  - **Linux / WSL2 GPU 探测**：读取 `/sys/class/drm/card*` 与 `/dev/dri/renderD*` + WSL2 `/dev/dxg`，通过 `golang.org/x/sys/unix` 校验设备读写权限、通过 `github.com/moby/sys/user v0.5.1` 检测用户是否属于 `video`/`render` 组并输出可执行修复提示、通过仅限 Linux 的 `github.com/jaypipes/ghw v0.27.0` 离线补全 PCI 设备可读名称；
  - **零 CGO 运行时驱动库探查**：基于 `github.com/ebitengine/purego v0.11.3` 动态探测 `nvml.dll`/`libnvidia-ml.so.1`（WSL2 下可直出宿主机 NVIDIA 显卡名与显存）、`nvcuda.dll`/`libcuda.so.1`、`libva.so.2` 与 `vulkan-1.dll`/`libvulkan.so.1`（传入 `--no-runtime-probe` 可跳过），结合活跃显卡精准推导 `candidate_backends`（不会在独显离线时误报 `cuda`）。

### 2. `capabilities topic` 组件帮助深度结构化（非实验，向后兼容 `capability-help/v1`）
- 在 `CapabilityHelpData` 与 `HelpInfo` 新增 `omitempty` 强类型约束字段：
  - 视频/硬件编码器：`supported_pixel_formats`、`supported_framerates`、`supported_hw_devices`；
  - 音频编码器：`supported_sample_rates`（`[]int`）、`supported_sample_formats`、`supported_channel_layouts`；
  - 封装格式（含 `topic format=mp4` 合并查询）：`muxer_defaults`（`common_extensions`、`mime_type`、`default_video_codec`、`default_audio_codec`、`default_subtitle_codec`）；
- 在 `HelpOption` 新增 `default`、`min`、`max` 字段（自动解析 FFmpeg 的 `(from X to Y)` 与 `(default Z)`，保持原 `description` 100% 向后兼容）；帮助缓存键升为 `help-v2:` 自动刷新旧缓存。

### 3. 契约序列化减重与底层平台加固
- **契约单次序列化去重**：新增 `contracts.ValidateResult`，将 `writeResult` 热路径的 4 次 `json.Marshal` + 3 次 `json.Unmarshal` 缩减为 1 次 `Marshal` + 1 次 `Unmarshal`；
- **Windows Reparse Point 重构**：引入 `github.com/Microsoft/go-winio v0.6.4`（仅 Windows 编译），用 `winio.EncodeReparsePoint` / `winio.DecodeReparsePoint` 替代手写二进制字节拼装并新增 `platform.ReadLinkTarget`；
- **`moby/sys` 与 `gopsutil/v4` 平台强化**：
  - `github.com/moby/sys/symlink v0.3.1`：在 `platform.ResolveInScope` 提供作用域内符号链接安全解析；
  - `github.com/moby/sys/mountinfo v0.8.0`：`doctor` 自动检测 `data-root` 所在挂载点是否设置了 `noexec`；
  - `github.com/moby/sys/sequential v0.8.0`：`download` 大文件 SHA-256 校验启用顺序扫描读优化；
  - `github.com/shirou/gopsutil/v4/process`：统一跨平台 `completion detect` 父进程链遍历，移除 3 个平台专用文件。

---

## 快速体验示例

```bash
# 1. 实验性本机硬件画像（人类可读 / 含虚拟适配器 / 机器可读 JSON）
one-more-ffmpeg hardware
one-more-ffmpeg hardware --include-virtual
one-more-ffmpeg hardware --json

# 2. 查看组件帮助深度结构化字段（支持像素格式、音频采样率、封装默认编码与选项范围/默认值）
one-more-ffmpeg capabilities topic encoder=libx264 --json
one-more-ffmpeg capabilities topic encoder=aac --json
one-more-ffmpeg capabilities topic format=mp4 --json
```

---

## 已知说明与后续预览计划
- Linux 二进制因引入 `ebitengine/purego` 动态探查系统 GPU 库而依赖标准 glibc 动态链接器（与上游 FFmpeg-Builds 的 glibc 要求一致）；
- 下一预览版 **`v1.3.0-pre2`** 将交付实验性 `one-more-ffmpeg preflight`（硬件编解码/滤镜 1～3 帧短链实测、容器 × 编码 `Muxer × Codec` 实测，以及基于 `expr-lang/expr` 的声明式硬件加速决策引擎）。

> 本仓库公开 Release 不包含任何 `nonfree` FFmpeg 二进制；详细变更见 [`CHANGELOG.md`](../../CHANGELOG.md)。
